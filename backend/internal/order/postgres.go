package order

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/routing"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	DB     *pgxpool.Pool
	RunID  string
	MaxAge time.Duration
}

const columns = `id,pickup_lat,pickup_lon,destination_lat,destination_lon,status,version,
 requested_at,driver_id,pickup_eta_seconds,pickup_estimator,pickup_is_estimate`

func scan(row pgx.Row) (Order, error) {
	var o Order
	err := row.Scan(&o.ID, &o.Pickup.Lat, &o.Pickup.Lon, &o.Destination.Lat, &o.Destination.Lon, &o.Status, &o.Version, &o.RequestedAt, &o.DriverID, &o.PickupETA, &o.Estimator, &o.IsEstimate)
	return o, err
}

func (s Store) Get(ctx context.Context, id string) (Order, error) {
	return scan(s.DB.QueryRow(ctx, "SELECT "+columns+" FROM orders WHERE run_id=$1 AND id=$2", s.RunID, id))
}

func (s Store) List(ctx context.Context, active bool) ([]Order, error) {
	rows, err := s.DB.Query(ctx, "SELECT "+columns+` FROM orders WHERE run_id=$1
 AND (NOT $2::boolean OR status IN ('REQUESTED','MATCHED','PICKED_UP')) ORDER BY requested_at,id`, s.RunID, active)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Order, error) { return scan(row) })
}

// A keyset cursor prevents an unserviceable first page from starving later orders.
// The uncorrelated EXISTS is a per-page shortcut when the entire fleet is busy.
// Actual eligibility and freshness still have to be checked by Claim.
func (s Store) Waiting(ctx context.Context, after *Order, limit int) ([]Order, error) {
	var stamp, id any
	if after != nil {
		stamp = after.RequestedAt
		id = after.ID
	}
	rows, err := s.DB.Query(ctx, "SELECT "+columns+`
		FROM orders
		WHERE run_id=$1 AND status='REQUESTED'
		  AND ($2::timestamptz IS NULL OR (requested_at,id)>($2,$3::uuid))
		  AND EXISTS (
		      SELECT 1 FROM drivers d
		      WHERE d.run_id=$1 AND d.online
		        AND NOT EXISTS (
		            SELECT 1 FROM orders busy
		            WHERE busy.driver_id=d.id AND busy.status IN ('MATCHED','PICKED_UP')
		        )
		  )
		ORDER BY requested_at,id LIMIT $4`, s.RunID, stamp, id, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Order, error) { return scan(row) })
}

// Every order mutation shares this commit boundary with its outbox event.
func (s Store) change(ctx context.Context, mutate func(pgx.Tx) (Order, error)) (Order, error) {
	var result Order
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		o, err := mutate(tx)
		if err != nil {
			return err
		}
		result = o
		_, err = tx.Exec(ctx, `INSERT INTO outbox(run_id,aggregate_type,aggregate_id,aggregate_version,event_type,payload)
 VALUES ($1,'order',$2,$3,$4,$5)`, s.RunID, o.ID, o.Version, "order."+strings.ToLower(string(o.Status)), o)
		return err
	})
	if err != nil {
		return Order{}, err
	}
	return result, nil
}

func (s Store) Create(ctx context.Context, t Trip) (Order, error) {
	return s.change(ctx, func(tx pgx.Tx) (Order, error) {
		return scan(tx.QueryRow(ctx, `INSERT INTO orders(run_id,pickup_lat,pickup_lon,destination_lat,destination_lon)
 VALUES($1,$2,$3,$4,$5) RETURNING `+columns, s.RunID, t.Pickup.Lat, t.Pickup.Lon, t.Destination.Lat, t.Destination.Lon))
	})
}

func (s Store) lock(ctx context.Context, tx pgx.Tx, id string, next Status) (Order, error) {
	o, err := scan(tx.QueryRow(ctx, "SELECT "+columns+" FROM orders WHERE run_id=$1 AND id=$2 FOR UPDATE", s.RunID, id))
	if err != nil {
		return Order{}, err
	}
	if !o.Status.Allows(next) {
		return Order{}, ErrTransition
	}
	return o, nil
}

func (s Store) Transition(ctx context.Context, id string, next Status, driverID string) (Order, error) {
	if next != Cancelled && next != PickedUp && next != Completed {
		return Order{}, ErrTransition
	}
	return s.change(ctx, func(tx pgx.Tx) (Order, error) {
		o, err := s.lock(ctx, tx, id, next)
		if err != nil {
			return Order{}, err
		}
		if next != Cancelled && (o.DriverID == nil || *o.DriverID != driverID) {
			return Order{}, ErrTransition
		}
		return scan(tx.QueryRow(ctx, `UPDATE orders SET status=$2,version=version+1,
 picked_up_at=CASE WHEN $2='PICKED_UP' THEN clock_timestamp() ELSE picked_up_at END,
 completed_at=CASE WHEN $2='COMPLETED' THEN clock_timestamp() ELSE completed_at END,
 cancelled_at=CASE WHEN $2='CANCELLED' THEN clock_timestamp() ELSE cancelled_at END
 WHERE id=$1 AND status=$3 RETURNING `+columns, id, next, o.Status))
	})
}

func (s Store) Claim(ctx context.Context, id, driverID string, observed time.Time, eta routing.Estimate) (Order, error) {
	o, err := s.change(ctx, func(tx pgx.Tx) (Order, error) {
		if _, err := s.lock(ctx, tx, id, Matched); err != nil {
			return Order{}, err
		}
		var online bool
		err := tx.QueryRow(ctx, "SELECT online FROM drivers WHERE id=$1 AND run_id=$2 FOR UPDATE", driverID, s.RunID).Scan(&online)
		if errors.Is(err, pgx.ErrNoRows) {
			return Order{}, ErrUnavailable
		}
		if err != nil {
			return Order{}, err
		}
		if !online {
			return Order{}, ErrUnavailable
		}
		// PostgreSQL now() freezes at BEGIN. Use wall time after waiting for locks.
		result, err := scan(tx.QueryRow(ctx, `UPDATE orders SET status='MATCHED',version=version+1,
 driver_id=$2, matched_at=clock_timestamp(),location_observed_at=$3,
 pickup_eta_seconds=$4,pickup_estimator=$5,pickup_is_estimate=$6
 WHERE id=$1 AND status='REQUESTED'
 AND clock_timestamp()-$3::timestamptz BETWEEN interval '0' AND $7 * interval '1 microsecond'
 AND NOT EXISTS (SELECT FROM orders WHERE driver_id=$2 AND status IN ('MATCHED','PICKED_UP'))
 RETURNING `+columns, id, driverID, observed, int(math.Round(eta.DurationSeconds)), eta.Estimator, eta.IsEstimate, s.MaxAge.Microseconds()))
		if errors.Is(err, pgx.ErrNoRows) {
			return Order{}, ErrUnavailable
		}
		return result, err
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "orders_one_active_per_driver" {
		return Order{}, ErrUnavailable
	}
	return o, err
}
