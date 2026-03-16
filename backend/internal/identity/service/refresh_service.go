package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"romino-backend/internal/identity/repository"
)

type RefreshService struct {
	db   *pgxpool.Pool
	repo repository.RefreshTokenRepository
}

func NewRefreshService(db *pgxpool.Pool) *RefreshService {
	return &RefreshService{
		db:   db,
		repo: repository.NewPGRefreshTokenRepository(db),
	}
}

func (s *RefreshService) Issue(
	ctx context.Context,
	userID, tenantID, sessionID uuid.UUID,
) (string, error) {
	raw, hash, err := generateRefreshToken()
	if err != nil {
		return "", err
	}
	expiresAt := time.Now().Add(30 * 24 * time.Hour)
	if _, err := s.repo.Create(ctx, userID, tenantID, sessionID, hash, expiresAt); err != nil {
		return "", err
	}
	return raw, nil
}

type RefreshResult struct {
	SessionID uuid.UUID
	UserID    uuid.UUID
	TenantID  uuid.UUID
	ExpiresAt time.Time
}

func (s *RefreshService) Refresh(ctx context.Context, rawToken string) (*RefreshResult, error) {
	if rawToken == "" {
		return nil, fmt.Errorf("missing token")
	}
	hash := hashRefreshToken(rawToken)
	rec, err := s.repo.FindActiveByHash(ctx, hash)
	if err != nil {
		return nil, err
	}

	// For now reuse existing session; rotate refresh token.
	if err := s.repo.Revoke(ctx, rec.ID); err != nil {
		return nil, err
	}

	_, err = s.Issue(ctx, rec.UserID, rec.TenantID, rec.SessionID)
	if err != nil {
		return nil, err
	}

	return &RefreshResult{
		SessionID: rec.SessionID,
		UserID:    rec.UserID,
		TenantID:  rec.TenantID,
		ExpiresAt: rec.ExpiresAt,
	}, nil
}

func generateRefreshToken() (string, []byte, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", nil, err
	}
	raw := hex.EncodeToString(buf)
	return raw, hashRefreshToken(raw), nil
}

func hashRefreshToken(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}

