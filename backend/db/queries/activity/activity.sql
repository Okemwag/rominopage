-- name: InsertActivity :exec
INSERT INTO activities (id, organization_id, actor_membership_id, contact_id, company_id, lead_id, deal_id, activity_type, description, metadata, occurred_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11);

-- name: InsertNote :one
INSERT INTO notes (id, organization_id, entity_type, entity_id, author_membership_id, body)
VALUES ($1, $2, $3, $4, $5, $6) RETURNING *;

-- name: GetNote :one
SELECT * FROM notes WHERE organization_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: UpdateNote :one
UPDATE notes SET body = $3, version = version + 1, updated_at = now()
WHERE organization_id = $1 AND id = $2 AND version = @expected_version AND deleted_at IS NULL RETURNING *;

-- name: DeleteNote :execrows
UPDATE notes SET deleted_at = now() WHERE organization_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: MoveNotes :exec
UPDATE notes SET entity_id = @to_id WHERE organization_id = @organization_id AND entity_type = @entity_type AND entity_id = @from_id;

-- name: MoveContactActivities :exec
UPDATE activities SET contact_id = @to_id WHERE organization_id = @organization_id AND contact_id = @from_id;

-- name: Timeline :many
SELECT * FROM (
    SELECT a.id, 'activity'::text AS kind, a.activity_type AS type, a.description AS body, a.metadata,
           a.actor_membership_id AS actor_id, u.full_name AS actor_name, a.occurred_at, 0::int AS version
    FROM activities a
    LEFT JOIN memberships m ON m.organization_id = a.organization_id AND m.id = a.actor_membership_id
    LEFT JOIN users u ON u.id = m.user_id
    WHERE a.organization_id = @organization_id
      AND CASE @entity_type::text
            WHEN 'contact' THEN a.contact_id = @entity_id
            WHEN 'company' THEN a.company_id = @entity_id
            WHEN 'lead' THEN a.lead_id = @entity_id
            WHEN 'deal' THEN a.deal_id = @entity_id END
    UNION ALL
    SELECT n.id, 'note'::text, 'note', n.body, '{}'::jsonb, n.author_membership_id, u.full_name, n.created_at, n.version
    FROM notes n
    JOIN memberships m ON m.organization_id = n.organization_id AND m.id = n.author_membership_id
    JOIN users u ON u.id = m.user_id
    WHERE n.organization_id = @organization_id AND n.entity_type = @entity_type::text AND n.entity_id = @entity_id AND n.deleted_at IS NULL
) t
WHERE (sqlc.narg('before_at')::timestamptz IS NULL OR (t.occurred_at, t.id) < (sqlc.narg('before_at')::timestamptz, sqlc.narg('before_id')::uuid))
ORDER BY t.occurred_at DESC, t.id DESC
LIMIT @row_limit;
