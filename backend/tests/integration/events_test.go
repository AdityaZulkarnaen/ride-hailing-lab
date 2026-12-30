//go:build integration

package integration

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/segmentio/kafka-go"

	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/events"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/order"
)

type capture struct {
	messages []kafka.Message
	reject   string
}

func (c *capture) WriteMessages(ctx context.Context, ms ...kafka.Message) error {
	for _, m := range ms {
		if string(m.Key) == c.reject {
			return errors.New("forced delivery failure")
		}
		c.messages = append(c.messages, m)
	}
	return nil
}

func TestDeliveryOrderingAndRollback(t *testing.T) {
	f := setup(t)
	ctx := t.Context()
	s := events.Store{DB: f.Orders.DB, Config: f.Config.Events}
	s.Config.Poll = time.Millisecond
	a, b := f.newOrder(t), f.newOrder(t)
	_, err := f.Orders.Transition(ctx, a.ID, order.Cancelled, "")
	check(t, err)
	c := capture{reject: a.ID}
	check(t, s.Publish(ctx, &c))
	stats, err := s.Stats(ctx)
	check(t, err)
	if stats.Pending != 2 || stats.Retries != 1 || len(c.messages) != 1 || string(c.messages[0].Key) != b.ID {
		t.Fatal(stats, c.messages)
	}
	// Move the retry deadline into the past without depending on wall-clock sleeps.
	_, err = s.DB.Exec(ctx, `UPDATE outbox SET next_attempt_at=clock_timestamp() WHERE published_at IS NULL`)
	check(t, err)
	c.reject = ""
	check(t, s.Publish(ctx, &c))
	check(t, s.Publish(ctx, &c))
	if len(c.messages) != 3 {
		t.Fatal(len(c.messages))
	}
	_, err = s.DB.Exec(ctx, `ALTER TABLE notifications ADD CONSTRAINT force_rollback CHECK(false) NOT VALID`)
	check(t, err)
	if err = s.Handle(ctx, c.messages[1]); err == nil {
		t.Fatal("notification should fail")
	}
	var n int
	check(t, s.DB.QueryRow(ctx, "SELECT count(*) FROM processed_events").Scan(&n))
	if n != 0 {
		t.Fatal("dedup marker survived rollback")
	}
	_, err = s.DB.Exec(ctx, "ALTER TABLE notifications DROP CONSTRAINT force_rollback")
	check(t, err)
	// A late earlier version adds history but must not undo cancellation.
	for _, i := range []int{2, 1, 2, 1} {
		check(t, s.Handle(ctx, c.messages[i]))
	}
	var notes []events.Notification
	check(t, f.request(ctx, "GET", "/orders/"+a.ID+"/notifications", nil, 200, &notes))
	if len(notes) != 2 || notes[0].Type != "order.requested" || notes[1].Type != "order.cancelled" || !notes[1].Gap {
		t.Fatal(notes)
	}
	current, err := f.Orders.Get(ctx, a.ID)
	check(t, err)
	if current.Status != order.Cancelled {
		t.Fatal(current)
	}
	check(t, f.request(ctx, "POST", "/simulation/reset", nil, 200, nil))
	check(t, s.Handle(ctx, c.messages[0]))
	check(t, f.request(ctx, "GET", "/orders/"+b.ID+"/notifications", nil, 404, nil))
	archived, err := s.List(ctx, f.Orders.RunID, b.ID)
	check(t, err)
	if len(archived) != 1 {
		t.Fatal(archived)
	}
}
