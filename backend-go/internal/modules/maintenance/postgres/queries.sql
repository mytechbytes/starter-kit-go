-- name: GetMaintenance :one
SELECT m.enabled, m.messages, m.expected_end, m.started_at, m.updated_by, m.updated_at,
       COALESCE(p.display_name, '') AS updated_by_name
FROM maintenance m
LEFT JOIN user_profiles p ON p.user_id = m.updated_by;

-- name: SaveMaintenance :exec
INSERT INTO maintenance (enabled, messages, expected_end, started_at, updated_by)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (one) DO UPDATE
SET enabled = EXCLUDED.enabled, messages = EXCLUDED.messages, expected_end = EXCLUDED.expected_end,
    started_at = EXCLUDED.started_at, updated_by = EXCLUDED.updated_by, updated_at = now();

-- name: LockMaintenance :exec
-- Changes to the switch wait for each other until the transaction ends.
SELECT pg_advisory_xact_lock(hashtext('maintenance'));
