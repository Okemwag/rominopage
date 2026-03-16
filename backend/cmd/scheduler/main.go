package main

import (
	"context"
	"log"
	"time"

	"romino-backend/internal/security/audit"
	"romino-backend/platform/config"
	"romino-backend/platform/database"
)

// scheduler is responsible for cron-like and time-based workflows such as
// workflow scheduling, billing invoicing, and cleanup tasks.
func main() {
	cfg := config.Load()
	ctx := context.Background()

	db, err := database.NewPostgresPool(ctx, cfg.PostgresURL)
	if err != nil {
		log.Fatalf("failed to connect to postgres: %v", err)
	}
	logger := audit.NewLogger(db)

	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	log.Println("scheduler started")
	for range ticker.C {
		if err := audit.RunAnomalyScan(ctx, db, logger); err != nil {
			log.Printf("anomaly scan error: %v", err)
		}
	}
}

