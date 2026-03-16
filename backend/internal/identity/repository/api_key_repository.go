package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type APIKeyRecord struct {
	ID         uuid.UUID
	TenantID   uuid.UUID
	Name       string
	Prefix     string
	SecretHash []byte
	LastUsedAt *string
	CreatedAt  string
	RevokedAt  *string
}

type APIKeyRepository interface {
	Create(ctx context.Context, tenantID uuid.UUID, name, prefix string, secretHash []byte) (*APIKeyRecord, error)
	ListByTenant(ctx context.Context, tenantID uuid.UUID) ([]APIKeyRecord, error)
	Revoke(ctx context.Context, tenantID, keyID uuid.UUID) error
	FindActiveByPrefix(ctx context.Context, prefix string) (*APIKeyRecord, error)
	MarkUsed(ctx context.Context, id uuid.UUID) error
}

type PGAPIKeyRepository struct {
	db *pgxpool.Pool
}

func NewPGAPIKeyRepository(db *pgxpool.Pool) *PGAPIKeyRepository {
	return &PGAPIKeyRepository{db: db}
}

func (r *PGAPIKeyRepository) Create(
	ctx context.Context,
	tenantID uuid.UUID,
	name, prefix string,
	secretHash []byte,
) (*APIKeyRecord, error) {
	const q = `
INSERT INTO api_keys (id, tenant_id, name, prefix, secret_hash)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, tenant_id, name, prefix, secret_hash, last_used_at, created_at, revoked_at
`
	id := uuid.New()
	row := r.db.QueryRow(ctx, q, id, tenantID, name, prefix, secretHash)
	var rec APIKeyRecord
	if err := row.Scan(
		&rec.ID,
		&rec.TenantID,
		&rec.Name,
		&rec.Prefix,
		&rec.SecretHash,
		&rec.LastUsedAt,
		&rec.CreatedAt,
		&rec.RevokedAt,
	); err != nil {
		return nil, err
	}
	return &rec, nil
}

func (r *PGAPIKeyRepository) ListByTenant(ctx context.Context, tenantID uuid.UUID) ([]APIKeyRecord, error) {
	const q = `
SELECT id, tenant_id, name, prefix, secret_hash, last_used_at, created_at, revoked_at
FROM api_keys
WHERE tenant_id = $1
ORDER BY created_at DESC
`
	rows, err := r.db.Query(ctx, q, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []APIKeyRecord
	for rows.Next() {
		var rec APIKeyRecord
		if err := rows.Scan(
			&rec.ID,
			&rec.TenantID,
			&rec.Name,
			&rec.Prefix,
			&rec.SecretHash,
			&rec.LastUsedAt,
			&rec.CreatedAt,
			&rec.RevokedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (r *PGAPIKeyRepository) Revoke(ctx context.Context, tenantID, keyID uuid.UUID) error {
	const q = `
UPDATE api_keys
SET revoked_at = NOW()
WHERE id = $1 AND tenant_id = $2 AND revoked_at IS NULL
`
	_, err := r.db.Exec(ctx, q, keyID, tenantID)
	return err
}

func (r *PGAPIKeyRepository) FindActiveByPrefix(ctx context.Context, prefix string) (*APIKeyRecord, error) {
	const q = `
SELECT id, tenant_id, name, prefix, secret_hash, last_used_at, created_at, revoked_at
FROM api_keys
WHERE prefix = $1 AND revoked_at IS NULL
`
	row := r.db.QueryRow(ctx, q, prefix)
	var rec APIKeyRecord
	if err := row.Scan(
		&rec.ID,
		&rec.TenantID,
		&rec.Name,
		&rec.Prefix,
		&rec.SecretHash,
		&rec.LastUsedAt,
		&rec.CreatedAt,
		&rec.RevokedAt,
	); err != nil {
		return nil, err
	}
	return &rec, nil
}

func (r *PGAPIKeyRepository) MarkUsed(ctx context.Context, id uuid.UUID) error {
	const q = `
UPDATE api_keys
SET last_used_at = NOW()
WHERE id = $1
`
	_, err := r.db.Exec(ctx, q, id)
	return err
}

