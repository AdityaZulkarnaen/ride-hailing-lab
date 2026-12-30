//go:build integration

package integration

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/order"
)

// The gate is released only after every participant has reached it.
func together(t *testing.T, n int, fn func(int) error) {
	t.Helper()
	gate := make(chan struct{})
	var ready sync.WaitGroup
	ready.Add(n)
	results := make(chan error, n)
	for i := range n {
		go func() {
			ready.Done()
			<-gate
			results <- fn(i)
		}()
	}
	ready.Wait()
	close(gate)
	for range n {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	if t.Failed() {
		t.FailNow()
	}
}

func TestHundredOrders(t *testing.T) {
	for _, mode := range []string{"concurrent_claims", "polling_worker", "batched_worker"} {
		t.Run(mode, func(t *testing.T) {
			f := setup(t)
			ctx, stop := context.WithTimeout(t.Context(), 20*time.Second)
			defer stop()
			quotes := make([]order.Quote, 100)
			unique := map[string]bool{}
			for i := range quotes {
				q := f.quote(t, trip)
				if unique[q.ID] {
					t.Fatal("duplicate quote")
				}
				unique[q.ID] = true
				quotes[i] = q
			}
			for i := range 10 {
				f.driver(t, i)
			}
			views, err := f.Drivers.List(ctx, nil)
			check(t, err)
			if len(views) != 10 {
				t.Fatal(len(views))
			}
			for _, v := range views {
				if !v.Available {
					t.Fatal("driver not available", v.ID)
				}
			}
			m := f.Matcher()
			passes := make(chan error, 1)
			done := make(chan struct{})
			m.Config.Strategy = "greedy"
			if mode == "batched_worker" {
				m.Config.Strategy = "batched"
			}
			if mode == "polling_worker" || mode == "batched_worker" {
				go func() {
					defer close(done)
					m.Run(ctx, func(err error) {
						select {
						case passes <- err:
						case <-ctx.Done():
						}
					})
				}()
				defer func() { stop(); <-done }()
				waitPass(t, ctx, passes)
			}
			orders := make([]order.Order, 100)
			together(t, 100, func(i int) error {
				return f.request(ctx, "POST", "/orders", booking(quotes[i]), 201, &orders[i])
			})
			seen := make(map[string]bool)
			for i, o := range orders {
				if o.QuoteID == nil || *o.QuoteID != quotes[i].ID || o.FareIDR == nil || *o.FareIDR != quotes[i].Fare.Total {
					t.Fatal("wrong quote or fare", i)
				}
				if o.ID == "" || seen[o.ID] || o.Status != order.Requested {
					t.Fatalf("invalid response %+v", o)
				}
				seen[o.ID] = true
			}
			if mode == "concurrent_claims" {
				together(t, 100, func(i int) error { return m.Match(ctx, orders[i]) })
			} else {
				// Drain any in-flight pass, then observe two complete sweeps after creation.
				for range 3 {
					waitPass(t, ctx, passes)
				}
				stop()
				<-done
			}
			f.verifyAssignments(t)
		})
	}
}

func waitPass(t *testing.T, ctx context.Context, passes <-chan error) {
	t.Helper()
	select {
	case err := <-passes:
		check(t, err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}

func (f *fixture) verifyAssignments(t *testing.T) {
	// Count orders and correlated outbox events in one PostgreSQL snapshot.
	var total, matched, drivers, waiting, requestedEvents, matchedEvents, events int
	err := f.Orders.DB.QueryRow(t.Context(), `
 SELECT count(*),count(*) FILTER (WHERE status='MATCHED'),
 count(DISTINCT driver_id) FILTER (WHERE status='MATCHED'),
 count(*) FILTER (WHERE status='REQUESTED' AND driver_id IS NULL),
 (SELECT count(DISTINCT e.aggregate_id) FROM outbox e JOIN orders o ON o.id=e.aggregate_id WHERE e.event_type='order.requested' AND e.aggregate_version=1),
 (SELECT count(DISTINCT e.aggregate_id) FROM outbox e JOIN orders o ON o.id=e.aggregate_id WHERE e.event_type='order.matched' AND e.aggregate_version=2 AND o.status='MATCHED' AND e.payload->>'driver_id'=o.driver_id::text),
 (SELECT count(*) FROM outbox)
 FROM orders`).Scan(&total, &matched, &drivers, &waiting, &requestedEvents, &matchedEvents, &events)
	check(t, err)
	report := fmt.Sprintf("total=%d MATCHED=%d unique_drivers=%d REQUESTED=%d duplicate_assignments=%d requested_events=%d matched_events=%d events=%d", total, matched, drivers, waiting, matched-drivers, requestedEvents, matchedEvents, events)
	t.Log(report)
	if total != 100 || matched != 10 || drivers != 10 || waiting != 90 || requestedEvents != 100 || matchedEvents != 10 || events != 110 {
		t.Fatal(report)
	}
}
