-- name: InsertLeadSource :one
INSERT INTO lead_sources (id, organization_id, name, source_type, is_system) VALUES ($1, $2, $3, $4, $5) RETURNING *;

-- name: ListLeadSources :many
SELECT * FROM lead_sources WHERE organization_id = $1 ORDER BY is_system DESC, lower(name);

-- name: GetLeadSource :one
SELECT * FROM lead_sources WHERE organization_id = $1 AND id = $2;

-- name: LeadSourceByType :one
SELECT * FROM lead_sources WHERE organization_id = $1 AND source_type = $2 AND active ORDER BY is_system DESC, created_at LIMIT 1;

-- name: UpdateLeadSource :one
UPDATE lead_sources SET name = $3, active = $4 WHERE organization_id = $1 AND id = $2 RETURNING *;

-- name: InsertLead :one
INSERT INTO leads (id, organization_id, contact_id, company_id, source_id, title, description, owner_membership_id, owner_team_id,
    status, priority, temperature, score, budget_minor, currency, product_interest, requirements, purchase_timeframe, next_action,
    next_follow_up_at, qualification_data, custom_fields, assignment_rule_id, sla_due_at, attribution)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25)
RETURNING *;

-- name: GetLead :one
SELECT * FROM leads WHERE organization_id = $1 AND id = $2;

-- name: LockLead :one
SELECT * FROM leads WHERE organization_id = $1 AND id = $2 FOR UPDATE;

-- name: UpdateLead :one
UPDATE leads SET contact_id = $3, company_id = $4, source_id = $5, title = $6, description = $7, priority = $8, budget_minor = $9,
    currency = $10, product_interest = $11, requirements = $12, purchase_timeframe = $13, next_action = $14, next_follow_up_at = $15,
    custom_fields = $16, version = version + 1, updated_at = now(), last_activity_at = now()
WHERE organization_id = $1 AND id = $2 AND version = @expected_version AND deleted_at IS NULL
RETURNING *;

-- name: SetLeadState :one
UPDATE leads SET status = $3, owner_membership_id = $4, owner_team_id = $5, qualification_data = $6, score = $7, temperature = $8,
    disqualification_reason = $9, first_response_at = $10, qualified_at = $11, converted_at = $12, converted_deal_id = $13,
    version = version + 1, updated_at = now(), last_activity_at = now()
WHERE organization_id = $1 AND id = $2
RETURNING *;

-- name: SetLeadDeleted :one
UPDATE leads SET deleted_at = sqlc.narg('deleted_at'), version = version + 1, updated_at = now()
WHERE organization_id = $1 AND id = $2 RETURNING *;

-- name: InsertLeadStatusHistory :exec
INSERT INTO lead_status_history (id, organization_id, lead_id, previous_status, new_status, changed_by, reason)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: InsertLeadAssignment :exec
INSERT INTO lead_assignments (id, organization_id, lead_id, previous_membership_id, assigned_membership_id, assigned_team_id, reason, assigned_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: LeadStatusHistory :many
SELECT h.*, u.full_name AS changed_by_name
FROM lead_status_history h
LEFT JOIN memberships m ON m.organization_id = h.organization_id AND m.id = h.changed_by
LEFT JOIN users u ON u.id = m.user_id
WHERE h.organization_id = $1 AND h.lead_id = $2 ORDER BY h.changed_at DESC LIMIT 200;

-- name: LeadAssignmentHistory :many
SELECT a.*, nu.full_name AS assigned_name, pu.full_name AS previous_name, bu.full_name AS assigned_by_name
FROM lead_assignments a
LEFT JOIN memberships nm ON nm.organization_id = a.organization_id AND nm.id = a.assigned_membership_id
LEFT JOIN users nu ON nu.id = nm.user_id
LEFT JOIN memberships pm ON pm.organization_id = a.organization_id AND pm.id = a.previous_membership_id
LEFT JOIN users pu ON pu.id = pm.user_id
LEFT JOIN memberships bm ON bm.organization_id = a.organization_id AND bm.id = a.assigned_by
LEFT JOIN users bu ON bu.id = bm.user_id
WHERE a.organization_id = $1 AND a.lead_id = $2 ORDER BY a.assigned_at DESC LIMIT 200;

-- name: ListLeads :many
SELECT l.*, c.display_name AS contact_name, src.name AS source_name, src.source_type, u.full_name AS owner_name
FROM leads l
JOIN contacts c ON c.organization_id = l.organization_id AND c.id = l.contact_id
LEFT JOIN lead_sources src ON src.organization_id = l.organization_id AND src.id = l.source_id
LEFT JOIN memberships m ON m.organization_id = l.organization_id AND m.id = l.owner_membership_id
LEFT JOIN users u ON u.id = m.user_id
WHERE l.organization_id = @organization_id
  AND (CASE WHEN @deleted::boolean THEN l.deleted_at IS NOT NULL ELSE l.deleted_at IS NULL END)
  AND (@all_visible::boolean OR l.owner_membership_id = ANY(@owner_ids::uuid[]) OR l.owner_team_id = ANY(@team_ids::uuid[])
       OR (@include_unassigned::boolean AND l.owner_membership_id IS NULL))
  AND (sqlc.narg('status')::text IS NULL OR l.status = sqlc.narg('status')::text)
  AND (sqlc.narg('temperature')::text IS NULL OR l.temperature = sqlc.narg('temperature')::text)
  AND (sqlc.narg('priority')::text IS NULL OR l.priority = sqlc.narg('priority')::text)
  AND (sqlc.narg('source_id')::uuid IS NULL OR l.source_id = sqlc.narg('source_id')::uuid)
  AND (sqlc.narg('source_type')::text IS NULL OR src.source_type = sqlc.narg('source_type')::text)
  AND (NOT @sla_breached::boolean OR (l.sla_breached_at IS NOT NULL AND l.first_response_at IS NULL))
  AND (sqlc.narg('owner_membership_id')::uuid IS NULL OR l.owner_membership_id = sqlc.narg('owner_membership_id')::uuid)
  AND (NOT @unassigned::boolean OR l.owner_membership_id IS NULL)
  AND (sqlc.narg('contact_id')::uuid IS NULL OR l.contact_id = sqlc.narg('contact_id')::uuid)
  AND (sqlc.narg('tag_id')::uuid IS NULL OR EXISTS (SELECT 1 FROM lead_tags lt WHERE lt.organization_id = l.organization_id AND lt.lead_id = l.id AND lt.tag_id = sqlc.narg('tag_id')::uuid))
  AND (sqlc.narg('follow_up_before')::timestamptz IS NULL OR l.next_follow_up_at < sqlc.narg('follow_up_before')::timestamptz)
  AND (sqlc.narg('q')::text IS NULL OR l.title ILIKE '%' || sqlc.narg('q')::text || '%' OR c.display_name ILIKE '%' || sqlc.narg('q')::text || '%')
  AND (sqlc.narg('after_created_at')::timestamptz IS NULL
       OR (l.created_at, l.id) < (sqlc.narg('after_created_at')::timestamptz, sqlc.narg('after_id')::uuid))
ORDER BY l.created_at DESC, l.id DESC
LIMIT @row_limit;
