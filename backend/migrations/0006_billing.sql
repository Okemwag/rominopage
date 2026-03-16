-- +goose Up
-- billing, subscriptions, usage, invoices tables (skeleton)

CREATE TABLE IF NOT EXISTS subscriptions (
    id           UUID PRIMARY KEY,
    tenant_id    UUID        NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    plan_code    TEXT        NOT NULL,
    status       TEXT        NOT NULL,
    current_period_start TIMESTAMPTZ NOT NULL,
    current_period_end   TIMESTAMPTZ NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);


-- +goose Down

DROP TABLE IF EXISTS subscriptions;

