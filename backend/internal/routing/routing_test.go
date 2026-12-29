package routing

import (
	"math"
	"testing"
)

func TestStraightLine(t *testing.T) {
	var estimator TravelTimeEstimator = StraightLine{EarthRadius: 6371000, Speed: 10}
	points := []Point{{Lat: 0.01}, {}}
	got, err := estimator.PickupETAs(t.Context(), points, Point{})
	if err != nil || len(got) != 2 {
		t.Fatalf("%v %v", got, err)
	}
	if math.Abs(got[0].DistanceMeters-1111.949) > 0.01 || math.Abs(got[0].DurationSeconds-111.195) > 0.01 || got[1].DistanceMeters != 0 || !got[0].IsEstimate || got[0].Estimator != "straight_line" {
		t.Fatal(got)
	}
}
