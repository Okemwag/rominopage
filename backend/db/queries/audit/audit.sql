-- name: InsertAuditLog :exec
INSERT INTO audit_logs (
    id, organization_id, actor_type, actor_id, action, resource_type, resource_id,
    changes, request_id, ip_address, user_agent
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11);

-- name: ListAuditLogs :many
SELECT id, actor_type, actor_id, action, resource_type, resource_id, changes, request_id, occurred_at
FROM audit_logs
WHERE organization_id = @organization_id
  AND (sqlc.narg('before_occurred_at')::timestamptz IS NULL
       OR (occurred_at, id) < (sqlc.narg('before_occurred_at')::timestamptz, sqlc.narg('before_id')::uuid))
ORDER BY occurred_at DESC, id DESC
LIMIT @row_limit;

-- name: ListAuditLogsFiltered :many
SELECT a.id, a.actor_type, a.actor_id, a.action, a.resource_type, a.resource_id, a.changes, a.request_id, a.occurred_at,
       u.full_name AS actor_name
FROM audit_logs a
LEFT JOIN users u ON u.id = a.actor_id
WHERE a.organization_id = @organization_id
  AND (sqlc.narg('action')::text IS NULL OR a.action = sqlc.narg('action')::text)
  AND (sqlc.narg('resource_type')::text IS NULL OR a.resource_type = sqlc.narg('resource_type')::text)
  AND (sqlc.narg('resource_id')::uuid IS NULL OR a.resource_id = sqlc.narg('resource_id')::uuid)
  AND (sqlc.narg('before_occurred_at')::timestamptz IS NULL
       OR (a.occurred_at, a.id) < (sqlc.narg('before_occurred_at')::timestamptz, sqlc.narg('before_id')::uuid))
ORDER BY a.occurred_at DESC, a.id DESC
LIMIT @row_limit;
