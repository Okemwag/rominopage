package service

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"romino-backend/internal/identity/crypto"
	"romino-backend/internal/identity/models"
	"romino-backend/internal/identity/repository"
)

var (
	ErrInvalidCredentials       = errors.New("invalid credentials")
	ErrTenantAlreadyExists     = errors.New("tenant already exists")
	ErrTenantProvisioningDenied = errors.New("tenant provisioning denied")
)

type AuthService struct {
	db    *pgxpool.Pool
	user  repository.UserRepository
	oauth repository.OAuthRepository
}

func NewAuthService(db *pgxpool.Pool) *AuthService {
	return &AuthService{
		db:    db,
		user:  repository.NewPGUserRepository(db),
		oauth: repository.NewPGOAuthRepository(db),
	}
}

type SignupResult struct {
	UserID   uuid.UUID
	TenantID uuid.UUID
	Email    string
	Name     string
	Role     string
}

func (s *AuthService) SignupWithPassword(
	ctx context.Context,
	tenantSlug, name, email, password string,
) (*SignupResult, error) {
	hash, err := crypto.HashPassword(password)
	if err != nil {
		return nil, err
	}

	rec, err := s.user.CreateInitialOwner(ctx, tenantSlug, name, email, hash)
	if err != nil {
		if errors.Is(err, repository.ErrTenantExists) {
			return nil, ErrTenantAlreadyExists
		}
		return nil, err
	}
	if err := s.ensureMembership(ctx, rec.TenantID, rec.ID, rec.Role); err != nil {
		return nil, err
	}

	return &SignupResult{
		UserID:   rec.ID,
		TenantID: rec.TenantID,
		Email:    rec.Email,
		Name:     rec.Name,
		Role:     rec.Role,
	}, nil
}

type LoginResult struct {
	SessionID uuid.UUID
	UserID    uuid.UUID
	TenantID  uuid.UUID
	Email     string
	Name      string
	Role      string
	ExpiresAt time.Time
}

// LoginOrSignupWithGoogle logs a user in with Google OAuth, creating a tenant
// and user record on first login for a given email.
func (s *AuthService) LoginOrSignupWithGoogle(
	ctx context.Context,
	tenantSlug, email, providerUserID, userAgent, ip string,
) (*LoginResult, error) {
	// Try to find existing user first.
	rec, err := s.user.FindByEmail(ctx, tenantSlug, email)
	if err != nil {
		if !errors.Is(err, repository.ErrUserNotFound) {
			return nil, err
		}
		// Only allow Google to bootstrap a brand-new tenant. Existing tenants
		// must onboard users explicitly rather than taking ownership by domain.
		created, err := s.user.CreateInitialOwner(ctx, tenantSlug, email, email, nil)
		if err != nil {
			if errors.Is(err, repository.ErrTenantExists) {
				return nil, ErrTenantProvisioningDenied
			}
			return nil, err
		}
		rec = created
	}
	if err := s.ensureMembership(ctx, rec.TenantID, rec.ID, rec.Role); err != nil {
		return nil, err
	}

	if _, err := s.oauth.CreateOrUpdate(ctx, rec.ID, models.OAuthProviderGoogle, providerUserID, email); err != nil {
		return nil, err
	}

	sessionID := uuid.New()
	expiresAt := time.Now().Add(15 * time.Minute)

	const q = `
INSERT INTO sessions (id, user_id, tenant_id, user_agent, ip_address, created_at, expires_at)
VALUES ($1, $2, $3, $4, NULLIF($5, ''), NOW(), $6)
`
	if _, err := s.db.Exec(ctx, q, sessionID, rec.ID, rec.TenantID, userAgent, ip, expiresAt); err != nil {
		return nil, err
	}

	return &LoginResult{
		SessionID: sessionID,
		UserID:    rec.ID,
		TenantID:  rec.TenantID,
		Email:     rec.Email,
		Name:      rec.Name,
		Role:      rec.Role,
		ExpiresAt: expiresAt,
	}, nil
}

func (s *AuthService) LoginWithPassword(
	ctx context.Context,
	tenantSlug, email, password, userAgent, ip string,
) (*LoginResult, error) {
	rec, err := s.user.FindByEmail(ctx, tenantSlug, email)
	if err != nil {
		if errors.Is(err, repository.ErrUserNotFound) {
			return nil, ErrInvalidCredentials
		}
		return nil, err
	}

	if !crypto.VerifyPassword(rec.PasswordHash, password) {
		return nil, ErrInvalidCredentials
	}
	if err := s.ensureMembership(ctx, rec.TenantID, rec.ID, rec.Role); err != nil {
		return nil, err
	}

	sessionID := uuid.New()
	expiresAt := time.Now().Add(15 * time.Minute)

	const q = `
INSERT INTO sessions (id, user_id, tenant_id, user_agent, ip_address, created_at, expires_at)
VALUES ($1, $2, $3, $4, NULLIF($5, ''), NOW(), $6)
`
	if _, err := s.db.Exec(ctx, q, sessionID, rec.ID, rec.TenantID, userAgent, ip, expiresAt); err != nil {
		return nil, err
	}

	return &LoginResult{
		SessionID: sessionID,
		UserID:    rec.ID,
		TenantID:  rec.TenantID,
		Email:     rec.Email,
		Name:      rec.Name,
		Role:      rec.Role,
		ExpiresAt: expiresAt,
	}, nil
}

// DeriveTenantSlugFromEmail is a helper that maps an email address to a
// tenant slug using the domain portion. It is intentionally simple for the
// initial implementation and can be replaced once explicit onboarding flows
// exist.
func DeriveTenantSlugFromEmail(email string) string {
	for i := 0; i < len(email); i++ {
		if email[i] == '@' && i+1 < len(email) {
			return email[i+1:]
		}
	}
	return "default"
}

func (s *AuthService) ensureMembership(ctx context.Context, tenantID, userID uuid.UUID, role string) error {
	const q = `
INSERT INTO memberships (id, tenant_id, user_id, role)
VALUES ($1, $2, $3, $4)
ON CONFLICT (tenant_id, user_id) DO UPDATE SET role = EXCLUDED.role
`
	_, err := s.db.Exec(ctx, q, uuid.New(), tenantID, userID, role)
	return err
}
