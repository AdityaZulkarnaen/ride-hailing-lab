package order

import (
	"errors"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/routing"
	"time"
)

type Status string

const (
	Requested Status = "REQUESTED"
	Matched   Status = "MATCHED"
	PickedUp  Status = "PICKED_UP"
	Completed Status = "COMPLETED"
	Cancelled Status = "CANCELLED"
)

func (s Status) Allows(next Status) bool {
	switch s {
	case Requested:
		return next == Matched || next == Cancelled
	case Matched:
		return next == PickedUp || next == Cancelled
	case PickedUp:
		return next == Completed
	default:
		return false
	}
}

var ErrTransition = errors.New("invalid transition")
var ErrUnavailable = errors.New("driver unavailable")

type Trip struct {
	Pickup      routing.Point `json:"pickup"`
	Destination routing.Point `json:"destination"`
}

type Order struct {
	QuoteID *string `json:"quote_id,omitempty"`
	FareIDR *int64  `json:"fare_idr,omitempty"`
	ID      string  `json:"id"`
	Trip
	Status      Status    `json:"status"`
	Version     int       `json:"version"`
	RequestedAt time.Time `json:"requested_at"`
	DriverID    *string   `json:"driver_id"`
	PickupETA   *int      `json:"pickup_eta_seconds,omitempty"`
	Estimator   *string   `json:"pickup_estimator,omitempty"`
	IsEstimate  *bool     `json:"pickup_is_estimate,omitempty"`
}
