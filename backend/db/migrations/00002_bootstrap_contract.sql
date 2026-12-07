-- Verifies the database bootstrap (infrastructure/database/*.sql) ran before
-- application migrations. Extensions and roles are created by a privileged
-- bootstrap step; the migration role is deliberately not a superuser.

-- +goose Up
-- +goose StatementBegin
DO $$
DECLARE
    missing text;
BEGIN
    SELECT string_agg(name, ', ') INTO missing
    FROM unnest(ARRAY['vector', 'pg_trgm']) AS name
    WHERE NOT EXISTS (SELECT 1 FROM pg_extension WHERE extname = name);
    IF missing IS NOT NULL THEN
        RAISE EXCEPTION 'missing extensions: % (run infrastructure/database/database.sql as a superuser)', missing;
    END IF;

    SELECT string_agg(name, ', ') INTO missing
    FROM unnest(ARRAY['salesflow_app', 'salesflow_dispatcher']) AS name
    WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = name);
    IF missing IS NOT NULL THEN
        RAISE EXCEPTION 'missing roles: % (run infrastructure/database/roles.sql)', missing;
    END IF;

    IF EXISTS (
        SELECT 1 FROM pg_roles
        WHERE rolname = 'salesflow_app' AND (rolsuper OR rolbypassrls OR rolcreaterole OR rolcreatedb)
    ) THEN
        RAISE EXCEPTION 'salesflow_app must not be superuser, BYPASSRLS, CREATEROLE or CREATEDB';
    END IF;
END
$$;
-- +goose StatementEnd

-- Runtime roles never touch migration bookkeeping.
REVOKE ALL ON goose_db_version FROM salesflow_app;
UPDATE schema_contracts SET version = 2, updated_at = now() WHERE name = 'core';

-- +goose Down
UPDATE schema_contracts SET version = 1, updated_at = now() WHERE name = 'core';
