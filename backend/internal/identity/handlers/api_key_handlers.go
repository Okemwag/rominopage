package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	idmw "romino-backend/internal/identity/middleware"
	"romino-backend/internal/identity/service"
	"romino-backend/internal/rbac"
	"romino-backend/internal/security/audit"
)

type APIKeyHTTPHandler struct {
	svc   *service.APIKeyService
	audit *audit.Logger
}

func NewAPIKeyHTTPHandler(app *fiber.App, svc *service.APIKeyService, authMW *idmw.AuthMiddleware, logger *audit.Logger) {
	h := &APIKeyHTTPHandler{svc: svc, audit: logger}
	group := app.Group("/v1/api-keys", authMW.RequireSession, rbac.RequireRole("owner", "admin"))
	group.Post("/", h.handleCreateKey)
	group.Get("/", h.handleListKeys)
	group.Delete("/:id", h.handleRevokeKey)
}

type createKeyRequest struct {
	Name string `json:"name"`
}

func (h *APIKeyHTTPHandler) handleCreateKey(c *fiber.Ctx) error {
	tenantVal := c.Locals("tenant_id")
	tenantID, ok := tenantVal.(uuid.UUID)
	if !ok {
		return c.Status(http.StatusUnauthorized).JSON(fiber.Map{"error": "invalid_tenant"})
	}

	var req createKeyRequest
	if err := c.BodyParser(&req); err != nil || req.Name == "" {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid_request_body"})
	}

	ctx, cancel := context.WithTimeout(c.Context(), 5*time.Second)
	defer cancel()

	created, err := h.svc.CreateKey(ctx, tenantID, req.Name)
	if err != nil {
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "create_failed"})
	}

	if h.audit != nil {
		userIDVal := c.Locals("user_id")
		if userID, ok := userIDVal.(uuid.UUID); ok {
			_ = h.audit.Record(ctx, audit.Event{
				TenantID: tenantID,
				UserID:   &userID,
				Action:   "api_key.create",
				Resource: created.ID.String(),
				IP:       c.IP(),
			})
		}
	}

	return c.Status(http.StatusCreated).JSON(fiber.Map{
		"id":      created.ID.String(),
		"name":    created.Name,
		"prefix":  created.Prefix,
		"api_key": created.FullKey, // show once
	})
}

func (h *APIKeyHTTPHandler) handleListKeys(c *fiber.Ctx) error {
	tenantVal := c.Locals("tenant_id")
	tenantID, ok := tenantVal.(uuid.UUID)
	if !ok {
		return c.Status(http.StatusUnauthorized).JSON(fiber.Map{"error": "invalid_tenant"})
	}

	ctx, cancel := context.WithTimeout(c.Context(), 5*time.Second)
	defer cancel()

	keys, err := h.svc.ListKeys(ctx, tenantID)
	if err != nil {
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "list_failed"})
	}

	type keyView struct {
		ID        string  `json:"id"`
		Name      string  `json:"name"`
		Prefix    string  `json:"prefix"`
		CreatedAt string  `json:"created_at"`
		LastUsed  *string `json:"last_used_at,omitempty"`
		Revoked   bool    `json:"revoked"`
	}

	out := make([]keyView, 0, len(keys))
	for _, k := range keys {
		out = append(out, keyView{
			ID:        k.ID.String(),
			Name:      k.Name,
			Prefix:    k.Prefix,
			CreatedAt: k.CreatedAt,
			LastUsed:  k.LastUsedAt,
			Revoked:   k.RevokedAt != nil,
		})
	}

	return c.JSON(out)
}

func (h *APIKeyHTTPHandler) handleRevokeKey(c *fiber.Ctx) error {
	tenantVal := c.Locals("tenant_id")
	tenantID, ok := tenantVal.(uuid.UUID)
	if !ok {
		return c.Status(http.StatusUnauthorized).JSON(fiber.Map{"error": "invalid_tenant"})
	}

	rawID := c.Params("id")
	id, err := uuid.Parse(rawID)
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid_id"})
	}

	ctx, cancel := context.WithTimeout(c.Context(), 5*time.Second)
	defer cancel()

	if err := h.svc.RevokeKey(ctx, tenantID, id); err != nil {
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "revoke_failed"})
	}

	if h.audit != nil {
		userIDVal := c.Locals("user_id")
		if userID, ok := userIDVal.(uuid.UUID); ok {
			_ = h.audit.Record(ctx, audit.Event{
				TenantID: tenantID,
				UserID:   &userID,
				Action:   "api_key.revoke",
				Resource: id.String(),
				IP:       c.IP(),
			})
		}
	}

	return c.SendStatus(http.StatusNoContent)
}
