package events

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/segmentio/kafka-go"

	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/config"
)

type Event struct {
	ID          string          `json:"event_id"`
	RunID       string          `json:"run_id"`
	Aggregate   string          `json:"aggregate_type"`
	AggregateID string          `json:"aggregate_id"`
	Version     int             `json:"aggregate_version"`
	Type        string          `json:"event_type"`
	Schema      int             `json:"schema_version"`
	Occurred    time.Time       `json:"occurred_at"`
	Payload     json.RawMessage `json:"payload"`
}

type Store struct {
	DB     *pgxpool.Pool
	Config config.Events
}
type pending struct {
	Event
	attempts int
}

// Materialize and close the query before Kafka I/O. A delayed event blocks
// later versions of its own aggregate only, including during backoff.
func (s Store) next(ctx context.Context) ([]pending, error) {
	rows, err := s.DB.Query(ctx, `SELECT event_id,run_id,aggregate_type,aggregate_id,aggregate_version,event_type,
 schema_version,occurred_at,payload,attempts FROM outbox o
 WHERE published_at IS NULL AND next_attempt_at<=clock_timestamp()
 AND NOT EXISTS (SELECT FROM outbox older WHERE older.aggregate_type=o.aggregate_type
 AND older.aggregate_id=o.aggregate_id AND older.aggregate_version<o.aggregate_version
 AND older.published_at IS NULL)
 ORDER BY next_attempt_at,occurred_at,event_id LIMIT $1`, s.Config.Batch)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (pending, error) {
		var e pending
		err := r.Scan(&e.ID, &e.RunID, &e.Aggregate, &e.AggregateID, &e.Version, &e.Type, &e.Schema, &e.Occurred, &e.Payload, &e.attempts)
		return e, err
	})
}

type Writer interface {
	WriteMessages(context.Context, ...kafka.Message) error
}

func (e Event) message(cfg config.Events) (kafka.Message, error) {
	topic, key := cfg.OrdersTopic, e.AggregateID
	if e.Aggregate == "payment" {
		var p struct {
			OrderID string `json:"order_id"`
		}
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return kafka.Message{}, err
		}
		topic, key = cfg.PaymentsTopic, p.OrderID
	}
	value, err := json.Marshal(e)
	return kafka.Message{Topic: topic, Key: []byte(key), Value: value}, err
}

// The acknowledgement and published_at cannot be atomic. A crash between
// them leads to another send of the same event_id, which the consumer handles.
func (s Store) Publish(ctx context.Context, w Writer) error {
	batch, err := s.next(ctx)
	if err != nil {
		return err
	}
	for _, e := range batch {
		msg, err := e.message(s.Config)
		if err == nil {
			send, cancel := context.WithTimeout(ctx, s.Config.Timeout)
			err = w.WriteMessages(send, msg)
			cancel()
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			delay := min(s.Config.MaxBackoff, s.Config.Poll<<min(e.attempts, 15))
			slog.Warn("outbox delivery deferred", "event", e.ID, "retry_in", delay, "error", err)
			_, err = s.DB.Exec(ctx, `UPDATE outbox SET attempts=attempts+1,
 next_attempt_at=clock_timestamp()+$2 * interval '1 millisecond'
 WHERE event_id=$1 AND published_at IS NULL`, e.ID, delay.Milliseconds())
		} else {
			_, err = s.DB.Exec(ctx, `UPDATE outbox SET published_at=clock_timestamp() WHERE event_id=$1 AND published_at IS NULL`, e.ID)
		}
		if err != nil {
			return fmt.Errorf("mark delivery: %w", err)
		}
	}
	return nil
}

type Stats struct {
	Pending       int64   `json:"pending"`
	Retries       int64   `json:"retries"`
	OldestSeconds float64 `json:"oldest_seconds"`
	Quarantined   int64   `json:"quarantined"`
}

func (s Store) Stats(ctx context.Context) (Stats, error) {
	var stat Stats
	err := s.DB.QueryRow(ctx, `SELECT count(*) FILTER(WHERE published_at IS NULL),COALESCE(sum(attempts),0),
 COALESCE(extract(epoch FROM clock_timestamp()-min(occurred_at) FILTER(WHERE published_at IS NULL)),0),
 (SELECT count(*) FROM quarantined_events) FROM outbox`).Scan(&stat.Pending, &stat.Retries, &stat.OldestSeconds, &stat.Quarantined)
	return stat, err
}
