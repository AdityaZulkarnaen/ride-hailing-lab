package routing

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestOSRM(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "106.8100000,-6.2000000") {
			t.Error(r.URL.Path)
		}
		if strings.HasPrefix(r.URL.Path, "/route/") {
			w.Write([]byte(`{"code":"Ok","routes":[{"distance":350.7,"duration":40.4,"geometry":{"type":"LineString","coordinates":[[106.81,-6.2],[106.82,-6.2]]}}]}`))
			return
		}
		// OSRM uses literal semicolons that net/url.Query rejects.
		if r.URL.RawQuery != "sources=0;1;2&destinations=3" {
			t.Error(r.URL)
		}
		w.Write([]byte(`{"code":"Ok","durations":[[360],[null],[180]]}`))
	}))
	defer server.Close()
	o := OSRM{server.URL, server.Client(), StraightLine{6371000, 8}}
	a, b := Point{-6.2, 106.81}, Point{-6.2, 106.82}
	e, err := o.Route(t.Context(), a, b)
	if err != nil || e.Rounded().DistanceMeters != 351 || e.Rounded().DurationSeconds != 40 || e.IsEstimate || e.Geometry.Coordinates[0][0] != 106.81 {
		t.Fatal(e, err)
	}
	table, err := o.PickupETAs(t.Context(), []Point{a, a, a}, b)
	if err != nil || !table[1].Unreachable || table[2].DurationSeconds != 180 || table[0].DurationSeconds != 360 {
		t.Fatal(table, err)
	}
}

func TestFallback(t *testing.T) {
	for _, body := range []string{"bad json", `{"code":"NoRoute"}`, `{"code":"Ok","durations":[[null]]}`, "timeout", "unavailable"} {
		t.Run(body, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if body == "timeout" {
					<-r.Context().Done()
					return
				}
				if body == "unavailable" {
					w.WriteHeader(503)
					return
				}
				w.Write([]byte(body))
			}))
			defer server.Close()
			o := OSRM{server.URL, &http.Client{Timeout: 50 * time.Millisecond}, StraightLine{6371000, 8}}
			from, to := Point{-6.2, 106.81}, Point{-6.2, 106.82}
			r, err := o.Route(t.Context(), from, to)
			if err != nil || !r.IsEstimate || r.Estimator != "straight_line" || r.FallbackReason == "" || len(r.Geometry.Coordinates) != 2 {
				t.Fatal(r, err)
			}
			table, err := o.PickupETAs(t.Context(), []Point{from}, to)
			if err != nil || !table[0].IsEstimate || table[0].FallbackReason == "" {
				t.Fatal(table, err)
			}
		})
	}
}
