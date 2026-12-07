-- name: SlugTaken :one
SELECT org_slug_taken(@slug::text)::boolean AS taken;

-- name: InsertOrganization :one
INSERT INTO organizations (id, name, slug, industry, country_code, currency, timezone, language, settings)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: GetOrganization :one
SELECT * FROM organizations WHERE id = $1;

-- name: UpdateOrganization :one
UPDATE organizations SET
    name = COALESCE(sqlc.narg('name'), name),
    legal_name = COALESCE(sqlc.narg('legal_name'), legal_name),
    industry = COALESCE(sqlc.narg('industry'), industry),
    country_code = COALESCE(sqlc.narg('country_code'), country_code),
    currency = COALESCE(sqlc.narg('currency'), currency),
    timezone = COALESCE(sqlc.narg('timezone'), timezone),
    language = COALESCE(sqlc.narg('language'), language),
    version = version + 1,
    updated_at = now()
WHERE id = @id AND version = @expected_version
RETURNING *;

-- name: InsertMembership :exec
INSERT INTO memberships (id, organization_id, user_id, role_id, status, joined_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: ListUserOrganizations :many
SELECT o.id, o.name, o.slug, o.status, m.id AS membership_id, r.key AS role_key, r.name AS role_name
FROM memberships m
JOIN organizations o ON o.id = m.organization_id
JOIN roles r ON r.organization_id = m.organization_id AND r.id = m.role_id
WHERE m.user_id = $1 AND m.status = 'active'
ORDER BY o.name, o.id;

-- name: ListMembers :many
SELECT m.id, m.user_id, u.full_name, u.email, m.status, r.key AS role_key, r.name AS role_name,
       m.joined_at, m.created_at, m.version
FROM memberships m
JOIN users u ON u.id = m.user_id
JOIN roles r ON r.organization_id = m.organization_id AND r.id = m.role_id
WHERE m.organization_id = @organization_id AND m.status <> 'removed'
  AND (sqlc.narg('after_created_at')::timestamptz IS NULL
       OR (m.created_at, m.id) > (sqlc.narg('after_created_at')::timestamptz, sqlc.narg('after_id')::uuid))
ORDER BY m.created_at, m.id
LIMIT @row_limit;

-- name: GetMember :one
SELECT m.id, m.user_id, m.role_id, m.status, m.version, m.joined_at, m.created_at,
       u.full_name, u.email, r.key AS role_key, r.name AS role_name
FROM memberships m
JOIN users u ON u.id = m.user_id
JOIN roles r ON r.organization_id = m.organization_id AND r.id = m.role_id
WHERE m.organization_id = $1 AND m.id = $2;

-- name: GetMembershipByUser :one
SELECT id, status, role_id FROM memberships WHERE organization_id = $1 AND user_id = $2;

-- name: CountActiveOwners :one
SELECT count(*) FROM memberships m
JOIN roles r ON r.organization_id = m.organization_id AND r.id = m.role_id
WHERE m.organization_id = $1 AND m.status = 'active' AND r.key = 'owner';

-- name: UpdateMembership :one
UPDATE memberships SET role_id = $3, status = $4, version = version + 1, updated_at = now()
WHERE organization_id = $1 AND id = $2 AND version = @expected_version
RETURNING id;

-- name: ReactivateMembership :exec
UPDATE memberships SET role_id = $3, status = 'active', joined_at = now(), version = version + 1, updated_at = now()
WHERE organization_id = $1 AND id = $2;

-- name: RoleIDByKey :one
SELECT id FROM roles WHERE organization_id = $1 AND key = $2;

-- name: UpdateSettings :one
UPDATE organizations SET settings = $2, version = version + 1, updated_at = now()
WHERE id = $1 AND version = @expected_version
RETURNING *;

-- name: InsertInvitation :exec
INSERT INTO invitations (id, organization_id, email, role_id, team_id, token_hash, invited_by, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: GetInvitation :one
SELECT * FROM invitations WHERE organization_id = $1 AND id = $2;

-- name: ListPendingInvitations :many
SELECT i.id, i.email, i.expires_at, i.created_at, r.key AS role_key, r.name AS role_name, i.team_id
FROM invitations i
JOIN roles r ON r.organization_id = i.organization_id AND r.id = i.role_id
WHERE i.organization_id = $1 AND i.accepted_at IS NULL AND i.revoked_at IS NULL
ORDER BY i.created_at DESC
LIMIT 200;

-- name: SetInvitationToken :exec
UPDATE invitations SET token_hash = $3, expires_at = $4
WHERE organization_id = $1 AND id = $2 AND accepted_at IS NULL AND revoked_at IS NULL;

-- name: RevokeInvitation :execrows
UPDATE invitations SET revoked_at = now()
WHERE organization_id = $1 AND id = $2 AND accepted_at IS NULL AND revoked_at IS NULL;

-- name: AcceptInvitation :execrows
UPDATE invitations SET accepted_at = now(), accepted_membership_id = $3
WHERE organization_id = $1 AND id = $2 AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at > now();

-- name: ActiveMemberEmailExists :one
SELECT EXISTS (
    SELECT 1 FROM memberships m JOIN users u ON u.id = m.user_id
    WHERE m.organization_id = $1 AND u.email = $2 AND m.status IN ('active', 'suspended')
)::boolean AS exists;

-- name: InsertTeam :one
INSERT INTO teams (id, organization_id, name, description, manager_membership_id)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetTeam :one
SELECT * FROM teams WHERE organization_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: ListTeams :many
SELECT t.*, (SELECT count(*) FROM team_members tm WHERE tm.organization_id = t.organization_id AND tm.team_id = t.id)::int AS member_count
FROM teams t WHERE t.organization_id = $1 AND t.deleted_at IS NULL ORDER BY lower(t.name);

-- name: UpdateTeam :one
UPDATE teams SET
    name = COALESCE(sqlc.narg('name'), name),
    description = COALESCE(sqlc.narg('description'), description),
    manager_membership_id = CASE WHEN @set_manager::boolean THEN sqlc.narg('manager_membership_id') ELSE manager_membership_id END,
    version = version + 1, updated_at = now()
WHERE organization_id = @organization_id AND id = @id AND version = @expected_version AND deleted_at IS NULL
RETURNING *;

-- name: DeleteTeam :execrows
UPDATE teams SET deleted_at = now(), updated_at = now() WHERE organization_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: AddTeamMember :exec
INSERT INTO team_members (organization_id, team_id, membership_id) VALUES ($1, $2, $3)
ON CONFLICT DO NOTHING;

-- name: RemoveTeamMember :execrows
DELETE FROM team_members WHERE organization_id = $1 AND team_id = $2 AND membership_id = $3;

-- name: ListTeamMembers :many
SELECT m.id, u.full_name, u.email, r.key AS role_key
FROM team_members tm
JOIN memberships m ON m.organization_id = tm.organization_id AND m.id = tm.membership_id
JOIN users u ON u.id = m.user_id
JOIN roles r ON r.organization_id = m.organization_id AND r.id = m.role_id
WHERE tm.organization_id = $1 AND tm.team_id = $2
ORDER BY u.full_name;
