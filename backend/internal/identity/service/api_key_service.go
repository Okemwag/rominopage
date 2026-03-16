package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"romino-backend/internal/identity/repository"
)

type APIKeyService struct {
	db      *pgxpool.Pool
	repo    repository.APIKeyRepository
	primary []byte
	legacy  [][]byte
}

func NewAPIKeyService(db *pgxpool.Pool, primary string, legacySecrets []string) *APIKeyService {
	var legacy [][]byte
	for _, s := range legacySecrets {
		if s == "" {
			continue
		}
		legacy = append(legacy, []byte(s))
	}
	return &APIKeyService{
		db:      db,
		repo:    repository.NewPGAPIKeyRepository(db),
		primary: []byte(primary),
		legacy:  legacy,
	}
}

type CreatedAPIKey struct {
	ID       uuid.UUID
	Name     string
	Prefix   string
	FullKey  string
}

func (s *APIKeyService) CreateKey(
	ctx context.Context,
	tenantID uuid.UUID,
	name string,
) (*CreatedAPIKey, error) {
	prefix, secretPart, err := generateKeyParts()
	if err != nil {
		return nil, err
	}

	fullKey := fmt.Sprintf("rom_live_%s_%s", prefix, secretPart)
	secretHash := s.hash(fullKey)

	rec, err := s.repo.Create(ctx, tenantID, name, prefix, secretHash)
	if err != nil {
		return nil, err
	}

	return &CreatedAPIKey{
		ID:      rec.ID,
		Name:    rec.Name,
		Prefix:  rec.Prefix,
		FullKey: fullKey,
	}, nil
}

func (s *APIKeyService) ListKeys(ctx context.Context, tenantID uuid.UUID) ([]repository.APIKeyRecord, error) {
	return s.repo.ListByTenant(ctx, tenantID)
}

func (s *APIKeyService) RevokeKey(ctx context.Context, tenantID, keyID uuid.UUID) error {
	return s.repo.Revoke(ctx, tenantID, keyID)
}

// Verify returns the tenant for a given full API key if valid.
func (s *APIKeyService) Verify(
	ctx context.Context,
	fullKey string,
) (*repository.APIKeyRecord, error) {
	prefix, err := extractPrefix(fullKey)
	if err != nil {
		return nil, err
	}

	rec, err := s.repo.FindActiveByPrefix(ctx, prefix)
	if err != nil {
		return nil, err
	}

	hashed := s.hash(fullKey)
	if hmac.Equal(rec.SecretHash, hashed) {
		_ = s.repo.MarkUsed(ctx, rec.ID)
		return rec, nil
	}

	// try legacy secrets
	for _, secret := range s.legacy {
		mac := hmac.New(sha256.New, secret)
		mac.Write([]byte(fullKey))
		if hmac.Equal(rec.SecretHash, mac.Sum(nil)) {
			_ = s.repo.MarkUsed(ctx, rec.ID)
			return rec, nil
		}
	}

	return nil, fmt.Errorf("invalid key")
}

func (s *APIKeyService) hash(fullKey string) []byte {
	mac := hmac.New(sha256.New, s.primary)
	mac.Write([]byte(fullKey))
	return mac.Sum(nil)
}

func generateKeyParts() (string, string, error) {
	prefixBytes := make([]byte, 6)
	secretBytes := make([]byte, 24)
	if _, err := rand.Read(prefixBytes); err != nil {
		return "", "", err
	}
	if _, err := rand.Read(secretBytes); err != nil {
		return "", "", err
	}
	return hex.EncodeToString(prefixBytes), hex.EncodeToString(secretBytes), nil
}

func extractPrefix(fullKey string) (string, error) {
	if !strings.HasPrefix(fullKey, "rom_live_") {
		return "", fmt.Errorf("invalid key format")
	}
	parts := strings.Split(fullKey, "_")
	if len(parts) != 3 {
		return "", fmt.Errorf("invalid key format")
	}
	return parts[1], nil
}

