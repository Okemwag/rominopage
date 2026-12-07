package authorization

import (
	"context"
	"errors"
	"regexp"
	"sort"
	"strings"

	"github.com/Okemwag/rominopage/backend/db/generated/authorizationdb"
	"github.com/Okemwag/rominopage/backend/internal/audit"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type RoleInput struct {
	Key         string           `json:"key" validate:"omitempty,max=50"`
	Name        string           `json:"name" validate:"required,max=100"`
	Description string           `json:"description" validate:"max=500"`
	Grants      map[string]Scope `json:"grants" validate:"required"`
}

var roleKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,49}$`)

func validateGrants(grants map[string]Scope, actor Principal) error {
	known := map[string]bool{}
	for _, c := range AllPermissions() {
		known[c] = true
	}
	for code, scope := range grants {
		if !known[code] {
			return apperr.Field("grants", "Unknown permission "+code+".")
		}
		if scope != ScopeOwn && scope != ScopeTeam && scope != ScopeAll {
			return apperr.Field("grants", "Scope must be own, team or all.")
		}
	}
	return CheckNoEscalation(actor, grants)
}

var scopeRank = map[Scope]int{ScopeOwn: 1, ScopeTeam: 2, ScopeAll: 3}

// CheckNoEscalation refuses grants beyond the actor's own: every permission
// must be held, at the same or a wider scope (own < team < all). Owners hold
// every permission at "all", so they can grant anything.
func CheckNoEscalation(actor Principal, grants map[string]Scope) error {
	for code, scope := range grants {
		held, ok := actor.ScopeOf(code)
		if !ok {
			return apperr.Forbidden("You can't grant a permission you don't have: " + code + ".")
		}
		if scopeRank[scope] > scopeRank[held] {
			return apperr.Forbidden("You can't grant " + code + " wider than your own (" + string(held) + ") access.")
		}
	}
	return nil
}

// CheckCanAssignRole refuses to give someone a role whose grants exceed the
// actor's own, so member.manage can't be used to obtain, for example,
// data.export through a second account.
func CheckCanAssignRole(ctx context.Context, tx pgx.Tx, actor Principal, roleID uuid.UUID) error {
	rows, err := authorizationdb.New(tx).RoleGrants(ctx, authorizationdb.RoleGrantsParams{OrganizationID: actor.OrganizationID, RoleID: roleID})
	if err != nil {
		return err
	}
	grants := make(map[string]Scope, len(rows))
	for _, r := range rows {
		grants[r.PermissionCode] = Scope(r.Scope)
	}
	return CheckNoEscalation(actor, grants)
}

// CreateRole adds a custom role (role.manage).
func (s *Service) CreateRole(ctx context.Context, p Principal, in RoleInput) (Role, error) {
	if err := p.Require(RoleManage); err != nil {
		return Role{}, err
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Key == "" {
		in.Key = strings.Trim(regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(strings.ToLower(in.Name), "_"), "_")
	}
	if !roleKeyPattern.MatchString(in.Key) || isSystemKey(in.Key) {
		return Role{}, apperr.Field("key", "Use lowercase letters, numbers and underscores, not a built-in role name.")
	}
	if err := validateGrants(in.Grants, p); err != nil {
		return Role{}, err
	}
	id := ids.New()
	err := database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		q := authorizationdb.New(tx)
		if err := q.InsertRole(ctx, authorizationdb.InsertRoleParams{ID: id, OrganizationID: p.OrganizationID, Key: in.Key, Name: in.Name, Description: in.Description}); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return apperr.Field("key", "A role with this key already exists.")
			}
			return err
		}
		if err := insertGrants(ctx, q, p.OrganizationID, id, in.Grants); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
			Action: "role.created", ResourceType: "role", ResourceID: id, Changes: map[string]audit.Change{"grants": {After: in.Grants}}})
	})
	return Role{ID: id, Key: in.Key, Name: in.Name, Description: in.Description, Grants: in.Grants}, err
}

// UpdateRole replaces a custom role's name, description and grants.
func (s *Service) UpdateRole(ctx context.Context, p Principal, roleID uuid.UUID, in RoleInput) (Role, error) {
	if err := p.Require(RoleManage); err != nil {
		return Role{}, err
	}
	if err := validateGrants(in.Grants, p); err != nil {
		return Role{}, err
	}
	var out Role
	err := database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		q := authorizationdb.New(tx)
		role, err := q.GetRole(ctx, authorizationdb.GetRoleParams{OrganizationID: p.OrganizationID, ID: roleID})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("Role not found.")
		}
		if err != nil {
			return err
		}
		if role.IsSystem {
			return apperr.Conflict("Built-in roles can't be edited. Create a custom role instead.")
		}
		if err := q.UpdateRole(ctx, authorizationdb.UpdateRoleParams{OrganizationID: p.OrganizationID, ID: roleID, Name: strings.TrimSpace(in.Name), Description: in.Description}); err != nil {
			return err
		}
		if err := q.DeleteRoleGrants(ctx, authorizationdb.DeleteRoleGrantsParams{OrganizationID: p.OrganizationID, RoleID: roleID}); err != nil {
			return err
		}
		if err := insertGrants(ctx, q, p.OrganizationID, roleID, in.Grants); err != nil {
			return err
		}
		out = Role{ID: roleID, Key: role.Key, Name: strings.TrimSpace(in.Name), Description: in.Description, Grants: in.Grants}
		return audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
			Action: "role.updated", ResourceType: "role", ResourceID: roleID, Changes: map[string]audit.Change{"grants": {After: in.Grants}}})
	})
	return out, err
}

// DeleteRole removes an unused custom role.
func (s *Service) DeleteRole(ctx context.Context, p Principal, roleID uuid.UUID) error {
	if err := p.Require(RoleManage); err != nil {
		return err
	}
	return database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		q := authorizationdb.New(tx)
		role, err := q.GetRole(ctx, authorizationdb.GetRoleParams{OrganizationID: p.OrganizationID, ID: roleID})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("Role not found.")
		}
		if err != nil {
			return err
		}
		if role.IsSystem {
			return apperr.Conflict("Built-in roles can't be deleted.")
		}
		n, err := q.RoleMemberCount(ctx, authorizationdb.RoleMemberCountParams{OrganizationID: p.OrganizationID, RoleID: roleID})
		if err != nil {
			return err
		}
		if n > 0 {
			return apperr.Conflict("Move the members of this role to another role first.")
		}
		if err := q.DeleteRoleGrants(ctx, authorizationdb.DeleteRoleGrantsParams{OrganizationID: p.OrganizationID, RoleID: roleID}); err != nil {
			return err
		}
		if err := q.DeleteRole(ctx, authorizationdb.DeleteRoleParams{OrganizationID: p.OrganizationID, ID: roleID}); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
			Action: "role.deleted", ResourceType: "role", ResourceID: roleID})
	})
}

func insertGrants(ctx context.Context, q *authorizationdb.Queries, orgID, roleID uuid.UUID, grants map[string]Scope) error {
	codes := make([]string, 0, len(grants))
	for c := range grants {
		codes = append(codes, c)
	}
	sort.Strings(codes)
	scopes := make([]string, len(codes))
	for i, c := range codes {
		scopes[i] = string(grants[c])
	}
	return q.InsertRoleGrants(ctx, authorizationdb.InsertRoleGrantsParams{OrganizationID: orgID, RoleID: roleID, Codes: codes, Scopes: scopes})
}

func isSystemKey(key string) bool {
	for _, r := range SystemRoles() {
		if r.Key == key {
			return true
		}
	}
	return false
}
