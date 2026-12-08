-- name: ActiveRules :many
SELECT * FROM assignment_rules
WHERE organization_id = $1 AND active AND deleted_at IS NULL
ORDER BY priority, created_at, id;

-- name: LockRule :one
-- Serializes assignment under one rule: the cursor is read and advanced while held (T006).
SELECT * FROM assignment_rules WHERE organization_id = $1 AND id = $2 AND active AND deleted_at IS NULL FOR UPDATE;

-- name: RuleCandidates :many
-- Active members of a rule in order, with their current open-lead load.
SELECT m.membership_id, m.position, m.max_open_leads,
       (SELECT count(*) FROM leads l
        WHERE l.organization_id = m.organization_id AND l.owner_membership_id = m.membership_id AND l.deleted_at IS NULL
          AND l.status IN ('new', 'assigned', 'contacted', 'qualifying', 'qualified'))::int AS open_leads
FROM assignment_rule_members m
JOIN memberships ms ON ms.organization_id = m.organization_id AND ms.id = m.membership_id
WHERE m.organization_id = $1 AND m.rule_id = $2 AND ms.status = 'active'
ORDER BY m.position;

-- name: SetRuleCursor :exec
UPDATE assignment_rules SET next_position = $3 WHERE organization_id = $1 AND id = $2;

-- name: ListRules :many
SELECT * FROM assignment_rules WHERE organization_id = $1 AND deleted_at IS NULL ORDER BY priority, created_at, id;

-- name: GetRule :one
SELECT * FROM assignment_rules WHERE organization_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: RuleMembers :many
SELECT m.rule_id, m.membership_id, m.position, m.max_open_leads, u.full_name, ms.status AS membership_status,
       (SELECT count(*) FROM leads l
        WHERE l.organization_id = m.organization_id AND l.owner_membership_id = m.membership_id AND l.deleted_at IS NULL
          AND l.status IN ('new', 'assigned', 'contacted', 'qualifying', 'qualified'))::int AS open_leads
FROM assignment_rule_members m
JOIN memberships ms ON ms.organization_id = m.organization_id AND ms.id = m.membership_id
JOIN users u ON u.id = ms.user_id
WHERE m.organization_id = $1 AND m.rule_id = ANY(@rule_ids::uuid[])
ORDER BY m.rule_id, m.position;

-- name: InsertRule :one
INSERT INTO assignment_rules (id, organization_id, name, priority, active, strategy, conditions, sla_minutes, sla_action)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: UpdateRule :one
UPDATE assignment_rules SET name = $3, priority = $4, active = $5, strategy = $6, conditions = $7, sla_minutes = $8,
    sla_action = $9, next_position = CASE WHEN @reset_cursor::boolean THEN 0 ELSE next_position END,
    version = version + 1, updated_at = now()
WHERE organization_id = $1 AND id = $2 AND version = @expected_version AND deleted_at IS NULL
RETURNING *;

-- name: DeleteRule :exec
UPDATE assignment_rules SET deleted_at = now(), active = false, version = version + 1, updated_at = now()
WHERE organization_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: ClearRuleMembers :exec
DELETE FROM assignment_rule_members WHERE organization_id = $1 AND rule_id = $2;

-- name: InsertRuleMember :exec
INSERT INTO assignment_rule_members (organization_id, rule_id, membership_id, position, max_open_leads)
VALUES ($1, $2, $3, $4, $5);

-- name: LockLeadForSLA :one
SELECT id, title, status, owner_membership_id, first_response_at, sla_due_at, sla_breached_at, assignment_rule_id, version, deleted_at
FROM leads WHERE organization_id = $1 AND id = $2 FOR UPDATE;

-- name: MarkSLABreached :exec
UPDATE leads SET sla_breached_at = now(), version = version + 1, updated_at = now()
WHERE organization_id = $1 AND id = $2;

-- name: ReassignForSLA :exec
UPDATE leads SET owner_membership_id = $3, status = 'assigned', sla_due_at = $4, sla_breached_at = NULL,
    version = version + 1, updated_at = now()
WHERE organization_id = $1 AND id = $2;

-- name: InsertAssignment :exec
INSERT INTO lead_assignments (id, organization_id, lead_id, previous_membership_id, assigned_membership_id, reason, assigned_by)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: MembersWithPermission :many
-- Active members holding a permission at organization-wide scope (e.g.
-- lead.assign for escalations), longest-standing first.
SELECT m.id
FROM memberships m
JOIN role_permissions rp ON rp.organization_id = m.organization_id AND rp.role_id = m.role_id
WHERE m.organization_id = $1 AND m.status = 'active' AND rp.permission_code = $2 AND rp.scope = 'all'
ORDER BY m.created_at, m.id
LIMIT 25;

-- name: Notify :exec
INSERT INTO notifications (id, organization_id, recipient_membership_id, notification_type, title, body, entity_type, entity_id, dedupe_key)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (organization_id, dedupe_key) WHERE dedupe_key IS NOT NULL DO NOTHING;

-- name: LockMemberLoad :exec
-- Serializes capacity checks for one member until the transaction ends.
SELECT pg_advisory_xact_lock(hashtextextended('assign|' || @membership_id::text, 0));

-- name: MemberOpenLeads :one
SELECT count(*)::int FROM leads
WHERE organization_id = $1 AND owner_membership_id = $2 AND deleted_at IS NULL
  AND status IN ('new', 'assigned', 'contacted', 'qualifying', 'qualified');
