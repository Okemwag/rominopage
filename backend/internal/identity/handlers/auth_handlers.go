package handlers

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"romino-backend/internal/identity/service"
	"romino-backend/internal/security/audit"
	redisrate "romino-backend/platform/redis"
)

type AuthHTTPHandler struct {
	auth  *service.AuthService
	rl    *redisrate.RateLimiter
	audit *audit.Logger
}

func NewAuthHTTPHandler(auth *service.AuthService, rl *redisrate.RateLimiter, logger *audit.Logger) *AuthHTTPHandler {
	return &AuthHTTPHandler{auth: auth, rl: rl, audit: logger}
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

func (h *AuthHTTPHandler) handleSignup(c *fiber.Ctx) error {
	var req signupRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}

	ctx, cancel := context.WithTimeout(c.Context(), 5*time.Second)
	defer cancel()

	res, err := h.auth.SignupWithPassword(ctx, req.TenantSlug, req.Name, req.Email, req.Password)
	if err != nil {
		if errors.Is(err, service.ErrTenantAlreadyExists) {
			return c.Status(http.StatusConflict).JSON(fiber.Map{"error": "tenant_already_exists"})
		}
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "signup_failed"})
	}

	if h.audit != nil {
		userID := res.UserID
		_ = h.audit.Record(ctx, audit.Event{
			TenantID: res.TenantID,
			UserID:   &userID,
			Action:   "auth.signup.password",
			Resource: "user",
			IP:       c.IP(),
		})
	}
	return c.Status(http.StatusCreated).JSON(fiber.Map{
		"user_id":   res.UserID.String(),
		"tenant_id": res.TenantID.String(),
		"email":     res.Email,
		"name":      res.Name,
		"role":      res.Role,
	})
}

func (h *AuthHTTPHandler) handleLogin(c *fiber.Ctx) error {
	if h.rl != nil {
		ip := c.IP()
		keyIP := fmt.Sprintf("rate:login:%s", ip)
		allowed, err := h.rl.Allow(c.Context(), keyIP, 10, time.Minute)
		if err == nil && !allowed {
			return c.Status(http.StatusTooManyRequests).JSON(fiber.Map{"error": "rate_limited"})
		}
	}

	var req loginRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}

	ctx, cancel := context.WithTimeout(c.Context(), 5*time.Second)
	defer cancel()

	ip, _, _ := net.SplitHostPort(c.Context().RemoteAddr().String())

	res, err := h.auth.LoginWithPassword(ctx, req.TenantSlug, req.Email, req.Password, string(c.Context().UserAgent()), ip)
	if err != nil {
		if err == service.ErrInvalidCredentials {
			if h.rl != nil {
				// Per-email failure counter.
				keyEmail := fmt.Sprintf("auth:fail:%s:%s", req.TenantSlug, strings.ToLower(req.Email))
				_, _ = h.rl.Allow(c.Context(), keyEmail, 5, 15*time.Minute)
			}
			if h.audit != nil {
				_ = h.audit.Record(ctx, audit.Event{
					TenantID: uuid.Nil,
					UserID:   nil,
					Action:   "auth.login.failed",
					Resource: "user",
					IP:       ip,
				})
			}
			return c.Status(http.StatusUnauthorized).JSON(fiber.Map{"error": "invalid_credentials"})
		}
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "login_failed"})
	}

	if h.audit != nil {
		userID := res.UserID
		_ = h.audit.Record(ctx, audit.Event{
			TenantID: res.TenantID,
			UserID:   &userID,
			Action:   "auth.login.password",
			Resource: "session",
			IP:       ip,
		})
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
