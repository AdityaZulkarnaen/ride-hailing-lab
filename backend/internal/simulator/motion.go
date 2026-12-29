package simulator

import (
	"math/rand/v2"

	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/config"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/routing"
)

// Each input stream has its own index. Retrying a route never changes
// the pickup sequence for another passenger.
func point(cfg config.Simulation, seed int64, stream, index int) routing.Point {
	r := rand.New(rand.NewPCG(uint64(seed), uint64(stream)<<32|uint64(index)))
	return routing.Point{Lat: cfg.CenterLat + (2*r.Float64()-1)*cfg.Spread, Lon: cfg.CenterLon + (2*r.Float64()-1)*cfg.Spread}
}

func coordinate(pair [2]float64) routing.Point { return routing.Point{Lon: pair[0], Lat: pair[1]} }

func interpolate(line [][2]float64, fraction, radius float64) routing.Point {
	if fraction <= 0 {
		return coordinate(line[0])
	}
	if fraction >= 1 {
		return coordinate(line[len(line)-1])
	}
	lengths := make([]float64, len(line))
	total := 0.0
	for i := 1; i < len(line); i++ {
		lengths[i] = routing.DistanceMeters(coordinate(line[i-1]), coordinate(line[i]), radius)
		total += lengths[i]
	}
	left := total * fraction
	for i := 1; i < len(line); i++ {
		if lengths[i] > 0 && left <= lengths[i] {
			a, b := coordinate(line[i-1]), coordinate(line[i])
			t := left / lengths[i]
			return routing.Point{Lat: a.Lat + t*(b.Lat-a.Lat), Lon: a.Lon + t*(b.Lon-a.Lon)}
		}
		left -= lengths[i]
	}
	return coordinate(line[len(line)-1])
}
