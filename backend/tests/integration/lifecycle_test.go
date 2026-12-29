//go:build integration

package integration

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/driver"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/order"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/routing"
)

func TestLifecycle(t *testing.T) {
	f := setup(t)
	ctx := t.Context()
	check(t, f.request(ctx, "GET", "/ready", nil, 200, nil))
	check(t, f.request(ctx, "POST", "/orders", map[string]any{"price": 1}, 400, nil))
	check(t, f.request(ctx, "POST", "/orders", trip, 400, nil))
	check(t, f.request(ctx, "POST", "/quotes", order.Trip{Pickup: trip.Pickup, Destination: trip.Pickup}, 422, nil))
	d := f.driver(t, 0)
	far := f.driver(t, 5)
	o := f.newOrder(t)
	path := "/orders/" + o.ID
	action := map[string]string{"driver_id": d.ID}
	check(t, f.request(ctx, "POST", path+"/pickup", action, 409, nil))
	check(t, f.Matcher().Match(ctx, o))
	check(t, f.request(ctx, "GET", path, nil, 200, &o))
	if o.Status != order.Matched || o.DriverID == nil || *o.DriverID != d.ID || o.Estimator == nil || *o.Estimator != "straight_line" || o.IsEstimate == nil || !*o.IsEstimate {
		t.Fatal(o)
	}
	check(t, f.request(ctx, "POST", path+"/pickup", map[string]string{"driver_id": far.ID}, 409, nil))
	check(t, f.request(ctx, "POST", path+"/pickup", action, 200, nil))
	check(t, f.request(ctx, "POST", path+"/cancel", nil, 409, nil))
	check(t, f.request(ctx, "POST", path+"/complete", action, 200, &o))
	if o.Version != 4 || o.Status != order.Completed {
		t.Fatal(o)
	}
	check(t, f.request(ctx, "POST", path+"/complete", action, 409, nil))
	var active []order.Order
	check(t, f.request(ctx, "GET", "/orders?active=true", nil, 200, &active))
	if len(active) != 0 {
		t.Fatal(active)
	}
	for _, match := range []bool{false, true} {
		second := f.newOrder(t)
		if match {
			check(t, f.Matcher().Match(ctx, second))
		}
		check(t, f.request(ctx, "POST", "/orders/"+second.ID+"/cancel", nil, 200, &second))
		if second.Status != order.Cancelled || (match && (second.DriverID == nil || *second.DriverID != d.ID)) {
			t.Fatal(second)
		}
	}
	var drivers []driver.View
	check(t, f.request(ctx, "GET", "/drivers", nil, 200, &drivers))
	if len(drivers) != 2 || !drivers[0].Available || !drivers[1].Available {
		t.Fatal(drivers)
	}
	var events int
	check(t, f.Orders.DB.QueryRow(ctx, "SELECT count(*) FROM outbox").Scan(&events))
	if events != 9 {
		t.Fatal(events)
	}
}

func TestCancelVersusPickup(t *testing.T) {
	f := setup(t)
	d := f.driver(t, 0)
	ctx := t.Context()
	o := f.newOrder(t)
	together(t, 2, func(_ int) error { return f.Matcher().Match(ctx, o) })
	var wins atomic.Int32
	together(t, 2, func(i int) error {
		next := []order.Status{order.Cancelled, order.PickedUp}[i]
		_, err := f.Orders.Transition(ctx, o.ID, next, d.ID)
		if errors.Is(err, order.ErrTransition) {
			return nil
		}
		if err == nil {
			wins.Add(1)
		}
		return err
	})
	got, err := f.Orders.Get(ctx, o.ID)
	check(t, err)
	if wins.Load() != 1 || got.Version != 3 || (got.Status != order.Cancelled && got.Status != order.PickedUp) {
		t.Fatal(wins.Load(), got)
	}
}

func TestDriverIndexUnderContention(t *testing.T) {
	f := setup(t)
	ctx := t.Context()
	d := f.driver(t, 0)
	orders := []order.Order{f.newOrder(t), f.newOrder(t)}
	var wins atomic.Int32
	// Bypass the service deliberately: only the database can protect these writes.
	together(t, 2, func(i int) error {
		tx, err := f.Orders.DB.Begin(ctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(ctx)
		_, err = tx.Exec(ctx, "UPDATE orders SET status='MATCHED',driver_id=$1 WHERE id=$2", d.ID, orders[i].ID)
		if err != nil {
			var pg *pgconn.PgError
			if errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == "orders_one_active_per_driver" {
				return nil
			}
			return err
		}
		if err = tx.Commit(ctx); err != nil {
			return err
		}
		wins.Add(1)
		return nil
	})
	if wins.Load() != 1 {
		t.Fatalf("commits=%d", wins.Load())
	}
	var winner, waiting string
	db := f.Orders.DB
	check(t, db.QueryRow(ctx, "SELECT id FROM orders WHERE status='MATCHED'").Scan(&winner))
	check(t, db.QueryRow(ctx, "SELECT id FROM orders WHERE status='REQUESTED'").Scan(&waiting))
	_, err := db.Exec(ctx, "UPDATE orders SET status='PICKED_UP' WHERE id=$1", winner)
	check(t, err)
	_, err = db.Exec(ctx, "UPDATE orders SET status='MATCHED',driver_id=$1 WHERE id=$2", d.ID, waiting)
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.ConstraintName != "orders_one_active_per_driver" {
		t.Fatalf("expected index conflict: %v", err)
	}
	_, err = db.Exec(ctx, "UPDATE orders SET status='COMPLETED' WHERE id=$1", winner)
	check(t, err)
	_, err = db.Exec(ctx, "UPDATE orders SET status='MATCHED',driver_id=$1 WHERE id=$2", d.ID, waiting)
	check(t, err)
}

func TestOutboxFailureRollsBack(t *testing.T) {
	f := setup(t)
	ctx := t.Context()
	f.driver(t, 0)
	o := f.newOrder(t)
	db := f.Orders.DB
	q := f.quote(t, trip)
	_, err := db.Exec(ctx, "ALTER TABLE outbox ADD CONSTRAINT reject_new CHECK(false) NOT VALID")
	check(t, err)
	if _, err = f.Orders.Create(ctx, q.ID); err == nil {
		t.Fatal("expected create failure")
	}
	if err = f.Matcher().Match(ctx, o); err == nil {
		t.Fatal("expected claim failure")
	}
	if _, err = f.Orders.Transition(ctx, o.ID, order.Cancelled, ""); err == nil {
		t.Fatal("expected cancellation failure")
	}
	var count, events int
	check(t, db.QueryRow(ctx, "SELECT count(*),(SELECT count(*) FROM outbox) FROM orders").Scan(&count, &events))
	stored, err := f.Orders.Get(ctx, o.ID)
	check(t, err)
	if count != 1 || events != 1 || stored.Version != 1 || stored.Status != order.Requested || stored.DriverID != nil {
		t.Fatal(count, events, stored)
	}
	_, err = db.Exec(ctx, "ALTER TABLE outbox DROP CONSTRAINT reject_new")
	check(t, err)
	check(t, f.request(ctx, "POST", "/orders", booking(q), 201, nil))
}

func TestFilterLocationsAndRetry(t *testing.T) {
	f := setup(t)
	ctx := t.Context()
	d := f.driver(t, 0)
	path := "/drivers/" + d.ID
	for _, tc := range []struct {
		age    time.Duration
		status int
	}{{31 * time.Second, 409}, {time.Second, 409}, {-time.Minute, 400}} {
		p := driver.Position{Point: trip.Pickup, ObservedAt: time.Now().Add(-tc.age)}
		check(t, f.request(ctx, "PUT", path+"/location", p, tc.status, nil))
	}
	check(t, f.request(ctx, "PATCH", path, map[string]bool{"online": false}, 200, nil))
	other := f.driver(t, 1)
	// Preserve GEO membership but simulate expired metadata.
	check(t, f.Drivers.Redis.Del(ctx, "run:{"+f.Orders.RunID+"}:driver:"+other.ID).Err())
	o := f.newOrder(t)
	m := f.Matcher()
	m.Config.Limit = 1
	check(t, m.Sweep(ctx))
	got, err := f.Orders.Get(ctx, o.ID)
	check(t, err)
	if got.Status != order.Requested {
		t.Fatal(got)
	}
	valid := f.driver(t, 2)
	check(t, m.Sweep(ctx))
	got, err = f.Orders.Get(ctx, o.ID)
	check(t, err)
	if got.DriverID == nil || *got.DriverID != valid.ID {
		t.Fatal(got)
	}
}

func TestPollingResumesAfterCapacityReturns(t *testing.T) {
	f := setup(t)
	ctx := t.Context()
	d := f.driver(t, 0)
	m := f.Matcher()
	m.Config.PageSize = 1
	// An unreachable order on page one must not block later orders.
	far := trip
	far.Pickup.Lon = 106.95
	first, err := f.Orders.Create(ctx, f.quote(t, far).ID)
	check(t, err)
	second := f.newOrder(t)
	third := f.newOrder(t)
	check(t, m.Sweep(ctx))
	busy, err := f.Orders.Get(ctx, second.ID)
	check(t, err)
	if busy.Status != order.Matched || busy.DriverID == nil || *busy.DriverID != d.ID {
		t.Fatal(busy)
	}
	page, err := f.Orders.Waiting(ctx, nil, 10)
	check(t, err)
	if len(page) != 0 {
		t.Fatal("worker should skip the full fleet")
	}
	_, err = f.Orders.Transition(ctx, second.ID, order.Cancelled, "")
	check(t, err)
	check(t, m.Sweep(ctx))
	for id, want := range map[string]order.Status{first.ID: order.Requested, second.ID: order.Cancelled, third.ID: order.Matched} {
		got, err := f.Orders.Get(ctx, id)
		check(t, err)
		if got.Status != want {
			t.Fatalf("%s: got %s want %s", id, got.Status, want)
		}
	}
}

func TestDriverMovedBeyondRadius(t *testing.T) {
	f := setup(t)
	ctx := t.Context()
	moved := f.driver(t, 0)
	// Reproduce an earlier GEO hit followed by a newer, out-of-radius position.
	key := "run:{" + f.Orders.RunID + "}:driver:" + moved.ID
	check(t, f.Drivers.Redis.HSet(ctx, key, "lon", 106.95).Err())
	o := f.newOrder(t)
	check(t, f.Matcher().Match(ctx, o))
	got, err := f.Orders.Get(ctx, o.ID)
	check(t, err)
	if got.Status != order.Requested {
		t.Fatalf("outside radius: got %s, want REQUESTED", got.Status)
	}
}

func TestStaleAfterLockWait(t *testing.T) {
	f := setup(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	d := f.driver(t, 0)
	o := f.newOrder(t)
	tx, err := f.Orders.DB.Begin(ctx)
	check(t, err)
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, "SELECT FROM drivers WHERE id=$1 FOR UPDATE", d.ID)
	check(t, err)
	// Use the database clock so the snapshot starts inside the 30s window.
	var observed time.Time
	check(t, tx.QueryRow(ctx, "SELECT clock_timestamp() - interval '29 seconds'").Scan(&observed))
	done := make(chan error, 1)
	go func() {
		_, err := f.Orders.Claim(ctx, o.ID, d.ID, observed, routing.Estimate{Estimator: "straight_line", IsEstimate: true})
		done <- err
	}()
	var sawWait bool
	for {
		var waiting, expired bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM pg_locks WHERE NOT granted AND locktype='transactionid'
 AND transactionid=pg_current_xact_id()::xid),clock_timestamp() > $1::timestamptz + interval '30 seconds'`, observed).Scan(&waiting, &expired)
		check(t, err)
		if waiting && !expired {
			sawWait = true
		}
		if expired {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	check(t, tx.Commit(ctx))
	if err := <-done; !sawWait || !errors.Is(err, order.ErrUnavailable) {
		t.Fatalf("waiting before expiry=%v result=%v", sawWait, err)
	}
	got, err := f.Orders.Get(ctx, o.ID)
	check(t, err)
	if got.Status != order.Requested {
		t.Fatal(got)
	}
}
