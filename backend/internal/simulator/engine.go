package simulator

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/pricing"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"time"

	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/driver"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/order"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/platform"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/routing"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/session"
)

type car struct {
	ID      string
	At      routing.Point
	Leg     string
	Route   routing.Estimate
	Elapsed float64
	Patrol  int
}
type checkpoint struct {
	Fleet          []car
	Generated      int
	SpikeStart     int64
	SpikeGenerated int
}

type paymentRequest struct {
	OrderID string `json:"order_id"`
}

type Engine struct {
	App    *platform.App
	URL    string
	Client *http.Client
	runID  string
	state  checkpoint
}

// Only session checkpoints use the DB directly. The simulator is an
// ordinary HTTP client for all driver, route and order operations.
func (e *Engine) request(ctx context.Context, method, path string, body, dest any) error {
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, e.URL+path, &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Run-Id", e.runID)
	if payment, ok := body.(paymentRequest); ok {
		req.Header.Set("Idempotency-Key", "sim:"+payment.OrderID+":1")
	}
	res, err := e.Client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 256))
		return fmt.Errorf("%s %s: %d %s", method, path, res.StatusCode, b)
	}
	if dest == nil {
		_, err = io.Copy(io.Discard, res.Body)
		return err
	}
	return json.NewDecoder(res.Body).Decode(dest)
}

func (e *Engine) restore(ctx context.Context, s session.Run) error {
	var state checkpoint
	raw, err := session.Checkpoint(ctx, e.App.Orders.DB, s.ID)
	if err != nil {
		return err
	}
	if len(raw) > 0 {
		if err = json.Unmarshal(raw, &state); err != nil {
			return err
		}
	}
	if len(state.Fleet) == s.DriverCount {
		e.state = state
		return nil
	}
	// Reconcile a crash during initial registration, before the first checkpoint.
	var drivers []driver.View
	if err = e.request(ctx, "GET", "/drivers", nil, &drivers); err != nil {
		return err
	}
	existing := map[string]string{}
	for _, d := range drivers {
		existing[d.Name] = d.ID
	}
	for i := len(state.Fleet); i < s.DriverCount; i++ {
		name := fmt.Sprintf("Driver %03d", i+1)
		d := driver.Driver{ID: existing[name]}
		if d.ID == "" {
			if err = e.request(ctx, "POST", "/drivers", map[string]any{"display_name": name, "online": true}, &d); err != nil {
				return err
			}
		}
		state.Fleet = append(state.Fleet, car{ID: d.ID, At: point(e.App.Config.Simulation, s.Seed, 1, i)})
	}
	e.state = state
	return nil
}

func (e *Engine) move(ctx context.Context, s session.Run, i int, o order.Order) error {
	c := &e.state.Fleet[i]
	cfg := e.App.Config.Simulation
	leg := o.ID + string(o.Status)
	if c.Leg != leg || len(c.Route.Geometry.Coordinates) < 2 {
		var target routing.Point
		switch o.Status {
		case order.Matched:
			target = o.Pickup
		case order.PickedUp:
			target = o.Destination
		default:
			target = point(cfg, s.Seed, 100+i, c.Patrol)
		}
		var route routing.Estimate
		if c.At == target {
			route = routing.Estimate{Geometry: routing.Geometry{Coordinates: [][2]float64{{target.Lon, target.Lat}, {target.Lon, target.Lat}}}}
		} else if err := e.request(ctx, "POST", "/routes", order.Trip{Pickup: c.At, Destination: target}, &route); err != nil {
			return err
		}
		if len(route.Geometry.Coordinates) < 2 {
			return fmt.Errorf("empty geometry")
		}
		c.Leg, c.Route, c.Elapsed = leg, route, 0
	}
	c.Elapsed += cfg.Tick.Seconds() * cfg.TimeScale
	fraction := min(1, c.Elapsed/max(1, c.Route.DurationSeconds))
	c.At = interpolate(c.Route.Geometry.Coordinates, fraction, e.App.Config.Matching.EarthRadius)
	p := driver.Position{Point: c.At, ObservedAt: time.Now().UTC(), IsEstimate: c.Route.IsEstimate}
	if err := e.request(ctx, "PUT", "/drivers/"+c.ID+"/location", p, nil); err != nil {
		return err
	}
	if fraction < 1 {
		return nil
	}
	c.Route = routing.Estimate{}
	if o.ID == "" {
		c.Patrol++
		return nil
	}
	action := "pickup"
	if o.Status == order.PickedUp {
		action = "complete"
	}
	return e.request(ctx, "POST", "/orders/"+o.ID+"/"+action, map[string]string{"driver_id": c.ID}, nil)
}

func (e *Engine) Step(ctx context.Context) error {
	var s session.Run
	if err := e.request(ctx, "GET", "/simulation", nil, &s); err != nil {
		return err
	}
	if s.State != "RUNNING" {
		return nil
	}
	if s.ID != e.runID {
		e.runID = s.ID
		if err := e.restore(ctx, s); err != nil {
			e.runID = ""
			return err
		}
	}
	// Recover missed payments on restart. Do not stop driver motion on a payment error.
	var pending []string
	if err := e.request(ctx, "GET", "/payments/pending", nil, &pending); err != nil {
		slog.Warn("load pending payments", "error", err)
	} else {
		for _, id := range pending {
			if err := e.request(ctx, "POST", "/payments", paymentRequest{id}, nil); err != nil {
				slog.Warn("simulate payment", "order", id, "error", err)
			}
		}
	}
	var orders []order.Order
	if err := e.request(ctx, "GET", "/orders?active=true", nil, &orders); err != nil {
		return err
	}
	assigned := map[string]order.Order{}
	for _, o := range orders {
		if o.DriverID != nil {
			assigned[*o.DriverID] = o
		}
	}
	for i, c := range e.state.Fleet {
		if err := e.move(ctx, s, i, assigned[c.ID]); err != nil {
			return err
		}
	}
	if err := e.App.ForRun(s.ID).Sample(ctx, time.Now()); err != nil {
		return err
	}
	cfg := e.App.Config.Simulation
	expected := int(float64(s.Tick+1) * cfg.Tick.Seconds() * float64(s.Rate) / 60)
	for e.state.Generated < expected {
		i := e.state.Generated
		trip := order.Trip{Pickup: point(cfg, s.Seed, 2, i), Destination: point(cfg, s.Seed, 3, i)}
		if err := e.book(ctx, trip); err != nil {
			return err
		}
		e.state.Generated++
	}
	if spike := s.Spike; spike != nil && s.Tick >= spike.Start && s.Tick < spike.End {
		if err := e.generateSpike(ctx, s, *spike); err != nil {
			return err
		}
	}
	return session.Save(ctx, e.App.Orders.DB, s, e.state)
}

func (e *Engine) book(ctx context.Context, trip order.Trip) error {
	var q struct {
		ID string `json:"quote_id"`
	}
	if err := e.request(ctx, "POST", "/quotes", trip, &q); err != nil {
		return err
	}
	return e.request(ctx, "POST", "/orders", map[string]string{"quote_id": q.ID}, nil)
}

func (e *Engine) generateSpike(ctx context.Context, s session.Run, spike session.Spike) error {
	sw, ne, ok := pricing.NewGrid(e.App.Config).Bounds(spike.Cell)
	if !ok {
		return fmt.Errorf("invalid spike cell %q", spike.Cell)
	}
	if e.state.SpikeStart != spike.Start {
		e.state.SpikeStart, e.state.SpikeGenerated = spike.Start, 0
	}
	cfg := e.App.Config.Simulation
	elapsed := min(float64(spike.Seconds), float64(s.Tick+1-spike.Start)*cfg.Tick.Seconds())
	target := int(elapsed * float64(spike.Rate) / 60)
	for e.state.SpikeGenerated < target {
		i := e.state.SpikeGenerated
		r := rand.New(rand.NewPCG(uint64(s.Seed), uint64(spike.Start)<<32|uint64(i)))
		pickup := routing.Point{Lat: sw.Lat + r.Float64()*(ne.Lat-sw.Lat), Lon: sw.Lon + r.Float64()*(ne.Lon-sw.Lon)}
		if err := e.book(ctx, order.Trip{Pickup: pickup, Destination: point(cfg, s.Seed, 4, i)}); err != nil {
			return err
		}
		e.state.SpikeGenerated++
	}
	return nil
}

func (e *Engine) Run(ctx context.Context) {
	ticker := time.NewTicker(e.App.Config.Simulation.Tick)
	defer ticker.Stop()
	for {
		if err := e.Step(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("simulation tick", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
