package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"romino-backend/internal/identity/models"
)

type OAuthRepository interface {
	FindByProviderUser(ctx context.Context, provider models.OAuthProvider, providerUserID string) (*models.OAuthAccount, error)
	CreateOrUpdate(
		ctx context.Context,
		userID uuid.UUID,
		provider models.OAuthProvider,
		providerUserID, email string,
	) (*models.OAuthAccount, error)
}

type PGOAuthRepository struct {
	db *pgxpool.Pool
}

func NewPGOAuthRepository(db *pgxpool.Pool) *PGOAuthRepository {
	return &PGOAuthRepository{db: db}
}

func (r *PGOAuthRepository) FindByProviderUser(
	ctx context.Context,
	provider models.OAuthProvider,
	providerUserID string,
) (*models.OAuthAccount, error) {
	const q = `
SELECT id, user_id, provider, provider_user_id, email, access_token, refresh_token, expires_at, created_at, updated_at
FROM oauth_accounts
WHERE provider = $1 AND provider_user_id = $2
`
	row := r.db.QueryRow(ctx, q, string(provider), providerUserID)
	var acc models.OAuthAccount
	if err := row.Scan(
		&acc.ID,
		&acc.UserID,
		&acc.Provider,
		&acc.ProviderUserID,
		&acc.Email,
		&acc.AccessToken,
		&acc.RefreshToken,
		&acc.ExpiresAt,
		&acc.CreatedAt,
		&acc.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return &acc, nil
}

func (r *PGOAuthRepository) CreateOrUpdate(
	ctx context.Context,
	userID uuid.UUID,
	provider models.OAuthProvider,
	providerUserID, email string,
) (*models.OAuthAccount, error) {
	const q = `
INSERT INTO oauth_accounts (id, user_id, provider, provider_user_id, email)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (provider, provider_user_id) DO UPDATE
SET user_id = EXCLUDED.user_id,
    email = EXCLUDED.email,
    updated_at = NOW()
RETURNING id, user_id, provider, provider_user_id, email, access_token, refresh_token, expires_at, created_at, updated_at
`
	accID := uuid.New()
	row := r.db.QueryRow(ctx, q, accID, userID, string(provider), providerUserID, email)
	var acc models.OAuthAccount
	if err := row.Scan(
		&acc.ID,
		&acc.UserID,
		&acc.Provider,
		&acc.ProviderUserID,
		&acc.Email,
		&acc.AccessToken,
		&acc.RefreshToken,
		&acc.ExpiresAt,
		&acc.CreatedAt,
		&acc.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return &acc, nil
}

