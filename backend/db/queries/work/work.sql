-- name: InsertTask :one
INSERT INTO tasks (id, organization_id, title, description, task_type, priority, status, owner_membership_id, owner_team_id, created_by,
    contact_id, company_id, lead_id, deal_id, due_at, reminder_at, recurrence, parent_task_id)
VALUES ($1, $2, $3, $4, $5, $6, 'pending', $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)
RETURNING *;

-- name: GetTask :one
SELECT * FROM tasks WHERE organization_id = $1 AND id = $2;

-- name: LockTask :one
SELECT * FROM tasks WHERE organization_id = $1 AND id = $2 FOR UPDATE;

-- name: UpdateTask :one
UPDATE tasks SET title = $3, description = $4, task_type = $5, priority = $6, owner_membership_id = $7, owner_team_id = $8,
    contact_id = $9, company_id = $10, lead_id = $11, deal_id = $12, due_at = $13, reminder_at = $14, recurrence = $15,
    version = version + 1, updated_at = now()
WHERE organization_id = $1 AND id = $2 AND version = @expected_version AND deleted_at IS NULL
RETURNING *;

-- name: SetTaskStatus :one
UPDATE tasks SET status = $3, completed_at = $4, version = version + 1, updated_at = now()
WHERE organization_id = $1 AND id = $2 RETURNING *;

-- name: SetTaskDeleted :one
UPDATE tasks SET deleted_at = sqlc.narg('deleted_at'), version = version + 1, updated_at = now()
WHERE organization_id = $1 AND id = $2 RETURNING *;

-- name: ListTasks :many
SELECT t.*, u.full_name AS owner_name, c.display_name AS contact_name, l.title AS lead_title, d.title AS deal_title
FROM tasks t
LEFT JOIN memberships m ON m.organization_id = t.organization_id AND m.id = t.owner_membership_id
LEFT JOIN users u ON u.id = m.user_id
LEFT JOIN contacts c ON c.organization_id = t.organization_id AND c.id = t.contact_id
LEFT JOIN leads l ON l.organization_id = t.organization_id AND l.id = t.lead_id
LEFT JOIN deals d ON d.organization_id = t.organization_id AND d.id = t.deal_id
WHERE t.organization_id = @organization_id AND t.deleted_at IS NULL
  AND (@all_visible::boolean OR t.owner_membership_id = ANY(@owner_ids::uuid[]) OR t.owner_team_id = ANY(@team_ids::uuid[]))
  AND (sqlc.narg('owner_membership_id')::uuid IS NULL OR t.owner_membership_id = sqlc.narg('owner_membership_id')::uuid)
  AND (sqlc.narg('status')::text IS NULL OR t.status = sqlc.narg('status')::text)
  AND (NOT @open_only::boolean OR t.status IN ('pending', 'in_progress'))
  AND (NOT @overdue_only::boolean OR (t.status IN ('pending', 'in_progress') AND t.due_at < now()))
  AND (sqlc.narg('due_before')::timestamptz IS NULL OR t.due_at < sqlc.narg('due_before')::timestamptz)
  AND (sqlc.narg('due_after')::timestamptz IS NULL OR t.due_at >= sqlc.narg('due_after')::timestamptz)
  AND (sqlc.narg('contact_id')::uuid IS NULL OR t.contact_id = sqlc.narg('contact_id')::uuid)
  AND (sqlc.narg('lead_id')::uuid IS NULL OR t.lead_id = sqlc.narg('lead_id')::uuid)
  AND (sqlc.narg('deal_id')::uuid IS NULL OR t.deal_id = sqlc.narg('deal_id')::uuid)
ORDER BY t.status IN ('completed', 'cancelled'), t.due_at NULLS LAST, t.created_at DESC, t.id
LIMIT @row_limit OFFSET @row_offset;

-- name: InsertAppointment :one
INSERT INTO appointments (id, organization_id, title, description, location, starts_at, ends_at, timezone, owner_membership_id,
    contact_id, lead_id, deal_id, reminder_at, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
RETURNING *;

-- name: GetAppointment :one
SELECT * FROM appointments WHERE organization_id = $1 AND id = $2;

-- name: UpdateAppointment :one
UPDATE appointments SET title = $3, description = $4, location = $5, starts_at = $6, ends_at = $7, timezone = $8,
    owner_membership_id = $9, contact_id = $10, lead_id = $11, deal_id = $12, reminder_at = $13, status = $14,
    version = version + 1, updated_at = now()
WHERE organization_id = $1 AND id = $2 AND version = @expected_version AND deleted_at IS NULL
RETURNING *;

-- name: OverlappingAppointments :many
SELECT id, title, starts_at, ends_at FROM appointments
WHERE organization_id = $1 AND owner_membership_id = $2 AND status = 'scheduled' AND deleted_at IS NULL
  AND id <> @exclude_id AND starts_at < @ends_at AND ends_at > @starts_at
LIMIT 10;

-- name: ListAppointments :many
SELECT a.*, u.full_name AS owner_name, c.display_name AS contact_name
FROM appointments a
JOIN memberships m ON m.organization_id = a.organization_id AND m.id = a.owner_membership_id
JOIN users u ON u.id = m.user_id
LEFT JOIN contacts c ON c.organization_id = a.organization_id AND c.id = a.contact_id
WHERE a.organization_id = @organization_id AND a.deleted_at IS NULL
  AND (@all_visible::boolean OR a.owner_membership_id = ANY(@owner_ids::uuid[]))
  AND (sqlc.narg('owner_membership_id')::uuid IS NULL OR a.owner_membership_id = sqlc.narg('owner_membership_id')::uuid)
  AND a.starts_at < @range_end AND a.ends_at > @range_start
ORDER BY a.starts_at
LIMIT 1000;

-- name: InsertNotification :exec
INSERT INTO notifications (id, organization_id, recipient_membership_id, notification_type, title, body, entity_type, entity_id, dedupe_key)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (organization_id, dedupe_key) WHERE dedupe_key IS NOT NULL DO NOTHING;

-- name: ListNotifications :many
SELECT * FROM notifications
WHERE organization_id = $1 AND recipient_membership_id = $2
  AND (NOT @unread_only::boolean OR read_at IS NULL)
ORDER BY created_at DESC LIMIT 100;

-- name: UnreadNotificationCount :one
SELECT count(*) FROM notifications WHERE organization_id = $1 AND recipient_membership_id = $2 AND read_at IS NULL;

-- name: MarkNotificationRead :execrows
UPDATE notifications SET read_at = now() WHERE organization_id = $1 AND recipient_membership_id = $2 AND id = $3 AND read_at IS NULL;

-- name: MarkAllNotificationsRead :exec
UPDATE notifications SET read_at = now() WHERE organization_id = $1 AND recipient_membership_id = $2 AND read_at IS NULL;

-- name: MemberContact :one
SELECT u.email, u.full_name, m.status FROM memberships m JOIN users u ON u.id = m.user_id
WHERE m.organization_id = $1 AND m.id = $2;
