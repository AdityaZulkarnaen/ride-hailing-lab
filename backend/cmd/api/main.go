package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/httpapi"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/platform"
)

func main() {
	if err := run(); err != nil {
		slog.Error("api", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	startup, cancel := context.WithTimeout(ctx, 30*time.Second)
	migrate := len(os.Args) == 2 && os.Args[1] == "migrate"
	app, err := platform.Open(startup, migrate)
	cancel()
	if err != nil || migrate {
		return err
	}
	defer app.Close()
	cfg := app.Config.App
	srv := http.Server{Addr: cfg.Listen, Handler: httpapi.New(app), ReadHeaderTimeout: cfg.RequestTimeout, ReadTimeout: cfg.RequestTimeout, WriteTimeout: 2 * cfg.RequestTimeout}
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServe() }()
	slog.Info("api started", "address", cfg.Listen)
	select {
	case err := <-done:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), cfg.RequestTimeout)
		defer cancel()
		return srv.Shutdown(shutdown)
	}
}
