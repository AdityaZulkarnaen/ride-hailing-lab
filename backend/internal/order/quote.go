package order

import (
	"context"
	"errors"
	"time"

	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/pricing"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/routing"
	"github.com/jackc/pgx/v5"
)

type Quote struct {
	ID string `json:"quote_id"`
	Trip
	Cell      string           `json:"cell_id"`
	Route     routing.Estimate `json:"route"`
	Fare      pricing.Fare     `json:"fare"`
	CreatedAt time.Time        `json:"created_at"`
	ExpiresAt time.Time        `json:"expires_at"`
}

func (s Store) SaveQuote(ctx context.Context, q Quote, ttl int) (Quote, error) {
	err := s.DB.QueryRow(ctx, `INSERT INTO quotes(run_id,pickup_lat,pickup_lon,destination_lat,destination_lon,route,cell_id,fare_breakdown,total_idr,created_at,expires_at)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,statement_timestamp(),statement_timestamp()+$10 * interval '1 second')
 RETURNING id,created_at,expires_at`, s.RunID, q.Pickup.Lat, q.Pickup.Lon, q.Destination.Lat, q.Destination.Lon, q.Route, q.Cell, q.Fare, q.Fare.Total, ttl).Scan(&q.ID, &q.CreatedAt, &q.ExpiresAt)
	return q, err
}

var ErrExpired = errors.New("quote expired")

type QuoteUsed struct{ OrderID string }

func (e *QuoteUsed) Error() string { return "quote already used" }

func (s Store) Create(ctx context.Context, quoteID string) (Order, error) {
	return s.change(ctx, func(tx pgx.Tx) (Order, error) {
		// A separate statement after FOR UPDATE sees an order committed while waiting.
		var id string
		err := tx.QueryRow(ctx, `SELECT id FROM quotes WHERE id=$1 AND run_id=$2 FOR UPDATE`, quoteID, s.RunID).Scan(&id)
		if err != nil {
			return Order{}, err
		}
		err = tx.QueryRow(ctx, `SELECT id FROM orders WHERE quote_id=$1`, id).Scan(&id)
		if err == nil {
			return Order{}, &QuoteUsed{OrderID: id}
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return Order{}, err
		}

		// Test expiry against the database wall clock, then copy the original price.
		o, err := scan(tx.QueryRow(ctx, `INSERT INTO orders(run_id,quote_id,fare_idr,pickup_lat,pickup_lon,destination_lat,destination_lon)
 SELECT run_id,id,total_idr,pickup_lat,pickup_lon,destination_lat,destination_lon
 FROM quotes WHERE id=$1 AND run_id=$2 AND expires_at>clock_timestamp()
 RETURNING `+columns, quoteID, s.RunID))
		if errors.Is(err, pgx.ErrNoRows) {
			return Order{}, ErrExpired
		}
		return o, err
	})
}
