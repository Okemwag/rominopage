package middleware

import (
	"net/http"
	"strings"

	"github.com/gofiber/fiber/v2"

	"romino-backend/internal/identity/service"
)

// APIKeyMiddleware authenticates machine clients using API keys.
type APIKeyMiddleware struct {
	api *service.APIKeyService
}

func NewAPIKeyMiddleware(api *service.APIKeyService) *APIKeyMiddleware {
	return &APIKeyMiddleware{api: api}
}

func (m *APIKeyMiddleware) RequireAPIKey(c *fiber.Ctx) error {
	fullKey := extractAPIKey(c)
	if fullKey == "" {
		return c.Status(http.StatusUnauthorized).JSON(fiber.Map{"error": "missing_api_key"})
	}

	rec, err := m.api.Verify(c.Context(), fullKey)
	if err != nil {
		return c.Status(http.StatusUnauthorized).JSON(fiber.Map{"error": "invalid_api_key"})
	}

	c.Locals("tenant_id", rec.TenantID)
	c.Locals("api_key_id", rec.ID)
	c.Locals("identity_type", "machine")
	return c.Next()
}

func extractAPIKey(c *fiber.Ctx) string {
	if h := c.Get("X-API-Key"); h != "" {
		return h
	}
	auth := c.Get("Authorization")
	if auth == "" {
		return ""
	}
	parts := strings.Fields(auth)
	if len(parts) == 2 && strings.EqualFold(parts[0], "ApiKey") {
		return parts[1]
	}
	return ""
}
