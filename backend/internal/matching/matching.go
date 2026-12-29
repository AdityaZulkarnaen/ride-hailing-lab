package matching

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/config"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/driver"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/order"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/routing"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/session"
)

type Matcher struct {
	Orders    order.Store
	Drivers   driver.Store
	Config    config.Matching
	Estimator routing.TravelTimeEstimator
	Timeout   time.Duration
}

type ranked struct {
	driver.Candidate
	eta routing.Estimate
}

func (m Matcher) Match(ctx context.Context, o order.Order) error {
	ids, err := m.Drivers.Nearby(ctx, o.Pickup, m.Config.Radius)
	if err != nil || len(ids) == 0 {
		return err
	}
	views, err := m.Drivers.List(ctx, ids)
	if err != nil {
		return err
	}
	// Positions may change between GEOSEARCH and the metadata read.
	// Recheck the radius and rank the fresh positions before applying the limit.
	var candidates []driver.Candidate
	for _, v := range views {
		if !v.Available {
			continue
		}
		distance := routing.DistanceMeters(v.Location.Point, o.Pickup, m.Config.EarthRadius)
		if distance <= m.Config.Radius {
			candidates = append(candidates, driver.Candidate{ID: v.ID, Position: *v.Location, Distance: distance})
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].Distance == candidates[j].Distance {
			return candidates[i].ID < candidates[j].ID
		}
		return candidates[i].Distance < candidates[j].Distance
	})
	for len(candidates) > 0 {
		n := min(m.Config.Limit, len(candidates))
		done, err := m.try(ctx, o, candidates[:n])
		if err != nil || done {
			return err
		}
		candidates = candidates[n:]
	}
	return nil
}

func (m Matcher) try(ctx context.Context, o order.Order, group []driver.Candidate) (bool, error) {
	points := make([]routing.Point, len(group))
	for i, c := range group {
		points[i] = c.Point
	}
	estimates, err := m.Estimator.PickupETAs(ctx, points, o.Pickup)
	if err != nil {
		return false, err
	}
	if len(estimates) != len(group) {
		return false, errors.New("incomplete ETA results")
	}
	rankedDrivers := make([]ranked, 0, len(group))
	for i, c := range group {
		if !estimates[i].Unreachable {
			rankedDrivers = append(rankedDrivers, ranked{c, estimates[i]})
		}
	}
	sort.Slice(rankedDrivers, func(i, j int) bool {
		a, b := rankedDrivers[i], rankedDrivers[j]
		if a.eta.DurationSeconds != b.eta.DurationSeconds {
			return a.eta.DurationSeconds < b.eta.DurationSeconds
		}
		if a.eta.DistanceMeters != b.eta.DistanceMeters {
			return a.eta.DistanceMeters < b.eta.DistanceMeters
		}
		return a.ID < b.ID
	})
	for _, c := range rankedDrivers {
		positions, err := m.Drivers.Read(ctx, []string{c.ID})
		if err != nil {
			return false, err
		}
		latest, ok := positions[c.ID]
		if !ok {
			continue
		}
		// A moved candidate must be ranked again on the next poll.
		if latest.Point != c.Point {
			continue
		}
		_, err = m.Orders.Claim(ctx, o.ID, c.ID, latest.ObservedAt, c.eta)
		switch {
		case errors.Is(err, order.ErrUnavailable):
			continue
		case errors.Is(err, order.ErrTransition):
			return true, nil // another worker or cancellation won
		default:
			return err == nil, err
		}
	}
	return false, nil
}

// Sweep reads a page at a time and never holds DB rows while calling Redis.
func (m Matcher) Sweep(ctx context.Context) error {
	var cursor *order.Order
	for {
		pageCtx, cancel := context.WithTimeout(ctx, m.Timeout)
		page, err := m.Orders.Waiting(pageCtx, cursor, m.Config.PageSize)
		cancel()
		if err != nil {
			return err
		}
		for _, o := range page {
			matchCtx, cancel := context.WithTimeout(ctx, m.Timeout)
			err = m.Match(matchCtx, o)
			cancel()
			if err != nil {
				return err
			}
		}
		if len(page) < m.Config.PageSize {
			return nil
		}
		cursor = &page[len(page)-1]
	}
}

func (m Matcher) Run(ctx context.Context, report func(error)) {
	for ctx.Err() == nil {
		run, err := session.Current(ctx, m.Orders.DB)
		if err == nil && run.State == "RUNNING" {
			m.Orders.RunID = run.ID
			m.Drivers.RunID = run.ID
			err = m.Sweep(ctx)
		}
		if ctx.Err() == nil {
			report(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(m.Config.Poll):
		}
	}
}
