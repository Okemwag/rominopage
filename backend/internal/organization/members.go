package organization

import (
	"context"
	"errors"

	"github.com/Okemwag/rominopage/backend/db/generated/organizationdb"
	"github.com/Okemwag/rominopage/backend/internal/audit"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var (
	ErrMemberNotFound = apperr.NotFound("Member not found.")
	ErrLastOwner      = apperr.Conflict("An organization needs at least one active owner. Make someone else an owner first.")
	ErrSelfChange     = apperr.Conflict("You can't change your own role or access. Ask another administrator.")
	ErrOwnerOnly      = apperr.Forbidden("Only an owner can grant or change the owner role.")
)

type UpdateMemberInput struct {
	ExpectedVersion int32   `json:"expected_version" validate:"required,min=1"`
	RoleKey         *string `json:"role_key" validate:"omitempty,max=50"`
	Status          *string `json:"status" validate:"omitempty,oneof=active suspended"`
}

func (s *Service) GetMember(ctx context.Context, p authorization.Principal, id uuid.UUID) (Member, error) {
	if err := p.Require(authorization.MemberRead); err != nil {
		return Member{}, err
	}
	var out Member
	err := database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		m, err := organizationdb.New(tx).GetMember(ctx, organizationdb.GetMemberParams{OrganizationID: p.OrganizationID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrMemberNotFound
		}
		out = memberFromRow(m)
		return err
	})
	return out, err
}

// UpdateMember changes a member's role or suspends/reactivates them.
// Suspension takes effect on the member's next request (T021).
func (s *Service) UpdateMember(ctx context.Context, p authorization.Principal, id uuid.UUID, in UpdateMemberInput) (Member, error) {
	if err := p.Require(authorization.MemberManage); err != nil {
		return Member{}, err
	}
	return s.changeMember(ctx, p, id, in.ExpectedVersion, in.RoleKey, in.Status, "member.updated")
}

// RemoveMember revokes a member's access. Their records stay attributed to them.
func (s *Service) RemoveMember(ctx context.Context, p authorization.Principal, id uuid.UUID, expectedVersion int32) error {
	if err := p.Require(authorization.MemberManage); err != nil {
		return err
	}
	removed := "removed"
	_, err := s.changeMember(ctx, p, id, expectedVersion, nil, &removed, "member.removed")
	return err
}

func (s *Service) changeMember(ctx context.Context, p authorization.Principal, id uuid.UUID, version int32, roleKey, status *string, action string) (Member, error) {
	if id == p.MembershipID {
		return Member{}, ErrSelfChange
	}
	var out Member
	err := database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		q := organizationdb.New(tx)
		// Lock the organization row so concurrent owner changes serialize.
		if _, err := tx.Exec(ctx, "SELECT 1 FROM organizations WHERE id = $1 FOR UPDATE", p.OrganizationID); err != nil {
			return err
		}
		m, err := q.GetMember(ctx, organizationdb.GetMemberParams{OrganizationID: p.OrganizationID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && m.Status == "removed") {
			return ErrMemberNotFound
		}
		if err != nil {
			return err
		}
		newRoleID, newRoleKey, newStatus := m.RoleID, m.RoleKey, m.Status
		if roleKey != nil && *roleKey != m.RoleKey {
			rid, err := q.RoleIDByKey(ctx, organizationdb.RoleIDByKeyParams{OrganizationID: p.OrganizationID, Key: *roleKey})
			if errors.Is(err, pgx.ErrNoRows) {
				return apperr.Field("role_key", "Unknown role.")
			}
			if err != nil {
				return err
			}
			if err := authorization.CheckCanAssignRole(ctx, tx, p, rid); err != nil {
				return err
			}
			newRoleID, newRoleKey = rid, *roleKey
		}
		if status != nil {
			newStatus = *status
		}
		touchesOwner := m.RoleKey == authorization.RoleOwner || newRoleKey == authorization.RoleOwner
		if touchesOwner && p.RoleKey != authorization.RoleOwner {
			return ErrOwnerOnly
		}
		losingOwner := m.RoleKey == authorization.RoleOwner && m.Status == "active" &&
			(newRoleKey != authorization.RoleOwner || newStatus != "active")
		if losingOwner {
			n, err := q.CountActiveOwners(ctx, p.OrganizationID)
			if err != nil {
				return err
			}
			if n <= 1 {
				return ErrLastOwner
			}
		}
		if _, err := q.UpdateMembership(ctx, organizationdb.UpdateMembershipParams{
			OrganizationID: p.OrganizationID, ID: id, RoleID: newRoleID, Status: newStatus, ExpectedVersion: version,
		}); errors.Is(err, pgx.ErrNoRows) {
			return apperr.VersionConflict
		} else if err != nil {
			return err
		}
		if newStatus != "active" {
			if _, err := tx.Exec(ctx, "DELETE FROM team_members WHERE organization_id = $1 AND membership_id = $2", p.OrganizationID, id); err != nil {
				return err
			}
		}
		updated, err := q.GetMember(ctx, organizationdb.GetMemberParams{OrganizationID: p.OrganizationID, ID: id})
		if err != nil {
			return err
		}
		out = memberFromRow(updated)
		return audit.Record(ctx, tx, audit.Entry{
			OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
			Action: action, ResourceType: "membership", ResourceID: id,
			Changes: map[string]audit.Change{"role": {Before: m.RoleKey, After: newRoleKey}, "status": {Before: m.Status, After: newStatus}},
		})
	})
	return out, err
}

func memberFromRow(m organizationdb.GetMemberRow) Member {
	out := Member{ID: m.ID, UserID: m.UserID, FullName: m.FullName, Email: m.Email, Status: m.Status,
		RoleKey: m.RoleKey, RoleName: m.RoleName, CreatedAt: m.CreatedAt.Time, Version: m.Version}
	if m.JoinedAt.Valid {
		t := m.JoinedAt.Time
		out.JoinedAt = &t
	}
	return out
}
