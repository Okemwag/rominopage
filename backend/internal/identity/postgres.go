package identity

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Pre-authentication lookups go through migrator-owned SECURITY DEFINER
// functions (migration 00003); sqlc cannot type table-returning functions,
// so these two queries are hand-written.

type credentialRow struct {
	ID           uuid.UUID
	PasswordHash *string
	Status       string
}

func lookupCredentials(ctx context.Context, tx pgx.Tx, email string) (credentialRow, bool, error) {
	var row credentialRow
	err := tx.QueryRow(ctx, "SELECT id, password_hash, status FROM auth_user_by_email($1)", email).
		Scan(&row.ID, &row.PasswordHash, &row.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return row, false, nil
	}
	return row, err == nil, err
}

type sessionRow struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	ExpiresAt  time.Time
	RevokedAt  *time.Time
	UserStatus string
}

func lookupSession(ctx context.Context, tx pgx.Tx, tokenHash []byte) (sessionRow, bool, error) {
	var row sessionRow
	err := tx.QueryRow(ctx,
		"SELECT id, user_id, expires_at, revoked_at, user_status FROM auth_session_by_token_hash($1)", tokenHash).
		Scan(&row.ID, &row.UserID, &row.ExpiresAt, &row.RevokedAt, &row.UserStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return row, false, nil
	}
	return row, err == nil, err
}

type tokenRow struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	Purpose    string
	Email      string
	ExpiresAt  time.Time
	ConsumedAt *time.Time
	Attempts   int32
}

func lookupToken(ctx context.Context, tx pgx.Tx, hash []byte) (tokenRow, bool, error) {
	var row tokenRow
	err := tx.QueryRow(ctx,
		"SELECT id, user_id, purpose, email, expires_at, consumed_at, attempts FROM auth_token_by_hash($1)", hash).
		Scan(&row.ID, &row.UserID, &row.Purpose, &row.Email, &row.ExpiresAt, &row.ConsumedAt, &row.Attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return row, false, nil
	}
	return row, err == nil, err
}
