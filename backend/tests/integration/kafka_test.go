//go:build integration && kafka

package integration

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/segmentio/kafka-go"

	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/events"
)

// Simulate a crash after the real broker acknowledged, before published_at.
type stopAfterAck struct {
	writer *kafka.Writer
	stop   context.CancelFunc
}

func (w stopAfterAck) WriteMessages(ctx context.Context, msg ...kafka.Message) error {
	if err := w.writer.WriteMessages(ctx, msg...); err != nil {
		return err
	}
	w.stop()
	return nil
}

func TestKafkaReplay(t *testing.T) {
	f := setup(t)
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	cfg := f.Config.Events
	cfg.OrdersTopic += "." + f.Orders.RunID
	cfg.PaymentsTopic += "." + f.Orders.RunID
	cfg.Group += "." + f.Orders.RunID
	cfg.Poll = 100 * time.Millisecond
	broker := os.Getenv("KAFKA_ADDR")
	s := events.Store{DB: f.Orders.DB, Config: cfg}
	check(t, s.EnsureTopics(ctx, broker))
	check(t, s.EnsureTopics(ctx, broker))
	trip := f.newOrder(t)
	// A pre-pricing event has no quote or amount.
	_, err := s.DB.Exec(ctx, `UPDATE outbox SET payload=payload-'quote_id'-'fare_idr'`)
	check(t, err)
	writer := s.Writer(broker)
	first, crash := context.WithCancel(ctx)
	defer crash()
	if err = s.Publish(first, stopAfterAck{writer, crash}); !errors.Is(err, context.Canceled) {
		t.Fatal("missing simulated crash", err)
	}
	check(t, writer.Close())
	stats, err := s.Stats(ctx)
	check(t, err)
	if stats.Pending != 1 {
		t.Fatal(stats)
	}
	writer = s.Writer(broker)
	defer writer.Close()
	check(t, s.Publish(ctx, writer))
	stats, err = s.Stats(ctx)
	check(t, err)
	if stats.Pending != 0 {
		t.Fatal(stats)
	}
	r := s.Reader(broker)
	original, err := r.FetchMessage(ctx)
	check(t, err)
	check(t, s.Handle(ctx, original))
	// Closing a reader without CommitMessages leaves this offset unacknowledged.
	check(t, r.Close())
	r = s.Reader(broker)
	defer r.Close()
	for i := 0; i < 2; i++ {
		msg, err := r.FetchMessage(ctx)
		check(t, err)
		if msg.Offset != original.Offset+int64(i) || string(msg.Value) != string(original.Value) {
			t.Fatal("replay changed record", msg.Offset)
		}
		check(t, s.Handle(ctx, msg))
		check(t, r.CommitMessages(ctx, msg))
	}
	notes, err := s.List(ctx, f.Orders.RunID, trip.ID)
	check(t, err)
	if len(notes) != 1 || notes[0].Type != "order.requested" {
		t.Fatal(notes)
	}
	bad := kafka.Message{Topic: cfg.OrdersTopic, Key: []byte(trip.ID), Value: []byte("bad-json")}
	check(t, writer.WriteMessages(ctx, bad))
	msg, err := r.FetchMessage(ctx)
	check(t, err)
	check(t, s.Handle(ctx, msg))
	check(t, s.Handle(ctx, msg))
	check(t, r.CommitMessages(ctx, msg))
	stats, err = s.Stats(ctx)
	check(t, err)
	if stats.Quarantined != 1 {
		t.Fatal(stats)
	}
	var raw []byte
	check(t, s.DB.QueryRow(ctx, "SELECT raw_message FROM quarantined_events").Scan(&raw))
	if string(raw) != "bad-json" {
		t.Fatal(string(raw))
	}
	t.Log("two acknowledged sends, three deliveries, one notification, one quarantined invalid record")
}
