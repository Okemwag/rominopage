package rbac

import (
	"net/http"
	"strings"

	"github.com/gofiber/fiber/v2"
)

// RequireRole enforces that the current user (from session middleware) has
// one of the allowed roles. Roles are compared case-insensitively.
func RequireRole(allowed ...string) fiber.Handler {
	return func(c fiber.Ctx) error {
		rawRole, ok := c.Locals("user_role").(string)
		if !ok || rawRole == "" {
			return c.Status(http.StatusForbidden).JSON(fiber.Map{"error": "forbidden"})
		}

		role := strings.ToLower(rawRole)
		for _, allowedRole := range allowed {
			if role == strings.ToLower(allowedRole) {
				return c.Next()
			}
		}

		return c.Status(http.StatusForbidden).JSON(fiber.Map{"error": "forbidden"})
	}
}

