package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"romino-backend/internal/tenant/models"
)

type MembershipRepository interface {
	ListByTenant(ctx context.Context, tenantID uuid.UUID) ([]models.Membership, error)
	UpsertOwner(ctx context.Context, tenantID, userID uuid.UUID) error
	UpsertWithRole(ctx context.Context, tenantID, userID uuid.UUID, role models.MembershipRole) error
	UpdateRole(ctx context.Context, tenantID, userID uuid.UUID, role models.MembershipRole) error
}

type PGMembershipRepository struct {
	db *pgxpool.Pool
}

func NewPGMembershipRepository(db *pgxpool.Pool) *PGMembershipRepository {
	return &PGMembershipRepository{db: db}
}

func (r *PGMembershipRepository) ListByTenant(ctx context.Context, tenantID uuid.UUID) ([]models.Membership, error) {
	const q = `
SELECT id, tenant_id, user_id, role, invited_by, created_at
FROM memberships
WHERE tenant_id = $1
ORDER BY created_at ASC
`
	rows, err := r.db.Query(ctx, q, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.Membership
	for rows.Next() {
		var m models.Membership
		if err := rows.Scan(&m.ID, &m.TenantID, &m.UserID, &m.Role, &m.InvitedBy, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// UpsertOwner ensures the given user has an owner membership for the tenant.
func (r *PGMembershipRepository) UpsertOwner(ctx context.Context, tenantID, userID uuid.UUID) error {
	const q = `
INSERT INTO memberships (id, tenant_id, user_id, role)
VALUES ($1, $2, $3, 'owner')
ON CONFLICT (tenant_id, user_id) DO UPDATE SET role = EXCLUDED.role
`
	_, err := r.db.Exec(ctx, q, uuid.New(), tenantID, userID)
	return err
}

func (r *PGMembershipRepository) UpsertWithRole(ctx context.Context, tenantID, userID uuid.UUID, role models.MembershipRole) error {
	const q = `
INSERT INTO memberships (id, tenant_id, user_id, role)
VALUES ($1, $2, $3, $4)
ON CONFLICT (tenant_id, user_id) DO UPDATE SET role = EXCLUDED.role
`
	_, err := r.db.Exec(ctx, q, uuid.New(), tenantID, userID, role)
	return err
}

func (r *PGMembershipRepository) UpdateRole(ctx context.Context, tenantID, userID uuid.UUID, role models.MembershipRole) error {
	const q = `
UPDATE memberships
SET role = $3
WHERE tenant_id = $1 AND user_id = $2
`
	_, err := r.db.Exec(ctx, q, tenantID, userID, role)
	return err
}


