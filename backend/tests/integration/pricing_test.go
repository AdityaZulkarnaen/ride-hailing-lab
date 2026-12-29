//go:build integration

package integration

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/order"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/platform"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/pricing"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/session"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/simulator"
)

func TestSingleUseQuote(t *testing.T) {
	f := setup(t)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	q := f.quote(t, trip)
	var winners atomic.Int32
	var conflicts atomic.Int32
	var ids [100]string
	together(t, 100, func(i int) error {
		var reply struct {
			ID    string `json:"id"`
			Error struct {
				Code    string
				OrderID string `json:"order_id"`
			}
		}
		// Collect both possible responses, then verify their status and identity.
		status, err := f.send(ctx, "POST", "/orders", booking(q), &reply)
		if err != nil {
			return err
		}
		switch {
		case status == 201 && reply.ID != "":
			winners.Add(1)
			ids[i] = reply.ID
		case status == 409 && reply.Error.Code == "QUOTE_USED":
			conflicts.Add(1)
			ids[i] = reply.Error.OrderID
		default:
			return fmt.Errorf("unexpected status %d: %+v", status, reply)
		}
		return nil
	})
	if winners.Load() != 1 || conflicts.Load() != 99 {
		t.Fatal(winners.Load(), conflicts.Load())
	}
	for _, id := range ids {
		if id != ids[0] || id == "" {
			t.Fatal(ids)
		}
	}
	check(t, f.request(ctx, "POST", "/orders/"+ids[0]+"/cancel", nil, 200, nil))
	check(t, f.request(ctx, "POST", "/orders", booking(q), 409, nil))
	var n, events int
	check(t, f.Orders.DB.QueryRow(ctx, "SELECT count(*),(SELECT count(*) FROM outbox) FROM orders").Scan(&n, &events))
	if n != 1 || events != 2 {
		t.Fatal(n, events)
	}
	t.Log("1 created, 99 conflicts, one order ID, replay blocked after cancellation")
}

func TestQuoteExpiresAfterLock(t *testing.T) {
	f := setup(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	q := f.quote(t, trip)
	tx, err := f.Orders.DB.Begin(ctx)
	check(t, err)
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `UPDATE quotes SET expires_at=clock_timestamp()+interval '1 second' WHERE id=$1`, q.ID)
	check(t, err)
	done := make(chan error, 1)
	go func() { _, err := f.Orders.Create(ctx, q.ID); done <- err }()
	sawWait := false
	for {
		var waiting, expired bool
		check(t, tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM pg_locks WHERE NOT granted AND locktype='transactionid'
 AND transactionid=pg_current_xact_id()::xid),clock_timestamp()>=expires_at FROM quotes WHERE id=$1`, q.ID).Scan(&waiting, &expired))
		if expired {
			break
		}
		if waiting {
			sawWait = true
		}
		time.Sleep(10 * time.Millisecond)
	}
	check(t, tx.Commit(ctx))
	if err := <-done; !sawWait || !errors.Is(err, order.ErrExpired) {
		t.Fatal(sawWait, err)
	}
	var res struct{ Error struct{ Code string } }
	check(t, f.request(ctx, "POST", "/orders", booking(q), 409, &res))
	if res.Error.Code != "QUOTE_EXPIRED" {
		t.Fatal(res)
	}
}

func TestSpikeAndLockedPrice(t *testing.T) {
	f := setup(t)
	ctx := t.Context()
	q := f.quote(t, trip)
	_, err := f.Orders.DB.Exec(ctx, "UPDATE runs SET driver_count=1 WHERE id=$1", f.Orders.RunID)
	check(t, err)
	payload := session.Spike{Cell: q.Cell, Rate: 60, Seconds: 10}
	var spike session.Spike
	check(t, f.request(ctx, "POST", "/simulation/spikes", payload, 202, &spike))
	check(t, f.request(ctx, "POST", "/simulation/spikes", payload, 409, nil))
	e := simulator.Engine{URL: f.server.URL, Client: f.server.Client(), App: f.App}
	for range 11 {
		check(t, e.Step(ctx))
	}
	orders, err := f.Orders.List(ctx, true)
	check(t, err)
	if len(orders) != 10 {
		t.Fatal(len(orders))
	}
	for _, o := range orders {
		if pricing.NewGrid(f.Config).ID(o.Pickup) != q.Cell || o.QuoteID == nil || o.FareIDR == nil {
			t.Fatal(o)
		}
	}
	now := time.Now().Add(time.Minute)
	check(t, f.Sample(ctx, now))
	check(t, f.Sample(ctx, now))
	fresh := f.quote(t, trip)
	if fresh.Fare.BPS != 13750 || fresh.Fare.Total <= q.Fare.Total {
		t.Fatal(q.Fare, fresh.Fare)
	}
	other := trip
	other.Pickup.Lon += 0.012
	if f.quote(t, other).Fare.BPS != 10000 {
		t.Fatal("surge leaked to adjacent cell")
	}
	var cells []platform.Zone
	check(t, f.request(ctx, "GET", "/surge", nil, 200, &cells))
	if len(cells) != 1 || cells[0].ID != q.Cell || cells[0].BPS != 13750 || len(cells[0].Polygon) != 4 {
		t.Fatal(cells)
	}
	check(t, f.Drivers.Redis.Del(ctx, f.SurgeKey()).Err())
	check(t, f.request(ctx, "POST", "/quotes", trip, 503, nil))
	check(t, f.request(ctx, "GET", "/surge", nil, 503, nil))
	var placed order.Order
	check(t, f.request(ctx, "POST", "/orders", booking(q), 201, &placed))
	if placed.FareIDR == nil || *placed.FareIDR != q.Fare.Total || placed.Trip != q.Trip {
		t.Fatal(placed)
	}
	check(t, f.Sample(ctx, time.Now()))
	check(t, f.request(ctx, "GET", "/surge", nil, 200, nil))
	t.Logf("10 spike orders, locked=%d new=%d multiplier=%d", q.Fare.Total, fresh.Fare.Total, fresh.Fare.BPS)
}
