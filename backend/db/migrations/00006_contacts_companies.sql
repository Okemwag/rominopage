-- Contacts and companies (E06; SPEC §4, §11; B§7.2, B§14.3–§14.4; A§8–§9).

-- +goose Up

CREATE TABLE companies (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    name text NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
    legal_name text,
    industry text,
    website text,
    email text,
    phone text CHECK (phone IS NULL OR phone ~ '^\+[1-9][0-9]{6,14}$'),
    registration_number text,
    address text,
    city text,
    country_code char(2) CHECK (country_code IS NULL OR country_code ~ '^[A-Z]{2}$'),
    size_range text CHECK (size_range IS NULL OR size_range IN ('1-10', '11-50', '51-200', '201-500', '501-1000', '1000+')),
    owner_membership_id uuid,
    custom_fields jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(custom_fields) = 'object'),
    version integer NOT NULL DEFAULT 1,
    deleted_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, id),
    FOREIGN KEY (organization_id, owner_membership_id) REFERENCES memberships (organization_id, id)
);
CREATE INDEX idx_companies_org_created ON companies (organization_id, created_at DESC, id DESC) WHERE deleted_at IS NULL;
CREATE INDEX idx_companies_name_trgm ON companies USING gin (name gin_trgm_ops);

CREATE TABLE contacts (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    first_name text,
    last_name text,
    display_name text NOT NULL CHECK (length(display_name) BETWEEN 1 AND 200),
    company_id uuid,
    job_title text,
    address text,
    city text,
    country_code char(2) CHECK (country_code IS NULL OR country_code ~ '^[A-Z]{2}$'),
    lifecycle_status text NOT NULL DEFAULT 'prospect'
        CHECK (lifecycle_status IN ('prospect', 'engaged', 'qualified', 'customer', 'repeat_customer', 'inactive')),
    source_type text,
    owner_membership_id uuid,
    owner_team_id uuid,
    custom_fields jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(custom_fields) = 'object'),
    last_contacted_at timestamptz,
    merged_into_id uuid,
    version integer NOT NULL DEFAULT 1,
    deleted_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, id),
    FOREIGN KEY (organization_id, company_id) REFERENCES companies (organization_id, id),
    FOREIGN KEY (organization_id, owner_membership_id) REFERENCES memberships (organization_id, id),
    FOREIGN KEY (organization_id, owner_team_id) REFERENCES teams (organization_id, id),
    FOREIGN KEY (organization_id, merged_into_id) REFERENCES contacts (organization_id, id)
);
CREATE INDEX idx_contacts_org_created ON contacts (organization_id, created_at DESC, id DESC) WHERE deleted_at IS NULL;
CREATE INDEX idx_contacts_org_owner ON contacts (organization_id, owner_membership_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_contacts_org_company ON contacts (organization_id, company_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_contacts_name_trgm ON contacts USING gin (display_name gin_trgm_ops);

CREATE TABLE contact_identities (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL,
    contact_id uuid NOT NULL,
    identity_type text NOT NULL CHECK (identity_type IN ('phone', 'email', 'whatsapp', 'facebook', 'instagram', 'external')),
    namespace text NOT NULL DEFAULT '',
    normalized_value text NOT NULL CHECK (length(normalized_value) BETWEEN 1 AND 320),
    display_value text NOT NULL,
    is_primary boolean NOT NULL DEFAULT false,
    verified_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, id),
    UNIQUE (organization_id, contact_id, identity_type, namespace, normalized_value),
    FOREIGN KEY (organization_id, contact_id) REFERENCES contacts (organization_id, id)
);
-- Not unique: shared numbers and emails are allowed and resolved explicitly (B§14.4).
CREATE INDEX idx_contact_identity_lookup ON contact_identities (organization_id, identity_type, namespace, normalized_value);
CREATE UNIQUE INDEX idx_contact_identity_primary ON contact_identities (organization_id, contact_id, identity_type) WHERE is_primary;
CREATE INDEX idx_contact_identity_value_trgm ON contact_identities USING gin (normalized_value gin_trgm_ops);

CREATE TABLE contact_verification_codes (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL,
    identity_id uuid NOT NULL,
    code_salt bytea NOT NULL,
    code_hash bytea NOT NULL,
    attempts integer NOT NULL DEFAULT 0,
    created_by uuid NOT NULL,
    expires_at timestamptz NOT NULL,
    consumed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (organization_id, identity_id) REFERENCES contact_identities (organization_id, id),
    FOREIGN KEY (organization_id, created_by) REFERENCES memberships (organization_id, id)
);
CREATE INDEX idx_contact_verification_identity ON contact_verification_codes (organization_id, identity_id, created_at DESC);

CREATE TABLE tags (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    name text NOT NULL CHECK (length(name) BETWEEN 1 AND 50),
    color text NOT NULL DEFAULT 'gray' CHECK (color ~ '^[a-z]+$'),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, id)
);
CREATE UNIQUE INDEX idx_tags_org_name ON tags (organization_id, lower(name));

CREATE TABLE contact_tags (
    organization_id uuid NOT NULL,
    contact_id uuid NOT NULL,
    tag_id uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (organization_id, contact_id, tag_id),
    FOREIGN KEY (organization_id, contact_id) REFERENCES contacts (organization_id, id),
    FOREIGN KEY (organization_id, tag_id) REFERENCES tags (organization_id, id)
);

CREATE TABLE custom_field_definitions (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    entity_type text NOT NULL CHECK (entity_type IN ('contact', 'company', 'lead', 'deal')),
    key text NOT NULL CHECK (key ~ '^[a-z][a-z0-9_]{0,49}$'),
    label text NOT NULL CHECK (length(label) BETWEEN 1 AND 100),
    data_type text NOT NULL CHECK (data_type IN ('text', 'number', 'boolean', 'date', 'select', 'multi_select')),
    options jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(options) = 'array'),
    required boolean NOT NULL DEFAULT false,
    position integer NOT NULL DEFAULT 0,
    deleted_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, id)
);
CREATE UNIQUE INDEX idx_custom_fields_key ON custom_field_definitions (organization_id, entity_type, key) WHERE deleted_at IS NULL;

CREATE TABLE consent_records (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL,
    contact_id uuid NOT NULL,
    channel text NOT NULL CHECK (channel IN ('whatsapp', 'sms', 'email', 'phone')),
    purpose text NOT NULL CHECK (purpose IN ('marketing', 'service', 'transactional')),
    lawful_basis text NOT NULL CHECK (lawful_basis IN ('consent', 'contract', 'legitimate_interest', 'legal_obligation')),
    status text NOT NULL CHECK (status IN ('granted', 'withdrawn')),
    source text NOT NULL,
    evidence jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(evidence) = 'object'),
    policy_version text,
    recorded_by uuid,
    captured_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (organization_id, contact_id) REFERENCES contacts (organization_id, id),
    FOREIGN KEY (organization_id, recorded_by) REFERENCES memberships (organization_id, id)
);
CREATE INDEX idx_consent_contact ON consent_records (organization_id, contact_id, channel, purpose, captured_at DESC);

CREATE TABLE contact_merge_history (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL,
    surviving_contact_id uuid NOT NULL,
    merged_contact_id uuid NOT NULL,
    merged_by uuid NOT NULL,
    snapshot jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (organization_id, surviving_contact_id) REFERENCES contacts (organization_id, id),
    FOREIGN KEY (organization_id, merged_contact_id) REFERENCES contacts (organization_id, id),
    FOREIGN KEY (organization_id, merged_by) REFERENCES memberships (organization_id, id)
);

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['companies', 'contacts', 'contact_identities', 'contact_verification_codes', 'tags',
                             'contact_tags', 'custom_field_definitions', 'consent_records', 'contact_merge_history'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY %I ON %I USING (organization_id = app_organization_id()) WITH CHECK (organization_id = app_organization_id())',
                       t || '_tenant', t);
        EXECUTE format('REVOKE TRUNCATE ON %I FROM salesflow_app', t);
    END LOOP;
END
$$;
-- +goose StatementEnd

-- Soft deletion only for business records; consent and merge history are append-only.
REVOKE DELETE ON companies, contacts, custom_field_definitions FROM salesflow_app;
REVOKE UPDATE, DELETE ON consent_records, contact_merge_history FROM salesflow_app;

UPDATE schema_contracts SET version = 6, updated_at = now() WHERE name = 'core';

-- +goose Down
UPDATE schema_contracts SET version = 5, updated_at = now() WHERE name = 'core';
DROP TABLE contact_merge_history;
DROP TABLE consent_records;
DROP TABLE custom_field_definitions;
DROP TABLE contact_tags;
DROP TABLE tags;
DROP TABLE contact_verification_codes;
DROP TABLE contact_identities;
DROP TABLE contacts;
DROP TABLE companies;
