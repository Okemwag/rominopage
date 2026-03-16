-- +goose Up
-- OAuth account linkage between Romino users and external identity providers.

CREATE TABLE IF NOT EXISTS oauth_accounts (
    id                UUID PRIMARY KEY,
    user_id           UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider          TEXT        NOT NULL, -- e.g. "google", "github", "microsoft"
    provider_user_id  TEXT        NOT NULL,
    email             TEXT        NOT NULL,
    access_token      BYTEA,
    refresh_token     BYTEA,
    expires_at        TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS oauth_accounts_provider_user_idx
    ON oauth_accounts (provider, provider_user_id);


-- +goose Down

DROP TABLE IF EXISTS oauth_accounts;

