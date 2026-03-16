package models

import (
	"time"

	"github.com/google/uuid"
)

type OAuthProvider string

const (
	OAuthProviderGoogle OAuthProvider = "google"
)

type OAuthAccount struct {
	ID               uuid.UUID
	UserID           uuid.UUID
	Provider         OAuthProvider
	ProviderUserID   string
	Email            string
	AccessToken      []byte
	RefreshToken     []byte
	ExpiresAt        *time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

