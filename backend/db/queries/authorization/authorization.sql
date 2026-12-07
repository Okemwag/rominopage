-- name: InsertRole :exec
INSERT INTO roles (id, organization_id, key, name, description, is_system)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: InsertRoleGrants :exec
INSERT INTO role_permissions (organization_id, role_id, permission_code, scope)
SELECT @organization_id::uuid, @role_id::uuid, unnest(@codes::text[]), unnest(@scopes::text[]);

-- name: LoadGrants :many
SELECT m.id AS membership_id, m.status AS membership_status, r.key AS role_key,
       rp.permission_code, rp.scope
FROM memberships m
JOIN roles r ON r.organization_id = m.organization_id AND r.id = m.role_id
LEFT JOIN role_permissions rp ON rp.organization_id = m.organization_id AND rp.role_id = r.id
WHERE m.organization_id = @organization_id AND m.user_id = @user_id;

-- name: ListRoles :many
SELECT r.id, r.key, r.name, r.description, r.is_system,
       COALESCE(
           jsonb_object_agg(rp.permission_code, rp.scope) FILTER (WHERE rp.permission_code IS NOT NULL),
           '{}'::jsonb
       )::jsonb AS grants
FROM roles r
LEFT JOIN role_permissions rp ON rp.organization_id = r.organization_id AND rp.role_id = r.id
WHERE r.organization_id = @organization_id
GROUP BY r.id
ORDER BY r.is_system DESC, r.name;

-- name: ListPermissionCatalog :many
SELECT code, description FROM permissions ORDER BY code;

-- name: TeamsOfMember :many
SELECT team_id FROM team_members WHERE organization_id = $1 AND membership_id = $2;

-- name: ColleagueMembershipIDs :many
SELECT DISTINCT tm2.membership_id
FROM team_members tm1
JOIN team_members tm2 ON tm2.organization_id = tm1.organization_id AND tm2.team_id = tm1.team_id
WHERE tm1.organization_id = $1 AND tm1.membership_id = $2;

-- name: GetRole :one
SELECT * FROM roles WHERE organization_id = $1 AND id = $2;

-- name: UpdateRole :exec
UPDATE roles SET name = $3, description = $4, updated_at = now() WHERE organization_id = $1 AND id = $2;

-- name: DeleteRoleGrants :exec
DELETE FROM role_permissions WHERE organization_id = $1 AND role_id = $2;

-- name: DeleteRole :exec
DELETE FROM roles WHERE organization_id = $1 AND id = $2;

-- name: RoleMemberCount :one
SELECT count(*) FROM memberships WHERE organization_id = $1 AND role_id = $2 AND status <> 'removed';

-- name: RoleGrants :many
SELECT permission_code, scope FROM role_permissions WHERE organization_id = $1 AND role_id = $2;
