-- name: UpsertMetaPage :one
INSERT INTO meta_pages (id, organization_id, integration_id, page_id, name)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (organization_id, page_id) DO UPDATE
SET integration_id = EXCLUDED.integration_id, name = EXCLUDED.name, updated_at = now()
RETURNING *;

-- name: SetMetaPageSubscribed :exec
UPDATE meta_pages SET subscribed = $3, updated_at = now() WHERE organization_id = $1 AND id = $2;

-- name: ListMetaPages :many
SELECT * FROM meta_pages WHERE organization_id = $1 ORDER BY name;

-- name: MetaPageByPageID :one
SELECT * FROM meta_pages WHERE organization_id = $1 AND page_id = $2;

-- name: UpsertMetaForm :one
-- New forms start enabled so no lead is lost before someone reviews them.
INSERT INTO meta_forms (id, organization_id, page_row_id, form_id, name, form_status, questions, mapping, enabled)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, true)
ON CONFLICT (organization_id, form_id) DO UPDATE
SET page_row_id = EXCLUDED.page_row_id, name = EXCLUDED.name, form_status = EXCLUDED.form_status,
    questions = EXCLUDED.questions, updated_at = now()
RETURNING *;

-- name: ListMetaForms :many
SELECT * FROM meta_forms WHERE organization_id = $1 ORDER BY name;

-- name: GetMetaForm :one
SELECT * FROM meta_forms WHERE organization_id = $1 AND id = $2;

-- name: MetaFormByFormID :one
SELECT * FROM meta_forms WHERE organization_id = $1 AND form_id = $2;

-- name: UpdateMetaForm :one
-- Omitted fields (NULL) keep their current value.
UPDATE meta_forms SET enabled = COALESCE(sqlc.narg('enabled')::boolean, enabled),
    mapping = COALESCE(sqlc.narg('mapping')::jsonb, mapping), version = version + 1, updated_at = now()
WHERE organization_id = @organization_id AND id = @id AND version = @expected_version
RETURNING *;

-- name: MetaFormReceived :exec
UPDATE meta_forms SET leads_received = leads_received + 1 WHERE organization_id = $1 AND id = $2;

-- name: MetaFormReconciled :exec
UPDATE meta_forms SET last_reconciled_at = $3 WHERE organization_id = $1 AND id = $2;
