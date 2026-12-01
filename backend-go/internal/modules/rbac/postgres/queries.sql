-- Only an active, undeleted account holds anything. Every query that grants access repeats that condition.

-- name: ListPlatformPermissions :many
SELECT p.scope, p.module, p.resource, p.action
FROM users u
JOIN user_roles ur ON ur.user_id = u.id
JOIN role_permissions rp ON rp.role_id = ur.role_id
JOIN permissions p ON p.id = rp.permission_id
WHERE u.id = $1 AND u.status = 'active' AND u.deleted_at IS NULL
ORDER BY p.scope, p.module, p.resource, p.action;

-- name: GetPlatformRole :one
SELECT r.id, r.name
FROM user_roles ur
JOIN roles r ON r.id = ur.role_id
WHERE ur.user_id = $1;

-- name: IsActiveMember :one
SELECT EXISTS (
    SELECT 1
    FROM team_members m
    JOIN teams t ON t.id = m.team_id
    JOIN users u ON u.id = m.user_id
    WHERE m.user_id = $1 AND m.team_id = $2 AND m.status = 'active'
      AND t.deleted_at IS NULL AND u.status = 'active' AND u.deleted_at IS NULL
);

-- name: ListTeamPermissions :many
SELECT p.scope, p.module, p.resource, p.action
FROM team_members m
JOIN teams t ON t.id = m.team_id
JOIN users u ON u.id = m.user_id
JOIN team_member_roles mr ON mr.member_id = m.id AND mr.team_id = m.team_id
JOIN roles r ON r.id = mr.role_id AND (r.team_id IS NULL OR r.team_id = m.team_id)
JOIN role_permissions rp ON rp.role_id = r.id
JOIN permissions p ON p.id = rp.permission_id
WHERE m.user_id = $1 AND m.team_id = $2 AND m.status = 'active'
  AND t.deleted_at IS NULL AND u.status = 'active' AND u.deleted_at IS NULL
  -- An archived team can be looked at, restored or deleted, and nothing else.
  AND (t.archived_at IS NULL OR p.action = 'read' OR (p.module = 'teams' AND p.resource = 'team' AND p.action = 'delete'))
ORDER BY p.module, p.resource, p.action;

-- name: ListMemberRoles :many
SELECT m.team_id, r.id AS role_id, r.name
FROM team_members m
JOIN team_member_roles mr ON mr.member_id = m.id
JOIN roles r ON r.id = mr.role_id
WHERE m.user_id = $1 AND m.status = 'active';

-- name: SetPlatformRole :exec
INSERT INTO user_roles (user_id, role_id, assigned_by)
VALUES ($1, $2, $3)
ON CONFLICT (user_id) DO UPDATE
SET role_id = EXCLUDED.role_id, assigned_by = EXCLUDED.assigned_by, assigned_at = now();

-- name: SetTeamRole :exec
INSERT INTO team_member_roles (member_id, team_id, role_id, assigned_by)
VALUES ($1, $2, $3, $4)
ON CONFLICT (member_id) DO UPDATE
SET role_id = EXCLUDED.role_id, assigned_by = EXCLUDED.assigned_by, assigned_at = now();

-- name: ListAllPermissions :many
SELECT scope, module, resource, action FROM permissions ORDER BY scope, module, resource, action;

-- name: FindRoleByKey :one
SELECT id, name FROM roles WHERE key = sqlc.arg(key)::text;

-- name: LockLockedRoles :many
-- Held until the transaction ends, so that two holders cannot both leave at once.
SELECT id FROM roles WHERE is_locked AND scope = 'platform' ORDER BY id FOR UPDATE;

-- name: IsLastLockedHolder :one
SELECT (EXISTS (
    SELECT 1 FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = $1 AND r.is_locked
) AND NOT EXISTS (
    SELECT 1 FROM user_roles ur
    JOIN roles r ON r.id = ur.role_id
    JOIN users u ON u.id = ur.user_id
    WHERE ur.user_id <> $1 AND r.is_locked AND u.status = 'active' AND u.deleted_at IS NULL
))::boolean AS is_last;

-- name: ListTeamRoleDefinitions :many
-- The roles a team may use: the shared ones, the most able first, then its own by name. members counts those in this
-- team who hold each.
SELECT r.id, r.team_id, r.name, r.description, r.is_system, r.is_locked,
       (SELECT count(*) FROM team_member_roles mr
        JOIN team_members m ON m.id = mr.member_id
        JOIN users u ON u.id = m.user_id
        WHERE mr.role_id = r.id AND mr.team_id = sqlc.arg(team_id)::uuid AND m.status <> 'removed' AND u.deleted_at IS NULL) AS members
FROM roles r
WHERE r.scope = 'team' AND (r.team_id IS NULL OR r.team_id = sqlc.arg(team_id)::uuid)
ORDER BY r.team_id IS NOT NULL,
         CASE WHEN r.team_id IS NULL THEN (SELECT count(*) FROM role_permissions rp WHERE rp.role_id = r.id) END DESC,
         lower(r.name), r.id;

-- name: ListTeamRolePermissions :many
SELECT rp.role_id, p.scope, p.module, p.resource, p.action
FROM roles r
JOIN role_permissions rp ON rp.role_id = r.id
JOIN permissions p ON p.id = rp.permission_id
WHERE r.scope = 'team' AND (r.team_id IS NULL OR r.team_id = sqlc.arg(team_id)::uuid)
ORDER BY p.module, p.resource, p.action;

-- name: ListTeamCatalogue :many
SELECT scope, module, resource, action, label FROM permissions WHERE scope = 'team' ORDER BY module, resource, action;

-- name: InsertTeamRole :exec
INSERT INTO roles (id, name, description, scope, team_id)
VALUES (sqlc.arg(id), sqlc.arg(name), sqlc.arg(description), 'team', sqlc.arg(team_id)::uuid);

-- name: UpdateTeamRole :exec
UPDATE roles SET name = sqlc.arg(name), description = sqlc.arg(description) WHERE id = sqlc.arg(id) AND team_id = sqlc.arg(team_id)::uuid;

-- name: ClearRolePermissions :exec
DELETE FROM role_permissions WHERE role_id = $1;

-- name: GrantTeamPermission :execrows
INSERT INTO role_permissions (role_id, role_scope, permission_id, permission_scope)
SELECT sqlc.arg(role_id), 'team', p.id, p.scope
FROM permissions p
WHERE p.scope = 'team' AND p.module = sqlc.arg(module) AND p.resource = sqlc.arg(resource) AND p.action = sqlc.arg(action);

-- name: ForgetRemovedHolders :exec
-- A removed member keeps the record of a role until that role is deleted.
DELETE FROM team_member_roles mr
USING team_members m
WHERE m.id = mr.member_id AND mr.team_id = $1 AND mr.role_id = $2 AND m.status = 'removed';

-- name: DeleteTeamRole :exec
DELETE FROM roles WHERE id = sqlc.arg(id) AND team_id = sqlc.arg(team_id)::uuid;

-- name: ListTeamHolders :many
-- The people who are active in a team and hold a permission there.
SELECT m.user_id
FROM team_members m
JOIN teams t ON t.id = m.team_id AND t.deleted_at IS NULL
JOIN users u ON u.id = m.user_id AND u.status = 'active' AND u.deleted_at IS NULL
JOIN team_member_roles mr ON mr.member_id = m.id AND mr.team_id = m.team_id
JOIN role_permissions rp ON rp.role_id = mr.role_id
JOIN permissions p ON p.id = rp.permission_id
WHERE m.team_id = sqlc.arg(team_id) AND m.status = 'active'
  AND p.scope = 'team' AND p.module = sqlc.arg(module) AND p.resource = sqlc.arg(resource) AND p.action = sqlc.arg(action)
ORDER BY m.user_id;

-- name: ListTeamsHolding :many
-- The teams in which a person holds a permission, on the same terms as ListTeamPermissions.
SELECT t.id
FROM team_members m
JOIN teams t ON t.id = m.team_id AND t.deleted_at IS NULL
JOIN users u ON u.id = m.user_id AND u.status = 'active' AND u.deleted_at IS NULL
JOIN team_member_roles mr ON mr.member_id = m.id AND mr.team_id = m.team_id
JOIN roles r ON r.id = mr.role_id AND (r.team_id IS NULL OR r.team_id = m.team_id)
JOIN role_permissions rp ON rp.role_id = r.id
JOIN permissions p ON p.id = rp.permission_id
WHERE m.user_id = sqlc.arg(user_id) AND m.status = 'active'
  AND p.scope = 'team' AND p.module = sqlc.arg(module) AND p.resource = sqlc.arg(resource) AND p.action = sqlc.arg(action)
  AND (t.archived_at IS NULL OR p.action = 'read' OR (p.module = 'teams' AND p.resource = 'team' AND p.action = 'delete'))
ORDER BY t.id;

-- name: ListRolePermissions :many
SELECT p.scope, p.module, p.resource, p.action
FROM role_permissions rp
JOIN permissions p ON p.id = rp.permission_id
WHERE rp.role_id = $1
ORDER BY p.scope, p.module, p.resource, p.action;

-- name: ListSharedRoles :many
-- The platform roles, then the team roles every team shares: built-in ones first, then by name. holders counts users,
-- or for a team role the memberships, that have each.
SELECT r.id, r.name, r.description, r.scope, r.is_system, r.is_locked,
       (CASE WHEN r.scope = 'platform' THEN
            (SELECT count(*) FROM user_roles ur JOIN users u ON u.id = ur.user_id AND u.deleted_at IS NULL WHERE ur.role_id = r.id)
       ELSE (SELECT count(*) FROM team_member_roles mr
             JOIN team_members m ON m.id = mr.member_id AND m.status <> 'removed'
             JOIN teams t ON t.id = m.team_id AND t.deleted_at IS NULL
             WHERE mr.role_id = r.id)
       END)::bigint AS holders
FROM roles r
WHERE r.team_id IS NULL
ORDER BY r.scope, r.is_system DESC, lower(r.name), r.id;

-- name: ListSharedRolePermissions :many
SELECT rp.role_id, p.scope, p.module, p.resource, p.action
FROM roles r
JOIN role_permissions rp ON rp.role_id = r.id
JOIN permissions p ON p.id = rp.permission_id
WHERE r.team_id IS NULL
ORDER BY p.scope, p.module, p.resource, p.action;

-- name: ListCatalogue :many
SELECT scope, module, resource, action, label FROM permissions ORDER BY scope, module, resource, action;

-- name: InsertSharedRole :exec
INSERT INTO roles (id, name, description, scope) VALUES ($1, $2, $3, $4);

-- name: RenameSharedRole :exec
UPDATE roles SET name = $2, description = $3 WHERE id = $1 AND team_id IS NULL;

-- name: GrantPermission :exec
INSERT INTO role_permissions (role_id, role_scope, permission_id, permission_scope)
SELECT sqlc.arg(role_id), sqlc.arg(role_scope), p.id, p.scope
FROM permissions p
WHERE p.scope = sqlc.arg(scope) AND p.module = sqlc.arg(module) AND p.resource = sqlc.arg(resource)
  AND p.action = sqlc.arg(action);

-- name: IsRoleHeld :one
SELECT (EXISTS (SELECT 1 FROM user_roles ur JOIN users u ON u.id = ur.user_id AND u.deleted_at IS NULL WHERE ur.role_id = $1)
    OR EXISTS (SELECT 1 FROM team_member_roles mr JOIN team_members m ON m.id = mr.member_id AND m.status <> 'removed'
               JOIN teams t ON t.id = m.team_id AND t.deleted_at IS NULL WHERE mr.role_id = $1)
    OR EXISTS (SELECT 1 FROM team_invitations i WHERE i.role_id = $1 AND i.status = 'pending'))::boolean AS held;

-- name: ForgetUserHolders :exec
DELETE FROM user_roles WHERE role_id = $1;

-- name: ForgetMemberHolders :exec
DELETE FROM team_member_roles WHERE role_id = $1;

-- name: DeleteSharedRole :exec
DELETE FROM roles WHERE id = $1 AND team_id IS NULL;

-- name: AnnounceRole :exec
INSERT INTO role_announcements (role_id, editor_id) VALUES ($1, $2)
ON CONFLICT (role_id) DO UPDATE
SET editor_id = EXCLUDED.editor_id, after_id = '00000000-0000-0000-0000-000000000000', created_at = now();

-- name: ClaimAnnouncement :one
-- The oldest waiting, held until the transaction ends; another worker takes the next.
SELECT a.role_id, a.editor_id, a.after_id, r.name, r.scope
FROM role_announcements a
JOIN roles r ON r.id = a.role_id
ORDER BY a.created_at, a.role_id
LIMIT 1
FOR UPDATE OF a SKIP LOCKED;

-- name: AdvanceAnnouncement :exec
UPDATE role_announcements SET after_id = $2 WHERE role_id = $1;

-- name: DeleteAnnouncement :exec
DELETE FROM role_announcements WHERE role_id = $1;

-- name: ListPlatformHolders :many
SELECT u.id
FROM user_roles ur
JOIN users u ON u.id = ur.user_id
WHERE ur.role_id = sqlc.arg(role_id) AND u.status = 'active' AND u.deleted_at IS NULL AND u.id > sqlc.arg(after_id)
ORDER BY u.id
LIMIT sqlc.arg(page_size);

-- name: ListSharedRoleHolders :many
SELECT m.id AS member_id, m.user_id, t.id AS team_id, t.name AS team_name
FROM team_member_roles mr
JOIN team_members m ON m.id = mr.member_id AND m.status = 'active'
JOIN teams t ON t.id = m.team_id AND t.deleted_at IS NULL AND t.archived_at IS NULL
JOIN users u ON u.id = m.user_id AND u.status = 'active' AND u.deleted_at IS NULL
WHERE mr.role_id = sqlc.arg(role_id) AND m.id > sqlc.arg(after_id)
ORDER BY m.id
LIMIT sqlc.arg(page_size);
