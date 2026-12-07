-- name: EmailTaken :one
SELECT auth_email_taken(@email::text)::boolean AS taken;

-- name: InsertUser :one
INSERT INTO users (id, email, full_name, password_hash)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetUser :one
SELECT * FROM users WHERE id = $1;

-- name: RecordLogin :exec
UPDATE users SET last_login_at = now() WHERE id = $1;

-- name: UpdatePasswordHash :exec
UPDATE users SET password_hash = $2, updated_at = now(), version = version + 1 WHERE id = $1;

-- name: InsertSession :exec
INSERT INTO sessions (id, user_id, token_hash, user_agent, ip_address, expires_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: TouchSession :exec
UPDATE sessions SET last_seen_at = now(), expires_at = @expires_at
WHERE id = @id AND revoked_at IS NULL AND last_seen_at < now() - interval '5 minutes';

-- name: RevokeSession :execrows
UPDATE sessions SET revoked_at = now()
WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL;

-- name: RevokeOtherSessions :execrows
UPDATE sessions SET revoked_at = now()
WHERE user_id = @user_id AND id <> @keep_id AND revoked_at IS NULL;

-- name: ListActiveSessions :many
SELECT id, user_agent, ip_address, created_at, last_seen_at, expires_at
FROM sessions
WHERE user_id = $1 AND revoked_at IS NULL AND expires_at > now()
ORDER BY last_seen_at DESC
LIMIT 100;

-- name: UpdateUserName :one
UPDATE users SET full_name = $2, updated_at = now(), version = version + 1 WHERE id = $1 RETURNING *;

-- name: MarkEmailVerified :exec
UPDATE users SET email_verified_at = COALESCE(email_verified_at, now()), updated_at = now() WHERE id = $1;

-- name: SetMFAEnabledAt :exec
UPDATE users SET mfa_enabled_at = $2, updated_at = now(), version = version + 1 WHERE id = $1;

-- name: RevokeAllSessions :exec
UPDATE sessions SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL;

-- name: InsertAuthToken :exec
INSERT INTO auth_tokens (id, user_id, purpose, email, token_hash, code_salt, code_hash, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: GetAuthToken :one
SELECT * FROM auth_tokens WHERE id = $1;

-- name: SetAuthTokenLink :exec
UPDATE auth_tokens SET token_hash = $2 WHERE id = $1 AND consumed_at IS NULL;

-- name: SetAuthTokenCode :exec
-- Attempts are deliberately not reset: guesses are capped per challenge, not per code.
UPDATE auth_tokens SET code_salt = $2, code_hash = $3, sent_count = sent_count + 1, last_sent_at = now()
WHERE id = $1 AND consumed_at IS NULL;

-- name: ClaimAuthTokenAttempt :one
-- Atomically spends one guess; no row means the challenge is used up, expired or out of guesses.
UPDATE auth_tokens SET attempts = attempts + 1
WHERE id = $1 AND attempts < sqlc.arg(max_attempts)::int AND consumed_at IS NULL AND expires_at > now()
RETURNING attempts;

-- name: ConsumeAuthToken :execrows
UPDATE auth_tokens SET consumed_at = now() WHERE id = $1 AND consumed_at IS NULL AND expires_at > now();

-- name: InvalidateAuthTokens :exec
UPDATE auth_tokens SET consumed_at = now()
WHERE user_id = $1 AND purpose = $2 AND consumed_at IS NULL;

-- name: LatestAuthTokenAt :one
SELECT COALESCE(max(created_at), '-infinity'::timestamptz)::timestamptz AS created_at
FROM auth_tokens WHERE user_id = $1 AND purpose = $2;

-- name: DeleteRecoveryCodes :exec
DELETE FROM mfa_recovery_codes WHERE user_id = $1;

-- name: InsertRecoveryCode :exec
INSERT INTO mfa_recovery_codes (id, user_id, code_hash) VALUES ($1, $2, $3);

-- name: UnusedRecoveryCodes :many
SELECT id, code_hash FROM mfa_recovery_codes WHERE user_id = $1 AND used_at IS NULL;

-- name: UseRecoveryCode :execrows
UPDATE mfa_recovery_codes SET used_at = now() WHERE id = $1 AND used_at IS NULL;
