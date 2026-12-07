-- name: UpsertTag :one
INSERT INTO tags (id, organization_id, name, color) VALUES ($1, $2, $3, $4)
ON CONFLICT (organization_id, lower(name)) DO UPDATE SET name = tags.name
RETURNING *;

-- name: ListTags :many
SELECT * FROM tags WHERE organization_id = $1 ORDER BY lower(name);

-- name: GetTag :one
SELECT * FROM tags WHERE organization_id = $1 AND id = $2;

-- name: TagContact :exec
INSERT INTO contact_tags (organization_id, contact_id, tag_id) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING;

-- name: UntagContact :exec
DELETE FROM contact_tags WHERE organization_id = $1 AND contact_id = $2 AND tag_id = $3;

-- name: ContactTags :many
SELECT t.* FROM contact_tags ct JOIN tags t ON t.organization_id = ct.organization_id AND t.id = ct.tag_id
WHERE ct.organization_id = $1 AND ct.contact_id = $2 ORDER BY lower(t.name);

-- name: MoveContactTags :exec
INSERT INTO contact_tags (organization_id, contact_id, tag_id)
SELECT src.organization_id, @to_contact_id, src.tag_id FROM contact_tags src WHERE src.organization_id = @organization_id AND src.contact_id = @from_contact_id
ON CONFLICT DO NOTHING;

-- name: DeleteContactTags :exec
DELETE FROM contact_tags WHERE organization_id = $1 AND contact_id = $2;

-- name: TagLead :exec
INSERT INTO lead_tags (organization_id, lead_id, tag_id) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING;

-- name: UntagLead :exec
DELETE FROM lead_tags WHERE organization_id = $1 AND lead_id = $2 AND tag_id = $3;

-- name: LeadTags :many
SELECT t.* FROM lead_tags lt JOIN tags t ON t.organization_id = lt.organization_id AND t.id = lt.tag_id
WHERE lt.organization_id = $1 AND lt.lead_id = $2 ORDER BY lower(t.name);

-- name: TagDeal :exec
INSERT INTO deal_tags (organization_id, deal_id, tag_id) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING;

-- name: UntagDeal :exec
DELETE FROM deal_tags WHERE organization_id = $1 AND deal_id = $2 AND tag_id = $3;

-- name: DealTags :many
SELECT t.* FROM deal_tags dt JOIN tags t ON t.organization_id = dt.organization_id AND t.id = dt.tag_id
WHERE dt.organization_id = $1 AND dt.deal_id = $2 ORDER BY lower(t.name);

-- name: ListCustomFields :many
SELECT * FROM custom_field_definitions
WHERE organization_id = $1 AND (sqlc.narg('entity_type')::text IS NULL OR entity_type = sqlc.narg('entity_type')::text) AND deleted_at IS NULL
ORDER BY entity_type, position, label;

-- name: InsertCustomField :one
INSERT INTO custom_field_definitions (id, organization_id, entity_type, key, label, data_type, options, required, position)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING *;

-- name: UpdateCustomField :one
UPDATE custom_field_definitions SET label = $3, options = $4, required = $5, position = $6, updated_at = now()
WHERE organization_id = $1 AND id = $2 AND deleted_at IS NULL RETURNING *;

-- name: DeleteCustomField :execrows
UPDATE custom_field_definitions SET deleted_at = now(), updated_at = now() WHERE organization_id = $1 AND id = $2 AND deleted_at IS NULL;
