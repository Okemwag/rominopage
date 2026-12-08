package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is shared by every process. Each process connects with its own
// database role (spec §34.3): migrate uses the migration role, api and worker
// the RLS-bound application role, and scheduler the outbox dispatcher role.
type Config struct {
	Environment  string
	DatabaseURL  string
	DBMaxConns   int32
	OTLPEndpoint string
	// MetricsAddr is the internal /metrics listener; empty uses the
	// process default (api :9090, worker :9091, scheduler :9092).
	MetricsAddr string

	// HTTP (api)
	HTTPAddr          string
	WebOrigins        []string
	RequestTimeout    time.Duration
	MaxBodyBytes      int64
	RateLimitPerSec   float64
	RateLimitBurst    int
	TrustProxyHeaders bool

	// Auth
	SessionTTL      time.Duration
	CookieSecure    bool
	Argon2MemoryKiB uint32
	Argon2Time      uint32

	// Email (Resend). Without a key, development logs emails instead.
	ResendAPIKey string
	EmailFrom    string
	// WebBaseURL builds links in emails; the first WEB_ORIGINS entry.
	WebBaseURL string

	// Integrations (ADR 0007). CredentialsKey encrypts provider secrets
	// (base64, 32 bytes); a labelled development key is used when unset
	// outside production. Meta settings are only needed to connect Meta.
	CredentialsKey  string
	MetaAppID       string
	MetaAppSecret   string
	MetaVerifyToken string
	// MetaWhatsAppConfigID enables WhatsApp Embedded Signup (ADR 0008 §1);
	// without it numbers are connected manually.
	MetaWhatsAppConfigID string

	// Object storage for message media (ADR 0008 §8): any S3-compatible
	// endpoint; empty means AWS S3. Development defaults to the local S3Mock.
	S3Endpoint string
	S3Bucket   string
	S3Region   string

	// Worker
	QueueConcurrency map[string]int

	// Scheduler
	DispatchInterval time.Duration
	DispatchBatch    int32
}

// Load reads the configuration for the api and worker processes.
func Load() (Config, error) { return load(true) }

// LoadScheduler reads the configuration for the scheduler, which only
// dispatches the outbox: it never encrypts provider credentials or sends
// email, so it doesn't require (and isn't given) those secrets.
func LoadScheduler() (Config, error) { return load(false) }

func load(appSecrets bool) (Config, error) {
	var errs []error
	cfg := Config{
		Environment:       value("APP_ENV", "development"),
		DatabaseURL:       os.Getenv("DATABASE_URL"),
		DBMaxConns:        int32(intValue("DB_MAX_CONNS", 10, &errs)),
		OTLPEndpoint:      os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"),
		MetricsAddr:       os.Getenv("METRICS_ADDR"),
		HTTPAddr:          value("HTTP_ADDR", ":8080"),
		WebOrigins:        splitList(value("WEB_ORIGINS", "http://localhost:3000")),
		RequestTimeout:    durationValue("HTTP_REQUEST_TIMEOUT", 15*time.Second, &errs),
		MaxBodyBytes:      int64(intValue("HTTP_MAX_BODY_BYTES", 1<<20, &errs)),
		RateLimitPerSec:   floatValue("RATE_LIMIT_PER_SECOND", 20, &errs),
		RateLimitBurst:    intValue("RATE_LIMIT_BURST", 40, &errs),
		TrustProxyHeaders: boolValue("TRUST_PROXY_HEADERS", false, &errs),
		DispatchInterval:  durationValue("OUTBOX_DISPATCH_INTERVAL", time.Second, &errs),
		SessionTTL:        durationValue("SESSION_TTL", 30*24*time.Hour, &errs),
		Argon2MemoryKiB:   uint32(intValue("ARGON2_MEMORY_KIB", 64*1024, &errs)),
		Argon2Time:        uint32(intValue("ARGON2_ITERATIONS", 3, &errs)),
		DispatchBatch:     int32(intValue("OUTBOX_DISPATCH_BATCH", 100, &errs)),
	}
	cfg.ResendAPIKey = os.Getenv("RESEND_API_KEY")
	cfg.EmailFrom = value("EMAIL_FROM", "SalesFlow <onboarding@resend.dev>")
	if len(cfg.WebOrigins) > 0 {
		cfg.WebBaseURL = cfg.WebOrigins[0]
	}
	cfg.CredentialsKey = os.Getenv("CREDENTIALS_KEY")
	cfg.MetaAppID, cfg.MetaAppSecret = os.Getenv("META_APP_ID"), os.Getenv("META_APP_SECRET")
	cfg.MetaVerifyToken = os.Getenv("META_WEBHOOK_VERIFY_TOKEN")
	cfg.MetaWhatsAppConfigID = os.Getenv("META_WHATSAPP_CONFIG_ID")
	cfg.S3Endpoint, cfg.S3Bucket = os.Getenv("S3_ENDPOINT"), os.Getenv("S3_BUCKET")
	cfg.S3Region = value("AWS_REGION", "us-east-1")
	if cfg.Environment == "development" {
		if cfg.S3Endpoint == "" {
			cfg.S3Endpoint = "http://localhost:9090"
		}
		if cfg.S3Bucket == "" {
			cfg.S3Bucket = "salesflow-local"
		}
	}
	if cfg.S3Bucket == "" && cfg.Environment == "production" {
		errs = append(errs, errors.New("S3_BUCKET is required in production"))
	}
	if appSecrets && cfg.CredentialsKey == "" && cfg.Environment == "production" {
		errs = append(errs, errors.New("CREDENTIALS_KEY is required in production"))
	}
	if appSecrets && cfg.ResendAPIKey == "" && cfg.Environment == "production" {
		errs = append(errs, errors.New("RESEND_API_KEY is required in production"))
	}
	// Secure cookies everywhere except plain-HTTP local development.
	cfg.CookieSecure = boolValue("COOKIE_SECURE", cfg.Environment != "development", &errs)
	if cfg.Argon2MemoryKiB < 8*1024 || cfg.Argon2Time < 1 {
		errs = append(errs, errors.New("ARGON2_MEMORY_KIB must be at least 8192 and ARGON2_ITERATIONS at least 1"))
	}
	concurrency, err := parseConcurrency(os.Getenv("WORKER_QUEUE_CONCURRENCY"))
	if err != nil {
		errs = append(errs, err)
	}
	cfg.QueueConcurrency = concurrency
	if cfg.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	if cfg.DBMaxConns < 1 || cfg.DispatchBatch < 1 || cfg.RateLimitBurst < 1 || cfg.MaxBodyBytes < 1 {
		errs = append(errs, errors.New("DB_MAX_CONNS, OUTBOX_DISPATCH_BATCH, RATE_LIMIT_BURST and HTTP_MAX_BODY_BYTES must be positive"))
	}
	if err := errors.Join(errs...); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func value(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func intValue(key string, fallback int, errs *[]error) int {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		*errs = append(*errs, fmt.Errorf("%s: %w", key, err))
	}
	return v
}

func floatValue(key string, fallback float64, errs *[]error) float64 {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || v <= 0 {
		*errs = append(*errs, fmt.Errorf("%s must be a positive number", key))
	}
	return v
}

func boolValue(key string, fallback bool, errs *[]error) bool {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		*errs = append(*errs, fmt.Errorf("%s: %w", key, err))
	}
	return v
}

func durationValue(key string, fallback time.Duration, errs *[]error) time.Duration {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	v, err := time.ParseDuration(raw)
	if err != nil || v <= 0 {
		*errs = append(*errs, fmt.Errorf("%s must be a positive duration", key))
	}
	return v
}

func splitList(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// parseConcurrency reads "queue=n,queue=n" overrides for worker queues.
func parseConcurrency(raw string) (map[string]int, error) {
	out := map[string]int{}
	for _, pair := range splitList(raw) {
		name, count, ok := strings.Cut(pair, "=")
		n, err := strconv.Atoi(strings.TrimSpace(count))
		if !ok || err != nil || n < 1 || strings.TrimSpace(name) == "" {
			return nil, fmt.Errorf("WORKER_QUEUE_CONCURRENCY: invalid entry %q (want queue=n)", pair)
		}
		out[strings.TrimSpace(name)] = n
	}
	return out, nil
}
