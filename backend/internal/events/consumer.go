package events

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/segmentio/kafka-go"
)

type Notification struct {
	ID       string    `json:"event_id"`
	Type     string    `json:"event_type"`
	Occurred time.Time `json:"occurred_at"`
	Gap      bool      `json:"version_gap"`
}

var uuid = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")

func (s Store) decode(m kafka.Message) (Event, error) {
	var e Event
	if err := json.Unmarshal(m.Value, &e); err != nil {
		return e, err
	}
	if !uuid.MatchString(e.ID) || !uuid.MatchString(e.RunID) || !uuid.MatchString(e.AggregateID) ||
		e.Occurred.IsZero() || e.Schema != 1 || e.Version <= 0 || e.Version > 2147483647 {
		return e, errors.New("invalid envelope or schema version")
	}
	if len(e.Payload) == 0 || e.Payload[0] != '{' {
		return e, errors.New("missing payload")
	}
	switch e.Type {
	case "order.requested", "order.matched", "order.picked_up", "order.completed", "order.cancelled":
		// Historical order events may have no fare or quote.
		if e.Aggregate == "order" && m.Topic == s.Config.OrdersTopic && string(m.Key) == e.AggregateID {
			return e, nil
		}
	case "payment.succeeded", "payment.failed":
		var p struct {
			ID      string `json:"payment_id"`
			OrderID string `json:"order_id"`
			Amount  *int64 `json:"amount_idr"`
		}
		if json.Unmarshal(e.Payload, &p) == nil && e.Aggregate == "payment" && m.Topic == s.Config.PaymentsTopic &&
			p.ID == e.AggregateID && uuid.MatchString(p.OrderID) && p.OrderID == string(m.Key) && p.Amount != nil && *p.Amount >= 0 {
			return e, nil
		}
	}
	return e, errors.New("unsupported event, inconsistent payload or wrong topic/key")
}

// Persist the deduplication marker and the visible effect together.
// Notifications are a history. They never overwrite order state or charge a rider.
func (s Store) record(ctx context.Context, e Event, orderID string) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO processed_events(consumer_name,event_id)
 VALUES($1,$2) ON CONFLICT DO NOTHING`, s.Config.Group, e.ID)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO notifications(event_id,recipient_id,run_id,order_id,event_type,
 aggregate_version,occurred_at,version_gap)
 VALUES ($1,'rider',$2,$3,$4,$5,$6,
 $5::integer>1 AND NOT EXISTS(SELECT FROM notifications
 WHERE run_id=$2 AND order_id=$3 AND event_type LIKE 'order.%' AND aggregate_version=$5-1))
 ON CONFLICT DO NOTHING`, e.ID, e.RunID, orderID, e.Type, e.Version, e.Occurred)
		return err
	})
}

// A bad record becomes safe to acknowledge only after its raw bytes are durable.
// Database errors are returned for retry without advancing the offset.
func (s Store) Handle(ctx context.Context, m kafka.Message) error {
	for attempt := 0; ; attempt++ {
		e, err := s.decode(m)
		if err == nil {
			return s.record(ctx, e, string(m.Key))
		}
		if attempt >= s.Config.InvalidRetries {
			raw := append([]byte{}, m.Value...)
			_, saveErr := s.DB.Exec(ctx, `INSERT INTO quarantined_events(topic,partition_id,kafka_offset,raw_message,reason)
 VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`, m.Topic, m.Partition, m.Offset, raw, err.Error())
			return saveErr
		}
		if !wait(ctx, s.Config.Poll) {
			return ctx.Err()
		}
	}
}

func (s Store) List(ctx context.Context, runID, orderID string) ([]Notification, error) {
	rows, err := s.DB.Query(ctx, `SELECT event_id,event_type,occurred_at,version_gap FROM notifications
 WHERE run_id=$1 AND order_id=$2 ORDER BY occurred_at,aggregate_version,event_id`, runID, orderID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Notification, error) {
		var n Notification
		err := r.Scan(&n.ID, &n.Type, &n.Occurred, &n.Gap)
		return n, err
	})
}
