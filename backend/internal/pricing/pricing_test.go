package pricing

import (
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/config"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/routing"
	"math"
	"testing"
	"time"
)

func TestFare(t *testing.T) {
	p := config.Pricing{Base: 5000, PerKM: 2500, PerMinute: 250, Minimum: 10000, MaxBPS: 25000}
	f, err := Calculate(p, 4200, 840, 15000)
	if err != nil || f != (Fare{"IDR", 5000, 10500, 3500, 19000, 15000, 9500, 0, 28500}) {
		t.Fatal(f, err)
	}
	f, err = Calculate(p, 400, 0, 15000)
	if err != nil || f.Total != 10000 || f.Adjustment != 1000 {
		t.Fatal(f, err)
	}
	f, err = Calculate(p, 1, 3, 15000)
	if err != nil || f.Distance != 3 || f.Time != 13 {
		t.Fatal(f, err)
	}
	for _, n := range []int64{-1, math.MaxInt64} {
		if _, err = Calculate(p, n, 0, 10000); err == nil {
			t.Fatal(n)
		}
	}
	p.Base = math.MaxInt64
	if _, err = Calculate(p, 1, 1, 10000); err == nil {
		t.Fatal("addition overflow")
	}
	if _, err = Calculate(p, 0, 0, 15000); err == nil {
		t.Fatal("multiplier overflow")
	}
}
func TestWindow(t *testing.T) {
	p := config.Pricing{Alpha: .25, Target: 1, Gain: .5, Sample: 5, Window: 60, MaxBPS: 25000}
	var w Window
	at := time.Unix(100, 0)
	s := Sample{at, map[string]Counts{"a": {8, 2}, "b": {1, 0}, "c": {1000, 0}}}
	if w.BPS("a") != One || !w.Add(p, s) || w.Add(p, s) || w.BPS("a") != 13750 || w.BPS("b") != One || w.BPS("c") != 13750 {
		t.Fatal(w)
	}
	for i := 1; i < 12; i++ {
		s.At = s.At.Add(5 * time.Second)
		w.Add(p, s)
		if w.BPS("c") > 25000 {
			t.Fatal(w)
		}
	}
	peak := w.BPS("a")
	for i := 12; i < 80; i++ {
		w.Add(p, Sample{at.Add(time.Duration(i) * 5 * time.Second), nil})
	}
	if len(w.Samples) != 12 || peak <= 13750 || w.BPS("a") != One || w.BPS("c") != One {
		t.Fatal(w)
	}
}
func TestGrid(t *testing.T) {
	c := config.Config{App: config.App{South: -6.38, North: -6.08, West: 106.68, East: 106.98}, Pricing: config.Pricing{Size: 1000}, Matching: config.Matching{EarthRadius: 6371000}}
	g := NewGrid(c)
	for _, p := range []routing.Point{{Lat: -6.38, Lon: 106.68}, {Lat: -6.08001, Lon: 106.97999}} {
		sw, ne, ok := g.Bounds(g.ID(p))
		if !ok || p.Lat < sw.Lat || p.Lon < sw.Lon || p.Lat >= ne.Lat || p.Lon >= ne.Lon || ne.Lat > c.App.North || ne.Lon > c.App.East {
			t.Fatal(p, sw, ne)
		}
	}
	for _, id := range []string{"", "-1:0", "2:2x", "100:0"} {
		if _, _, ok := g.Bounds(id); ok {
			t.Fatal(id)
		}
	}
}
