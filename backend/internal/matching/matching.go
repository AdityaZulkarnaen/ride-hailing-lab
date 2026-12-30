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

func (m Matcher) candidates(ctx context.Context, o order.Order) ([]driver.Candidate, error) {
	ids, err := m.Drivers.Nearby(ctx, o.Pickup, m.Config.Radius)
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	views, err := m.Drivers.List(ctx, ids)
	if err != nil {
		return nil, err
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
	return candidates, nil
}

func (m Matcher) Match(ctx context.Context, o order.Order) error {
	candidates, err := m.candidates(ctx, o)
	if err != nil {
		return err
	}
	for len(candidates) > 0 {
		n := min(m.Config.Limit, len(candidates))
		group, err := m.estimate(ctx, o, candidates[:n])
		if err != nil {
			return err
		}
		done, err := m.try(ctx, o, group)
		if err != nil || done {
			return err
		}
		candidates = candidates[n:]
	}
	return nil
}

func (m Matcher) estimate(ctx context.Context, o order.Order, group []driver.Candidate) ([]ranked, error) {
	points := make([]routing.Point, len(group))
	for i, c := range group {
		points[i] = c.Point
	}
	estimates, err := m.Estimator.PickupETAs(ctx, points, o.Pickup)
	if err != nil {
		return nil, err
	}
	if len(estimates) != len(group) {
		return nil, errors.New("incomplete ETA results")
	}
	rankedDrivers := make([]ranked, 0, len(group))
	for i, c := range group {
		if !estimates[i].Unreachable {
			rankedDrivers = append(rankedDrivers, ranked{c, estimates[i]})
		}
	}
	return rankedDrivers, nil
}

// Re-read the location after routing, then use the same SQL transaction for both strategies.
func (m Matcher) claim(ctx context.Context, orderID string, c ranked) error {
	positions, err := m.Drivers.Read(ctx, []string{c.ID})
	if err != nil {
		return err
	}
	latest, ok := positions[c.ID]
	if !ok || latest.Point != c.Point {
		return order.ErrUnavailable
	}
	_, err = m.Orders.Claim(ctx, orderID, c.ID, latest.ObservedAt, c.eta)
	return err
}

func (m Matcher) try(ctx context.Context, o order.Order, rankedDrivers []ranked) (bool, error) {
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
		err := m.claim(ctx, o.ID, c)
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
		if m.Config.Strategy == "batched" {
			if err := m.batch(ctx, page); err != nil {
				return err
			}
		} else {
			for _, o := range page {
				matchCtx, cancel := context.WithTimeout(ctx, m.Timeout)
				err = m.Match(matchCtx, o)
				cancel()
				if err != nil {
					return err
				}
			}
		}
		if len(page) < m.Config.PageSize {
			return nil
		}
		cursor = &page[len(page)-1]
	}
}

func (m Matcher) Run(ctx context.Context, report func(error)) {
	interval := m.Config.Poll
	if m.Config.Strategy == "batched" {
		interval = m.Config.BatchWindow
	}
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
		case <-time.After(interval):
		}
	}
}
