package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type SessionRecord struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	TenantID  uuid.UUID
	UserAgent string
	IPAddress *string
	CreatedAt time.Time
	ExpiresAt time.Time
	RevokedAt *time.Time
}

type SessionRepository interface {
	ListByUser(ctx context.Context, userID uuid.UUID) ([]SessionRecord, error)
	Revoke(ctx context.Context, userID, sessionID uuid.UUID) error
	RevokeAllExcept(ctx context.Context, userID, keepID uuid.UUID) error
}

type PGSessionRepository struct {
	db *pgxpool.Pool
}

func NewPGSessionRepository(db *pgxpool.Pool) *PGSessionRepository {
	return &PGSessionRepository{db: db}
}

func (r *PGSessionRepository) ListByUser(ctx context.Context, userID uuid.UUID) ([]SessionRecord, error) {
	const q = `
SELECT id, user_id, tenant_id, user_agent, ip_address, created_at, expires_at, revoked_at
FROM sessions
WHERE user_id = $1
ORDER BY created_at DESC
`
	rows, err := r.db.Query(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []SessionRecord
	for rows.Next() {
		var rec SessionRecord
		if err := rows.Scan(
			&rec.ID,
			&rec.UserID,
			&rec.TenantID,
			&rec.UserAgent,
			&rec.IPAddress,
			&rec.CreatedAt,
			&rec.ExpiresAt,
			&rec.RevokedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (r *PGSessionRepository) Revoke(ctx context.Context, userID, sessionID uuid.UUID) error {
	const q = `
UPDATE sessions
SET revoked_at = NOW()
WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL
`
	_, err := r.db.Exec(ctx, q, sessionID, userID)
	return err
}

func (r *PGSessionRepository) RevokeAllExcept(ctx context.Context, userID, keepID uuid.UUID) error {
	const q = `
UPDATE sessions
SET revoked_at = NOW()
WHERE user_id = $1 AND id <> $2 AND revoked_at IS NULL
`
	_, err := r.db.Exec(ctx, q, userID, keepID)
	return err
}

