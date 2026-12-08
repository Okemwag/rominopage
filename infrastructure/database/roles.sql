-- Cluster-level roles (spec §34.3). Run once per cluster as a superuser with
-- psql variables migrator_password, app_password and dispatcher_password.
-- Production provisions the same roles through infrastructure-as-code.
--
--   salesflow_migrator   owns the schema; runs migrations only.
--   salesflow_app        api and worker runtime; subject to RLS.
--   salesflow_dispatcher scheduler outbox dispatcher; BYPASSRLS but granted
--                        only the outbox and River job insertion.
\set ON_ERROR_STOP on

-- Roles are created without a password and the password is set in a
-- separate statement: if CREATE ROLE fails (Cloud SQL may refuse BYPASSRLS),
-- the statement Postgres logs with the error carries no secret.
CREATE OR REPLACE FUNCTION pg_temp.ensure_role(name text, attrs text) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = name) THEN
    EXECUTE format('CREATE ROLE %I LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE %s', name, attrs);
  END IF;
END $$;

SELECT pg_temp.ensure_role('salesflow_migrator', 'NOBYPASSRLS');
SELECT pg_temp.ensure_role('salesflow_app', 'NOBYPASSRLS');
SELECT pg_temp.ensure_role('salesflow_dispatcher', 'BYPASSRLS');

SELECT format('ALTER ROLE salesflow_migrator PASSWORD %L', :'migrator_password') \gexec
SELECT format('ALTER ROLE salesflow_app PASSWORD %L', :'app_password') \gexec
SELECT format('ALTER ROLE salesflow_dispatcher PASSWORD %L', :'dispatcher_password') \gexec
