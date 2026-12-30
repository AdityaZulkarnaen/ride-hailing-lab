package payment

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrConflict   = errors.New("idempotency key already used for a different request")
	ErrPaid       = errors.New("order already paid")
	ErrNotPayable = errors.New("order is not a completed priced trip")
)

type Store struct {
	DB       *pgxpool.Pool
	RunID    string
	Scenario string
}
type Payment struct {
	ID      string    `json:"payment_id"`
	OrderID string    `json:"order_id"`
	Amount  int64     `json:"amount_idr"`
	Status  string    `json:"status"`
	Created time.Time `json:"created_at"`
}
type Response struct {
	Status int
	Body   []byte
}

type reader interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func replay(ctx context.Context, db reader, key, fingerprint string) (Response, error) {
	var result Response
	var old string
	err := db.QueryRow(ctx, `SELECT request_fingerprint,response_status,response_body FROM payments WHERE idempotency_key=$1`, key).Scan(&old, &result.Status, &result.Body)
	if err == nil && old != fingerprint {
		return Response{}, ErrConflict
	}
	return result, err
}

func (s Store) Pay(ctx context.Context, id, key string) (Response, error) {
	fingerprint := "POST /payments/" + s.RunID + "/" + id
	if res, err := replay(ctx, s.DB, key, fingerprint); !errors.Is(err, pgx.ErrNoRows) {
		return res, err
	}
	var result Response
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		// Serialize attempts for the same order, then re-read the key after waiting.
		var amount *int64
		var state string
		err := tx.QueryRow(ctx, `SELECT o.status,o.fare_idr FROM orders o JOIN runs r ON o.run_id=r.id
 WHERE o.run_id=$1 AND o.id=$2 AND r.archived_at IS NULL FOR UPDATE OF o FOR SHARE OF r`, s.RunID, id).Scan(&state, &amount)
		if err != nil {
			return err
		}
		result, err = replay(ctx, tx, key, fingerprint)
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if state != "COMPLETED" || amount == nil {
			return ErrNotPayable
		}
		var attempts int
		var paid bool
		err = tx.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE status='SUCCEEDED')>0 FROM payments WHERE order_id=$1`, id).Scan(&attempts, &paid)
		if err != nil {
			return err
		}
		if paid {
			return ErrPaid
		}
		p := Payment{OrderID: id, Amount: *amount, Status: "SUCCEEDED"}
		if s.Scenario == "fail" || (s.Scenario == "fail_first" && attempts == 0) {
			p.Status = "FAILED"
		}
		if err = tx.QueryRow(ctx, "SELECT gen_random_uuid(),clock_timestamp()").Scan(&p.ID, &p.Created); err != nil {
			return err
		}
		p.Created = p.Created.UTC()
		result.Status = 201
		result.Body, err = json.Marshal(p)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO payments(id,run_id,order_id,amount_idr,status,idempotency_key,request_fingerprint,response_status,response_body,created_at)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, p.ID, s.RunID, id, p.Amount, p.Status, key, fingerprint, result.Status, result.Body, p.Created)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO outbox(run_id,aggregate_type,aggregate_id,aggregate_version,event_type,payload)
 VALUES($1,'payment',$2,1,$3,$4)`, s.RunID, p.ID, "payment."+strings.ToLower(p.Status), p)
		return err
	})
	// Different orders lock different rows and may race for the same key.
	var dbErr *pgconn.PgError
	if errors.As(err, &dbErr) && dbErr.Code == "23505" {
		switch dbErr.ConstraintName {
		case "payments_idempotency_key_key":
			return replay(ctx, s.DB, key, fingerprint)
		case "payments_one_success":
			return Response{}, ErrPaid
		}
	}
	if err != nil {
		return Response{}, err
	}
	return result, nil
}

// Pick up unfinished work even after a crash between completion and the POST.
// FAILED is a finished attempt. Another attempt requires an explicit new key.
func (s Store) Pending(ctx context.Context, limit int) ([]string, error) {
	rows, err := s.DB.Query(ctx, `SELECT id FROM orders o WHERE run_id=$1 AND auto_payment AND status='COMPLETED'
 AND NOT EXISTS(SELECT FROM payments WHERE order_id=o.id) ORDER BY completed_at,id LIMIT $2`, s.RunID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (s Store) Latest(ctx context.Context, id string) (*Payment, error) {
	p := Payment{OrderID: id}
	err := s.DB.QueryRow(ctx, `SELECT id,status,amount_idr,created_at FROM payments WHERE run_id=$1 AND order_id=$2 ORDER BY created_at DESC,id DESC LIMIT 1`, s.RunID, id).Scan(&p.ID, &p.Status, &p.Amount, &p.Created)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &p, err
}
