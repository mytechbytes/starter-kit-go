-- name: ListFlags :many
SELECT f.key, f.name, f.description, f.enabled, f.updated_by, f.updated_at, COALESCE(p.display_name, '') AS updated_by_name,
       f.targeted, f.plan_ids, f.team_ids, f.percent
FROM feature_flags f
LEFT JOIN user_profiles p ON p.user_id = f.updated_by
ORDER BY f.key;

-- name: InsertFlag :exec
INSERT INTO feature_flags (key, name, description, enabled, updated_by) VALUES ($1, $2, $3, $4, $5);

-- name: SaveFlag :exec
INSERT INTO feature_flags (key, name, description, enabled, updated_by, targeted, plan_ids, team_ids, percent)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (key) DO UPDATE
SET name = EXCLUDED.name, description = EXCLUDED.description, enabled = EXCLUDED.enabled, updated_by = EXCLUDED.updated_by,
    targeted = EXCLUDED.targeted, plan_ids = EXCLUDED.plan_ids, team_ids = EXCLUDED.team_ids, percent = EXCLUDED.percent;

-- name: DeleteFlag :execrows
DELETE FROM feature_flags WHERE key = $1;

-- name: LockFlags :exec
-- Changes to flags wait for each other until the transaction ends.
SELECT pg_advisory_xact_lock(hashtext('feature_flags'));
