-- name: InsertKey :exec
INSERT INTO api_keys (id, team_id, name, prefix, secret_hash, permissions, rate_per_minute, created_by, created_at, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);

-- name: GetKeyByHash :one
SELECT k.id, k.team_id, k.name, k.permissions, k.rate_per_minute, k.created_by, k.expires_at, k.revoked_at
FROM api_keys k
JOIN teams t ON t.id = k.team_id AND t.deleted_at IS NULL
WHERE k.secret_hash = $1;

-- name: ListKeys :many
SELECT k.id, k.team_id, k.name, k.prefix, k.permissions, k.rate_per_minute, k.created_by, k.created_at, k.expires_at,
       k.last_used_at, k.revoked_at, COALESCE(p.display_name, '') AS created_by_name
FROM api_keys k
LEFT JOIN user_profiles p ON p.user_id = k.created_by
WHERE k.team_id = sqlc.arg(team_id)
ORDER BY k.created_at DESC, k.id DESC
LIMIT sqlc.arg(max_rows)::int;

-- name: CountLiveKeys :one
SELECT count(*) FROM api_keys WHERE team_id = $1 AND revoked_at IS NULL AND expires_at > now();

-- name: RevokeKey :execrows
UPDATE api_keys SET revoked_at = now(), revoked_by = sqlc.arg(revoked_by)::uuid
WHERE id = sqlc.arg(id) AND team_id = sqlc.arg(team_id) AND revoked_at IS NULL;

-- name: TouchKey :exec
UPDATE api_keys SET last_used_at = now()
WHERE id = $1 AND (last_used_at IS NULL OR last_used_at < now() - interval '1 minute');
