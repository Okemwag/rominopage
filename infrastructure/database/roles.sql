-- Cluster-level roles (spec §34.3). Run once per cluster as a superuser with
-- psql variables migrator_password, app_password and dispatcher_password.
-- Production provisions the same roles through infrastructure-as-code.
--
--   salesflow_migrator   owns the schema; runs migrations only.
--   salesflow_app        api and worker runtime; subject to RLS.
--   salesflow_dispatcher scheduler outbox dispatcher; BYPASSRLS but granted
--                        only the outbox and River job insertion.
\set ON_ERROR_STOP on

SELECT format('CREATE ROLE salesflow_migrator LOGIN PASSWORD %L NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS', :'migrator_password')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'salesflow_migrator') \gexec

SELECT format('CREATE ROLE salesflow_app LOGIN PASSWORD %L NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS', :'app_password')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'salesflow_app') \gexec

SELECT format('CREATE ROLE salesflow_dispatcher LOGIN PASSWORD %L NOSUPERUSER NOCREATEDB NOCREATEROLE BYPASSRLS', :'dispatcher_password')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'salesflow_dispatcher') \gexec
