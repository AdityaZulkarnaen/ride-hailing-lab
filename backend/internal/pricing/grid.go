package pricing

import (
	"fmt"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/config"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/routing"
	"math"
)

type Grid struct {
	area             config.App
	latStep, lonStep float64
}

func NewGrid(c config.Config) Grid {
	step := c.Pricing.Size * 180 / (math.Pi * c.Matching.EarthRadius)
	latitude := (c.App.South + c.App.North) / 2
	return Grid{c.App, step, step / math.Cos(latitude*math.Pi/180)}
}

func (g Grid) ID(p routing.Point) string {
	x := math.Floor((p.Lon - g.area.West) / g.lonStep)
	y := math.Floor((p.Lat - g.area.South) / g.latStep)
	return fmt.Sprintf("%d:%d", int(x), int(y))
}

// Corners are clipped to the service area at the north and east edges.
func (g Grid) Bounds(id string) (sw, ne routing.Point, ok bool) {
	var x, y int
	if _, err := fmt.Sscanf(id, "%d:%d", &x, &y); err != nil || x < 0 || y < 0 || id != fmt.Sprintf("%d:%d", x, y) {
		return
	}
	sw = routing.Point{Lat: g.area.South + float64(y)*g.latStep, Lon: g.area.West + float64(x)*g.lonStep}
	ne = routing.Point{Lat: min(g.area.North, sw.Lat+g.latStep), Lon: min(g.area.East, sw.Lon+g.lonStep)}
	return sw, ne, sw.Lat < ne.Lat && sw.Lon < ne.Lon
}
