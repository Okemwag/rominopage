package organization

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/organizationdb"
	"github.com/Okemwag/rominopage/backend/internal/audit"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var ErrTeamNotFound = apperr.NotFound("Team not found.")

type Team struct {
	ID                  uuid.UUID    `json:"id"`
	Name                string       `json:"name"`
	Description         string       `json:"description"`
	ManagerMembershipID *uuid.UUID   `json:"manager_membership_id"`
	MemberCount         int32        `json:"member_count"`
	Members             []TeamMember `json:"members,omitempty"`
	Version             int32        `json:"version"`
	CreatedAt           time.Time    `json:"created_at"`
}

type TeamMember struct {
	MembershipID uuid.UUID `json:"membership_id"`
	FullName     string    `json:"full_name"`
	Email        string    `json:"email"`
	RoleKey      string    `json:"role_key"`
}

type TeamInput struct {
	Name                string     `json:"name" validate:"required,max=100"`
	Description         string     `json:"description" validate:"max=500"`
	ManagerMembershipID *uuid.UUID `json:"manager_membership_id"`
}

type UpdateTeamInput struct {
	ExpectedVersion     int32      `json:"expected_version" validate:"required,min=1"`
	Name                *string    `json:"name" validate:"omitempty,max=100"`
	Description         *string    `json:"description" validate:"omitempty,max=500"`
	ManagerMembershipID *uuid.UUID `json:"manager_membership_id"`
	ClearManager        bool       `json:"clear_manager"`
}

// canManage: team.manage at "all" scope, or the team's own manager.
func canManage(p authorization.Principal, team organizationdb.Team) error {
	scope, ok := p.ScopeOf(authorization.TeamManage)
	if !ok {
		return authorization.ErrForbidden
	}
	if scope == authorization.ScopeAll || (team.ManagerMembershipID.Valid && team.ManagerMembershipID.UUID == p.MembershipID) {
		return nil
	}
	return authorization.ErrForbidden
}

func (s *Service) ListTeams(ctx context.Context, p authorization.Principal) ([]Team, error) {
	if err := p.Require(authorization.MemberRead); err != nil {
		return nil, err
	}
	var out []Team
	err := database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		rows, err := organizationdb.New(tx).ListTeams(ctx, p.OrganizationID)
		for _, r := range rows {
			t := Team{ID: r.ID, Name: r.Name, Description: r.Description, MemberCount: r.MemberCount, Version: r.Version, CreatedAt: r.CreatedAt.Time}
			if r.ManagerMembershipID.Valid {
				t.ManagerMembershipID = &r.ManagerMembershipID.UUID
			}
			out = append(out, t)
		}
		return err
	})
	return out, err
}

func (s *Service) GetTeam(ctx context.Context, p authorization.Principal, id uuid.UUID) (Team, error) {
	if err := p.Require(authorization.MemberRead); err != nil {
		return Team{}, err
	}
	var out Team
	err := database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		q := organizationdb.New(tx)
		t, err := q.GetTeam(ctx, organizationdb.GetTeamParams{OrganizationID: p.OrganizationID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrTeamNotFound
		}
		if err != nil {
			return err
		}
		out = toTeam(t)
		members, err := q.ListTeamMembers(ctx, organizationdb.ListTeamMembersParams{OrganizationID: p.OrganizationID, TeamID: id})
		for _, m := range members {
			out.Members = append(out.Members, TeamMember{MembershipID: m.ID, FullName: m.FullName, Email: m.Email, RoleKey: m.RoleKey})
		}
		out.MemberCount = int32(len(out.Members))
		return err
	})
	return out, err
}

func (s *Service) CreateTeam(ctx context.Context, p authorization.Principal, in TeamInput) (Team, error) {
	if scope, ok := p.ScopeOf(authorization.TeamManage); !ok || scope != authorization.ScopeAll {
		return Team{}, authorization.ErrForbidden
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return Team{}, apperr.Field("name", "Enter a team name.")
	}
	var out Team
	err := database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		q := organizationdb.New(tx)
		t, err := q.InsertTeam(ctx, organizationdb.InsertTeamParams{ID: ids.New(), OrganizationID: p.OrganizationID, Name: name,
			Description: in.Description, ManagerMembershipID: nullUUID(in.ManagerMembershipID)})
		if isUniqueViolation(err) {
			return apperr.Field("name", "A team with this name already exists.")
		}
		if isForeignKeyViolation(err) {
			return apperr.Field("manager_membership_id", "Unknown member.")
		}
		if err != nil {
			return err
		}
		if in.ManagerMembershipID != nil {
			if err := q.AddTeamMember(ctx, organizationdb.AddTeamMemberParams{OrganizationID: p.OrganizationID, TeamID: t.ID, MembershipID: *in.ManagerMembershipID}); err != nil {
				return err
			}
		}
		out = toTeam(t)
		return audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
			Action: "team.created", ResourceType: "team", ResourceID: t.ID})
	})
	return out, err
}

func (s *Service) UpdateTeam(ctx context.Context, p authorization.Principal, id uuid.UUID, in UpdateTeamInput) (Team, error) {
	var out Team
	err := database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		q := organizationdb.New(tx)
		team, err := q.GetTeam(ctx, organizationdb.GetTeamParams{OrganizationID: p.OrganizationID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrTeamNotFound
		}
		if err != nil {
			return err
		}
		if err := canManage(p, team); err != nil {
			return err
		}
		params := organizationdb.UpdateTeamParams{OrganizationID: p.OrganizationID, ID: id, ExpectedVersion: in.ExpectedVersion,
			Name: textPtr(in.Name), Description: textPtr(in.Description)}
		if in.ManagerMembershipID != nil || in.ClearManager {
			params.SetManager, params.ManagerMembershipID = true, nullUUID(in.ManagerMembershipID)
		}
		t, err := q.UpdateTeam(ctx, params)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return apperr.VersionConflict
		case isUniqueViolation(err):
			return apperr.Field("name", "A team with this name already exists.")
		case isForeignKeyViolation(err):
			return apperr.Field("manager_membership_id", "Unknown member.")
		case err != nil:
			return err
		}
		out = toTeam(t)
		return audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
			Action: "team.updated", ResourceType: "team", ResourceID: id})
	})
	return out, err
}

func (s *Service) DeleteTeam(ctx context.Context, p authorization.Principal, id uuid.UUID) error {
	if scope, ok := p.ScopeOf(authorization.TeamManage); !ok || scope != authorization.ScopeAll {
		return authorization.ErrForbidden
	}
	return database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		q := organizationdb.New(tx)
		n, err := q.DeleteTeam(ctx, organizationdb.DeleteTeamParams{OrganizationID: p.OrganizationID, ID: id})
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrTeamNotFound
		}
		if _, err := tx.Exec(ctx, "DELETE FROM team_members WHERE organization_id = $1 AND team_id = $2", p.OrganizationID, id); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
			Action: "team.deleted", ResourceType: "team", ResourceID: id})
	})
}

// SetTeamMembership adds or removes one member.
func (s *Service) SetTeamMembership(ctx context.Context, p authorization.Principal, teamID, membershipID uuid.UUID, add bool) error {
	return database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		q := organizationdb.New(tx)
		team, err := q.GetTeam(ctx, organizationdb.GetTeamParams{OrganizationID: p.OrganizationID, ID: teamID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrTeamNotFound
		}
		if err != nil {
			return err
		}
		if err := canManage(p, team); err != nil {
			return err
		}
		action := "team.member_added"
		if add {
			m, err := q.GetMember(ctx, organizationdb.GetMemberParams{OrganizationID: p.OrganizationID, ID: membershipID})
			if errors.Is(err, pgx.ErrNoRows) || (err == nil && m.Status != "active") {
				return ErrMemberNotFound
			}
			if err != nil {
				return err
			}
			if err := q.AddTeamMember(ctx, organizationdb.AddTeamMemberParams{OrganizationID: p.OrganizationID, TeamID: teamID, MembershipID: membershipID}); err != nil {
				return err
			}
		} else {
			action = "team.member_removed"
			n, err := q.RemoveTeamMember(ctx, organizationdb.RemoveTeamMemberParams{OrganizationID: p.OrganizationID, TeamID: teamID, MembershipID: membershipID})
			if err != nil {
				return err
			}
			if n == 0 {
				return ErrMemberNotFound
			}
		}
		return audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
			Action: action, ResourceType: "team", ResourceID: teamID, Changes: map[string]audit.Change{"membership_id": {After: membershipID}}})
	})
}

func toTeam(t organizationdb.Team) Team {
	out := Team{ID: t.ID, Name: t.Name, Description: t.Description, Version: t.Version, CreatedAt: t.CreatedAt.Time}
	if t.ManagerMembershipID.Valid {
		out.ManagerMembershipID = &t.ManagerMembershipID.UUID
	}
	return out
}
