//go:build integration

package integration

import (
	"testing"

	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/order"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/routing"
)

func TestBatchRanksAcrossOrders(t *testing.T) {
	for _, strategy := range []string{"greedy", "batched"} {
		t.Run(strategy, func(t *testing.T) {
			f := setup(t)
			ctx := t.Context()
			car := f.driver(t, 0)
			far := trip
			far.Pickup.Lat -= 0.01
			var first order.Order
			check(t, f.request(ctx, "POST", "/orders", booking(f.quote(t, far)), 201, &first))
			second := f.newOrder(t)
			third := f.newOrder(t)
			m := f.Matcher()
			m.Config.Strategy = strategy
			m.Estimator = routing.StraightLine{EarthRadius: m.Config.EarthRadius, Speed: m.Config.Speed}
			check(t, m.Sweep(ctx))
			want := first.ID
			if strategy == "batched" {
				// The second and third requests are equally close. The older one wins.
				want = second.ID
			}
			for _, id := range []string{first.ID, second.ID, third.ID} {
				got, err := f.Orders.Get(ctx, id)
				check(t, err)
				if id == want {
					if got.Status != order.Matched || got.DriverID == nil || *got.DriverID != car.ID {
						t.Fatal("wrong winner", got)
					}
				} else if got.Status != order.Requested || got.DriverID != nil {
					t.Fatal("unexpected assignment", got)
				}
			}
		})
	}
}

func TestBatchTriesNextGroupAndPage(t *testing.T) {
	f := setup(t)
	ctx := t.Context()
	f.driver(t, 0)
	f.driver(t, 1)
	f.driver(t, 2)
	for range 3 {
		f.newOrder(t)
	}
	m := f.Matcher()
	m.Config.Strategy, m.Config.Limit, m.Config.PageSize = "batched", 1, 2
	check(t, m.Sweep(ctx))
	got, err := f.Orders.List(ctx, true)
	check(t, err)
	seen := map[string]bool{}
	for _, o := range got {
		if o.Status != order.Matched || o.DriverID == nil || seen[*o.DriverID] {
			t.Fatal("expected distinct assignments", got)
		}
		seen[*o.DriverID] = true
	}
	if len(seen) != 3 {
		t.Fatal("missed a group or page", seen)
	}
}
