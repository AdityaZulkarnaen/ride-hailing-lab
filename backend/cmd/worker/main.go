package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/platform"
	"github.com/AdityaZulkarnaen/ride-hailing-lab/backend/internal/simulator"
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
	engine := simulator.Engine{App: app, URL: os.Getenv("API_URL"), Client: &http.Client{Timeout: app.Config.App.RequestTimeout}}
	stopped := make(chan struct{})
	go func() { defer close(stopped); engine.Run(ctx) }()
	app.Matcher().Run(ctx, func(err error) {
		if err != nil && ctx.Err() == nil {
			slog.Error("matching sweep", "error", err)
		}
	})
	<-stopped
}
