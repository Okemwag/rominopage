-- name: ListNumbers :many
SELECT * FROM whatsapp_numbers WHERE organization_id = $1 ORDER BY created_at;

-- name: NumberByPhoneID :one
SELECT * FROM whatsapp_numbers WHERE organization_id = $1 AND phone_number_id = $2;

-- name: GetNumber :one
SELECT * FROM whatsapp_numbers WHERE organization_id = $1 AND id = $2;

-- name: UpsertNumber :one
INSERT INTO whatsapp_numbers (id, organization_id, integration_id, waba_id, phone_number_id, display_phone_number, verified_name, quality_rating)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (organization_id, phone_number_id) DO UPDATE SET integration_id = EXCLUDED.integration_id, waba_id = EXCLUDED.waba_id,
    display_phone_number = EXCLUDED.display_phone_number, verified_name = EXCLUDED.verified_name,
    quality_rating = EXCLUDED.quality_rating, active = true, updated_at = now()
RETURNING *;

-- name: DeactivateNumbers :exec
UPDATE whatsapp_numbers SET active = false, updated_at = now() WHERE organization_id = $1 AND integration_id = $2;

-- name: ListTemplates :many
SELECT * FROM message_templates WHERE organization_id = $1 AND integration_id = $2
  AND (NOT @approved_only::boolean OR status = 'approved')
ORDER BY name, language;

-- name: GetTemplate :one
SELECT * FROM message_templates WHERE organization_id = $1 AND integration_id = $2 AND name = $3 AND language = $4;

-- name: UpsertTemplate :exec
INSERT INTO message_templates (id, organization_id, integration_id, provider_template_id, name, language, category, status, components, synced_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, now())
ON CONFLICT (organization_id, integration_id, name, language) DO UPDATE SET provider_template_id = EXCLUDED.provider_template_id,
    category = EXCLUDED.category, status = EXCLUDED.status, components = EXCLUDED.components, synced_at = now();

-- name: DisableMissingTemplates :exec
-- Templates deleted on Meta's side since the last sync.
UPDATE message_templates SET status = 'disabled', synced_at = now()
WHERE organization_id = $1 AND integration_id = $2 AND synced_at < $3 AND status <> 'disabled';
