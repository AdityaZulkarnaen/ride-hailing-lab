package httpapi

import (
	"errors"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/order"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/platform"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/pricing"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/routing"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/session"
	"math"
	"net/http"
	"strconv"
)

func (a api) quote(w http.ResponseWriter, r *http.Request) {
	var trip order.Trip
	if !a.trip(w, r, &trip) {
		return
	}
	route, err := a.Routing.Route(r.Context(), trip.Pickup, trip.Destination)
	if err != nil {
		reply(w, 0, nil, err)
		return
	}
	window, err := a.Window(r.Context())
	if err != nil {
		problem(w, 503, "SURGE_UNAVAILABLE")
		return
	}
	id := pricing.NewGrid(a.Config).ID(trip.Pickup)
	route = route.Rounded()
	fare, err := pricing.Calculate(a.Config.Pricing, int64(route.DistanceMeters), int64(route.DurationSeconds), window.BPS(id))
	if err != nil {
		reply(w, 0, nil, err)
		return
	}
	q, err := a.Orders.SaveQuote(r.Context(), order.Quote{Trip: trip, Cell: id, Route: route, Fare: fare}, a.Config.Pricing.TTL)
	reply(w, 201, q, err)
}

func (a api) createOrder(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ID string `json:"quote_id"`
	}
	if !decode(w, r, &input) {
		return
	}
	if !uuid.MatchString(input.ID) {
		problem(w, 400, "INVALID_REQUEST")
		return
	}
	o, err := a.Orders.Create(r.Context(), input.ID)
	var used *order.QuoteUsed
	switch {
	case errors.Is(err, order.ErrExpired):
		problem(w, 409, "QUOTE_EXPIRED")
	case errors.As(err, &used):
		reply(w, 409, map[string]any{"error": map[string]string{"code": "QUOTE_USED", "message": used.Error(), "order_id": used.OrderID}}, nil)
	default:
		reply(w, 201, o, err)
	}
}

func (a api) surge(w http.ResponseWriter, r *http.Request) {
	window, err := a.Window(r.Context())
	if err != nil {
		problem(w, 503, "SURGE_UNAVAILABLE")
		return
	}
	zones := []platform.Zone{}
	if r.URL.RawQuery != "" {
		lat, err1 := strconv.ParseFloat(r.URL.Query().Get("lat"), 64)
		lon, err2 := strconv.ParseFloat(r.URL.Query().Get("lon"), 64)
		point := routing.Point{Lat: lat, Lon: lon}
		if err1 != nil || err2 != nil || !a.inArea(point) {
			problem(w, 422, "OUTSIDE_AREA")
			return
		}
		zones = append(zones, a.Zone(window, pricing.NewGrid(a.Config).ID(point)))
	} else {
		for id := range window.EMA {
			zones = append(zones, a.Zone(window, id))
		}
	}
	reply(w, 200, zones, nil)
}

func (a api) spike(w http.ResponseWriter, r *http.Request) {
	var input session.Spike
	if !decode(w, r, &input) {
		return
	}
	p := a.Config.Pricing
	_, _, ok := pricing.NewGrid(a.Config).Bounds(input.Cell)
	if !ok || input.Rate < 1 || input.Rate > p.SpikeRate || input.Seconds < 1 || input.Seconds > p.SpikeDuration || input.Rate*input.Seconds < 60 || input.Start != 0 || input.End != 0 {
		problem(w, 400, "INVALID_REQUEST")
		return
	}
	ticks := int64(math.Ceil(float64(input.Seconds) / a.Config.Simulation.Tick.Seconds()))
	result, err := session.Schedule(r.Context(), a.Orders.DB, a.Orders.RunID, input, ticks)
	if errors.Is(err, session.ErrState) {
		problem(w, 409, "SPIKE_ACTIVE")
		return
	}
	reply(w, 202, result, err)
}
