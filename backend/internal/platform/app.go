package platform

import (
	"context"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/config"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/driver"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/matching"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/order"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/routing"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/migrations"
)

type App struct {
	Config  config.Config
	Drivers driver.Store
	Orders  order.Store
}

func Open(ctx context.Context, migrate bool) (*App, error) {
	dir := os.Getenv("CONFIG_DIR")
	if dir == "" {
		dir = "../configs"
	}
	cfg, err := config.Load(dir)
	if err != nil {
		return nil, err
	}
	pg, err := pgxpool.ParseConfig("")
	if err != nil {
		return nil, err
	}
	pg.MaxConns = cfg.App.MaxConnections
	db, err := pgxpool.NewWithConfig(ctx, pg)
	if err != nil {
		return nil, err
	}
	if migrate {
		defer db.Close()
		return nil, migrations.Apply(ctx, db)
	}
	var runID string
	if err = db.QueryRow(ctx, "SELECT id FROM runs WHERE archived_at IS NULL").Scan(&runID); err != nil {
		db.Close()
		return nil, fmt.Errorf("load run after migration: %w", err)
	}
	cache := redis.NewClient(&redis.Options{Addr: os.Getenv("REDIS_ADDR")})
	return New(cfg, db, cache, runID), nil
}

func New(cfg config.Config, db *pgxpool.Pool, cache *redis.Client, runID string) *App {
	locations := driver.Locations{Redis: cache, RunID: runID, MaxAge: cfg.Matching.MaxAge}
	return &App{Config: cfg, Drivers: driver.Store{DB: db, Locations: locations}, Orders: order.Store{DB: db, RunID: runID, MaxAge: cfg.Matching.MaxAge}}
}

func (a *App) Matcher() matching.Matcher {
	m := a.Config.Matching
	return matching.Matcher{Drivers: a.Drivers, Orders: a.Orders, Config: m, Timeout: a.Config.App.RequestTimeout, Estimator: routing.StraightLine{EarthRadius: m.EarthRadius, Speed: m.Speed}}
}

func (a *App) Close() {
	a.Drivers.Redis.Close()
	a.Orders.DB.Close()
}
