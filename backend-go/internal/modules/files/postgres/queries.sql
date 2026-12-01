-- name: InsertFile :exec
INSERT INTO files (id, owner_user_id, team_id, kind, storage_key, content_type, size_bytes) VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: GetFile :one
SELECT id, owner_user_id, team_id, kind, storage_key, content_type, size_bytes, created_at FROM files WHERE id = $1;

-- name: DeleteFile :one
DELETE FROM files WHERE id = $1 RETURNING storage_key;

-- name: ListStoredFiles :many
-- Every file in the order of its key, a page at a time: for moving them between stores.
SELECT storage_key, size_bytes FROM files WHERE storage_key > sqlc.arg(after)::text ORDER BY storage_key LIMIT sqlc.arg(max_rows)::int;
