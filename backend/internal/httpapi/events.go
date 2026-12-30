package httpapi

import (
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/events"
	"net/http"
)

func (a api) events() events.Store {
	return events.Store{DB: a.Orders.DB, Config: a.Config.Events}
}

func (a api) eventStatus(w http.ResponseWriter, r *http.Request) {
	stats, err := a.events().Stats(r.Context())
	reply(w, 200, stats, err)
}

func (a api) notifications(w http.ResponseWriter, r *http.Request) {
	if !validID(w, r) {
		return
	}
	id := r.PathValue("id")
	if _, err := a.Orders.Get(r.Context(), id); err != nil {
		reply(w, 0, nil, err)
		return
	}
	data, err := a.events().List(r.Context(), a.Orders.RunID, id)
	reply(w, 200, data, err)
}
