-- Phase 2: lead acquisition (ADR 0007; SPEC §10, §15; E11, E12, E13, E14b).

-- +goose Up

-- E11 Assignment engine -----------------------------------------------------------
CREATE TABLE assignment_rules (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    name text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    priority integer NOT NULL DEFAULT 100 CHECK (priority BETWEEN 0 AND 10000),
    active boolean NOT NULL DEFAULT true,
    strategy text NOT NULL CHECK (strategy IN ('round_robin', 'load_balanced', 'specific_member')),
    -- {"source_types": [...], "priorities": [...]}; empty lists match everything.
    conditions jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(conditions) = 'object'),
    -- Round-robin cursor: the position to try first. Read and advanced under FOR UPDATE.
    next_position integer NOT NULL DEFAULT 0 CHECK (next_position >= 0),
    sla_minutes integer CHECK (sla_minutes IS NULL OR sla_minutes BETWEEN 1 AND 10080),
    sla_action text NOT NULL DEFAULT 'notify' CHECK (sla_action IN ('notify', 'reassign')),
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    deleted_at timestamptz,
    UNIQUE (organization_id, id)
);
CREATE INDEX idx_assignment_rules_active ON assignment_rules (organization_id, priority) WHERE active AND deleted_at IS NULL;

CREATE TABLE assignment_rule_members (
    organization_id uuid NOT NULL,
    rule_id uuid NOT NULL,
    membership_id uuid NOT NULL,
    position integer NOT NULL CHECK (position >= 0),
    max_open_leads integer CHECK (max_open_leads IS NULL OR max_open_leads BETWEEN 1 AND 100000),
    PRIMARY KEY (organization_id, rule_id, membership_id),
    UNIQUE (organization_id, rule_id, position),
    FOREIGN KEY (organization_id, rule_id) REFERENCES assignment_rules (organization_id, id),
    FOREIGN KEY (organization_id, membership_id) REFERENCES memberships (organization_id, id)
);

ALTER TABLE leads
    ADD COLUMN assignment_rule_id uuid,
    ADD COLUMN sla_due_at timestamptz,
    ADD COLUMN sla_breached_at timestamptz,
    -- {"provider": "meta_lead_ads", "form_id": ..., "ad_id": ..., "campaign_id": ..., "utm_source": ...}
    ADD COLUMN attribution jsonb NOT NULL DEFAULT '{}'::jsonb;
-- NOT VALID first so the ALTER doesn't scan leads under its lock; the
-- VALIDATE statements take a lighter lock. Open-lead counts use
-- idx_leads_org_owner_status (00007).
ALTER TABLE leads ADD CONSTRAINT leads_attribution_object CHECK (jsonb_typeof(attribution) = 'object') NOT VALID,
    ADD CONSTRAINT leads_assignment_rule_fk FOREIGN KEY (organization_id, assignment_rule_id)
        REFERENCES assignment_rules (organization_id, id) NOT VALID;
ALTER TABLE leads VALIDATE CONSTRAINT leads_attribution_object;
ALTER TABLE leads VALIDATE CONSTRAINT leads_assignment_rule_fk;

-- E12 Integration registry ------------------------------------------------------------
CREATE TABLE integrations (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    provider text NOT NULL CHECK (provider IN ('meta_lead_ads')),
    status text NOT NULL DEFAULT 'connecting' CHECK (status IN (
        'disconnected', 'connecting', 'connected', 'degraded', 'reauthorization_required', 'suspended')),
    display_name text NOT NULL DEFAULT '',
    external_account_id text,
    connected_by uuid,
    last_error text,
    last_synced_at timestamptz,
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, id),
    FOREIGN KEY (organization_id, connected_by) REFERENCES memberships (organization_id, id)
);
CREATE UNIQUE INDEX idx_integrations_account ON integrations (organization_id, provider, external_account_id)
    WHERE external_account_id IS NOT NULL;

-- Envelope-encrypted secrets: ciphertext under a per-row data key, which is
-- itself wrapped by the key-encryption key named by key_id.
CREATE TABLE integration_credentials (
    organization_id uuid NOT NULL,
    integration_id uuid NOT NULL,
    name text NOT NULL CHECK (name ~ '^[a-z_]+(:[A-Za-z0-9_.-]{1,100})?$'),
    key_id text NOT NULL,
    wrapped_key bytea NOT NULL,
    ciphertext bytea NOT NULL,
    expires_at timestamptz,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (organization_id, integration_id, name),
    FOREIGN KEY (organization_id, integration_id) REFERENCES integrations (organization_id, id)
);

-- (provider, external account) -> organization, readable across tenants only
-- through the definer functions below (ADR 0007 §5).
CREATE TABLE integration_routes (
    organization_id uuid NOT NULL REFERENCES organizations (id),
    provider text NOT NULL CHECK (provider IN ('meta_lead_ads', 'web_form')),
    external_id text NOT NULL CHECK (length(external_id) BETWEEN 1 AND 200),
    -- The integration (Meta) or web form the external ID belongs to.
    target_id uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (organization_id, provider, external_id),
    -- A Facebook page (or form key) belongs to one workspace, so its leads
    -- are never copied into a second organization.
    UNIQUE (provider, external_id)
);

CREATE TABLE oauth_states (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    user_id uuid NOT NULL REFERENCES users (id),
    provider text NOT NULL,
    state_hash bytea NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    consumed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, id)
);

-- Provider webhooks before tenant resolution: deliberately not tenant data.
CREATE TABLE webhook_inbox (
    id uuid PRIMARY KEY,
    provider text NOT NULL,
    dedupe_key text NOT NULL,
    payload jsonb NOT NULL,
    status text NOT NULL DEFAULT 'received' CHECK (status IN ('received', 'processed', 'failed', 'ignored')),
    attempts integer NOT NULL DEFAULT 0,
    last_error text,
    received_at timestamptz NOT NULL DEFAULT now(),
    processed_at timestamptz,
    UNIQUE (provider, dedupe_key)
);

-- E13 Meta Lead Ads ------------------------------------------------------------------
CREATE TABLE meta_pages (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL,
    integration_id uuid NOT NULL,
    page_id text NOT NULL,
    name text NOT NULL,
    subscribed boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, id),
    UNIQUE (organization_id, page_id),
    FOREIGN KEY (organization_id, integration_id) REFERENCES integrations (organization_id, id)
);

CREATE TABLE meta_forms (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL,
    page_row_id uuid NOT NULL,
    form_id text NOT NULL,
    name text NOT NULL,
    form_status text NOT NULL DEFAULT 'ACTIVE',
    questions jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(questions) = 'array'),
    -- Meta field key -> SalesFlow field (first_name, email, phone, ... or custom:<key>).
    mapping jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(mapping) = 'object'),
    enabled boolean NOT NULL DEFAULT false,
    last_reconciled_at timestamptz,
    leads_received integer NOT NULL DEFAULT 0,
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, id),
    UNIQUE (organization_id, form_id),
    FOREIGN KEY (organization_id, page_row_id) REFERENCES meta_pages (organization_id, id)
);

-- One lead per external submission, however many times it is delivered (T003).
CREATE TABLE lead_external_refs (
    organization_id uuid NOT NULL,
    provider text NOT NULL,
    external_id text NOT NULL,
    lead_id uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (organization_id, provider, external_id),
    FOREIGN KEY (organization_id, lead_id) REFERENCES leads (organization_id, id)
);

-- E14b Website forms ------------------------------------------------------------------
CREATE TABLE web_forms (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    public_key text NOT NULL UNIQUE CHECK (public_key ~ '^[A-Za-z0-9_-]{16,64}$'),
    name text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    title text NOT NULL DEFAULT '' CHECK (length(title) <= 200),
    description text NOT NULL DEFAULT '' CHECK (length(description) <= 1000),
    -- [{key, label, type, required, options, maps_to}]
    fields jsonb NOT NULL CHECK (jsonb_typeof(fields) = 'array'),
    submit_label text NOT NULL DEFAULT 'Send' CHECK (length(submit_label) BETWEEN 1 AND 40),
    success_message text NOT NULL DEFAULT 'Thank you. We''ll be in touch shortly.' CHECK (length(success_message) <= 500),
    redirect_url text CHECK (redirect_url IS NULL OR redirect_url ~ '^https://'),
    allowed_origins text[] NOT NULL DEFAULT '{}',
    consent_text text CHECK (consent_text IS NULL OR length(consent_text) <= 500),
    tags text[] NOT NULL DEFAULT '{}',
    active boolean NOT NULL DEFAULT true,
    submissions_count integer NOT NULL DEFAULT 0,
    created_by uuid NOT NULL,
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    deleted_at timestamptz,
    UNIQUE (organization_id, id),
    FOREIGN KEY (organization_id, created_by) REFERENCES memberships (organization_id, id)
);

CREATE TABLE form_submissions (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL,
    form_id uuid NOT NULL,
    client_submission_id text CHECK (client_submission_id IS NULL OR length(client_submission_id) BETWEEN 8 AND 100),
    lead_id uuid,
    contact_id uuid,
    data jsonb NOT NULL CHECK (jsonb_typeof(data) = 'object'),
    page_url text,
    referrer text,
    ip_hash bytea,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, id),
    FOREIGN KEY (organization_id, form_id) REFERENCES web_forms (organization_id, id),
    FOREIGN KEY (organization_id, lead_id) REFERENCES leads (organization_id, id),
    FOREIGN KEY (organization_id, contact_id) REFERENCES contacts (organization_id, id)
);
CREATE UNIQUE INDEX idx_form_submissions_client ON form_submissions (organization_id, form_id, client_submission_id)
    WHERE client_submission_id IS NOT NULL;
CREATE INDEX idx_form_submissions_form ON form_submissions (organization_id, form_id, created_at DESC, id DESC);

-- Row level security --------------------------------------------------------------------
-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['assignment_rules', 'assignment_rule_members', 'integrations', 'integration_credentials',
                             'integration_routes', 'oauth_states', 'meta_pages', 'meta_forms', 'lead_external_refs',
                             'web_forms', 'form_submissions'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        IF t <> 'integration_routes' THEN
            EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        END IF;
        EXECUTE format('CREATE POLICY %I ON %I USING (organization_id = app_organization_id()) WITH CHECK (organization_id = app_organization_id())',
                       t || '_tenant', t);
        EXECUTE format('REVOKE TRUNCATE ON %I FROM salesflow_app', t);
    END LOOP;
END
$$;
-- +goose StatementEnd

-- Soft deletion for configuration; removable join and routing rows.
REVOKE DELETE ON assignment_rules, integrations, oauth_states, meta_pages, meta_forms, lead_external_refs,
    web_forms, form_submissions FROM salesflow_app;
REVOKE TRUNCATE, DELETE ON webhook_inbox FROM salesflow_app;
-- Deduplication keys are append-only.
REVOKE UPDATE ON lead_external_refs FROM salesflow_app;

-- Cross-tenant routing (definer = migrator; integration_routes is not forced).
CREATE FUNCTION integration_route_orgs(p_provider text, p_external_id text)
    RETURNS TABLE (organization_id uuid, target_id uuid)
    LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public, pg_temp
    AS $$ SELECT r.organization_id, r.target_id FROM integration_routes r
          WHERE r.provider = p_provider AND r.external_id = p_external_id $$;

CREATE FUNCTION integration_routes_for(p_provider text)
    RETURNS TABLE (organization_id uuid, external_id text)
    LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public, pg_temp
    -- Meta only: web form keys must not be enumerable.
    AS $$ SELECT r.organization_id, r.external_id FROM integration_routes r
          WHERE r.provider = p_provider AND p_provider <> 'web_form' $$;

-- Public web form keys are routed the same way (provider 'web_form').
REVOKE ALL ON FUNCTION integration_route_orgs(text, text), integration_routes_for(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION integration_route_orgs(text, text), integration_routes_for(text) TO salesflow_app;

UPDATE schema_contracts SET version = 12, updated_at = now() WHERE name = 'core';

-- +goose Down
UPDATE schema_contracts SET version = 11, updated_at = now() WHERE name = 'core';
DROP FUNCTION integration_routes_for(text);
DROP FUNCTION integration_route_orgs(text, text);
DROP TABLE form_submissions;
DROP TABLE web_forms;
DROP TABLE lead_external_refs;
DROP TABLE meta_forms;
DROP TABLE meta_pages;
DROP TABLE webhook_inbox;
DROP TABLE oauth_states;
DROP TABLE integration_routes;
DROP TABLE integration_credentials;
DROP TABLE integrations;
ALTER TABLE leads DROP COLUMN attribution, DROP COLUMN sla_breached_at, DROP COLUMN sla_due_at, DROP COLUMN assignment_rule_id;
DROP TABLE assignment_rule_members;
DROP TABLE assignment_rules;
