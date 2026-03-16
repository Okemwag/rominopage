package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrUserNotFound = errors.New("user not found")
)

// UserRecord is a storage-focused representation.
type UserRecord struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	Email       string
	Name        string
	Role        string
	PasswordHash []byte
	IsVerified  bool
}

type UserRepository interface {
	FindByEmail(ctx context.Context, tenantSlug, email string) (*UserRecord, error)
	CreateWithPassword(ctx context.Context, tenantSlug, name, email, role string, passwordHash []byte) (*UserRecord, error)
}

type PGUserRepository struct {
	db *pgxpool.Pool
}

func NewPGUserRepository(db *pgxpool.Pool) *PGUserRepository {
	return &PGUserRepository{db: db}
}

func (r *PGUserRepository) FindByEmail(ctx context.Context, tenantSlug, email string) (*UserRecord, error) {
	const q = `
SELECT u.id, u.tenant_id, u.email, u.name, u.role, u.password_hash, u.is_verified
FROM users u
JOIN tenants t ON t.id = u.tenant_id
WHERE t.slug = lower($1) AND lower(u.email) = lower($2)
`
	row := r.db.QueryRow(ctx, q, tenantSlug, email)
	var rec UserRecord
	if err := row.Scan(&rec.ID, &rec.TenantID, &rec.Email, &rec.Name, &rec.Role, &rec.PasswordHash, &rec.IsVerified); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	return &rec, nil
}

func (r *PGUserRepository) CreateWithPassword(
	ctx context.Context,
	tenantSlug, name, email, role string,
	passwordHash []byte,
) (*UserRecord, error) {
	const q = `
WITH tenant AS (
    INSERT INTO tenants (id, name, slug)
    VALUES ($1, $2, lower($3))
    ON CONFLICT (slug) DO UPDATE SET name = EXCLUDED.name
    RETURNING id
)
INSERT INTO users (id, tenant_id, email, name, role, password_hash, is_verified)
VALUES ($4, (SELECT id FROM tenant), lower($5), $6, $7, $8, FALSE)
RETURNING id, tenant_id, email, name, role, password_hash, is_verified
`
	tenantID := uuid.New()
	userID := uuid.New()
	row := r.db.QueryRow(ctx, q,
		tenantID, name, tenantSlug,
		userID, email, name, role, passwordHash,
	)
	var rec UserRecord
	if err := row.Scan(&rec.ID, &rec.TenantID, &rec.Email, &rec.Name, &rec.Role, &rec.PasswordHash, &rec.IsVerified); err != nil {
		return nil, err
	}
	return &rec, nil
}


