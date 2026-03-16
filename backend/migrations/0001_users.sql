-- +goose Up
-- core tenant and user tables for identity & isolation

CREATE TABLE IF NOT EXISTS tenants (
    id           UUID PRIMARY KEY,
    name         TEXT        NOT NULL,
    slug         TEXT        NOT NULL UNIQUE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS users (
    id             UUID PRIMARY KEY,
    tenant_id      UUID        NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    email          TEXT        NOT NULL,
    name           TEXT        NOT NULL,
    role           TEXT        NOT NULL, -- logical role within tenant (owner/admin/operator/viewer/etc.)
    password_hash  BYTEA,               -- nullable for SSO-only accounts
    is_verified    BOOLEAN     NOT NULL DEFAULT FALSE,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS users_tenant_email_idx
    ON users (tenant_id, lower(email));


-- +goose Down

DROP TABLE IF EXISTS users;
DROP TABLE IF EXISTS tenants;

