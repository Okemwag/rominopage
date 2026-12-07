-- Per-database bootstrap. Run as a superuser in each application database
-- after roles.sql. Application migrations verify this ran (00002).
\set ON_ERROR_STOP on

CREATE EXTENSION IF NOT EXISTS vector;
CREATE EXTENSION IF NOT EXISTS pg_trgm;

SELECT format('REVOKE ALL ON DATABASE %I FROM PUBLIC', current_database()) \gexec
SELECT format('GRANT CONNECT ON DATABASE %I TO salesflow_migrator, salesflow_app, salesflow_dispatcher', current_database()) \gexec

ALTER SCHEMA public OWNER TO salesflow_migrator;
REVOKE ALL ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO salesflow_app, salesflow_dispatcher;

-- Tables the migrator creates are usable by the runtime role by default.
-- Migrations revoke rights a table must not grant (append-only history etc.)
-- and grant the dispatcher explicitly.
ALTER DEFAULT PRIVILEGES FOR ROLE salesflow_migrator IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO salesflow_app;
ALTER DEFAULT PRIVILEGES FOR ROLE salesflow_migrator IN SCHEMA public
    GRANT USAGE, SELECT ON SEQUENCES TO salesflow_app;
