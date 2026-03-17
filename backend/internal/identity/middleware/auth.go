package middleware

import (
	"net/http"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	contextKeyUserID   = "user_id"
	contextKeyTenantID = "tenant_id"
	contextKeyUserRole = "user_role"
)

// AuthMiddleware loads the current session + user from the database and
// attaches identity information to the request context. It expects an
// opaque session identifier provided via either:
//
// - Authorization: Session <session-id>
// - X-Session-ID: <session-id>
type AuthMiddleware struct {
	db *pgxpool.Pool
}

func NewAuthMiddleware(db *pgxpool.Pool) *AuthMiddleware {
	return &AuthMiddleware{db: db}
}

// RequireSession ensures a valid session is present; otherwise it returns 401.
func (m *AuthMiddleware) RequireSession(c *fiber.Ctx) error {
	sessionID, ok := extractSessionID(c)
	if !ok {
		return c.Status(http.StatusUnauthorized).JSON(fiber.Map{"error": "missing_session"})
	}

	sid, err := uuid.Parse(sessionID)
	if err != nil {
		return c.Status(http.StatusUnauthorized).JSON(fiber.Map{"error": "invalid_session"})
	}

	const q = `
SELECT s.user_id, s.tenant_id, u.role
FROM sessions s
JOIN users u ON u.id = s.user_id
WHERE s.id = $1 AND s.expires_at > NOW() AND s.revoked_at IS NULL
`
	row := m.db.QueryRow(c.Context(), q, sid)

	var userID, tenantID uuid.UUID
	var role string
	if err := row.Scan(&userID, &tenantID, &role); err != nil {
		if err == pgx.ErrNoRows {
			return c.Status(http.StatusUnauthorized).JSON(fiber.Map{"error": "session_not_found"})
		}
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "session_lookup_failed"})
	}

	c.Locals(contextKeyUserID, userID)
	c.Locals(contextKeyTenantID, tenantID)
	c.Locals(contextKeyUserRole, role)

	return c.Next()
}

func extractSessionID(c *fiber.Ctx) (string, bool) {
	if h := c.Get("X-Session-ID"); h != "" {
		return h, true
	}
	auth := c.Get("Authorization")
	if auth == "" {
		return "", false
	}
	parts := strings.Fields(auth)
	if len(parts) == 2 && strings.EqualFold(parts[0], "Session") {
		return parts[1], true
	}
	return "", false
}
