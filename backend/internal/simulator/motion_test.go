package simulator

import (
	"math"
	"testing"

	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/config"
)

func TestMotionFollowsCorner(t *testing.T) {
	path := [][2]float64{{0, 0}, {1, 0}, {1, 0}, {1, 1}}
	p := interpolate(path, 0.75, 6371000)
	if p.Lon != 1 || math.Abs(p.Lat-0.5) > 0.000001 {
		t.Fatal(p)
	}
}
func TestSeededStreams(t *testing.T) {
	cfg := config.Simulation{Spread: .025}
	p := point(cfg, 42, 1, 0)
	if p != point(cfg, 42, 1, 0) || p == point(cfg, 43, 1, 0) || p == point(cfg, 42, 2, 0) {
		t.Fatal(p)
	}
}
