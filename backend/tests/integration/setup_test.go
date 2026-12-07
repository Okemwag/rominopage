// Package integration runs against a real PostgreSQL bootstrapped with
// infrastructure/database/*.sql. It needs one URL per database role:
//
//	TEST_MIGRATOR_DATABASE_URL, TEST_APP_DATABASE_URL, TEST_DISPATCHER_DATABASE_URL
//
// The database name must end in _test because the suite migrates it down.
package integration

import (
	"context"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Okemwag/rominopage/backend/db"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/jackc/pgx/v5/pgxpool"
)

type env struct {
	app        *pgxpool.Pool
	dispatcher *pgxpool.Pool
	migrator   *pgxpool.Pool
}

func setup(t *testing.T) *env {
	t.Helper()
	urls := map[string]string{}
	for _, key := range []string{"TEST_MIGRATOR_DATABASE_URL", "TEST_APP_DATABASE_URL", "TEST_DISPATCHER_DATABASE_URL"} {
		v := os.Getenv(key)
		if v == "" {
			t.Skipf("%s is not set", key)
		}
		parsed, err := url.Parse(v)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(parsed.Path, "_test") {
			t.Fatalf("%s: refusing to use a database whose name does not end in _test", key)
		}
		urls[key] = v
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	migratorURL := urls["TEST_MIGRATOR_DATABASE_URL"]
	if err := database.MigrateUp(ctx, migratorURL, db.Migrations()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if err := database.MigrateDownAll(ctx, migratorURL, db.Migrations()); err != nil {
			t.Errorf("down migrations: %v", err)
		}
	})
	open := func(key string) *pgxpool.Pool {
		pool, err := database.Open(ctx, urls[key], 4)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		return pool
	}
	return &env{
		migrator:   open("TEST_MIGRATOR_DATABASE_URL"),
		app:        open("TEST_APP_DATABASE_URL"),
		dispatcher: open("TEST_DISPATCHER_DATABASE_URL"),
	}
}

func testContext(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return ctx
}
