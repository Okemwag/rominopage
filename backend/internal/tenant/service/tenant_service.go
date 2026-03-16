package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"romino-backend/internal/tenant/models"
	"romino-backend/internal/tenant/repository"
)

type TenantService struct {
	db          *pgxpool.Pool
	memberships repository.MembershipRepository
	invites     repository.InvitationRepository
}

func NewTenantService(db *pgxpool.Pool) *TenantService {
	return &TenantService{
		db:          db,
		memberships: repository.NewPGMembershipRepository(db),
		invites:     repository.NewPGInvitationRepository(db),
	}
}

func (s *TenantService) ListMembers(ctx context.Context, tenantID uuid.UUID) ([]models.Membership, error) {
	return s.memberships.ListByTenant(ctx, tenantID)
}

type InviteResult struct {
	InvitationID uuid.UUID
	Token        string
}

func (s *TenantService) InviteMember(
	ctx context.Context,
	tenantID uuid.UUID,
	email string,
	role models.MembershipRole,
	invitedBy *uuid.UUID,
	baseURL string,
) (*InviteResult, error) {
	token, err := generateToken()
	if err != nil {
		return nil, err
	}

	inv := models.Invitation{
		TenantID:  tenantID,
		Email:     email,
		Role:      role,
		Token:     token,
		InvitedBy: invitedBy,
	}

	created, err := s.invites.Create(ctx, inv)
	if err != nil {
		return nil, err
	}

	// In the future, send email using baseURL + token.
	_ = baseURL

	return &InviteResult{
		InvitationID: created.ID,
		Token:        token,
	}, nil
}

// AcceptInvitation links the current user to the tenant via a membership and
// marks the invitation as accepted.
func (s *TenantService) AcceptInvitation(
	ctx context.Context,
	userID uuid.UUID,
	token string,
) (*models.Membership, error) {
	inv, err := s.invites.FindByToken(ctx, token)
	if err != nil {
		return nil, err
	}

	if inv.Status != models.InvitationStatusPending {
		return nil, fmt.Errorf("invitation not pending")
	}

	if err := s.invites.MarkAccepted(ctx, inv.ID); err != nil {
		return nil, err
	}

	if err := s.memberships.UpsertWithRole(ctx, inv.TenantID, userID, inv.Role); err != nil {
		return nil, err
	}

	return &models.Membership{
		ID:       uuid.Nil, // not fetched; can be enriched later if needed
		TenantID: inv.TenantID,
		UserID:   userID,
		Role:     inv.Role,
	}, nil
}

func generateToken() (string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// ChangeMemberRole updates a member's role within a tenant.
func (s *TenantService) ChangeMemberRole(
	ctx context.Context,
	tenantID, userID uuid.UUID,
	role models.MembershipRole,
) error {
	// Prevent demoting the last owner.
	if role != models.MembershipRoleOwner {
		members, err := s.memberships.ListByTenant(ctx, tenantID)
		if err != nil {
			return err
		}
		ownerCount := 0
		for _, m := range members {
			if m.Role == models.MembershipRoleOwner {
				ownerCount++
			}
		}
		if ownerCount == 1 {
			return fmt.Errorf("cannot_demote_last_owner")
		}
	}

	return s.memberships.UpdateRole(ctx, tenantID, userID, role)
}

// TransferOwnership moves the owner role from currentOwnerID to targetUserID.
func (s *TenantService) TransferOwnership(
	ctx context.Context,
	tenantID, currentOwnerID, targetUserID uuid.UUID,
) error {
	// Demote current owner to admin and promote target to owner.
	if err := s.memberships.UpdateRole(ctx, tenantID, currentOwnerID, models.MembershipRoleAdmin); err != nil {
		return err
	}
	if err := s.memberships.UpdateRole(ctx, tenantID, targetUserID, models.MembershipRoleOwner); err != nil {
		return err
	}
	return nil
}


