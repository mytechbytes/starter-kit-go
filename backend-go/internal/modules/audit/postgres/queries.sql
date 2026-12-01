-- name: InsertEntry :exec
INSERT INTO audit_logs (id, actor_user_id, team_id, category, action, target_type, target_id, ip, user_agent, metadata)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);

-- name: ListByActor :many
SELECT id, action, created_at FROM audit_logs
WHERE actor_user_id = sqlc.arg(actor_id)::uuid
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(max_rows)::int;

-- name: ListSecurityEvents :many
-- What a person did to their account, and what was done to it. Sign-ins have a history of their own.
SELECT id, action, ip, user_agent, created_at
FROM audit_logs
WHERE category IN ('security', 'account') AND action <> 'session.started'
  AND (actor_user_id = sqlc.arg(user_id)::uuid OR (target_type = 'user' AND target_id = sqlc.arg(user_id)::uuid))
ORDER BY CASE WHEN sqlc.arg(ascending)::boolean THEN created_at END ASC, created_at DESC, id DESC
LIMIT sqlc.arg(max_rows)::int OFFSET sqlc.arg(skip)::int;

-- name: CountSecurityEvents :one
SELECT count(*) FROM audit_logs
WHERE category IN ('security', 'account') AND action <> 'session.started'
  AND (actor_user_id = sqlc.arg(user_id)::uuid OR (target_type = 'user' AND target_id = sqlc.arg(user_id)::uuid));
