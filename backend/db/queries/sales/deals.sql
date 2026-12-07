-- name: InsertDeal :one
INSERT INTO deals (id, organization_id, contact_id, company_id, lead_id, pipeline_id, stage_id, owner_membership_id, owner_team_id,
    title, description, value_minor, currency, probability, expected_close_date, status, closed_at, custom_fields)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
RETURNING *;

-- name: GetDeal :one
SELECT * FROM deals WHERE organization_id = $1 AND id = $2;

-- name: LockDeal :one
SELECT * FROM deals WHERE organization_id = $1 AND id = $2 FOR UPDATE;

-- name: DealByLead :one
SELECT * FROM deals WHERE organization_id = $1 AND lead_id = $2;

-- name: UpdateDeal :one
UPDATE deals SET contact_id = $3, company_id = $4, owner_membership_id = $5, owner_team_id = $6, title = $7, description = $8,
    value_minor = $9, currency = $10, probability = $11, expected_close_date = $12, competitors = $13, custom_fields = $14,
    version = version + 1, updated_at = now()
WHERE organization_id = $1 AND id = $2 AND version = @expected_version AND deleted_at IS NULL
RETURNING *;

-- name: MoveDeal :one
UPDATE deals SET pipeline_id = $3, stage_id = $4, status = $5, closed_at = $6, win_reason = $7, loss_reason = $8,
    stage_entered_at = CASE WHEN stage_id = $4 THEN stage_entered_at ELSE now() END,
    version = version + 1, updated_at = now()
WHERE organization_id = $1 AND id = $2 AND version = @expected_version AND deleted_at IS NULL
RETURNING *;

-- name: SetDealDeleted :one
UPDATE deals SET deleted_at = sqlc.narg('deleted_at'), version = version + 1, updated_at = now()
WHERE organization_id = $1 AND id = $2 RETURNING *;

-- name: InsertStageHistory :exec
INSERT INTO deal_stage_history (id, organization_id, deal_id, from_stage_id, to_stage_id, from_status, to_status, changed_by, reason)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: StageHistory :many
SELECT h.*, fs.name AS from_stage_name, ts.name AS to_stage_name, u.full_name AS changed_by_name
FROM deal_stage_history h
LEFT JOIN pipeline_stages fs ON fs.organization_id = h.organization_id AND fs.id = h.from_stage_id
JOIN pipeline_stages ts ON ts.organization_id = h.organization_id AND ts.id = h.to_stage_id
LEFT JOIN memberships m ON m.organization_id = h.organization_id AND m.id = h.changed_by
LEFT JOIN users u ON u.id = m.user_id
WHERE h.organization_id = $1 AND h.deal_id = $2
ORDER BY h.changed_at DESC LIMIT 200;

-- name: ListDeals :many
SELECT d.*, c.display_name AS contact_name, s.name AS stage_name, s.probability AS stage_probability, s.rotting_days,
       p.name AS pipeline_name, u.full_name AS owner_name
FROM deals d
JOIN contacts c ON c.organization_id = d.organization_id AND c.id = d.contact_id
JOIN pipeline_stages s ON s.organization_id = d.organization_id AND s.id = d.stage_id
JOIN pipelines p ON p.organization_id = d.organization_id AND p.id = d.pipeline_id
LEFT JOIN memberships m ON m.organization_id = d.organization_id AND m.id = d.owner_membership_id
LEFT JOIN users u ON u.id = m.user_id
WHERE d.organization_id = @organization_id
  AND (CASE WHEN @deleted::boolean THEN d.deleted_at IS NOT NULL ELSE d.deleted_at IS NULL END)
  AND (@all_visible::boolean OR d.owner_membership_id = ANY(@owner_ids::uuid[]) OR d.owner_team_id = ANY(@team_ids::uuid[]))
  AND (sqlc.narg('pipeline_id')::uuid IS NULL OR d.pipeline_id = sqlc.narg('pipeline_id')::uuid)
  AND (sqlc.narg('stage_id')::uuid IS NULL OR d.stage_id = sqlc.narg('stage_id')::uuid)
  AND (sqlc.narg('status')::text IS NULL OR d.status = sqlc.narg('status')::text)
  AND (sqlc.narg('owner_membership_id')::uuid IS NULL OR d.owner_membership_id = sqlc.narg('owner_membership_id')::uuid)
  AND (sqlc.narg('contact_id')::uuid IS NULL OR d.contact_id = sqlc.narg('contact_id')::uuid)
  AND (sqlc.narg('company_id')::uuid IS NULL OR d.company_id = sqlc.narg('company_id')::uuid)
  AND (sqlc.narg('q')::text IS NULL OR d.title ILIKE '%' || sqlc.narg('q')::text || '%' OR c.display_name ILIKE '%' || sqlc.narg('q')::text || '%')
  AND (sqlc.narg('min_value')::bigint IS NULL OR d.value_minor >= sqlc.narg('min_value')::bigint)
  AND (sqlc.narg('after_created_at')::timestamptz IS NULL
       OR (d.created_at, d.id) < (sqlc.narg('after_created_at')::timestamptz, sqlc.narg('after_id')::uuid))
ORDER BY d.created_at DESC, d.id DESC
LIMIT @row_limit;

-- name: BoardDeals :many
SELECT d.*, c.display_name AS contact_name, u.full_name AS owner_name
FROM deals d
JOIN contacts c ON c.organization_id = d.organization_id AND c.id = d.contact_id
LEFT JOIN memberships m ON m.organization_id = d.organization_id AND m.id = d.owner_membership_id
LEFT JOIN users u ON u.id = m.user_id
WHERE d.organization_id = @organization_id AND d.pipeline_id = @pipeline_id AND d.deleted_at IS NULL
  AND (d.status = 'open' OR d.closed_at > now() - interval '30 days')
  AND (@all_visible::boolean OR d.owner_membership_id = ANY(@owner_ids::uuid[]) OR d.owner_team_id = ANY(@team_ids::uuid[]))
  AND (sqlc.narg('owner_membership_id')::uuid IS NULL OR d.owner_membership_id = sqlc.narg('owner_membership_id')::uuid)
ORDER BY d.stage_entered_at DESC
LIMIT 2000;

-- name: Forecast :many
SELECT d.currency, count(*)::int AS deal_count, COALESCE(sum(d.value_minor), 0)::bigint AS value_minor,
       COALESCE(sum((d.value_minor::numeric * COALESCE(d.probability, s.probability) / 100)::bigint), 0)::bigint AS weighted_minor
FROM deals d
JOIN pipeline_stages s ON s.organization_id = d.organization_id AND s.id = d.stage_id
WHERE d.organization_id = @organization_id AND d.status = 'open' AND d.deleted_at IS NULL
  AND (sqlc.narg('pipeline_id')::uuid IS NULL OR d.pipeline_id = sqlc.narg('pipeline_id')::uuid)
  AND (@all_visible::boolean OR d.owner_membership_id = ANY(@owner_ids::uuid[]) OR d.owner_team_id = ANY(@team_ids::uuid[]))
GROUP BY d.currency ORDER BY d.currency;
