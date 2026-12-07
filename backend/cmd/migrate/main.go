// Command migrate applies River and application migrations. It must run with
// the salesflow_migrator role (owner of the schema), never the runtime role.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/Okemwag/rominopage/backend/db"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(); err != nil {
		log.Error("migration failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) != 2 || (os.Args[1] != "up" && os.Args[1] != "status") {
		return fmt.Errorf("usage: migrate up|status")
	}
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if os.Args[1] == "up" {
		return database.MigrateUp(ctx, databaseURL, db.Migrations())
	}
	lines, err := database.MigrationStatus(ctx, databaseURL, db.Migrations())
	for _, line := range lines {
		fmt.Println(line)
	}
	return err
}
