-- name: ListAnnouncements :many
SELECT a.id, a.level, a.role_id, COALESCE(r.name, '') AS role_name, a.starts_at, a.ends_at, a.texts, a.created_by,
       COALESCE(p.display_name, '') AS created_by_name, a.updated_at
FROM announcements a
LEFT JOIN roles r ON r.id = a.role_id
LEFT JOIN user_profiles p ON p.user_id = a.created_by
ORDER BY a.starts_at DESC, a.id DESC
LIMIT sqlc.arg(max_rows)::int OFFSET sqlc.arg(skip)::int;

-- name: CountAnnouncements :one
SELECT count(*) FROM announcements;

-- name: GetAnnouncement :one
SELECT id, level, role_id, starts_at, ends_at, texts, created_by, updated_at
FROM announcements WHERE id = $1
FOR UPDATE;

-- name: InsertAnnouncement :exec
INSERT INTO announcements (id, level, role_id, starts_at, ends_at, texts, created_by) VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: SaveAnnouncement :execrows
UPDATE announcements SET level = $2, role_id = $3, starts_at = $4, ends_at = $5, texts = $6 WHERE id = $1;

-- name: DeleteAnnouncement :execrows
DELETE FROM announcements WHERE id = $1;

-- name: CurrentAnnouncements :many
SELECT a.id, a.level, a.starts_at, a.texts
FROM announcements a
WHERE a.starts_at <= now() AND (a.ends_at IS NULL OR a.ends_at > now())
  AND (a.role_id IS NULL OR a.role_id = sqlc.narg(role_id)::uuid)
  AND NOT EXISTS (SELECT 1 FROM announcement_dismissals d WHERE d.announcement_id = a.id AND d.user_id = sqlc.arg(user_id)::uuid)
ORDER BY a.starts_at DESC, a.id DESC
LIMIT sqlc.arg(max_rows)::int;

-- name: DismissAnnouncement :exec
INSERT INTO announcement_dismissals (announcement_id, user_id) VALUES ($1, $2) ON CONFLICT DO NOTHING;
