package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/driver"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/order"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/platform"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/session"
)

type dashboard struct {
	app     *platform.App
	mu      sync.RWMutex
	runID   string
	handler http.Handler
	feed    feed
}

func New(app *platform.App) http.Handler {
	d := &dashboard{app: app, runID: app.Orders.RunID, handler: business(app)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /simulation", d.current)
	mux.HandleFunc("POST /simulation/spikes", d.serve)
	mux.HandleFunc("POST /simulation/{action}", d.control)
	mux.HandleFunc("GET /events", d.stream)
	mux.HandleFunc("GET /snapshot", d.snapshot)
	mux.HandleFunc("/", d.serve)
	return mux
}

func (d *dashboard) current(w http.ResponseWriter, r *http.Request) {
	run, err := session.Current(r.Context(), d.app.Orders.DB)
	reply(w, 200, run, err)
}

func (d *dashboard) serve(w http.ResponseWriter, r *http.Request) {
	// Admit each business request against one run. Pause/reset wait for
	// in-flight HTTP actions, but long-lived SSE requests never hold this lock.
	d.mu.RLock()
	defer d.mu.RUnlock()
	if r.Method != http.MethodGet && r.URL.Path != "/routes" {
		if r.Header.Get("X-Run-Id") != d.runID {
			problem(w, 409, "RUN_CHANGED")
			return
		}
		run, err := session.Current(r.Context(), d.app.Orders.DB)
		if err != nil {
			reply(w, 0, nil, err)
			return
		}
		if run.State != "RUNNING" && r.URL.Path != "/payments" && !strings.HasSuffix(r.URL.Path, "/cancel") {
			problem(w, 409, "NOT_RUNNING")
			return
		}
	}
	d.handler.ServeHTTP(w, r)
}

func (d *dashboard) control(w http.ResponseWriter, r *http.Request) {
	action := r.PathValue("action")
	var input *session.Options
	if action == "start" && r.ContentLength != 0 {
		if !decode(w, r, &input) {
			return
		}
		cfg := d.app.Config.Simulation
		if input == nil || input.DriverCount < 1 || input.DriverCount > cfg.MaxDrivers || input.Rate < 0 || input.Rate > cfg.MaxRate || input.Seed < 0 || input.Seed > 2147483647 {
			problem(w, 400, "INVALID_REQUEST")
			return
		}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	run, err := session.Control(r.Context(), d.app.Orders.DB, r.Header.Get("X-Run-Id"), action, input)
	if errors.Is(err, session.ErrChanged) {
		problem(w, 409, "RUN_CHANGED")
		return
	}
	if errors.Is(err, session.ErrState) {
		problem(w, 409, "INVALID_TRANSITION")
		return
	}
	if err == nil {
		if run.ID != d.runID {
			d.runID = run.ID
			d.handler = business(d.app.ForRun(run.ID))
		}
		d.feed.mu.Lock()
		d.feed.value.refreshAt = time.Time{}
		d.feed.mu.Unlock()
	}
	reply(w, 200, run, err)
}

type snapshot struct {
	refreshAt         time.Time
	NotificationCount int64           `json:"notification_count"`
	Zones             []platform.Zone `json:"surge_cells"`
	PricingReady      bool            `json:"pricing_ready"`
	SpikeRate         int             `json:"spike_orders_per_minute"`
	SpikeDuration     int             `json:"spike_duration_seconds"`
	RunID             string          `json:"run_id"`
	Seq               int64           `json:"seq"`
	Time              time.Time       `json:"server_time"`
	Simulation        session.Run     `json:"simulation"`
	Drivers           []driver.View   `json:"drivers"`
	Orders            []order.Order   `json:"orders"`
}

type feed struct {
	mu    sync.Mutex
	value snapshot
}

func (d *dashboard) read(ctx context.Context) (snapshot, error) {
	// All connected browsers share a bounded, immutable snapshot per interval.
	f := &d.feed
	f.mu.Lock()
	defer f.mu.Unlock()
	if time.Now().Before(f.value.refreshAt) {
		return f.value, nil
	}
	ctx, cancel := context.WithTimeout(ctx, d.app.Config.App.RequestTimeout)
	defer cancel()
	run, err := session.Current(ctx, d.app.Orders.DB)
	if err != nil {
		return snapshot{}, err
	}
	app := d.app.ForRun(run.ID)
	drivers, err := app.Drivers.List(ctx, nil)
	if err != nil {
		return snapshot{}, err
	}
	orders, err := app.Orders.List(ctx, true)
	if err != nil {
		return snapshot{}, err
	}
	var notifications int64
	if err := app.Orders.DB.QueryRow(ctx, "SELECT count(*) FROM notifications WHERE run_id=$1", run.ID).Scan(&notifications); err != nil {
		return snapshot{}, err
	}
	window, windowErr := app.Window(ctx)
	zones := []platform.Zone{}
	if windowErr == nil {
		for id := range window.EMA {
			if window.BPS(id) > 10000 {
				zones = append(zones, app.Zone(window, id))
			}
		}
	}
	p := app.Config.Pricing
	now := time.Now()
	f.value = snapshot{
		refreshAt:         now.Add(d.app.Config.Simulation.StreamInterval),
		NotificationCount: notifications,
		Zones:             zones, PricingReady: windowErr == nil,
		SpikeRate: p.SpikeRate, SpikeDuration: p.SpikeDuration,
		RunID: run.ID, Seq: f.value.Seq + 1, Time: now.UTC(),
		Simulation: run, Drivers: drivers, Orders: orders,
	}
	return f.value, nil
}

func (d *dashboard) snapshot(w http.ResponseWriter, r *http.Request) {
	data, err := d.read(r.Context())
	reply(w, 200, data, err)
}

func (d *dashboard) stream(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	controller := http.NewResponseController(w)
	var last snapshot
	for {
		data, err := d.read(r.Context())
		if err != nil {
			return
		}
		if last.Seq != data.Seq {
			event := "update"
			if last.RunID != data.RunID || data.Seq != last.Seq+1 {
				event = "snapshot"
			}
			encoded, err := json.Marshal(data)
			if err != nil {
				return
			}
			// Refresh the write deadline for each frame instead of timing out the stream.
			_ = controller.SetWriteDeadline(time.Now().Add(d.app.Config.App.RequestTimeout))
			if _, err = fmt.Fprintf(w, "id: %s/%d\nevent: %s\ndata: %s\n\n", data.RunID, data.Seq, event, encoded); err != nil {
				return
			}
			if controller.Flush() != nil {
				return
			}
			last = data
		}
		select {
		case <-r.Context().Done():
			return
		// All clients wake when the shared frame expires. An independent
		// ticker can wake just before expiry and skip a full position update.
		case <-time.After(time.Until(data.refreshAt)):
		}
	}
}
