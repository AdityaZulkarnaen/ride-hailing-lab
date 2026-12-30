package matching

import (
	"context"
	"errors"
	"sort"

	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/order"
)

type pair struct {
	ride *order.Order
	car  ranked
}

func (p pair) before(other pair) bool {
	if p.car.eta.DurationSeconds != other.car.eta.DurationSeconds {
		return p.car.eta.DurationSeconds < other.car.eta.DurationSeconds
	}
	if !p.ride.RequestedAt.Equal(other.ride.RequestedAt) {
		return p.ride.RequestedAt.Before(other.ride.RequestedAt)
	}
	if p.ride.ID != other.ride.ID {
		return p.ride.ID < other.ride.ID
	}
	return p.car.ID < other.car.ID
}

// The page bounds the number of orders. candidate_limit bounds each Table call,
// not the number of fallback choices when two orders want the same driver.
func (m Matcher) pairs(ctx context.Context, ride *order.Order) ([]pair, error) {
	ctx, cancel := context.WithTimeout(ctx, m.Timeout)
	defer cancel()
	candidates, err := m.candidates(ctx, *ride)
	if err != nil {
		return nil, err
	}
	var result []pair
	for len(candidates) > 0 {
		n := min(m.Config.Limit, len(candidates))
		group, err := m.estimate(ctx, *ride, candidates[:n])
		if err != nil {
			return nil, err
		}
		for _, car := range group {
			result = append(result, pair{ride, car})
		}
		candidates = candidates[n:]
	}
	return result, nil
}

func (m Matcher) batch(ctx context.Context, page []order.Order) error {
	var choices []pair
	for i := range page {
		pairs, err := m.pairs(ctx, &page[i])
		if err != nil {
			return err
		}
		choices = append(choices, pairs...)
	}
	sort.Slice(choices, func(i, j int) bool { return choices[i].before(choices[j]) })

	// Local sets avoid redundant work. Only a committed claim consumes a car.
	done, busy := map[string]bool{}, map[string]bool{}
	for _, p := range choices {
		if done[p.ride.ID] || busy[p.car.ID] {
			continue
		}
		claimCtx, cancel := context.WithTimeout(ctx, m.Timeout)
		err := m.claim(claimCtx, p.ride.ID, p.car)
		cancel()
		switch {
		case err == nil:
			done[p.ride.ID], busy[p.car.ID] = true, true
		case errors.Is(err, order.ErrTransition):
			done[p.ride.ID] = true
		case errors.Is(err, order.ErrUnavailable):
			continue
		default:
			return err
		}
	}
	return nil
}
