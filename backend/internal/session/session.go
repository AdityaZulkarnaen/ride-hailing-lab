package session

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Options struct {
	DriverCount int   `json:"driver_count"`
	Rate        int   `json:"orders_per_minute"`
	Seed        int64 `json:"seed"`
}

type Spike struct {
	Cell    string `json:"cell_id"`
	Rate    int    `json:"extra_orders_per_minute"`
	Seconds int    `json:"duration_seconds"`
	Start   int64  `json:"start_tick"`
	End     int64  `json:"end_tick"`
}

type Run struct {
	Spike *Spike `json:"spike,omitempty"`
	ID    string `json:"run_id"`
	State string `json:"state"`
	Tick  int64  `json:"tick"`
	Options
}

var ErrChanged = errors.New("run changed")
var ErrState = errors.New("invalid simulation state")

const fields = "id,state,tick,driver_count,orders_per_minute,seed,spike"

func scan(row pgx.Row) (Run, error) {
	var s Run
	err := row.Scan(&s.ID, &s.State, &s.Tick, &s.DriverCount, &s.Rate, &s.Seed, &s.Spike)
	return s, err
}

func Current(ctx context.Context, db *pgxpool.Pool) (Run, error) {
	return scan(db.QueryRow(ctx, "SELECT "+fields+" FROM runs WHERE archived_at IS NULL"))
}

func Control(ctx context.Context, db *pgxpool.Pool, id, action string, input *Options) (Run, error) {
	var result Run
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		current, err := scan(tx.QueryRow(ctx, "SELECT "+fields+" FROM runs WHERE archived_at IS NULL FOR UPDATE"))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrChanged
		}
		if err != nil {
			return err
		}
		if id != current.ID {
			return ErrChanged
		}
		switch {
		case action == "reset":
			if _, err = tx.Exec(ctx, "UPDATE runs SET archived_at=clock_timestamp() WHERE id=$1", id); err != nil {
				return err
			}
			result, err = scan(tx.QueryRow(ctx, "INSERT INTO runs DEFAULT VALUES RETURNING "+fields))
		case action == "start" && current.State == "READY" && input != nil:
			result, err = scan(tx.QueryRow(ctx, "UPDATE runs SET state='RUNNING',driver_count=$2,orders_per_minute=$3,seed=$4 WHERE id=$1 RETURNING "+fields, id, input.DriverCount, input.Rate, input.Seed))
		case action == "start" && current.State == "PAUSED" && input == nil:
			result, err = scan(tx.QueryRow(ctx, "UPDATE runs SET state='RUNNING' WHERE id=$1 RETURNING "+fields, id))
		case action == "pause" && current.State == "RUNNING":
			result, err = scan(tx.QueryRow(ctx, "UPDATE runs SET state='PAUSED' WHERE id=$1 RETURNING "+fields, id))
		default:
			return ErrState
		}
		return err
	})
	return result, err
}

func Checkpoint(ctx context.Context, db *pgxpool.Pool, id string) (json.RawMessage, error) {
	var state json.RawMessage
	err := db.QueryRow(ctx, "SELECT checkpoint FROM runs WHERE id=$1 AND archived_at IS NULL", id).Scan(&state)
	return state, err
}

func Save(ctx context.Context, db *pgxpool.Pool, s Run, data any) error {
	tag, err := db.Exec(ctx, `UPDATE runs SET checkpoint=$1,tick=tick+1 WHERE id=$2 AND tick=$3 AND archived_at IS NULL AND state='RUNNING'`, data, s.ID, s.Tick)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrChanged
	}
	return nil
}

// Start on the next tick so an in-flight checkpoint cannot skip the first order.
func Schedule(ctx context.Context, db *pgxpool.Pool, id string, spike Spike, ticks int64) (Spike, error) {
	err := db.QueryRow(ctx, `UPDATE runs SET spike=$2::jsonb ||
 jsonb_build_object('start_tick',tick+1,'end_tick',tick+1+$3::bigint)
 WHERE id=$1 AND archived_at IS NULL AND state='RUNNING'
 AND (spike IS NULL OR (spike->>'end_tick')::bigint<=tick)
 RETURNING spike`, id, spike, ticks).Scan(&spike)
	if errors.Is(err, pgx.ErrNoRows) {
		return Spike{}, ErrState
	}
	return spike, err
}
