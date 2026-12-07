// Package identity owns users, passwords and sessions (M01; SPEC §6, §12;
// B§7.1, B§30.1–§30.2). Web clients authenticate with an HttpOnly session
// cookie; API clients may send the same opaque token as a Bearer token.
// Only SHA-256 hashes of tokens are stored.
package identity

import (
	"context"
	"net/http"
	"time"

	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/google/uuid"
)

const SessionCookieName = "sf_session"

type User struct {
	ID              uuid.UUID  `json:"id"`
	Email           string     `json:"email"`
	FullName        string     `json:"full_name"`
	EmailVerifiedAt *time.Time `json:"email_verified_at"`
	MFAEnabled      bool       `json:"mfa_enabled"`
	Status          string     `json:"status"`
	CreatedAt       time.Time  `json:"created_at"`
}

type Session struct {
	ID         uuid.UUID `json:"id"`
	UserAgent  string    `json:"user_agent"`
	IPAddress  string    `json:"ip_address,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	Current    bool      `json:"current"`
}

// Authenticated is the identity attached to a request.
type Authenticated struct {
	UserID    uuid.UUID
	SessionID uuid.UUID
	ViaCookie bool
}

// MaxCodeSends caps emails per sign-in challenge (the first send plus resends).
const MaxCodeSends = 5

var (
	ErrInvalidCredentials = apperr.Unauthenticated("Invalid email or password.")
	ErrEmailTaken         = apperr.Conflict("An account with this email already exists. Sign in instead.")
	ErrAccountDisabled    = apperr.New(http.StatusForbidden, "FORBIDDEN", "This account is suspended. Contact your administrator.")
	ErrSessionNotFound    = apperr.NotFound("Session not found.")
	ErrUnauthenticated    = apperr.Unauthenticated("Sign in to continue.")
	ErrTooManyAttempts    = apperr.New(http.StatusTooManyRequests, "RATE_LIMIT_EXCEEDED", "Too many sign-in attempts. Wait a few minutes and try again.")
	ErrTooSoon            = apperr.New(http.StatusTooManyRequests, "RATE_LIMIT_EXCEEDED", "A message was sent moments ago. Wait a minute before asking for another.")
	ErrInvalidToken       = apperr.New(http.StatusUnprocessableEntity, "VALIDATION_ERROR", "This link is invalid or has expired. Request a new one.")
	ErrInvalidCode        = apperr.Field("code", "That code is incorrect or has expired.")
	ErrTooManySends       = apperr.New(http.StatusTooManyRequests, "RATE_LIMIT_EXCEEDED", "Too many codes sent for this sign-in. Sign in again to start over.")
	ErrCodeAttempts       = apperr.New(http.StatusTooManyRequests, "RATE_LIMIT_EXCEEDED", "Too many incorrect codes. Sign in again to get a new code.")
	ErrEmailNotVerified   = apperr.New(http.StatusForbidden, "FORBIDDEN", "Confirm your email address first.")
	ErrMFAAlreadyEnabled  = apperr.Conflict("Two-step verification is already on.")
	ErrMFANotEnabled      = apperr.Conflict("Two-step verification is not on.")
	ErrWrongPassword      = apperr.Field("current_password", "Your current password is incorrect.")
)

func contextWithAuth(ctx context.Context, a Authenticated) context.Context {
	return context.WithValue(ctx, authKey{}, a)
}
