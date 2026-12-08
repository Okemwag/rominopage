// Command api serves the HTTP API. It connects with the RLS-bound
// salesflow_app database role.
package main

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Okemwag/rominopage/backend/internal/app"
	"github.com/Okemwag/rominopage/backend/internal/platform/config"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	httpapi "github.com/Okemwag/rominopage/backend/internal/platform/http"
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
		log.Error("api stopped", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	shutdownTelemetry, err := telemetry.Start(ctx, "salesflow-api", cfg.OTLPEndpoint)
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
	metrics.Serve(ctx, cmp.Or(cfg.MetricsAddr, ":9090"), reg, log)
	readiness := database.NewReadiness(pool)
	if err := readiness.Check(ctx); err != nil {
		return err
	}

	// Insert-only River client: the API enqueues jobs inside its transactions.
	inserter, err := river.NewClient[pgx.Tx](riverpgxv5.New(pool), &river.Config{Logger: log})
	if err != nil {
		return err
	}
	store, err := storage.NewS3(storage.Config{Endpoint: cfg.S3Endpoint, Bucket: cfg.S3Bucket, Region: cfg.S3Region})
	if err != nil {
		return err
	}
	hasher := security.Hasher{Params: security.DefaultArgon2Params}
	hasher.Params.MemoryKiB, hasher.Params.Iterations = cfg.Argon2MemoryKiB, cfg.Argon2Time
	services, err := app.New(pool, inserter, log, app.Config{Hasher: hasher, SessionTTL: cfg.SessionTTL, CookieSecure: cfg.CookieSecure, WebBaseURL: cfg.WebBaseURL,
		CredentialsKey: cfg.CredentialsKey, MetaAppID: cfg.MetaAppID, MetaAppSecret: cfg.MetaAppSecret, MetaVerifyToken: cfg.MetaVerifyToken,
		MetaWhatsAppConfigID: cfg.MetaWhatsAppConfigID, Store: store})
	if err != nil {
		return err
	}
	server := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: httpapi.NewRouter(services.RouterOptions(httpapi.Options{
			Log:               log,
			Readiness:         readiness,
			WebOrigins:        cfg.WebOrigins,
			RequestTimeout:    cfg.RequestTimeout,
			MaxBodyBytes:      cfg.MaxBodyBytes,
			RateLimitPerSec:   cfg.RateLimitPerSec,
			RateLimitBurst:    cfg.RateLimitBurst,
			TrustProxyHeaders: cfg.TrustProxyHeaders,
			Metrics:           metrics.HTTP(reg),
		})),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	// One LISTEN connection feeds every SSE stream; it ends with ctx.
	go services.Hub.Run(ctx)
	errs := make(chan error, 1)
	go func() { errs <- server.ListenAndServe() }()
	log.Info("api listening", "address", cfg.HTTPAddr, "environment", cfg.Environment)
	select {
	case <-ctx.Done():
	case err := <-errs:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	}
	end, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return server.Shutdown(end)
}
