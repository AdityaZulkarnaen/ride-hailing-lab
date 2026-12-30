package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/driver"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/order"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/platform"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/routing"
)

type api struct{ *platform.App }

func business(app *platform.App) http.Handler {
	a := api{app}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { reply(w, 200, map[string]string{"status": "ok"}, nil) })
	mux.HandleFunc("GET /ready", a.ready)
	mux.HandleFunc("POST /routes", a.route)
	mux.HandleFunc("POST /quotes", a.quote)
	mux.HandleFunc("GET /surge", a.surge)
	mux.HandleFunc("POST /simulation/spikes", a.spike)
	mux.HandleFunc("POST /drivers", a.createDriver)
	mux.HandleFunc("GET /drivers", a.listDrivers)
	mux.HandleFunc("PATCH /drivers/{id}", a.online)
	mux.HandleFunc("PUT /drivers/{id}/location", a.location)
	mux.HandleFunc("POST /orders", a.createOrder)
	mux.HandleFunc("POST /payments", a.pay)
	mux.HandleFunc("GET /orders/{id}/notifications", a.notifications)
	mux.HandleFunc("GET /events/status", a.eventStatus)
	mux.HandleFunc("GET /payments/pending", a.pendingPayments)
	mux.HandleFunc("GET /orders/{id}/payment", a.latestPayment)
	mux.HandleFunc("GET /orders", a.listOrders)
	mux.HandleFunc("GET /orders/{id}", a.getOrder)
	mux.HandleFunc("POST /orders/{id}/pickup", a.transition(order.PickedUp))
	mux.HandleFunc("POST /orders/{id}/complete", a.transition(order.Completed))
	mux.HandleFunc("POST /orders/{id}/cancel", a.transition(order.Cancelled))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), app.Config.App.RequestTimeout)
		defer cancel()
		mux.ServeHTTP(w, r.WithContext(ctx))
	})
}

func reply(w http.ResponseWriter, status int, data any, err error) {
	if err != nil {
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			problem(w, 404, "NOT_FOUND")
		case errors.Is(err, order.ErrTransition):
			problem(w, 409, "INVALID_TRANSITION")
		case errors.Is(err, driver.ErrOutdated):
			problem(w, 409, "LOCATION_OUTDATED")
		default:
			slog.Error("request failed", "error", err)
			problem(w, 503, "DEPENDENCY_UNAVAILABLE")
		}
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if status != http.StatusNoContent {
		json.NewEncoder(w).Encode(data)
	}
}

func problem(w http.ResponseWriter, status int, code string) {
	reply(w, status, map[string]any{"error": map[string]string{"code": code, "message": http.StatusText(status)}}, nil)
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	dec.DisallowUnknownFields()
	if dec.Decode(v) != nil || dec.Decode(new(any)) != io.EOF {
		problem(w, 400, "INVALID_REQUEST")
		return false
	}
	return true
}

var uuid = regexp.MustCompile("^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$")

func validID(w http.ResponseWriter, r *http.Request) bool {
	if !uuid.MatchString(r.PathValue("id")) {
		problem(w, 400, "INVALID_REQUEST")
		return false
	}
	return true
}

func (a api) inArea(p routing.Point) bool {
	c := a.Config.App
	return p.Lat >= c.South && p.Lat < c.North && p.Lon >= c.West && p.Lon < c.East
}

func (a api) ready(w http.ResponseWriter, r *http.Request) {
	err := a.Orders.DB.Ping(r.Context())
	if err == nil {
		err = a.Drivers.Redis.Ping(r.Context()).Err()
	}
	reply(w, 200, map[string]any{"status": "ready", "server_time": time.Now().UTC()}, err)
}

type driverInput struct {
	Name   string `json:"display_name"`
	Online *bool  `json:"online"`
}

func (a api) createDriver(w http.ResponseWriter, r *http.Request) {
	var input driverInput
	if !decode(w, r, &input) {
		return
	}
	name := strings.TrimSpace(input.Name)
	if name == "" || len([]rune(name)) > 100 || input.Online == nil {
		problem(w, 400, "INVALID_REQUEST")
		return
	}
	d, err := a.Drivers.Create(r.Context(), name, *input.Online)
	reply(w, 201, d, err)
}

func (a api) listDrivers(w http.ResponseWriter, r *http.Request) {
	ds, err := a.Drivers.List(r.Context(), nil)
	reply(w, 200, ds, err)
}

func (a api) online(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Online *bool `json:"online"`
	}
	if !validID(w, r) || !decode(w, r, &input) {
		return
	}
	if input.Online == nil {
		problem(w, 400, "INVALID_REQUEST")
		return
	}
	d, err := a.Drivers.SetOnline(r.Context(), r.PathValue("id"), *input.Online)
	reply(w, 200, d, err)
}

func (a api) location(w http.ResponseWriter, r *http.Request) {
	var p driver.Position
	if !validID(w, r) || !decode(w, r, &p) {
		return
	}
	if p.ObservedAt.IsZero() || p.ObservedAt.After(time.Now()) {
		problem(w, 400, "INVALID_REQUEST")
		return
	}
	if !a.inArea(p.Point) {
		problem(w, 422, "OUTSIDE_AREA")
		return
	}
	err := a.Drivers.UpdateLocation(r.Context(), r.PathValue("id"), p)
	reply(w, 204, nil, err)
}

func (a api) trip(w http.ResponseWriter, r *http.Request, trip *order.Trip) bool {
	if !decode(w, r, trip) {
		return false
	}
	if !a.inArea(trip.Pickup) || !a.inArea(trip.Destination) {
		problem(w, 422, "OUTSIDE_AREA")
		return false
	}
	if trip.Pickup == trip.Destination {
		problem(w, 422, "INVALID_COORDINATES")
		return false
	}
	return true
}
func (a api) route(w http.ResponseWriter, r *http.Request) {
	var trip order.Trip
	if !a.trip(w, r, &trip) {
		return
	}
	e, err := a.Routing.Route(r.Context(), trip.Pickup, trip.Destination)
	reply(w, 200, e.Rounded(), err)
}

func (a api) getOrder(w http.ResponseWriter, r *http.Request) {
	if !validID(w, r) {
		return
	}
	o, err := a.Orders.Get(r.Context(), r.PathValue("id"))
	reply(w, 200, o, err)
}

func (a api) listOrders(w http.ResponseWriter, r *http.Request) {
	active := r.URL.Query().Get("active")
	if active != "" && active != "true" && active != "false" {
		problem(w, 400, "INVALID_REQUEST")
		return
	}
	orders, err := a.Orders.List(r.Context(), active == "true")
	reply(w, 200, orders, err)
}

func (a api) transition(next order.Status) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !validID(w, r) {
			return
		}
		var id string
		if next == order.Cancelled {
			var cancel struct {
				Reason string `json:"reason"`
			}
			if r.ContentLength != 0 && !decode(w, r, &cancel) {
				return
			}
		} else {
			var input struct {
				DriverID string `json:"driver_id"`
			}
			if !decode(w, r, &input) {
				return
			}
			if !uuid.MatchString(input.DriverID) {
				problem(w, 400, "INVALID_REQUEST")
				return
			}
			id = input.DriverID
		}
		o, err := a.Orders.Transition(r.Context(), r.PathValue("id"), next, id)
		reply(w, 200, o, err)
	}
}
