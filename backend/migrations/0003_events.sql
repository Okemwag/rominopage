-- +goose Up
-- behavioral events hot storage (partitioning strategy to be refined later)

CREATE TABLE IF NOT EXISTS events (
    id            UUID PRIMARY KEY,
    tenant_id     UUID        NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    user_id       UUID,
    session_id    UUID,
    event_type    TEXT        NOT NULL,
    product_area  TEXT        NOT NULL,
    action        TEXT        NOT NULL,
    outcome       TEXT        NOT NULL,
    latency_ms    INTEGER     NOT NULL,
    error_code    TEXT,
    metadata      JSONB,
    occurred_at   TIMESTAMPTZ NOT NULL,
    received_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS events_tenant_time_idx
    ON events (tenant_id, occurred_at DESC);


-- +goose Down

DROP TABLE IF EXISTS events;

