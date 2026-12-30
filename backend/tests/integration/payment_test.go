//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/order"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/payment"
)

func (f *fixture) completeTrip(t *testing.T) order.Order {
	t.Helper()
	ctx := t.Context()
	f.driver(t, 0)
	o := f.newOrder(t)
	check(t, f.Matcher().Match(ctx, o))
	matched, err := f.Orders.Get(ctx, o.ID)
	check(t, err)
	if matched.DriverID == nil {
		t.Fatal("not matched")
	}
	for _, action := range []string{"pickup", "complete"} {
		check(t, f.request(ctx, "POST", "/orders/"+o.ID+"/"+action, map[string]string{"driver_id": *matched.DriverID}, 200, &o))
	}
	return o
}

func (f *fixture) pay(ctx context.Context, id, key string) (int, string, error) {
	req, err := http.NewRequestWithContext(ctx, "POST", f.server.URL+"/payments", strings.NewReader(`{"order_id":"`+id+`"}`))
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Run-Id", f.Orders.RunID)
	req.Header.Set("Idempotency-Key", key)
	res, err := f.server.Client().Do(req)
	if err != nil {
		return 0, "", err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	return res.StatusCode, string(body), err
}

func TestPaymentKeys(t *testing.T) {
	f := setup(t)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	first := f.completeTrip(t)
	second := f.completeTrip(t)
	unfinished := f.newOrder(t)
	for _, tc := range []struct {
		id, key string
		code    int
		msg     string
	}{
		{first.ID, "", 400, "IDEMPOTENCY_KEY_REQUIRED"},
		{unfinished.ID, "new", 409, "NOT_PAYABLE"},
	} {
		code, body, err := f.pay(ctx, tc.id, tc.key)
		check(t, err)
		if code != tc.code || !strings.Contains(body, tc.msg) {
			t.Fatal(code, body)
		}
	}
	var bodies [100]string
	together(t, 100, func(i int) error {
		status, body, err := f.pay(ctx, first.ID, "shared")
		if err != nil {
			return err
		}
		if status != 201 {
			return fmt.Errorf("payment %d: %s", status, body)
		}
		bodies[i] = body
		return nil
	})
	for _, body := range bodies {
		if body != bodies[0] {
			t.Fatal("response changed on replay")
		}
	}
	var result payment.Payment
	check(t, json.Unmarshal([]byte(bodies[0]), &result))
	if result.Amount != *first.FareIDR || result.OrderID != first.ID || result.Status != "SUCCEEDED" {
		t.Fatal(result)
	}
	code, body, err := f.pay(ctx, second.ID, "shared")
	check(t, err)
	if code != 409 || !strings.Contains(body, "IDEMPOTENCY_CONFLICT") {
		t.Fatal(code, body)
	}
	var codes [2]int
	together(t, 2, func(i int) error {
		status, body, err := f.pay(ctx, second.ID, fmt.Sprintf("key-%d", i))
		if err != nil {
			return err
		}
		if status != 201 && !(status == 409 && strings.Contains(body, "ALREADY_PAID")) {
			return fmt.Errorf("%d: %s", status, body)
		}
		codes[i] = status
		return nil
	})
	if codes[0] == codes[1] {
		t.Fatal(codes)
	}
	var n, events int
	check(t, f.Orders.DB.QueryRow(ctx, `SELECT count(*),(SELECT count(*) FROM outbox WHERE event_type='payment.succeeded') FROM payments`).Scan(&n, &events))
	if n != 2 || events != 2 {
		t.Fatal(n, events)
	}
	t.Log("100 byte-identical HTTP 201 responses, one success per order, 2 payment events for 2 trips")
}

func TestPaymentRollbackAndReplay(t *testing.T) {
	f := setup(t)
	ctx := t.Context()
	o := f.completeTrip(t)
	db := f.Orders.DB
	_, err := db.Exec(ctx, "ALTER TABLE outbox ADD CONSTRAINT reject_payment CHECK(aggregate_type<>'payment') NOT VALID")
	check(t, err)
	store := payment.Store{DB: db, RunID: f.Orders.RunID, Scenario: "fail_first"}
	if _, err = store.Pay(ctx, o.ID, "attempt-1"); err == nil {
		t.Fatal("missing outbox error")
	}
	var count int
	check(t, db.QueryRow(ctx, "SELECT count(*) FROM payments").Scan(&count))
	if count != 0 {
		t.Fatal(count)
	}
	_, err = db.Exec(ctx, "ALTER TABLE outbox DROP CONSTRAINT reject_payment")
	check(t, err)
	// Simulate losing the response after commit, then replay against a different scenario.
	lost, err := store.Pay(ctx, o.ID, "attempt-1")
	check(t, err)
	status, body, err := f.pay(ctx, o.ID, "attempt-1")
	check(t, err)
	if status != 201 || !bytes.Equal(lost.Body, []byte(body)) || !strings.Contains(body, "FAILED") {
		t.Fatal(status, body)
	}
	status, body, err = f.pay(ctx, o.ID, "attempt-2")
	check(t, err)
	if status != 201 || !strings.Contains(body, "SUCCEEDED") {
		t.Fatal(status, body)
	}
	again, err := store.Pay(ctx, o.ID, "attempt-1")
	check(t, err)
	if !bytes.Equal(again.Body, lost.Body) {
		t.Fatal("failed result changed after success")
	}
	var success, failed, events int
	check(t, db.QueryRow(ctx, `SELECT count(*) FILTER (WHERE status='SUCCEEDED'),count(*) FILTER (WHERE status='FAILED'),
 (SELECT count(*) FROM outbox WHERE aggregate_type='payment') FROM payments`).Scan(&success, &failed, &events))
	if success != 1 || failed != 1 || events != 2 {
		t.Fatal(success, failed, events)
	}
}
