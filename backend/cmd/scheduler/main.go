// Command scheduler runs time-driven platform loops. Today that is the
// transactional outbox dispatcher; persisted delays and scheduled actions
// (spec §36.6, §50.4) join it in Phase 6. It connects with the
// salesflow_dispatcher database role, which may read every tenant's outbox
// and nothing else.
package main

import (
	"cmp"
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Okemwag/rominopage/backend/internal/platform/config"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/events"
	"github.com/Okemwag/rominopage/backend/internal/platform/metrics"
	"github.com/Okemwag/rominopage/backend/internal/platform/telemetry"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("scheduler stopped", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.LoadScheduler()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	shutdownTelemetry, err := telemetry.Start(ctx, "salesflow-scheduler", cfg.OTLPEndpoint)
	if err != nil {
		return err
	}
	defer func() {
		end, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = shutdownTelemetry(end)
	}()
	pool, err := database.Open(ctx, cfg.DatabaseURL, cfg.DBMaxConns)
	if err != nil {
		return err
	}
	defer pool.Close()
	reg := metrics.NewRegistry()
	metrics.Pool(reg, pool)
	metrics.Outbox(reg, pool)
	metrics.Serve(ctx, cmp.Or(cfg.MetricsAddr, ":9092"), reg, log)

	// Insert-only River client: the scheduler enqueues, workers execute.
	insertOnly, err := river.NewClient[pgx.Tx](riverpgxv5.New(pool), &river.Config{Logger: log})
	if err != nil {
		return err
	}
	dispatcher := &events.Dispatcher{Pool: pool, River: insertOnly, Batch: cfg.DispatchBatch, Log: log}
	log.Info("scheduler started", "dispatch_interval", cfg.DispatchInterval.String(), "dispatch_batch", cfg.DispatchBatch)
	dispatcher.Run(ctx, cfg.DispatchInterval)
	log.Info("scheduler stopping")
	return nil
}
