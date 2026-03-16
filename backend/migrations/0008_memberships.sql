-- +goose Up
-- tenant membership and invitation management

CREATE TABLE IF NOT EXISTS memberships (
    id         UUID PRIMARY KEY,
    tenant_id  UUID        NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    user_id    UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role       TEXT        NOT NULL, -- owner|admin|member|viewer
    invited_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS memberships_tenant_user_idx
    ON memberships (tenant_id, user_id);

CREATE TABLE IF NOT EXISTS invitations (
    id         UUID PRIMARY KEY,
    tenant_id  UUID        NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    email      TEXT        NOT NULL,
    role       TEXT        NOT NULL,
    token      TEXT        NOT NULL UNIQUE,
    status     TEXT        NOT NULL DEFAULT 'pending', -- pending|accepted|revoked
    invited_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    accepted_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS invitations_tenant_email_idx
    ON invitations (tenant_id, lower(email));


-- +goose Down

DROP TABLE IF EXISTS invitations;
DROP TABLE IF EXISTS memberships;

