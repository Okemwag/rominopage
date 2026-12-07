package database

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ErrMissingTenant is returned when a tenant transaction is requested without
// an organization.
var ErrMissingTenant = errors.New("database: tenant transaction requires an organization ID")

// ErrMissingUser is returned when a user transaction is requested without a user.
var ErrMissingUser = errors.New("database: user transaction requires a user ID")

// Beginner is satisfied by *pgxpool.Pool and pgx.Tx.
type Beginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

type userKey struct{}

// WithUser records the authenticated user so every transaction opened from
// this context sets app.user_id for row-level security.
func WithUser(ctx context.Context, userID uuid.UUID) context.Context {
	return context.WithValue(ctx, userKey{}, userID)
}

// UserFromContext returns the authenticated user, if any.
func UserFromContext(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(userKey{}).(uuid.UUID)
	return id, ok && id != uuid.Nil
}

// InTenantTx runs fn in a transaction whose row-level-security context is the
// given organization, plus the authenticated user from ctx when present
// (SPEC §5). Settings are transaction-local, so they cannot leak to the next
// user of a pooled connection. Callers must already have verified that the
// actor may act for this organization.
func InTenantTx(ctx context.Context, db Beginner, organizationID uuid.UUID, fn func(pgx.Tx) error) error {
	if organizationID == uuid.Nil {
		return ErrMissingTenant
	}
	user, _ := UserFromContext(ctx)
	return inScopedTx(ctx, db, organizationID, user, fn)
}

// InUserTx runs fn with only app.user_id set: for a user's own identity data
// and their membership list, before any organization is selected.
func InUserTx(ctx context.Context, db Beginner, userID uuid.UUID, fn func(pgx.Tx) error) error {
	if userID == uuid.Nil {
		return ErrMissingUser
	}
	return inScopedTx(ctx, db, uuid.Nil, userID, fn)
}

// InTx runs fn with no RLS context. Only definer-function lookups and global
// tables are visible.
func InTx(ctx context.Context, db Beginner, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, db, fn)
}

func inScopedTx(ctx context.Context, db Beginner, org, user uuid.UUID, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx,
			"SELECT set_config('app.organization_id', $1, true), set_config('app.user_id', $2, true)",
			idOrEmpty(org), idOrEmpty(user),
		); err != nil {
			return fmt.Errorf("set row-level security context: %w", err)
		}
		return fn(tx)
	})
}

func idOrEmpty(id uuid.UUID) string {
	if id == uuid.Nil {
		return ""
	}
	return id.String()
}
