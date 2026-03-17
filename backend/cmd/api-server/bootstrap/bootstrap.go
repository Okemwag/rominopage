package bootstrap

import (
	"context"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gofiber/fiber/v2"

	"romino-backend/internal/identity/handlers"
	"romino-backend/internal/identity/service"
	idmw "romino-backend/internal/identity/middleware"
	tenantHandlers "romino-backend/internal/tenant/handlers"
	tenantService "romino-backend/internal/tenant/service"
	"romino-backend/internal/security/audit"
	"romino-backend/platform/config"
	"romino-backend/platform/database"
	httpmw "romino-backend/platform/middleware"
	redisinfr "romino-backend/platform/redis"
)

// Run wires configuration and starts the API server.
// For now it only exposes a basic health endpoint; domain routers will be
// mounted here as they are implemented.
func Run() {
	cfg := config.Load()
	ctx := context.Background()

	db, err := database.NewPostgresPool(ctx, cfg.PostgresURL)
	if err != nil {
		log.Fatalf("failed to connect to postgres: %v", err)
	}

	app := fiber.New(fiber.Config{
		DisableStartupMessage: true,
		ReadTimeout:           15 * time.Second,
		WriteTimeout:          15 * time.Second,
		IdleTimeout:           60 * time.Second,
	})

	// global middleware (CORS, logging, recovery, request IDs)
	httpmw.Register(app)

	app.Get("/healthz", func(c *fiber.Ctx) error {
		return c.SendString("ok")
	})

	// Shared Redis rate limiter (optional).
	redisClient := redisinfr.NewClient(cfg.RedisAddr)
	rateLimiter := redisinfr.NewRateLimiter(redisClient)

	// Audit logger
	auditLogger := audit.NewLogger(db)

	// Identity / auth routes
	authSvc := service.NewAuthService(db)
	authHTTP := handlers.NewAuthHTTPHandler(authSvc, rateLimiter, auditLogger)
	authHTTP.RegisterRoutes(app)
	handlers.RegisterGoogleOAuthRoutes(app, authSvc, rateLimiter, auditLogger)

	// Tenant / membership routes
	authMiddleware := idmw.NewAuthMiddleware(db)
	tenantSvc := tenantService.NewTenantService(db)
	tenantHandlers.NewTenantHTTPHandler(app, tenantSvc, authMiddleware, auditLogger)

	// API key management (protected by session + RBAC).
	apiKeySecret := cfg.APIKeySecret
	var legacySecrets []string
	if cfg.APIKeySecretLegacy != "" {
		legacySecrets = strings.Split(cfg.APIKeySecretLegacy, ",")
	}
	apiKeySvc := service.NewAPIKeyService(db, apiKeySecret, legacySecrets)
	handlers.NewAPIKeyHTTPHandler(app, apiKeySvc, authMiddleware, auditLogger)

	// Session management routes
	sessionSvc := service.NewSessionService(db)
	handlers.NewSessionHTTPHandler(app, sessionSvc, authMiddleware, auditLogger)

	go func() {
		log.Printf("romino api-server listening on %s", cfg.HTTPAddr)
		if err := app.Listen(cfg.HTTPAddr); err != nil {
			log.Fatalf("api-server error: %v", err)
		}
	}()

	// graceful shutdown
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := app.ShutdownWithContext(ctx); err != nil {
		log.Printf("api-server graceful shutdown failed: %v", err)
	}
}
