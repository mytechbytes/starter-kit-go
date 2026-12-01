-- name: SlugExists :one
SELECT EXISTS (SELECT 1 FROM teams WHERE slug = $1 AND deleted_at IS NULL);

-- name: CreateTeam :exec
INSERT INTO teams (id, name, slug, description, owner_user_id, is_personal)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: FindTeamByOwnerAndName :one
SELECT id, name, slug, description, owner_user_id, is_personal
FROM teams
WHERE owner_user_id = $1 AND name = $2 AND deleted_at IS NULL
LIMIT 1;

-- name: GetTeam :one
SELECT id, name, slug, description, owner_user_id, is_personal, logo_file_id, settings, archived_at, created_at
FROM teams
WHERE id = $1 AND deleted_at IS NULL;

-- name: LockTeam :one
-- Held until the transaction ends: changes to one team's members, invitations and roles happen one after another.
SELECT id, name, slug, description, owner_user_id, is_personal, logo_file_id, settings, archived_at, created_at
FROM teams
WHERE id = $1 AND deleted_at IS NULL
FOR UPDATE;

-- name: UpdateTeam :exec
UPDATE teams SET name = $2, description = $3, settings = $4 WHERE id = $1;

-- name: SetTeamArchived :exec
UPDATE teams SET archived_at = CASE WHEN sqlc.arg(archived)::boolean THEN now() END WHERE id = sqlc.arg(id);

-- name: SetTeamOwner :exec
UPDATE teams SET owner_user_id = $2 WHERE id = $1;

-- name: SetTeamLogo :exec
UPDATE teams SET logo_file_id = $2 WHERE id = $1;

-- name: CreateMember :exec
INSERT INTO team_members (id, team_id, user_id, status, added_by)
VALUES ($1, $2, $3, 'active', $4);

-- name: GetMember :one
SELECT m.id, m.team_id, m.user_id, m.status, m.joined_at, mr.role_id
FROM team_members m
JOIN users u ON u.id = m.user_id
LEFT JOIN team_member_roles mr ON mr.member_id = m.id
WHERE m.id = $1 AND m.team_id = $2 AND u.deleted_at IS NULL;

-- name: GetMemberOfUser :one
SELECT m.id, m.team_id, m.user_id, m.status, m.joined_at, mr.role_id
FROM team_members m
JOIN users u ON u.id = m.user_id
LEFT JOIN team_member_roles mr ON mr.member_id = m.id
WHERE m.team_id = $1 AND m.user_id = $2 AND u.deleted_at IS NULL;

-- name: SetMemberStatus :exec
UPDATE team_members
SET status = sqlc.arg(status)::text,
    suspended_at = CASE WHEN sqlc.arg(status)::text = 'suspended' THEN now() END,
    removed_at = CASE WHEN sqlc.arg(status)::text = 'removed' THEN now() END
WHERE id = sqlc.arg(id);

-- name: RejoinMember :exec
-- Someone who was removed comes back under the same membership.
UPDATE team_members
SET status = 'active', joined_at = now(), suspended_at = NULL, removed_at = NULL, added_by = $2
WHERE id = $1 AND status = 'removed';

-- name: ListActiveMemberships :many
SELECT m.id AS member_id, m.team_id, m.joined_at, t.name, t.slug, t.is_personal, t.logo_file_id, t.archived_at
FROM team_members m
JOIN teams t ON t.id = m.team_id
WHERE m.user_id = $1 AND m.status = 'active' AND t.deleted_at IS NULL
ORDER BY t.is_personal DESC, lower(t.name), t.id;

-- name: MembershipExists :one
SELECT EXISTS (SELECT 1 FROM team_members WHERE team_id = $1 AND user_id = $2);

-- name: LockOwnedTeams :many
-- Held until the transaction ends, so that nobody joins a team while its owner leaves.
SELECT id, name, logo_file_id FROM teams WHERE owner_user_id = $1 AND deleted_at IS NULL ORDER BY id FOR UPDATE;

-- name: HasOtherMembers :one
SELECT EXISTS (
    SELECT 1 FROM team_members m
    JOIN users u ON u.id = m.user_id
    WHERE m.team_id = sqlc.arg(team_id) AND m.user_id <> sqlc.arg(user_id) AND m.status <> 'removed' AND u.deleted_at IS NULL
);

-- name: DeleteTeam :exec
UPDATE teams SET deleted_at = now(), logo_file_id = NULL WHERE id = $1 AND deleted_at IS NULL;

-- name: LockDeletedTeam :one
SELECT id, name, slug, description, owner_user_id, is_personal, logo_file_id, settings, archived_at, created_at
FROM teams
WHERE id = $1 AND deleted_at IS NOT NULL
FOR UPDATE;

-- name: UndeleteTeam :exec
UPDATE teams SET deleted_at = NULL, slug = $2 WHERE id = $1 AND deleted_at IS NOT NULL;

-- name: MembersWithoutRole :many
SELECT m.id FROM team_members m
WHERE m.team_id = $1 AND m.status <> 'removed'
  AND NOT EXISTS (SELECT 1 FROM team_member_roles mr WHERE mr.member_id = m.id)
ORDER BY m.id;

-- name: RemoveMemberships :exec
UPDATE team_members SET status = 'removed', removed_at = now() WHERE user_id = $1 AND status <> 'removed';

-- name: ShareTeam :one
SELECT EXISTS (
    SELECT 1 FROM team_members a
    JOIN team_members b ON b.team_id = a.team_id
    JOIN teams t ON t.id = a.team_id
    WHERE a.user_id = sqlc.arg(first) AND b.user_id = sqlc.arg(second)
      AND a.status = 'active' AND b.status = 'active' AND t.deleted_at IS NULL
);

-- name: InsertInvitation :exec
INSERT INTO team_invitations (id, team_id, email, role_id, token_hash, invited_by, expires_at)
VALUES (sqlc.arg(id), sqlc.arg(team_id), sqlc.arg(email), sqlc.arg(role_id)::uuid, sqlc.arg(token_hash),
    sqlc.arg(invited_by)::uuid, sqlc.arg(expires_at));

-- name: GetInvitation :one
SELECT id, team_id, email, role_id, status, invited_by, expires_at, sent_count, last_sent_at, created_at
FROM team_invitations
WHERE id = $1 AND team_id = $2;

-- name: FindInvitationByToken :one
SELECT id, team_id, email, role_id, status, invited_by, expires_at, sent_count, last_sent_at, created_at
FROM team_invitations
WHERE token_hash = $1;

-- name: FindPendingInvitation :one
SELECT id, team_id, email, role_id, status, invited_by, expires_at, sent_count, last_sent_at, created_at
FROM team_invitations
WHERE team_id = sqlc.arg(team_id) AND email = lower(sqlc.arg(email)::text) AND status = 'pending';

-- name: RenewInvitation :exec
UPDATE team_invitations
SET token_hash = sqlc.arg(token_hash), invited_by = sqlc.arg(invited_by)::uuid, expires_at = sqlc.arg(expires_at),
    sent_count = sent_count + 1, last_sent_at = now()
WHERE id = sqlc.arg(id) AND status = 'pending';

-- name: AnswerInvitation :execrows
UPDATE team_invitations SET status = $2, responded_at = now() WHERE id = $1 AND status = 'pending';

-- name: CancelInvitationsOfTeam :exec
UPDATE team_invitations SET status = 'cancelled', responded_at = now() WHERE team_id = $1 AND status = 'pending';

-- name: CancelInvitationsSentBy :exec
UPDATE team_invitations SET status = 'cancelled', responded_at = now()
WHERE team_id = sqlc.arg(team_id) AND invited_by = sqlc.arg(inviter)::uuid AND status = 'pending';

-- name: CancelAllInvitationsSentBy :exec
UPDATE team_invitations SET status = 'cancelled', responded_at = now()
WHERE invited_by = sqlc.arg(inviter)::uuid AND status = 'pending';

-- name: DeleteInvitationsTo :exec
-- An invitation holds the address it was sent to, which goes when its owner's account does.
DELETE FROM team_invitations i
USING users u
WHERE u.id = $1 AND i.email = lower(u.email);

-- name: RoleInUse :one
SELECT (EXISTS (
    SELECT 1 FROM team_member_roles mr
    JOIN team_members m ON m.id = mr.member_id
    WHERE mr.team_id = sqlc.arg(team_id) AND mr.role_id = sqlc.arg(role_id) AND m.status <> 'removed'
) OR EXISTS (
    SELECT 1 FROM team_invitations i
    WHERE i.team_id = sqlc.arg(team_id) AND i.role_id = sqlc.arg(role_id)::uuid AND i.status = 'pending'
))::boolean AS in_use;

-- name: RoleHolders :many
SELECT m.user_id FROM team_member_roles mr
JOIN team_members m ON m.id = mr.member_id
WHERE mr.team_id = sqlc.arg(team_id) AND mr.role_id = sqlc.arg(role_id) AND m.status = 'active'
ORDER BY m.user_id;

-- name: ListInvitationsTo :many
SELECT i.id, i.team_id, i.email, i.role_id, i.status, i.invited_by, i.expires_at, i.sent_count, i.last_sent_at, i.created_at
FROM team_invitations i
JOIN teams t ON t.id = i.team_id AND t.deleted_at IS NULL
WHERE i.email = sqlc.arg(email)::text AND i.status = 'pending' AND i.expires_at > now()
ORDER BY i.created_at DESC, i.id;

-- name: GetAnyInvitation :one
-- Not for a team's screens, which name the team: this is for the person invited, whose address the caller checks.
SELECT id, team_id, email, role_id, status, invited_by, expires_at, sent_count, last_sent_at, created_at
FROM team_invitations
WHERE id = $1;

-- name: PruneInvitations :execrows
-- Those answered or cancelled, and those left unanswered, long ago.
DELETE FROM team_invitations
WHERE (status <> 'pending' AND COALESCE(responded_at, updated_at) < sqlc.arg(before)::timestamptz)
   OR (status = 'pending' AND expires_at < sqlc.arg(before)::timestamptz);

-- name: CountSeats :one
SELECT
    (SELECT count(*) FROM team_members m WHERE m.team_id = sqlc.arg(team_id)::uuid AND m.status <> 'removed')::int AS members,
    (SELECT count(*) FROM team_invitations i WHERE i.team_id = sqlc.arg(team_id)::uuid AND i.status = 'pending'
        AND i.expires_at > now() AND i.email <> sqlc.arg(except_email)::text)::int AS invited;
