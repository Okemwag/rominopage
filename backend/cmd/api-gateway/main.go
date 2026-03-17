package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gofiber/fiber/v2"

	"romino-backend/platform/config"
)

// apiGateway is the entrypoint for the Go backend. For now it is a thin HTTP
// server that will grow into the modular monolith hosting auth, RBAC, billing,
// event ingestion and workspace APIs.
func main() {
	cfg := config.Load()
	app := fiber.New(fiber.Config{
		ReadTimeout:           15 * time.Second,
		WriteTimeout:          15 * time.Second,
		IdleTimeout:           60 * time.Second,
		DisableStartupMessage: true,
	})

	// Simple health endpoint so this binary can be wired into Kubernetes and CI
	// health checks immediately.
	app.Get("/healthz", func(c *fiber.Ctx) error {
		return c.SendString("ok")
	})

	go func() {
		log.Printf("romino-backend api-gateway listening on %s", cfg.HTTPAddr)
		if err := app.Listen(cfg.HTTPAddr); err != nil {
			log.Fatalf("server error: %v", err)
		}
	}()

	// Graceful shutdown
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := app.ShutdownWithContext(ctx); err != nil {
		log.Printf("graceful shutdown failed: %v", err)
	}
	log.Println("romino-backend api-gateway stopped")
}
