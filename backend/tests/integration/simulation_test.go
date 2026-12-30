//go:build integration

package integration

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/driver"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/order"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/routing"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/session"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/simulator"
)

func TestFastestPickupWins(t *testing.T) {
	f := setup(t)
	near := f.driver(t, 0)
	far := f.driver(t, 1)
	o := f.newOrder(t)
	osrm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/table/v1/driving/106.8272000,-6.1754000;106.8273000,-6.1754000;") || r.URL.RawQuery != "sources=0;1&destinations=2" {
			t.Error(r.URL)
		}
		fmt.Fprint(w, `{"code":"Ok","durations":[[360],[180]]}`)
	}))
	defer osrm.Close()
	m := f.Matcher()
	m.Estimator = routing.OSRM{URL: osrm.URL, Client: osrm.Client(), Fallback: routing.StraightLine{EarthRadius: 6371000, Speed: 8}}
	check(t, m.Match(t.Context(), o))
	got, err := f.Orders.Get(t.Context(), o.ID)
	check(t, err)
	if got.DriverID == nil || *got.DriverID != far.ID || *got.PickupETA != 180 || *got.IsEstimate || *got.Estimator != "osrm" {
		t.Fatal(got)
	}
	osrm.Close()
	o = f.newOrder(t)
	check(t, m.Match(t.Context(), o))
	got, err = f.Orders.Get(t.Context(), o.ID)
	check(t, err)
	if got.DriverID == nil || *got.DriverID != near.ID || !*got.IsEstimate || *got.Estimator != "straight_line" {
		t.Fatal(got)
	}
}

func TestSessionControlsAndSimulator(t *testing.T) {
	f := setup(t)
	ctx := t.Context()
	prior := f.newOrder(t)
	var run session.Run
	check(t, f.request(ctx, "POST", "/simulation/reset", nil, 200, &run))
	if run.ID == f.Orders.RunID || run.State != "READY" {
		t.Fatal(run)
	}
	check(t, f.request(ctx, "POST", "/orders", trip, 409, nil))
	if _, err := f.Orders.Get(ctx, prior.ID); err != nil {
		t.Fatal("missing archived order", err)
	}
	f.App = f.ForRun(run.ID)
	t.Cleanup(func() {
		if err := f.Drivers.Redis.Del(context.Background(), "run:{"+run.ID+"}:geo").Err(); err != nil {
			t.Error(err)
		}
	})
	check(t, f.request(ctx, "POST", "/orders", trip, 409, nil))
	opt := session.Options{DriverCount: 3, Rate: 60, Seed: 42}
	check(t, f.request(ctx, "POST", "/simulation/start", opt, 200, &run))
	if run.Options != opt || run.State != "RUNNING" {
		t.Fatal(run)
	}
	engine := simulator.Engine{URL: f.server.URL, Client: f.server.Client(), App: f.App}
	check(t, engine.Step(ctx))
	var fleet []driver.View
	check(t, f.request(ctx, "GET", "/drivers", nil, 200, &fleet))
	if len(fleet) != 3 || fleet[0].Location == nil {
		t.Fatal(fleet)
	}
	check(t, f.request(ctx, "POST", "/simulation/pause", nil, 200, &run))
	check(t, engine.Step(ctx))
	check(t, f.request(ctx, "GET", "/simulation", nil, 200, &run))
	if run.State != "PAUSED" || run.Tick != 1 {
		t.Fatal(run)
	}
	check(t, f.request(ctx, "POST", "/orders", trip, 409, nil))
	check(t, f.request(ctx, "POST", "/simulation/start", nil, 200, &run))
	// Recreate the worker from its persisted checkpoint without reseeding drivers.
	resumed := simulator.Engine{URL: f.server.URL, Client: f.server.Client(), App: f.App}
	check(t, resumed.Step(ctx))
	var after []driver.View
	check(t, f.request(ctx, "GET", "/drivers", nil, 200, &after))
	if len(after) != 3 || after[0].ID != fleet[0].ID || after[0].Location == nil || after[0].Location.Point == fleet[0].Location.Point {
		t.Fatal(after)
	}
	orders, err := f.Orders.List(ctx, true)
	check(t, err)
	if len(orders) != 2 {
		t.Fatal(orders)
	}
}

func TestStreamFollowsSnapshotExpiry(t *testing.T) {
	f := setup(t)
	interval := f.Config.Simulation.StreamInterval
	ctx, cancel := context.WithTimeout(t.Context(), 5*interval)
	defer cancel()
	type frame struct {
		Seq  int64     `json:"seq"`
		Time time.Time `json:"server_time"`
	}
	// Join partway through another browser's cached snapshot. A ticker
	// started on connection would delay the next position by another 60%.
	var first frame
	check(t, f.request(ctx, "GET", "/snapshot", nil, 200, &first))
	time.Sleep(3 * interval / 5)
	req, err := http.NewRequestWithContext(ctx, "GET", f.server.URL+"/events", nil)
	check(t, err)
	res, err := f.server.Client().Do(req)
	check(t, err)
	defer res.Body.Close()
	scanner := bufio.NewScanner(res.Body)
	for i := range 3 {
		for scanner.Scan() && !strings.HasPrefix(scanner.Text(), "data: ") {
		}
		check(t, scanner.Err())
		var got frame
		check(t, json.Unmarshal([]byte(strings.TrimPrefix(scanner.Text(), "data: ")), &got))
		delay := got.Time.Sub(first.Time)
		t.Logf("frame %d after %s", got.Seq, delay)
		want := time.Duration(i) * interval
		if got.Seq != first.Seq+int64(i) || delay < want || delay >= want+interval/2 {
			t.Fatalf("expected frame %d near %s, got %d at %s", first.Seq+int64(i), want, got.Seq, delay)
		}
	}
}

func TestReconnectGetsFreshSnapshot(t *testing.T) {
	f := setup(t)
	type frame struct {
		RunID  string        `json:"run_id"`
		Seq    int64         `json:"seq"`
		Orders []order.Order `json:"orders"`
	}
	read := func() (f1 frame) {
		ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, "GET", f.server.URL+"/events", nil)
		check(t, err)
		res, err := f.server.Client().Do(req)
		check(t, err)
		defer res.Body.Close()
		if res.Header.Get("Content-Type") != "text/event-stream" {
			t.Fatal(res.Header)
		}
		scanner := bufio.NewScanner(res.Body)
		if !scanner.Scan() || !strings.HasPrefix(scanner.Text(), "id: ") {
			t.Fatal("missing id")
		}
		if !scanner.Scan() || scanner.Text() != "event: snapshot" {
			t.Fatal("missing snapshot")
		}
		if !scanner.Scan() {
			t.Fatal("missing frame")
		}
		check(t, json.Unmarshal([]byte(strings.TrimPrefix(scanner.Text(), "data: ")), &f1))
		return f1
	}
	old := read()
	f.newOrder(t)
	// A control change invalidates the cached frame immediately.
	check(t, f.request(t.Context(), "POST", "/simulation/pause", nil, 200, nil))
	next := read()
	if old.RunID != next.RunID || next.Seq <= old.Seq || len(old.Orders) != 0 || len(next.Orders) != 1 {
		t.Fatal(old, next)
	}
}
