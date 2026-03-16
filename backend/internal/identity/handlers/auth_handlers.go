package handlers

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/gofiber/fiber/v2"

	"romino-backend/internal/identity/service"
	redisrate "romino-backend/platform/redis"
)

type AuthHTTPHandler struct {
	auth  *service.AuthService
	rl    *redisrate.RateLimiter
}

func NewAuthHTTPHandler(auth *service.AuthService, rl *redisrate.RateLimiter) *AuthHTTPHandler {
	return &AuthHTTPHandler{auth: auth, rl: rl}
}

type signupRequest struct {
	TenantSlug string `json:"tenant_slug"`
	Name       string `json:"name"`
	Email      string `json:"email"`
	Password   string `json:"password"`
}

type loginRequest struct {
	TenantSlug string `json:"tenant_slug"`
	Email      string `json:"email"`
	Password   string `json:"password"`
}

func (h *AuthHTTPHandler) RegisterRoutes(app *fiber.App) {
	app.Post("/v1/auth/signup", h.handleSignup)
	app.Post("/v1/auth/login", h.handleLogin)
}

func (h *AuthHTTPHandler) handleSignup(c fiber.Ctx) error {
	var req signupRequest
	if err := c.Bind().Body(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}

	ctx, cancel := context.WithTimeout(c.Context(), 5*time.Second)
	defer cancel()

	res, err := h.auth.SignupWithPassword(ctx, req.TenantSlug, req.Name, req.Email, req.Password)
	if err != nil {
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "signup_failed"})
	}

	return c.Status(http.StatusCreated).JSON(fiber.Map{
		"user_id":   res.UserID.String(),
		"tenant_id": res.TenantID.String(),
		"email":     res.Email,
		"name":      res.Name,
		"role":      res.Role,
	})
}

func (h *AuthHTTPHandler) handleLogin(c fiber.Ctx) error {
	if h.rl != nil {
		ip := c.IP()
		key := fmt.Sprintf("rate:login:%s", ip)
		allowed, err := h.rl.Allow(c.Context(), key, 5, time.Minute)
		if err != nil {
			// Fail open on limiter errors to avoid blocking logins.
		} else if !allowed {
			return c.Status(http.StatusTooManyRequests).JSON(fiber.Map{"error": "rate_limited"})
		}
	}

	var req loginRequest
	if err := c.Bind().Body(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}

	ctx, cancel := context.WithTimeout(c.Context(), 5*time.Second)
	defer cancel()

	ip, _, _ := net.SplitHostPort(c.Context().RemoteAddr().String())

	res, err := h.auth.LoginWithPassword(ctx, req.TenantSlug, req.Email, req.Password, string(c.Context().UserAgent()), ip)
	if err != nil {
		if err == service.ErrInvalidCredentials {
			return c.Status(http.StatusUnauthorized).JSON(fiber.Map{"error": "invalid_credentials"})
		}
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "login_failed"})
	}

	// For now we return the opaque session ID; later this can move to a
	// secure httpOnly cookie or signed token.
	return c.Status(http.StatusOK).JSON(fiber.Map{
		"session_id": res.SessionID.String(),
		"user_id":    res.UserID.String(),
		"tenant_id":  res.TenantID.String(),
		"email":      res.Email,
		"name":       res.Name,
		"role":       res.Role,
		"expires_at": res.ExpiresAt.UTC().Format(time.RFC3339),
	})
}

