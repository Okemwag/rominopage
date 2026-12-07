-- name: GetSchemaContract :one
SELECT version FROM schema_contracts WHERE name = $1;
