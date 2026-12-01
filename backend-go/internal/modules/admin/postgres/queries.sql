-- name: GetSetting :one
SELECT value FROM system_settings WHERE key = $1;

-- name: SetSetting :exec
INSERT INTO system_settings (key, value, updated_by) VALUES (sqlc.arg(key), sqlc.arg(value), sqlc.arg(updated_by)::uuid)
ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_by = EXCLUDED.updated_by;
