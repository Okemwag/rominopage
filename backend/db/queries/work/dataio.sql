-- name: InsertImport :one
INSERT INTO data_imports (id, organization_id, entity_type, filename, file_format, file_data, mapping, duplicate_strategy, total_rows, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING id, entity_type, status, filename, file_format, mapping, duplicate_strategy, total_rows, created_rows, updated_rows,
    skipped_rows, failed_rows, errors, created_by, created_at, started_at, completed_at;

-- name: GetImport :one
SELECT * FROM data_imports WHERE organization_id = $1 AND id = $2;

-- name: StartImport :execrows
UPDATE data_imports SET status = 'processing', started_at = now() WHERE organization_id = $1 AND id = $2 AND status = 'pending';

-- name: FinishImport :exec
UPDATE data_imports SET status = $3, created_rows = $4, updated_rows = $5, skipped_rows = $6, failed_rows = $7, errors = $8,
    completed_at = now(), file_data = NULL
WHERE organization_id = $1 AND id = $2;

-- name: ListImports :many
SELECT id, entity_type, status, filename, file_format, mapping, duplicate_strategy, total_rows, created_rows, updated_rows,
    skipped_rows, failed_rows, errors, created_by, created_at, started_at, completed_at
FROM data_imports WHERE organization_id = $1 ORDER BY created_at DESC LIMIT 50;

-- name: InsertExport :one
INSERT INTO data_exports (id, organization_id, entity_type, filters, created_by)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, entity_type, status, filters, row_count, error, created_by, created_at, completed_at, expires_at;

-- name: GetExport :one
SELECT * FROM data_exports WHERE organization_id = $1 AND id = $2;

-- name: FinishExport :exec
UPDATE data_exports SET status = $3, file_data = $4, row_count = $5, error = $6, completed_at = now()
WHERE organization_id = $1 AND id = $2;

-- name: ListExports :many
SELECT id, entity_type, status, filters, row_count, error, created_by, created_at, completed_at, expires_at
FROM data_exports WHERE organization_id = $1 AND created_by = $2 ORDER BY created_at DESC LIMIT 50;
