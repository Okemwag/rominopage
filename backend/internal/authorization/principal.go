package authorization

import (
	"context"

	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/google/uuid"
)

var (
	// ErrForbidden: the member lacks the permission (403 FORBIDDEN).
	ErrForbidden = apperr.Forbidden("You don't have permission to do this.")
	// ErrNotMember: no active membership. A 404 so the organization's
	// existence is not disclosed (T002).
	ErrNotMember = apperr.NotFound("Organization not found.")
)

// Principal is an authenticated user acting within one organization.
type Principal struct {
	UserID         uuid.UUID
	OrganizationID uuid.UUID
	MembershipID   uuid.UUID
	RoleKey        string
	grants         map[string]Scope
}

func NewPrincipal(userID, orgID, membershipID uuid.UUID, roleKey string, grants map[string]Scope) Principal {
	copied := make(map[string]Scope, len(grants))
	for k, v := range grants {
		copied[k] = v
	}
	return Principal{UserID: userID, OrganizationID: orgID, MembershipID: membershipID, RoleKey: roleKey, grants: copied}
}

// Can reports whether the principal holds permission at any scope.
func (p Principal) Can(permission string) bool {
	_, ok := p.grants[permission]
	return ok
}

// ScopeOf returns the record scope of a permission.
func (p Principal) ScopeOf(permission string) (Scope, bool) {
	s, ok := p.grants[permission]
	return s, ok
}

// Require returns ErrForbidden unless the principal holds permission.
func (p Principal) Require(permission string) error {
	if !p.Can(permission) {
		return ErrForbidden
	}
	return nil
}

// Permissions returns a copy of the grants, for the client's UI hints.
func (p Principal) Permissions() map[string]Scope {
	out := make(map[string]Scope, len(p.grants))
	for k, v := range p.grants {
		out[k] = v
	}
	return out
}

type principalKey struct{}

func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

// PrincipalFrom returns the principal set by the membership middleware.
func PrincipalFrom(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}

// RoleSystem marks the principal integrations and public forms act as.
const RoleSystem = "system"

// SystemPrincipal acts for integrations and public forms (ADR 0007): every
// permission at "all" scope and no membership. Writes that record an actor
// store NULL for it.
func SystemPrincipal(orgID uuid.UUID) Principal {
	return NewPrincipal(uuid.Nil, orgID, uuid.Nil, RoleSystem, grant(ScopeAll, AllPermissions()...))
}

// IsSystem reports whether the principal is SystemPrincipal.
func (p Principal) IsSystem() bool { return p.MembershipID == uuid.Nil }

// Actor is the membership to record as the actor, NULL for the system.
func (p Principal) Actor() uuid.NullUUID {
	return uuid.NullUUID{UUID: p.MembershipID, Valid: p.MembershipID != uuid.Nil}
}
