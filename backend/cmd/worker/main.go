// Command worker runs River job workers. It connects with the RLS-bound
// salesflow_app database role and sets tenant context per job.
package main

import (
	"cmp"
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Okemwag/rominopage/backend/internal/app"
	"github.com/Okemwag/rominopage/backend/internal/platform/config"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/jobs"
	"github.com/Okemwag/rominopage/backend/internal/platform/metrics"
	"github.com/Okemwag/rominopage/backend/internal/platform/security"
	"github.com/Okemwag/rominopage/backend/internal/platform/storage"
	"github.com/Okemwag/rominopage/backend/internal/platform/telemetry"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("worker stopped", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	queues, err := jobs.QueueConfig(cfg.QueueConcurrency)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	shutdownTelemetry, err := telemetry.Start(ctx, "salesflow-worker", cfg.OTLPEndpoint)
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
	metrics.Queues(reg, pool)
	metrics.Serve(ctx, cmp.Or(cfg.MetricsAddr, ":9091"), reg, log)
	if err := database.NewReadiness(pool).Check(ctx); err != nil {
		return err
	}

	// Workers enqueue follow-up jobs (e.g. recurring tasks) through this
	// insert-only client inside their own transactions.
	inserter, err := river.NewClient[pgx.Tx](riverpgxv5.New(pool), &river.Config{Logger: log})
	if err != nil {
		return err
	}
	store, err := storage.NewS3(storage.Config{Endpoint: cfg.S3Endpoint, Bucket: cfg.S3Bucket, Region: cfg.S3Region})
	if err != nil {
		return err
	}
	hasher := security.Hasher{Params: security.DefaultArgon2Params}
	services, err := app.New(pool, inserter, log, app.Config{Hasher: hasher, SessionTTL: cfg.SessionTTL, WebBaseURL: cfg.WebBaseURL,
		CredentialsKey: cfg.CredentialsKey, MetaAppID: cfg.MetaAppID, MetaAppSecret: cfg.MetaAppSecret, MetaVerifyToken: cfg.MetaVerifyToken,
		MetaWhatsAppConfigID: cfg.MetaWhatsAppConfigID, Store: store})
	if err != nil {
		return err
	}
	workers := river.NewWorkers()
	if err := services.RegisterWorkers(workers, app.Mailer(cfg.ResendAPIKey, cfg.EmailFrom, log)); err != nil {
		return err
	}
	if cfg.ResendAPIKey == "" {
		log.Warn("RESEND_API_KEY not set: emails are logged, not sent")
	}
	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Queues:       queues,
		Workers:      workers,
		Logger:       log,
		PeriodicJobs: app.PeriodicJobs(),
	})
	if err != nil {
		return err
	}
	if err := client.Start(ctx); err != nil {
		return err
	}
	log.Info("worker started", "queues", len(queues))
	<-ctx.Done()
	end, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return client.Stop(end)
}
