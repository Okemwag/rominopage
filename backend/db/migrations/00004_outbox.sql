-- Transactional outbox (SPEC §7, B§16). Business transactions append events
-- with the same tenant context as their mutation; the scheduler's dispatcher
-- role enqueues them for delivery; consumers deduplicate through
-- processed_events. Delivery attempts are tracked on the River job.

-- +goose Up
CREATE TABLE outbox_events (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    event_type text NOT NULL CHECK (event_type ~ '^[a-z][a-z_]*(\.[a-z][a-z_]*)+$'),
    event_version integer NOT NULL DEFAULT 1 CHECK (event_version > 0),
    aggregate_type text NOT NULL CHECK (aggregate_type ~ '^[a-z][a-z_]*$'),
    aggregate_id uuid NOT NULL,
    aggregate_version integer NOT NULL DEFAULT 0 CHECK (aggregate_version >= 0),
    data jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(data) = 'object'),
    correlation_id text,
    causation_id uuid,
    occurred_at timestamptz NOT NULL DEFAULT now(),
    published_at timestamptz,
    UNIQUE (organization_id, id)
);

CREATE INDEX idx_outbox_pending
    ON outbox_events (occurred_at, id)
    WHERE published_at IS NULL;

CREATE INDEX idx_outbox_org_aggregate
    ON outbox_events (organization_id, aggregate_type, aggregate_id, occurred_at);

ALTER TABLE outbox_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE outbox_events FORCE ROW LEVEL SECURITY;

CREATE POLICY outbox_events_tenant_isolation ON outbox_events
    USING (organization_id = app_organization_id())
    WITH CHECK (organization_id = app_organization_id());

-- The application appends and reads; it never rewrites event history.
REVOKE UPDATE, DELETE, TRUNCATE ON outbox_events FROM salesflow_app;

-- The dispatcher is the only cross-tenant reader (BYPASSRLS) and may only
-- mark events published and enqueue River jobs. River's batch insert upserts
-- on unique_key with DO UPDATE SET kind, which needs UPDATE on that column.
GRANT SELECT, UPDATE (published_at) ON outbox_events TO salesflow_dispatcher;
GRANT SELECT, INSERT, UPDATE (kind) ON river_job TO salesflow_dispatcher;
GRANT USAGE, SELECT ON SEQUENCE river_job_id_seq TO salesflow_dispatcher;

CREATE TABLE processed_events (
    consumer_name text NOT NULL CHECK (consumer_name ~ '^[a-z][a-z0-9_.]*$'),
    event_id uuid NOT NULL,
    processed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (consumer_name, event_id)
);

REVOKE UPDATE, DELETE, TRUNCATE ON processed_events FROM salesflow_app;

UPDATE schema_contracts SET version = 4, updated_at = now() WHERE name = 'core';

-- +goose Down
UPDATE schema_contracts SET version = 3, updated_at = now() WHERE name = 'core';
REVOKE ALL ON SEQUENCE river_job_id_seq FROM salesflow_dispatcher;
REVOKE ALL ON river_job FROM salesflow_dispatcher;
DROP TABLE processed_events;
DROP TABLE outbox_events;
