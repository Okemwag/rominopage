package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/gofiber/fiber/v2"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/idtoken"

	"romino-backend/internal/identity/service"
	"romino-backend/internal/security/audit"
	redisrate "romino-backend/platform/redis"
)

func newGoogleOAuthConfig() *oauth2.Config {
	clientID := os.Getenv("GOOGLE_CLIENT_ID")
	clientSecret := os.Getenv("GOOGLE_CLIENT_SECRET")
	redirectURL := os.Getenv("GOOGLE_REDIRECT_URL")

	if clientID == "" || clientSecret == "" || redirectURL == "" {
		return nil
	}

	return &oauth2.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		RedirectURL:  redirectURL,
		Scopes: []string{
			"openid",
			"email",
			"profile",
		},
		Endpoint: google.Endpoint,
	}
}

// RegisterGoogleOAuthRoutes wires Google OAuth start + callback routes.
func RegisterGoogleOAuthRoutes(app *fiber.App, auth *service.AuthService, rl *redisrate.RateLimiter, logger *audit.Logger) {
	cfg := newGoogleOAuthConfig()
	if cfg == nil {
		// Misconfigured; do not register routes.
		return
	}

	app.Get("/v1/auth/oauth/google/start", func(c *fiber.Ctx) error {
		state := "romino" // TODO: replace with signed nonce
		url := cfg.AuthCodeURL(state, oauth2.AccessTypeOnline)
		return c.Redirect(url, http.StatusFound)
	})

	app.Get("/v1/auth/oauth/google/callback", func(c *fiber.Ctx) error {
		if rl != nil {
			ip := c.IP()
			key := fmt.Sprintf("rate:oauth_google:%s", ip)
			allowed, err := rl.Allow(c.Context(), key, 10, time.Minute)
			if err == nil && !allowed {
				return c.Status(http.StatusTooManyRequests).JSON(fiber.Map{"error": "rate_limited"})
			}
		}
		code := c.Query("code")
		if code == "" {
			return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "missing_code"})
		}

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		token, err := cfg.Exchange(ctx, code)
		if err != nil {
			return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "token_exchange_failed"})
		}

		// Verify ID token if present.
		rawIDToken, ok := token.Extra("id_token").(string)
		if !ok || rawIDToken == "" {
			return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "missing_id_token"})
		}

		payload, err := idtoken.Validate(ctx, rawIDToken, cfg.ClientID)
		if err != nil {
			return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "id_token_invalid"})
		}

		email, _ := payload.Claims["email"].(string)
		sub, _ := payload.Claims["sub"].(string)
		if email == "" || sub == "" {
			return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "id_token_incomplete"})
		}

		// Derive tenant slug from email domain as a fast path.
		tenantSlug := service.DeriveTenantSlugFromEmail(email)

		res, err := auth.LoginOrSignupWithGoogle(ctx, tenantSlug, email, sub, c.Get("User-Agent"), c.IP())
		if err != nil {
			if errors.Is(err, service.ErrTenantProvisioningDenied) {
				return c.Status(http.StatusForbidden).JSON(fiber.Map{"error": "oauth_provisioning_denied"})
			}
			return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "oauth_login_failed"})
		}

		if logger != nil {
			userID := res.UserID
			_ = logger.Record(ctx, audit.Event{
				TenantID: res.TenantID,
				UserID:   &userID,
				Action:   "auth.login.google",
				Resource: "session",
				IP:       c.IP(),
			})
		}

		return c.Status(http.StatusOK).JSON(fiber.Map{
			"session_id": res.SessionID.String(),
			"user_id":    res.UserID.String(),
			"tenant_id":  res.TenantID.String(),
			"email":      res.Email,
			"name":       res.Name,
			"role":       res.Role,
			"expires_at": res.ExpiresAt.UTC().Format(time.RFC3339),
		})
	})
}
