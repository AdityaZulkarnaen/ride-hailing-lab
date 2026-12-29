//go:build integration

package integration

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/config"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/driver"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/httpapi"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/order"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/platform"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/routing"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/migrations"
)

type fixture struct {
	*platform.App
	server *httptest.Server
}

var trip = order.Trip{Pickup: routing.Point{Lat: -6.1754, Lon: 106.8272}, Destination: routing.Point{Lat: -6.195, Lon: 106.823}}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func setup(t *testing.T) *fixture {
	t.Helper()
	ctx := t.Context()
	cfg, err := config.Load(os.Getenv("CONFIG_DIR"))
	check(t, err)
	pg, err := pgxpool.ParseConfig("")
	check(t, err)
	pg.MaxConns = cfg.App.MaxConnections
	schema := "test_" + rand.Text()
	// Scope all DDL and test rows to this randomly named schema.
	schema = fmt.Sprintf("%q", schema)
	pg.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, pg)
	check(t, err)
	t.Cleanup(db.Close)
	_, err = db.Exec(ctx, "CREATE SCHEMA "+schema)
	check(t, err)
	t.Cleanup(func() {
		_, err := db.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		if err != nil {
			t.Error(err)
		}
	})
	check(t, migrations.Apply(ctx, db))
	check(t, migrations.Apply(ctx, db))
	var runID string
	check(t, db.QueryRow(ctx, "SELECT id FROM runs WHERE archived_at IS NULL").Scan(&runID))
	_, err = db.Exec(ctx, "UPDATE runs SET state='RUNNING' WHERE id=$1", runID)
	check(t, err)
	cache := redis.NewClient(&redis.Options{Addr: os.Getenv("REDIS_ADDR")})
	check(t, cache.Ping(ctx).Err())
	t.Cleanup(func() {
		defer cache.Close()
		// Driver metadata expires by itself. Remove only this run's GEO set.
		if err := cache.Del(context.Background(), "run:{"+runID+"}:geo").Err(); err != nil {
			t.Error(err)
		}
	})
	app := platform.New(cfg, db, cache, runID)
	check(t, app.Sample(ctx, time.Now()))
	t.Cleanup(func() {
		if err := cache.Del(context.Background(), app.SurgeKey()).Err(); err != nil {
			t.Error(err)
		}
	})
	server := httptest.NewServer(httpapi.New(app))
	t.Cleanup(server.Close)
	return &fixture{app, server}
}

func (f *fixture) request(ctx context.Context, method, path string, body any, status int, dest any) error {
	got, err := f.send(ctx, method, path, body, dest)
	if err != nil {
		return err
	}
	if got != status {
		return fmt.Errorf("%s %s: got %d want %d", method, path, got, status)
	}
	return nil
}
func (f *fixture) send(ctx context.Context, method, path string, body, dest any) (int, error) {
	var b bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&b).Encode(body); err != nil {
			return 0, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, f.server.URL+path, &b)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Run-Id", f.Orders.RunID)
	res, err := f.server.Client().Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if dest != nil {
		return res.StatusCode, json.NewDecoder(res.Body).Decode(dest)
	}
	_, err = io.Copy(io.Discard, res.Body)
	return res.StatusCode, err
}

func (f *fixture) driver(t *testing.T, i int) driver.Driver {
	t.Helper()
	var d driver.Driver
	check(t, f.request(t.Context(), "POST", "/drivers", map[string]any{"display_name": fmt.Sprintf("Driver %d", i), "online": true}, 201, &d))
	p := driver.Position{Point: trip.Pickup, ObservedAt: time.Now().UTC()}
	p.Lon += float64(i) * 0.0001
	check(t, f.request(t.Context(), "PUT", "/drivers/"+d.ID+"/location", p, 204, nil))
	return d
}

func (f *fixture) quote(t *testing.T, journey order.Trip) order.Quote {
	t.Helper()
	var q order.Quote
	check(t, f.request(t.Context(), "POST", "/quotes", journey, 201, &q))
	if q.ID == "" || q.Fare.Total < f.Config.Pricing.Minimum {
		t.Fatal(q)
	}
	return q
}
func booking(q order.Quote) map[string]string { return map[string]string{"quote_id": q.ID} }

func (f *fixture) newOrder(t *testing.T) order.Order {
	t.Helper()
	var o order.Order
	check(t, f.request(t.Context(), "POST", "/orders", booking(f.quote(t, trip)), 201, &o))
	return o
}
