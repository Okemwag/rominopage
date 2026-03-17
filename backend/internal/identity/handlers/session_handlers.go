package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	idmw "romino-backend/internal/identity/middleware"
	"romino-backend/internal/identity/service"
	"romino-backend/internal/security/audit"
)

type SessionHTTPHandler struct {
	svc    *service.SessionService
	authMW *idmw.AuthMiddleware
	audit  *audit.Logger
}

func NewSessionHTTPHandler(app *fiber.App, svc *service.SessionService, authMW *idmw.AuthMiddleware, logger *audit.Logger) {
	h := &SessionHTTPHandler{svc: svc, authMW: authMW, audit: logger}
	group := app.Group("/v1/auth/sessions", authMW.RequireSession)
	group.Get("/", h.handleListSessions)
	group.Delete("/:id", h.handleRevokeSession)
	group.Delete("/others", h.handleRevokeOtherSessions)

	// Logout current session endpoint.
	app.Post("/v1/auth/logout", authMW.RequireSession, h.handleLogoutCurrent)
}

func (h *SessionHTTPHandler) handleListSessions(c *fiber.Ctx) error {
	userIDVal := c.Locals("user_id")
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		return c.Status(http.StatusUnauthorized).JSON(fiber.Map{"error": "invalid_user"})
	}

	ctx, cancel := context.WithTimeout(c.Context(), 5*time.Second)
	defer cancel()

	sessions, err := h.svc.ListUserSessions(ctx, userID)
	if err != nil {
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "list_failed"})
	}

	type sessionView struct {
		ID        string  `json:"id"`
		TenantID  string  `json:"tenant_id"`
		UserAgent string  `json:"user_agent"`
		IP        *string `json:"ip_address,omitempty"`
		CreatedAt string  `json:"created_at"`
		ExpiresAt string  `json:"expires_at"`
		Revoked   bool    `json:"revoked"`
	}

	out := make([]sessionView, 0, len(sessions))
	for _, s := range sessions {
		var ip *string
		if s.IPAddress != nil {
			ip = s.IPAddress
		}
		out = append(out, sessionView{
			ID:        s.ID.String(),
			TenantID:  s.TenantID.String(),
			UserAgent: s.UserAgent,
			IP:        ip,
			CreatedAt: s.CreatedAt.Format(time.RFC3339),
			ExpiresAt: s.ExpiresAt.Format(time.RFC3339),
			Revoked:   s.RevokedAt != nil,
		})
	}

	return c.JSON(out)
}

func (h *SessionHTTPHandler) handleRevokeSession(c *fiber.Ctx) error {
	userIDVal := c.Locals("user_id")
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		return c.Status(http.StatusUnauthorized).JSON(fiber.Map{"error": "invalid_user"})
	}

	rawID := c.Params("id")
	id, err := uuid.Parse(rawID)
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid_id"})
	}

	ctx, cancel := context.WithTimeout(c.Context(), 5*time.Second)
	defer cancel()

	if err := h.svc.RevokeSession(ctx, userID, id); err != nil {
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "revoke_failed"})
	}

	if h.audit != nil {
		_ = h.audit.Record(ctx, audit.Event{
			TenantID: uuid.Nil,
			UserID:   &userID,
			Action:   "auth.session.revoke",
			Resource: id.String(),
			IP:       c.IP(),
		})
	}

	return c.SendStatus(http.StatusNoContent)
}

func (h *SessionHTTPHandler) handleRevokeOtherSessions(c *fiber.Ctx) error {
	userIDVal := c.Locals("user_id")
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		return c.Status(http.StatusUnauthorized).JSON(fiber.Map{"error": "invalid_user"})
	}

	// Current session ID is passed in header for now.
	currentIDRaw := c.Get("X-Session-ID")
	currentID, err := uuid.Parse(currentIDRaw)
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid_current_session"})
	}

	ctx, cancel := context.WithTimeout(c.Context(), 5*time.Second)
	defer cancel()

	if err := h.svc.RevokeOtherSessions(ctx, userID, currentID); err != nil {
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "revoke_failed"})
	}

	if h.audit != nil {
		_ = h.audit.Record(ctx, audit.Event{
			TenantID: uuid.Nil,
			UserID:   &userID,
			Action:   "auth.session.revoke_others",
			Resource: currentID.String(),
			IP:       c.IP(),
		})
	}

	return c.SendStatus(http.StatusNoContent)
}

// handleLogoutCurrent revokes the current session only.
func (h *SessionHTTPHandler) handleLogoutCurrent(c *fiber.Ctx) error {
	userIDVal := c.Locals("user_id")
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		return c.Status(http.StatusUnauthorized).JSON(fiber.Map{"error": "invalid_user"})
	}

	currentIDRaw := c.Get("X-Session-ID")
	if currentIDRaw == "" {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "missing_session_id"})
	}
	currentID, err := uuid.Parse(currentIDRaw)
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid_session_id"})
	}

	ctx, cancel := context.WithTimeout(c.Context(), 5*time.Second)
	defer cancel()

	if err := h.svc.RevokeSession(ctx, userID, currentID); err != nil {
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "logout_failed"})
	}

	if h.audit != nil {
		_ = h.audit.Record(ctx, audit.Event{
			TenantID: uuid.Nil,
			UserID:   &userID,
			Action:   "auth.session.logout",
			Resource: currentID.String(),
			IP:       c.IP(),
		})
	}

	return c.SendStatus(http.StatusNoContent)
}
