-- +goose Up
-- One-time codes: resends no longer reset the attempt counter, and are capped
-- and spaced per challenge (security review: OTP brute force via resend).
ALTER TABLE auth_tokens
    ADD COLUMN sent_count integer NOT NULL DEFAULT 0 CHECK (sent_count >= 0),
    ADD COLUMN last_sent_at timestamptz;

UPDATE schema_contracts SET version = 10, updated_at = now() WHERE name = 'core';

-- +goose Down
UPDATE schema_contracts SET version = 9, updated_at = now() WHERE name = 'core';
ALTER TABLE auth_tokens DROP COLUMN last_sent_at, DROP COLUMN sent_count;
