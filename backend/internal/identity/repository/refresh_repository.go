package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type RefreshTokenRecord struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	TenantID  uuid.UUID
	SessionID uuid.UUID
	TokenHash []byte
	CreatedAt time.Time
	ExpiresAt time.Time
	RevokedAt *time.Time
}

type RefreshTokenRepository interface {
	Create(ctx context.Context, userID, tenantID, sessionID uuid.UUID, tokenHash []byte, expiresAt time.Time) (*RefreshTokenRecord, error)
	FindActiveByHash(ctx context.Context, tokenHash []byte) (*RefreshTokenRecord, error)
	Revoke(ctx context.Context, id uuid.UUID) error
}

type PGRefreshTokenRepository struct {
	db *pgxpool.Pool
}

func NewPGRefreshTokenRepository(db *pgxpool.Pool) *PGRefreshTokenRepository {
	return &PGRefreshTokenRepository{db: db}
}

func (r *PGRefreshTokenRepository) Create(
	ctx context.Context,
	userID, tenantID, sessionID uuid.UUID,
	tokenHash []byte,
	expiresAt time.Time,
) (*RefreshTokenRecord, error) {
	const q = `
INSERT INTO refresh_tokens (id, user_id, tenant_id, session_id, token_hash, expires_at)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, user_id, tenant_id, session_id, token_hash, created_at, expires_at, revoked_at
`
	id := uuid.New()
	row := r.db.QueryRow(ctx, q, id, userID, tenantID, sessionID, tokenHash, expiresAt)
	var rec RefreshTokenRecord
	if err := row.Scan(
		&rec.ID,
		&rec.UserID,
		&rec.TenantID,
		&rec.SessionID,
		&rec.TokenHash,
		&rec.CreatedAt,
		&rec.ExpiresAt,
		&rec.RevokedAt,
	); err != nil {
		return nil, err
	}
	return &rec, nil
}

func (r *PGRefreshTokenRepository) FindActiveByHash(ctx context.Context, tokenHash []byte) (*RefreshTokenRecord, error) {
	const q = `
SELECT id, user_id, tenant_id, session_id, token_hash, created_at, expires_at, revoked_at
FROM refresh_tokens
WHERE token_hash = $1 AND revoked_at IS NULL AND expires_at > NOW()
`
	row := r.db.QueryRow(ctx, q, tokenHash)
	var rec RefreshTokenRecord
	if err := row.Scan(
		&rec.ID,
		&rec.UserID,
		&rec.TenantID,
		&rec.SessionID,
		&rec.TokenHash,
		&rec.CreatedAt,
		&rec.ExpiresAt,
		&rec.RevokedAt,
	); err != nil {
		return nil, err
	}
	return &rec, nil
}

func (r *PGRefreshTokenRepository) Revoke(ctx context.Context, id uuid.UUID) error {
	const q = `
UPDATE refresh_tokens
SET revoked_at = NOW()
WHERE id = $1 AND revoked_at IS NULL
`
	_, err := r.db.Exec(ctx, q, id)
	return err
}

