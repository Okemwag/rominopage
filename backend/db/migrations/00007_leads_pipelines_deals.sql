-- Leads, pipelines and deals (E07–E08; SPEC §11; B§7.3–§7.4, B§14.4; A§10–§11),
-- plus notes and the activity timeline shared by CRM records.

-- +goose Up
CREATE TABLE lead_sources (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    name text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    source_type text NOT NULL CHECK (source_type IN (
        'manual', 'website', 'whatsapp', 'meta_lead_ads', 'instagram_lead_ads', 'phone', 'email', 'sms',
        'messenger', 'instagram_dm', 'referral', 'walk_in', 'import', 'api', 'qr_code', 'other')),
    is_system boolean NOT NULL DEFAULT false,
    active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, id)
);
CREATE UNIQUE INDEX idx_lead_sources_name ON lead_sources (organization_id, lower(name));

CREATE TABLE pipelines (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    name text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    description text NOT NULL DEFAULT '',
    is_default boolean NOT NULL DEFAULT false,
    is_active boolean NOT NULL DEFAULT true,
    position integer NOT NULL DEFAULT 0,
    -- win_reasons / loss_reasons arrays (PIP-010)
    configuration jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(configuration) = 'object'),
    version integer NOT NULL DEFAULT 1,
    deleted_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, id)
);
CREATE UNIQUE INDEX idx_pipelines_default ON pipelines (organization_id) WHERE is_default AND deleted_at IS NULL;

CREATE TABLE pipeline_stages (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL,
    pipeline_id uuid NOT NULL,
    name text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    position integer NOT NULL CHECK (position >= 0),
    probability smallint NOT NULL CHECK (probability BETWEEN 0 AND 100),
    stage_type text NOT NULL DEFAULT 'open' CHECK (stage_type IN ('open', 'won', 'lost')),
    color text NOT NULL DEFAULT 'gray',
    rotting_days integer CHECK (rotting_days IS NULL OR rotting_days > 0),
    required_fields jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(required_fields) = 'array'),
    deleted_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, id),
    UNIQUE (organization_id, pipeline_id, id),
    FOREIGN KEY (organization_id, pipeline_id) REFERENCES pipelines (organization_id, id)
);
CREATE UNIQUE INDEX idx_pipeline_stage_position ON pipeline_stages (organization_id, pipeline_id, position) WHERE deleted_at IS NULL;

CREATE TABLE leads (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    contact_id uuid NOT NULL,
    company_id uuid,
    source_id uuid,
    title text NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
    description text,
    owner_membership_id uuid,
    owner_team_id uuid,
    status text NOT NULL DEFAULT 'new' CHECK (status IN (
        'new', 'assigned', 'contacted', 'qualifying', 'qualified', 'unqualified', 'converted', 'archived')),
    priority text NOT NULL DEFAULT 'normal' CHECK (priority IN ('low', 'normal', 'high', 'urgent')),
    temperature text NOT NULL DEFAULT 'unclassified' CHECK (temperature IN ('hot', 'warm', 'cold', 'unclassified')),
    score smallint NOT NULL DEFAULT 0 CHECK (score BETWEEN 0 AND 100),
    budget_minor bigint CHECK (budget_minor IS NULL OR budget_minor >= 0),
    currency char(3) NOT NULL DEFAULT 'KES' CHECK (currency ~ '^[A-Z]{3}$'),
    product_interest text,
    requirements text,
    purchase_timeframe text CHECK (purchase_timeframe IS NULL OR purchase_timeframe IN (
        'immediate', 'within_30_days', 'within_90_days', 'within_6_months', 'later', 'unknown')),
    next_action text,
    next_follow_up_at timestamptz,
    qualification_data jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(qualification_data) = 'object'),
    custom_fields jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(custom_fields) = 'object'),
    disqualification_reason text,
    first_response_at timestamptz,
    last_activity_at timestamptz,
    qualified_at timestamptz,
    converted_at timestamptz,
    converted_deal_id uuid,
    version integer NOT NULL DEFAULT 1,
    deleted_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, id),
    FOREIGN KEY (organization_id, contact_id) REFERENCES contacts (organization_id, id),
    FOREIGN KEY (organization_id, company_id) REFERENCES companies (organization_id, id),
    FOREIGN KEY (organization_id, source_id) REFERENCES lead_sources (organization_id, id),
    FOREIGN KEY (organization_id, owner_membership_id) REFERENCES memberships (organization_id, id),
    FOREIGN KEY (organization_id, owner_team_id) REFERENCES teams (organization_id, id),
    CHECK ((status = 'converted') = (converted_at IS NOT NULL))
);
CREATE INDEX idx_leads_org_created ON leads (organization_id, created_at DESC, id DESC) WHERE deleted_at IS NULL;
CREATE INDEX idx_leads_org_owner_status ON leads (organization_id, owner_membership_id, status) WHERE deleted_at IS NULL;
CREATE INDEX idx_leads_follow_up ON leads (organization_id, next_follow_up_at) WHERE deleted_at IS NULL AND next_follow_up_at IS NOT NULL;
CREATE INDEX idx_leads_contact ON leads (organization_id, contact_id);
CREATE INDEX idx_leads_title_trgm ON leads USING gin (title gin_trgm_ops);

CREATE TABLE deals (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    contact_id uuid NOT NULL,
    company_id uuid,
    lead_id uuid,
    pipeline_id uuid NOT NULL,
    stage_id uuid NOT NULL,
    owner_membership_id uuid,
    owner_team_id uuid,
    title text NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
    description text,
    value_minor bigint NOT NULL DEFAULT 0 CHECK (value_minor >= 0),
    currency char(3) NOT NULL DEFAULT 'KES' CHECK (currency ~ '^[A-Z]{3}$'),
    probability smallint CHECK (probability IS NULL OR probability BETWEEN 0 AND 100),
    expected_close_date date,
    status text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'won', 'lost')),
    closed_at timestamptz,
    win_reason text,
    loss_reason text,
    competitors text,
    custom_fields jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(custom_fields) = 'object'),
    stage_entered_at timestamptz NOT NULL DEFAULT now(),
    last_activity_at timestamptz,
    version integer NOT NULL DEFAULT 1,
    deleted_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, id),
    FOREIGN KEY (organization_id, contact_id) REFERENCES contacts (organization_id, id),
    FOREIGN KEY (organization_id, company_id) REFERENCES companies (organization_id, id),
    FOREIGN KEY (organization_id, lead_id) REFERENCES leads (organization_id, id),
    FOREIGN KEY (organization_id, pipeline_id, stage_id) REFERENCES pipeline_stages (organization_id, pipeline_id, id),
    FOREIGN KEY (organization_id, owner_membership_id) REFERENCES memberships (organization_id, id),
    FOREIGN KEY (organization_id, owner_team_id) REFERENCES teams (organization_id, id),
    CHECK ((status = 'open') = (closed_at IS NULL))
);
-- One deal per converted lead: double conversion cannot create two deals (T007).
CREATE UNIQUE INDEX idx_deals_lead ON deals (organization_id, lead_id) WHERE lead_id IS NOT NULL;
CREATE INDEX idx_deals_board ON deals (organization_id, pipeline_id, stage_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_deals_org_owner ON deals (organization_id, owner_membership_id, status) WHERE deleted_at IS NULL;
CREATE INDEX idx_deals_title_trgm ON deals USING gin (title gin_trgm_ops);

ALTER TABLE leads ADD FOREIGN KEY (organization_id, converted_deal_id) REFERENCES deals (organization_id, id);

CREATE TABLE lead_tags (
    organization_id uuid NOT NULL, lead_id uuid NOT NULL, tag_id uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (organization_id, lead_id, tag_id),
    FOREIGN KEY (organization_id, lead_id) REFERENCES leads (organization_id, id),
    FOREIGN KEY (organization_id, tag_id) REFERENCES tags (organization_id, id)
);

CREATE TABLE deal_tags (
    organization_id uuid NOT NULL, deal_id uuid NOT NULL, tag_id uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (organization_id, deal_id, tag_id),
    FOREIGN KEY (organization_id, deal_id) REFERENCES deals (organization_id, id),
    FOREIGN KEY (organization_id, tag_id) REFERENCES tags (organization_id, id)
);

CREATE TABLE lead_status_history (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL,
    lead_id uuid NOT NULL,
    previous_status text,
    new_status text NOT NULL,
    changed_by uuid,
    reason text,
    changed_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (organization_id, lead_id) REFERENCES leads (organization_id, id)
);
CREATE INDEX idx_lead_status_history ON lead_status_history (organization_id, lead_id, changed_at DESC);

CREATE TABLE lead_assignments (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL,
    lead_id uuid NOT NULL,
    previous_membership_id uuid,
    assigned_membership_id uuid,
    assigned_team_id uuid,
    reason text NOT NULL DEFAULT 'manual',
    assigned_by uuid,
    assigned_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (organization_id, lead_id) REFERENCES leads (organization_id, id)
);
CREATE INDEX idx_lead_assignments ON lead_assignments (organization_id, lead_id, assigned_at DESC);

CREATE TABLE deal_stage_history (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL,
    deal_id uuid NOT NULL,
    from_stage_id uuid,
    to_stage_id uuid NOT NULL,
    from_status text,
    to_status text NOT NULL,
    changed_by uuid,
    reason text,
    changed_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (organization_id, deal_id) REFERENCES deals (organization_id, id)
);
CREATE INDEX idx_deal_stage_history ON deal_stage_history (organization_id, deal_id, changed_at DESC);

CREATE TABLE notes (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    entity_type text NOT NULL CHECK (entity_type IN ('contact', 'company', 'lead', 'deal')),
    entity_id uuid NOT NULL,
    author_membership_id uuid NOT NULL,
    body text NOT NULL CHECK (length(body) BETWEEN 1 AND 10000),
    version integer NOT NULL DEFAULT 1,
    deleted_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, id),
    FOREIGN KEY (organization_id, author_membership_id) REFERENCES memberships (organization_id, id)
);
CREATE INDEX idx_notes_entity ON notes (organization_id, entity_type, entity_id, created_at DESC) WHERE deleted_at IS NULL;

CREATE TABLE activities (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    actor_membership_id uuid,
    contact_id uuid,
    company_id uuid,
    lead_id uuid,
    deal_id uuid,
    activity_type text NOT NULL CHECK (activity_type ~ '^[a-z]+(\.[a-z_]+)+$'),
    description text NOT NULL,
    metadata jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(metadata) = 'object'),
    occurred_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (organization_id, contact_id) REFERENCES contacts (organization_id, id),
    FOREIGN KEY (organization_id, company_id) REFERENCES companies (organization_id, id),
    FOREIGN KEY (organization_id, lead_id) REFERENCES leads (organization_id, id),
    FOREIGN KEY (organization_id, deal_id) REFERENCES deals (organization_id, id)
);
CREATE INDEX idx_activities_contact ON activities (organization_id, contact_id, occurred_at DESC) WHERE contact_id IS NOT NULL;
CREATE INDEX idx_activities_lead ON activities (organization_id, lead_id, occurred_at DESC) WHERE lead_id IS NOT NULL;
CREATE INDEX idx_activities_deal ON activities (organization_id, deal_id, occurred_at DESC) WHERE deal_id IS NOT NULL;
CREATE INDEX idx_activities_company ON activities (organization_id, company_id, occurred_at DESC) WHERE company_id IS NOT NULL;

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['lead_sources', 'pipelines', 'pipeline_stages', 'leads', 'deals', 'lead_tags', 'deal_tags',
                             'lead_status_history', 'lead_assignments', 'deal_stage_history', 'notes', 'activities'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY %I ON %I USING (organization_id = app_organization_id()) WITH CHECK (organization_id = app_organization_id())',
                       t || '_tenant', t);
        EXECUTE format('REVOKE TRUNCATE ON %I FROM salesflow_app', t);
    END LOOP;
END
$$;
-- +goose StatementEnd

REVOKE DELETE ON lead_sources, pipelines, pipeline_stages, leads, deals, notes FROM salesflow_app;
-- History is append-only. Merges may re-point the contact of activities and leads.
REVOKE UPDATE, DELETE ON lead_status_history, lead_assignments, deal_stage_history FROM salesflow_app;
REVOKE UPDATE, DELETE ON activities FROM salesflow_app;
GRANT UPDATE (contact_id, company_id) ON activities TO salesflow_app;

UPDATE schema_contracts SET version = 7, updated_at = now() WHERE name = 'core';

-- +goose Down
UPDATE schema_contracts SET version = 6, updated_at = now() WHERE name = 'core';
DROP TABLE activities;
DROP TABLE notes;
DROP TABLE deal_stage_history;
DROP TABLE lead_assignments;
DROP TABLE lead_status_history;
DROP TABLE deal_tags;
DROP TABLE lead_tags;
ALTER TABLE leads DROP CONSTRAINT IF EXISTS leads_organization_id_converted_deal_id_fkey;
DROP TABLE deals;
DROP TABLE leads;
DROP TABLE pipeline_stages;
DROP TABLE pipelines;
DROP TABLE lead_sources;
