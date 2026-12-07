#!/bin/sh
# Local development bootstrap, run by the postgres image on first start.
# Creates the Salesflow roles, the application database's test twin, and the
# extensions and grants for both.
set -eu

psql_admin() {
    psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" "$@"
}

psql_admin --dbname postgres \
    -v migrator_password="$SALESFLOW_MIGRATOR_PASSWORD" \
    -v app_password="$SALESFLOW_APP_PASSWORD" \
    -v dispatcher_password="$SALESFLOW_DISPATCHER_PASSWORD" \
    -f /salesflow/database/roles.sql

psql_admin --dbname postgres -c "CREATE DATABASE \"${POSTGRES_DB}_test\""

for db in "$POSTGRES_DB" "${POSTGRES_DB}_test"; do
    psql_admin --dbname "$db" -f /salesflow/database/database.sql
done
