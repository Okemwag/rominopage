-- CSV/XLSX import and export jobs (E14a; B§7.2 CON-003/004). Files up to
-- 5 MiB are held in the row until processed or expired; object storage
-- replaces this when attachments arrive (Phase 3).

-- +goose Up
CREATE TABLE data_imports (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    entity_type text NOT NULL CHECK (entity_type IN ('contact', 'lead')),
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'processing', 'completed', 'failed')),
    filename text NOT NULL,
    file_format text NOT NULL CHECK (file_format IN ('csv', 'xlsx')),
    file_data bytea,
    -- column header -> field key
    mapping jsonb NOT NULL CHECK (jsonb_typeof(mapping) = 'object'),
    duplicate_strategy text NOT NULL DEFAULT 'skip' CHECK (duplicate_strategy IN ('skip', 'update', 'create')),
    total_rows integer NOT NULL DEFAULT 0,
    created_rows integer NOT NULL DEFAULT 0,
    updated_rows integer NOT NULL DEFAULT 0,
    skipped_rows integer NOT NULL DEFAULT 0,
    failed_rows integer NOT NULL DEFAULT 0,
    errors jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(errors) = 'array'),
    created_by uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    started_at timestamptz,
    completed_at timestamptz,
    UNIQUE (organization_id, id),
    FOREIGN KEY (organization_id, created_by) REFERENCES memberships (organization_id, id)
);
CREATE INDEX idx_data_imports_org ON data_imports (organization_id, created_at DESC);

CREATE TABLE data_exports (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations (id),
    entity_type text NOT NULL CHECK (entity_type IN ('contact', 'lead', 'deal')),
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'processing', 'completed', 'failed')),
    filters jsonb NOT NULL DEFAULT '{}'::jsonb,
    file_data bytea,
    row_count integer NOT NULL DEFAULT 0,
    error text,
    created_by uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    completed_at timestamptz,
    expires_at timestamptz NOT NULL DEFAULT now() + interval '7 days',
    UNIQUE (organization_id, id),
    FOREIGN KEY (organization_id, created_by) REFERENCES memberships (organization_id, id)
);
CREATE INDEX idx_data_exports_org ON data_exports (organization_id, created_at DESC);

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['data_imports', 'data_exports'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY %I ON %I USING (organization_id = app_organization_id()) WITH CHECK (organization_id = app_organization_id())',
                       t || '_tenant', t);
        EXECUTE format('REVOKE TRUNCATE, DELETE ON %I FROM salesflow_app', t);
    END LOOP;
END
$$;
-- +goose StatementEnd

UPDATE schema_contracts SET version = 9, updated_at = now() WHERE name = 'core';

-- +goose Down
UPDATE schema_contracts SET version = 8, updated_at = now() WHERE name = 'core';
DROP TABLE data_exports;
DROP TABLE data_imports;
