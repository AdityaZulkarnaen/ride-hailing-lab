package routing

import (
	"context"
	"math"
)

type Point struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

type Estimate struct {
	DistanceMeters  float64
	DurationSeconds float64
	Estimator       string
	IsEstimate      bool
}

// PickupETAs returns one result per driver in the original input order.
type TravelTimeEstimator interface {
	Route(context.Context, Point, Point) (Estimate, error)
	PickupETAs(context.Context, []Point, Point) ([]Estimate, error)
}

type StraightLine struct {
	EarthRadius float64
	Speed       float64
}

func DistanceMeters(from, to Point, earthRadius float64) float64 {
	const rad = math.Pi / 180
	dLat := math.Sin((to.Lat - from.Lat) * rad / 2)
	dLon := math.Sin((to.Lon - from.Lon) * rad / 2)
	a := dLat*dLat + math.Cos(from.Lat*rad)*math.Cos(to.Lat*rad)*dLon*dLon
	return 2 * earthRadius * math.Asin(math.Sqrt(min(1, a)))
}

func (s StraightLine) Route(_ context.Context, from, to Point) (Estimate, error) {
	meters := DistanceMeters(from, to, s.EarthRadius)
	return Estimate{meters, meters / s.Speed, "straight_line", true}, nil
}

func (s StraightLine) PickupETAs(ctx context.Context, drivers []Point, pickup Point) ([]Estimate, error) {
	estimates := make([]Estimate, len(drivers))
	for i, driver := range drivers {
		e, err := s.Route(ctx, driver, pickup)
		if err != nil {
			return nil, err
		}
		estimates[i] = e
	}
	return estimates, nil
}
