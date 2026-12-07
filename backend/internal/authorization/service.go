package authorization

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/Okemwag/rominopage/backend/db/generated/authorizationdb"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// Resolve loads the user's active membership and grants in an organization.
func (s *Service) Resolve(ctx context.Context, orgID, userID uuid.UUID) (Principal, error) {
	var p Principal
	ctx = database.WithUser(ctx, userID)
	err := database.InTenantTx(ctx, s.pool, orgID, func(tx pgx.Tx) error {
		rows, err := authorizationdb.New(tx).LoadGrants(ctx, authorizationdb.LoadGrantsParams{OrganizationID: orgID, UserID: userID})
		if err != nil {
			return fmt.Errorf("load grants: %w", err)
		}
		if len(rows) == 0 || rows[0].MembershipStatus != "active" {
			return ErrNotMember
		}
		grants := map[string]Scope{}
		for _, r := range rows {
			if r.PermissionCode.Valid {
				grants[r.PermissionCode.String] = Scope(r.Scope.String)
			}
		}
		p = NewPrincipal(userID, orgID, rows[0].MembershipID, rows[0].RoleKey, grants)
		return nil
	})
	return p, err
}

// SeedSystemRoles creates the default roles inside the caller's tenant
// transaction and returns their IDs by key.
func SeedSystemRoles(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) (map[string]uuid.UUID, error) {
	q := authorizationdb.New(tx)
	out := map[string]uuid.UUID{}
	for _, role := range SystemRoles() {
		id := ids.New()
		if err := q.InsertRole(ctx, authorizationdb.InsertRoleParams{
			ID: id, OrganizationID: orgID, Key: role.Key, Name: role.Name, Description: role.Description, IsSystem: true,
		}); err != nil {
			return nil, fmt.Errorf("insert role %s: %w", role.Key, err)
		}
		codes := make([]string, 0, len(role.Grants))
		for c := range role.Grants {
			codes = append(codes, c)
		}
		sort.Strings(codes)
		scopes := make([]string, len(codes))
		for i, c := range codes {
			scopes[i] = string(role.Grants[c])
		}
		if err := q.InsertRoleGrants(ctx, authorizationdb.InsertRoleGrantsParams{
			OrganizationID: orgID, RoleID: id, Codes: codes, Scopes: scopes,
		}); err != nil {
			return nil, fmt.Errorf("grant role %s: %w", role.Key, err)
		}
		out[role.Key] = id
	}
	return out, nil
}

// Role is the API view of a role.
type Role struct {
	ID          uuid.UUID        `json:"id"`
	Key         string           `json:"key"`
	Name        string           `json:"name"`
	Description string           `json:"description"`
	IsSystem    bool             `json:"is_system"`
	Grants      map[string]Scope `json:"grants"`
}

func (s *Service) ListRoles(ctx context.Context, p Principal) ([]Role, error) {
	if err := p.Require(MemberRead); err != nil {
		return nil, err
	}
	var out []Role
	err := database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		rows, err := authorizationdb.New(tx).ListRoles(ctx, p.OrganizationID)
		if err != nil {
			return err
		}
		for _, r := range rows {
			role := Role{ID: r.ID, Key: r.Key, Name: r.Name, Description: r.Description, IsSystem: r.IsSystem, Grants: map[string]Scope{}}
			if err := json.Unmarshal(r.Grants, &role.Grants); err != nil {
				return fmt.Errorf("decode grants: %w", err)
			}
			out = append(out, role)
		}
		return nil
	})
	return out, err
}

type Permission struct {
	Code        string `json:"code"`
	Description string `json:"description"`
}

func (s *Service) ListPermissions(ctx context.Context, p Principal) ([]Permission, error) {
	if err := p.Require(MemberRead); err != nil {
		return nil, err
	}
	var out []Permission
	err := database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		rows, err := authorizationdb.New(tx).ListPermissionCatalog(ctx)
		for _, r := range rows {
			out = append(out, Permission{Code: r.Code, Description: r.Description})
		}
		return err
	})
	return out, err
}
