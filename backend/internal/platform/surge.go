package platform

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/order"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/pricing"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/routing"
	"github.com/redis/go-redis/v9"
	"time"
)

type Zone struct {
	ID      string          `json:"cell_id"`
	Polygon []routing.Point `json:"polygon"`
	BPS     int64           `json:"surge_bps"`
	At      time.Time       `json:"sampled_at"`
}

func (a *App) Zone(w pricing.Window, id string) Zone {
	sw, ne, _ := pricing.NewGrid(a.Config).Bounds(id)
	return Zone{id, []routing.Point{sw, {Lat: ne.Lat, Lon: sw.Lon}, ne, {Lat: sw.Lat, Lon: ne.Lon}}, w.BPS(id), w.Last()}
}

func (a *App) SurgeKey() string { return "run:{" + a.Orders.RunID + "}:pricing" }

func (a *App) Window(ctx context.Context) (pricing.Window, error) {
	var w pricing.Window
	data, err := a.Drivers.Redis.Get(ctx, a.SurgeKey()).Bytes()
	if err != nil {
		return w, err
	}
	if err = json.Unmarshal(data, &w); err != nil {
		return w, err
	}
	if len(w.Samples) == 0 {
		return w, redis.Nil
	}
	return w, nil
}

// A single simulator writes one bounded window per run. GET readers never
// advance the EMA. SET replaces history and multipliers in one operation.
func (a *App) Sample(ctx context.Context, now time.Time) error {
	p := a.Config.Pricing
	interval := time.Duration(p.Sample) * time.Second
	w, err := a.Window(ctx)
	if err != nil && !errors.Is(err, redis.Nil) {
		return err
	}
	now = now.UTC().Truncate(interval)
	if !now.After(w.Last()) {
		return nil
	}
	orders, err := a.Orders.List(ctx, true)
	if err != nil {
		return err
	}
	drivers, err := a.Drivers.List(ctx, nil)
	if err != nil {
		return err
	}
	grid := pricing.NewGrid(a.Config)
	counts := map[string]pricing.Counts{}
	for _, o := range orders {
		if o.Status == order.Requested {
			id := grid.ID(o.Pickup)
			c := counts[id]
			c.Demand++
			counts[id] = c
		}
	}
	for _, d := range drivers {
		if d.Available {
			id := grid.ID(d.Location.Point)
			c := counts[id]
			c.Supply++
			counts[id] = c
		}
	}
	if !w.Add(p, pricing.Sample{At: now, Cells: counts}) {
		return nil
	}
	raw, err := json.Marshal(w)
	if err != nil {
		return err
	}
	return a.Drivers.Redis.Set(ctx, a.SurgeKey(), raw, 2*interval).Err()
}
