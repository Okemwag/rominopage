package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	idmw "romino-backend/internal/identity/middleware"
	"romino-backend/internal/rbac"
	"romino-backend/internal/security/audit"
	"romino-backend/internal/tenant/models"
	"romino-backend/internal/tenant/service"
)

type TenantHTTPHandler struct {
	svc       *service.TenantService
	authMW    *idmw.AuthMiddleware
	audit     *audit.Logger
}

func NewTenantHTTPHandler(
	app *fiber.App,
	svc *service.TenantService,
	authMW *idmw.AuthMiddleware,
	logger *audit.Logger,
) {
	h := &TenantHTTPHandler{svc: svc, authMW: authMW, audit: logger}

	group := app.Group("/v1/tenants", authMW.RequireSession)
	group.Get("/members", h.handleListMembers)
	// Only owner/admin can invite members.
	group.Post("/members/invite", rbac.RequireRole("owner", "admin"), h.handleInviteMember)
	group.Post("/members/accept", h.handleAcceptInvitation)
	group.Patch("/members/:userId/role", rbac.RequireRole("owner"), h.handleChangeMemberRole)
	group.Post("/members/:userId/transfer-ownership", rbac.RequireRole("owner"), h.handleTransferOwnership)
}

func (h *TenantHTTPHandler) handleListMembers(c *fiber.Ctx) error {
	tenantIDVal := c.Locals("tenant_id")
	tenantID, ok := tenantIDVal.(uuid.UUID)
	if !ok {
		return c.Status(http.StatusUnauthorized).JSON(fiber.Map{"error": "invalid_tenant"})
	}

	ctx, cancel := context.WithTimeout(c.Context(), 5*time.Second)
	defer cancel()

	members, err := h.svc.ListMembers(ctx, tenantID)
	if err != nil {
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "list_members_failed"})
	}

	return c.JSON(members)
}

type inviteMemberRequest struct {
	Email string                 `json:"email"`
	Role  models.MembershipRole  `json:"role"`
}

func (h *TenantHTTPHandler) handleInviteMember(c *fiber.Ctx) error {
	tenantIDVal := c.Locals("tenant_id")
	userIDVal := c.Locals("user_id")
	tenantID, ok1 := tenantIDVal.(uuid.UUID)
	userID, ok2 := userIDVal.(uuid.UUID)
	if !ok1 || !ok2 {
		return c.Status(http.StatusUnauthorized).JSON(fiber.Map{"error": "invalid_identity"})
	}

	var req inviteMemberRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid_request_body"})
	}

	ctx, cancel := context.WithTimeout(c.Context(), 5*time.Second)
	defer cancel()

	baseURL := "" // TODO: derive from config / request host
	result, err := h.svc.InviteMember(ctx, tenantID, req.Email, req.Role, &userID, baseURL)
	if err != nil {
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "invite_failed"})
	}

	if h.audit != nil {
		_ = h.audit.Record(ctx, audit.Event{
			TenantID: tenantID,
			UserID:   &userID,
			Action:   "tenant.invite.create",
			Resource: result.InvitationID.String(),
			IP:       c.IP(),
		})
	}

	return c.Status(http.StatusCreated).JSON(fiber.Map{
		"invitation_id": result.InvitationID.String(),
		"token":         result.Token,
	})
}

type acceptInviteRequest struct {
	Token string `json:"token"`
}

func (h *TenantHTTPHandler) handleAcceptInvitation(c *fiber.Ctx) error {
	userIDVal := c.Locals("user_id")
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		return c.Status(http.StatusUnauthorized).JSON(fiber.Map{"error": "invalid_user"})
	}

	var req acceptInviteRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid_request_body"})
	}

	ctx, cancel := context.WithTimeout(c.Context(), 5*time.Second)
	defer cancel()

	m, err := h.svc.AcceptInvitation(ctx, userID, req.Token)
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "accept_failed"})
	}

	if h.audit != nil {
		_ = h.audit.Record(ctx, audit.Event{
			TenantID: m.TenantID,
			UserID:   &userID,
			Action:   "tenant.invite.accept",
			Resource: m.TenantID.String(),
			IP:       c.IP(),
		})
	}

	return c.Status(http.StatusOK).JSON(m)
}

type changeRoleRequest struct {
	Role models.MembershipRole `json:"role"`
}

// TODO: add stricter business rules (e.g. cannot demote last owner).
func (h *TenantHTTPHandler) handleChangeMemberRole(c *fiber.Ctx) error {
	tenantIDVal := c.Locals("tenant_id")
	tenantID, ok := tenantIDVal.(uuid.UUID)
	if !ok {
		return c.Status(http.StatusUnauthorized).JSON(fiber.Map{"error": "invalid_tenant"})
	}

	rawUserID := c.Params("userId")
	userID, err := uuid.Parse(rawUserID)
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid_user_id"})
	}

	var req changeRoleRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid_request_body"})
	}

	ctx, cancel := context.WithTimeout(c.Context(), 5*time.Second)
	defer cancel()

	if err := h.svc.ChangeMemberRole(ctx, tenantID, userID, req.Role); err != nil {
		if err.Error() == "cannot_demote_last_owner" {
			return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "cannot_demote_last_owner"})
		}
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "change_role_failed"})
	}

	if h.audit != nil {
		userIDVal := c.Locals("user_id")
		if actorID, ok := userIDVal.(uuid.UUID); ok {
			_ = h.audit.Record(ctx, audit.Event{
				TenantID: tenantID,
				UserID:   &actorID,
				Action:   "tenant.member.role_change",
				Resource: userID.String(),
				IP:       c.IP(),
			})
		}
	}

	return c.SendStatus(http.StatusNoContent)
}

// handleTransferOwnership assigns the owner role to the target user and demotes
// the current owner to admin.
func (h *TenantHTTPHandler) handleTransferOwnership(c *fiber.Ctx) error {
	tenantIDVal := c.Locals("tenant_id")
	actorVal := c.Locals("user_id")
	tenantID, ok1 := tenantIDVal.(uuid.UUID)
	actorID, ok2 := actorVal.(uuid.UUID)
	if !ok1 || !ok2 {
		return c.Status(http.StatusUnauthorized).JSON(fiber.Map{"error": "invalid_identity"})
	}

	rawUserID := c.Params("userId")
	targetID, err := uuid.Parse(rawUserID)
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid_user_id"})
	}

	ctx, cancel := context.WithTimeout(c.Context(), 5*time.Second)
	defer cancel()

	if err := h.svc.TransferOwnership(ctx, tenantID, actorID, targetID); err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "transfer_failed"})
	}

	if h.audit != nil {
		_ = h.audit.Record(ctx, audit.Event{
			TenantID: tenantID,
			UserID:   &actorID,
			Action:   "tenant.owner.transfer",
			Resource: targetID.String(),
			IP:       c.IP(),
		})
	}

	return c.SendStatus(http.StatusNoContent)
}
