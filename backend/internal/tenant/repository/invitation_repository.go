package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"romino-backend/internal/tenant/models"
)

type InvitationRepository interface {
	Create(ctx context.Context, inv models.Invitation) (*models.Invitation, error)
	FindByToken(ctx context.Context, token string) (*models.Invitation, error)
	MarkAccepted(ctx context.Context, id uuid.UUID) error
}

type PGInvitationRepository struct {
	db *pgxpool.Pool
}

func NewPGInvitationRepository(db *pgxpool.Pool) *PGInvitationRepository {
	return &PGInvitationRepository{db: db}
}

func (r *PGInvitationRepository) Create(ctx context.Context, inv models.Invitation) (*models.Invitation, error) {
	const q = `
INSERT INTO invitations (id, tenant_id, email, role, token, status, invited_by)
VALUES ($1, $2, lower($3), $4, $5, $6, $7)
RETURNING created_at
`
	inv.ID = uuid.New()
	inv.Status = models.InvitationStatusPending
	row := r.db.QueryRow(ctx, q, inv.ID, inv.TenantID, inv.Email, inv.Role, inv.Token, inv.Status, inv.InvitedBy)
	if err := row.Scan(&inv.CreatedAt); err != nil {
		return nil, err
	}
	return &inv, nil
}

func (r *PGInvitationRepository) FindByToken(ctx context.Context, token string) (*models.Invitation, error) {
	const q = `
SELECT id, tenant_id, email, role, token, status, invited_by, created_at, accepted_at
FROM invitations
WHERE token = $1
`
	row := r.db.QueryRow(ctx, q, token)
	var inv models.Invitation
	if err := row.Scan(
		&inv.ID,
		&inv.TenantID,
		&inv.Email,
		&inv.Role,
		&inv.Token,
		&inv.Status,
		&inv.InvitedBy,
		&inv.CreatedAt,
		&inv.AcceptedAt,
	); err != nil {
		return nil, err
	}
	return &inv, nil
}

func (r *PGInvitationRepository) MarkAccepted(ctx context.Context, id uuid.UUID) error {
	const q = `
UPDATE invitations
SET status = 'accepted', accepted_at = NOW()
WHERE id = $1
`
	_, err := r.db.Exec(ctx, q, id)
	return err
}

