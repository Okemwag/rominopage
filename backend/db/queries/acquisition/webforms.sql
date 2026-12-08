-- name: InsertWebForm :one
INSERT INTO web_forms (id, organization_id, public_key, name, title, description, fields, submit_label, success_message,
    redirect_url, allowed_origins, consent_text, tags, active, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
RETURNING *;

-- name: UpdateWebForm :one
UPDATE web_forms SET name = $3, title = $4, description = $5, fields = $6, submit_label = $7, success_message = $8,
    redirect_url = $9, allowed_origins = $10, consent_text = $11, tags = $12, active = $13,
    version = version + 1, updated_at = now()
WHERE organization_id = $1 AND id = $2 AND version = @expected_version AND deleted_at IS NULL
RETURNING *;

-- name: DeleteWebForm :exec
UPDATE web_forms SET deleted_at = now(), active = false, version = version + 1, updated_at = now()
WHERE organization_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: GetWebForm :one
SELECT * FROM web_forms WHERE organization_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: ListWebForms :many
SELECT * FROM web_forms WHERE organization_id = $1 AND deleted_at IS NULL ORDER BY created_at DESC;

-- name: InsertSubmission :one
-- A retried submission (same client_submission_id) inserts nothing.
INSERT INTO form_submissions (id, organization_id, form_id, client_submission_id, data, page_url, referrer, ip_hash)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (organization_id, form_id, client_submission_id) WHERE client_submission_id IS NOT NULL DO NOTHING
RETURNING id;

-- name: LinkSubmission :exec
UPDATE form_submissions SET lead_id = $3, contact_id = $4 WHERE organization_id = $1 AND id = $2;

-- name: CountWebFormSubmission :exec
UPDATE web_forms SET submissions_count = submissions_count + 1 WHERE organization_id = $1 AND id = $2;

-- name: ListSubmissions :many
SELECT s.id, s.form_id, s.lead_id, s.contact_id, s.data, s.page_url, s.referrer, s.created_at,
       l.title AS lead_title, c.display_name AS contact_name
FROM form_submissions s
LEFT JOIN leads l ON l.organization_id = s.organization_id AND l.id = s.lead_id
LEFT JOIN contacts c ON c.organization_id = s.organization_id AND c.id = s.contact_id
WHERE s.organization_id = @organization_id AND s.form_id = @form_id
  AND (sqlc.narg('after_created_at')::timestamptz IS NULL
       OR (s.created_at, s.id) < (sqlc.narg('after_created_at')::timestamptz, sqlc.narg('after_id')::uuid))
ORDER BY s.created_at DESC, s.id DESC
LIMIT @row_limit;
