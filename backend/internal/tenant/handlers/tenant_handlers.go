package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	idmw "romino-backend/internal/identity/middleware"
	"romino-backend/internal/rbac"
	"romino-backend/internal/tenant/models"
	"romino-backend/internal/tenant/service"
)

type TenantHTTPHandler struct {
	svc       *service.TenantService
	authMW    *idmw.AuthMiddleware
}

func NewTenantHTTPHandler(
	app *fiber.App,
	svc *service.TenantService,
	authMW *idmw.AuthMiddleware,
) {
	h := &TenantHTTPHandler{svc: svc, authMW: authMW}

	group := app.Group("/v1/tenants", authMW.RequireSession)
	group.Get("/members", h.handleListMembers)
	// Only owner/admin can invite members.
	group.Post("/members/invite", rbac.RequireRole("owner", "admin"), h.handleInviteMember)
	group.Post("/members/accept", h.handleAcceptInvitation)
	group.Patch("/members/:userId/role", rbac.RequireRole("owner"), h.handleChangeMemberRole)
}

func (h *TenantHTTPHandler) handleListMembers(c fiber.Ctx) error {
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

func (h *TenantHTTPHandler) handleInviteMember(c fiber.Ctx) error {
	tenantIDVal := c.Locals("tenant_id")
	userIDVal := c.Locals("user_id")
	tenantID, ok1 := tenantIDVal.(uuid.UUID)
	userID, ok2 := userIDVal.(uuid.UUID)
	if !ok1 || !ok2 {
		return c.Status(http.StatusUnauthorized).JSON(fiber.Map{"error": "invalid_identity"})
	}

	var req inviteMemberRequest
	if err := c.Bind().Body(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid_request_body"})
	}

	ctx, cancel := context.WithTimeout(c.Context(), 5*time.Second)
	defer cancel()

	baseURL := "" // TODO: derive from config / request host
	result, err := h.svc.InviteMember(ctx, tenantID, req.Email, req.Role, &userID, baseURL)
	if err != nil {
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": "invite_failed"})
	}

	return c.Status(http.StatusCreated).JSON(fiber.Map{
		"invitation_id": result.InvitationID.String(),
		"token":         result.Token,
	})
}

type acceptInviteRequest struct {
	Token string `json:"token"`
}

func (h *TenantHTTPHandler) handleAcceptInvitation(c fiber.Ctx) error {
	userIDVal := c.Locals("user_id")
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		return c.Status(http.StatusUnauthorized).JSON(fiber.Map{"error": "invalid_user"})
	}

	var req acceptInviteRequest
	if err := c.Bind().Body(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid_request_body"})
	}

	ctx, cancel := context.WithTimeout(c.Context(), 5*time.Second)
	defer cancel()

	m, err := h.svc.AcceptInvitation(ctx, userID, req.Token)
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "accept_failed"})
	}

	return c.Status(http.StatusOK).JSON(m)
}

type changeRoleRequest struct {
	Role models.MembershipRole `json:"role"`
}

// TODO: add stricter business rules (e.g. cannot demote last owner).
func (h *TenantHTTPHandler) handleChangeMemberRole(c fiber.Ctx) error {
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
	if err := c.Bind().Body(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "invalid_request_body"})
	}

	ctx, cancel := context.WithTimeout(c.Context(), 5*time.Second)
	defer cancel()

	if err := h.svc.ChangeMemberRole(ctx, tenantID, userID, req.Role); err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "change_role_failed"})
	}

	return c.SendStatus(http.StatusNoContent)
}

