-- +goose Up
-- autonomous actions, logs, and rollback tables

CREATE TABLE IF NOT EXISTS actions (
    id           UUID PRIMARY KEY,
    tenant_id    UUID        NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    type         TEXT        NOT NULL,
    target       TEXT        NOT NULL,
    confidence   REAL        NOT NULL,
    risk_score   REAL        NOT NULL,
    reversible   BOOLEAN     NOT NULL DEFAULT FALSE,
    status       TEXT        NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS action_logs (
    id         UUID PRIMARY KEY,
    action_id  UUID        NOT NULL REFERENCES actions(id) ON DELETE CASCADE,
    message    TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS rollback_instructions (
    id         UUID PRIMARY KEY,
    action_id  UUID        NOT NULL REFERENCES actions(id) ON DELETE CASCADE,
    handler    TEXT        NOT NULL,
    metadata   JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);


-- +goose Down

DROP TABLE IF EXISTS rollback_instructions;
DROP TABLE IF EXISTS action_logs;
DROP TABLE IF EXISTS actions;

