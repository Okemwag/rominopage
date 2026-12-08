package config

import (
	"testing"
	"time"
)

func TestLoadRequiresDatabase(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	if _, err := Load(); err == nil {
		t.Fatal("expected missing DATABASE_URL error")
	}
}

func TestLoadDefaults(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	t.Setenv("HTTP_ADDR", "")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr != ":8080" || cfg.DBMaxConns != 10 || cfg.RequestTimeout != 15*time.Second {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if len(cfg.WebOrigins) != 1 || cfg.WebOrigins[0] != "http://localhost:3000" {
		t.Fatalf("WebOrigins = %v", cfg.WebOrigins)
	}
}

func TestLoadOverrides(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	t.Setenv("DB_MAX_CONNS", "25")
	t.Setenv("WEB_ORIGINS", "https://app.example, https://admin.example")
	t.Setenv("WORKER_QUEUE_CONCURRENCY", "ai=2, payments=4")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DBMaxConns != 25 || len(cfg.WebOrigins) != 2 || cfg.QueueConcurrency["ai"] != 2 || cfg.QueueConcurrency["payments"] != 4 {
		t.Fatalf("overrides not applied: %+v", cfg)
	}
}

func TestLoadRejectsInvalidValues(t *testing.T) {
	for key, bad := range map[string]string{
		"DB_MAX_CONNS":             "zero",
		"HTTP_REQUEST_TIMEOUT":     "-1s",
		"WORKER_QUEUE_CONCURRENCY": "ai=0",
		"RATE_LIMIT_PER_SECOND":    "-3",
	} {
		t.Run(key, func(t *testing.T) {
			t.Setenv("DATABASE_URL", "postgres://localhost/test")
			t.Setenv(key, bad)
			if _, err := Load(); err == nil {
				t.Fatalf("expected %s=%q to be rejected", key, bad)
			}
		})
	}
}

// The scheduler gets only DATABASE_URL in production (least privilege), so it
// must start without the api/worker secrets; the api must not.
func TestLoadSchedulerSkipsAppSecrets(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	t.Setenv("S3_BUCKET", "bucket")
	t.Setenv("CREDENTIALS_KEY", "")
	t.Setenv("RESEND_API_KEY", "")
	if _, err := LoadScheduler(); err != nil {
		t.Fatalf("LoadScheduler: %v", err)
	}
	if _, err := Load(); err == nil {
		t.Fatal("Load accepted production config without CREDENTIALS_KEY and RESEND_API_KEY")
	}
}
