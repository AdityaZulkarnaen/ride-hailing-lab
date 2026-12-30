package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/payment"
)

func (a api) payments() payment.Store {
	return payment.Store{DB: a.Orders.DB, RunID: a.Orders.RunID, Scenario: a.Config.Events.Scenario}
}

func (a api) pay(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" || len(key) > 200 || len(r.Header.Values("Idempotency-Key")) != 1 {
		problem(w, 400, "IDEMPOTENCY_KEY_REQUIRED")
		return
	}
	var body struct {
		ID string `json:"order_id"`
	}
	if !decode(w, r, &body) {
		return
	}
	body.ID = strings.ToLower(body.ID)
	if !uuid.MatchString(body.ID) {
		problem(w, 400, "INVALID_REQUEST")
		return
	}
	result, err := a.payments().Pay(r.Context(), body.ID, key)
	switch {
	case errors.Is(err, payment.ErrConflict):
		problem(w, 409, "IDEMPOTENCY_CONFLICT")
	case errors.Is(err, payment.ErrPaid):
		problem(w, 409, "ALREADY_PAID")
	case errors.Is(err, payment.ErrNotPayable):
		problem(w, 409, "NOT_PAYABLE")
	case err != nil:
		reply(w, 0, nil, err)
	default:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(result.Status)
		w.Write(result.Body)
	}
}

func (a api) pendingPayments(w http.ResponseWriter, r *http.Request) {
	ids, err := a.payments().Pending(r.Context(), a.Config.Events.Batch)
	reply(w, 200, ids, err)
}

func (a api) latestPayment(w http.ResponseWriter, r *http.Request) {
	if !validID(w, r) {
		return
	}
	id := r.PathValue("id")
	if _, err := a.Orders.Get(r.Context(), id); err != nil {
		reply(w, 0, nil, err)
		return
	}
	p, err := a.payments().Latest(r.Context(), id)
	reply(w, 200, p, err)
}
