package main

import (
	"context"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/platform"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	startup, cancel := context.WithTimeout(ctx, 30*time.Second)
	app, err := platform.Open(startup, false)
	cancel()
	if err != nil {
		slog.Error("startup", "error", err)
		os.Exit(1)
	}
	defer app.Close()
	slog.Info("worker started", "run_id", app.Orders.RunID)
	app.Matcher().Run(ctx, func(err error) {
		if err != nil {
			slog.Error("matching sweep", "error", err)
		}
	})
}
