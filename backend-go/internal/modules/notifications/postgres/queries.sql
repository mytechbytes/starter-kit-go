-- name: InsertDelivery :exec
INSERT INTO notification_deliveries (id, user_id, channel, destination, event_type, content_encrypted, expires_at, notification_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: ClaimDelivery :one
-- Taken by one worker only. One that was taken long ago and never finished is taken again.
UPDATE notification_deliveries
SET status = 'sending', attempts = attempts + 1, next_attempt_at = now() + interval '5 minutes'
WHERE id = $1 AND status IN ('pending', 'sending') AND next_attempt_at <= now()
RETURNING id, channel, destination, event_type, content_encrypted, attempts, expires_at;

-- name: FinishDelivery :exec
UPDATE notification_deliveries
SET status = $2, content_encrypted = NULL, last_error = $3,
    sent_at = CASE WHEN $2 = 'sent' THEN now() END
WHERE id = $1;

-- name: RetryDelivery :exec
UPDATE notification_deliveries SET status = 'pending', next_attempt_at = $2, last_error = $3 WHERE id = $1;

-- name: DueDeliveries :many
SELECT id FROM notification_deliveries
WHERE status IN ('pending', 'sending') AND next_attempt_at <= now()
ORDER BY next_attempt_at
LIMIT $1;

-- name: DeleteDeliveriesOfUser :exec
DELETE FROM notification_deliveries WHERE user_id = sqlc.arg(user_id)::uuid;

-- name: InsertNotification :exec
INSERT INTO notifications (id, user_id, team_id, category, event_type, title, body, link)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: CountUnread :one
SELECT count(*) FROM notifications
WHERE user_id = $1 AND read_at IS NULL AND archived_at IS NULL AND deleted_at IS NULL;

-- name: MarkRead :execrows
UPDATE notifications SET read_at = now()
WHERE user_id = sqlc.arg(user_id) AND id = ANY (sqlc.arg(ids)::uuid[]) AND read_at IS NULL AND deleted_at IS NULL;

-- name: MarkUnread :execrows
UPDATE notifications SET read_at = NULL
WHERE user_id = sqlc.arg(user_id) AND id = ANY (sqlc.arg(ids)::uuid[]) AND read_at IS NOT NULL AND deleted_at IS NULL;

-- name: MarkAllRead :execrows
UPDATE notifications SET read_at = now()
WHERE user_id = $1 AND read_at IS NULL AND archived_at IS NULL AND deleted_at IS NULL;

-- name: Archive :execrows
-- What is put away has been dealt with.
UPDATE notifications SET archived_at = now(), read_at = COALESCE(read_at, now())
WHERE user_id = sqlc.arg(user_id) AND id = ANY (sqlc.arg(ids)::uuid[]) AND archived_at IS NULL AND deleted_at IS NULL;

-- name: Unarchive :execrows
UPDATE notifications SET archived_at = NULL
WHERE user_id = sqlc.arg(user_id) AND id = ANY (sqlc.arg(ids)::uuid[]) AND archived_at IS NOT NULL AND deleted_at IS NULL;

-- name: DeleteNotifications :execrows
-- The row stays for the deliveries that point to it; its words do not.
UPDATE notifications SET deleted_at = now(), title = '', body = '', link = NULL
WHERE user_id = sqlc.arg(user_id) AND id = ANY (sqlc.arg(ids)::uuid[]) AND deleted_at IS NULL;

-- name: EraseNotifications :exec
DELETE FROM notifications WHERE user_id = $1;

-- name: ListPreferences :many
SELECT category, channel, enabled FROM notification_preferences WHERE user_id = $1 ORDER BY category, channel;

-- name: SetPreference :exec
INSERT INTO notification_preferences (user_id, category, channel, enabled)
VALUES ($1, $2, $3, $4)
ON CONFLICT (user_id, category, channel) DO UPDATE SET enabled = EXCLUDED.enabled, updated_at = now();

-- name: ErasePreferences :exec
DELETE FROM notification_preferences WHERE user_id = $1;

-- name: GetTemplate :one
SELECT subject, body, updated_at FROM notification_templates WHERE event_type = $1 AND channel = $2 AND locale = $3;

-- name: ListTemplates :many
SELECT event_type, channel, subject, body, updated_at FROM notification_templates WHERE locale = $1 ORDER BY event_type, channel;

-- name: SaveTemplate :exec
INSERT INTO notification_templates (event_type, channel, locale, subject, body, updated_by)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (event_type, channel, locale) DO UPDATE
SET subject = EXCLUDED.subject, body = EXCLUDED.body, updated_by = EXCLUDED.updated_by, updated_at = now();

-- name: DeleteTemplate :execrows
DELETE FROM notification_templates WHERE event_type = $1 AND channel = $2 AND locale = $3;

-- name: PruneDeliveries :execrows
-- Only what is finished with: a message still waiting stays.
DELETE FROM notification_deliveries WHERE status IN ('sent', 'failed', 'skipped') AND created_at < $1;

-- name: PruneNotifications :execrows
DELETE FROM notifications
WHERE created_at < sqlc.arg(before)::timestamptz OR deleted_at < sqlc.arg(deleted_before)::timestamptz;

-- name: LockDevices :exec
-- Changes to one person's browsers wait for each other until the transaction ends.
SELECT pg_advisory_xact_lock(hashtext('push_subscriptions:' || sqlc.arg(user_id)::uuid::text));

-- name: SaveDevice :exec
INSERT INTO push_subscriptions (id, user_id, session_id, endpoint_hash, subscription, device)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (endpoint_hash) DO UPDATE
SET user_id = EXCLUDED.user_id, session_id = EXCLUDED.session_id, subscription = EXCLUDED.subscription, device = EXCLUDED.device;

-- name: ListDevices :many
-- Live leaves out a browser whose sign-in has been ended, has run out or is gone: nothing more goes to it.
SELECT d.id, d.user_id, d.session_id, d.endpoint_hash, d.subscription, d.device, d.created_at
FROM push_subscriptions d
LEFT JOIN user_sessions s ON s.id = d.session_id
WHERE d.user_id = sqlc.arg(user_id)
  AND (NOT sqlc.arg(live)::boolean OR (s.id IS NOT NULL AND s.revoked_at IS NULL AND s.expires_at > now()))
ORDER BY d.created_at DESC, d.id DESC;

-- name: DeleteDevice :execrows
DELETE FROM push_subscriptions WHERE id = $1 AND user_id = $2;

-- name: ForgetDevice :exec
DELETE FROM push_subscriptions WHERE endpoint_hash = $1;

-- name: DeleteDevicesOfUser :exec
DELETE FROM push_subscriptions WHERE user_id = $1;

-- name: ListSealedDeliveries :many
SELECT id, content_encrypted FROM notification_deliveries
WHERE content_encrypted IS NOT NULL AND id > sqlc.arg(after)::uuid ORDER BY id LIMIT sqlc.arg(max_rows)::int;

-- name: ReplaceDeliveryContent :execrows
UPDATE notification_deliveries SET content_encrypted = sqlc.arg(value)::bytea
WHERE id = sqlc.arg(id) AND content_encrypted = sqlc.arg(old)::bytea;

-- name: ListSealedDevices :many
SELECT id, endpoint_hash, subscription FROM push_subscriptions WHERE id > sqlc.arg(after)::uuid ORDER BY id LIMIT sqlc.arg(max_rows)::int;

-- name: ReplaceDeviceSubscription :execrows
UPDATE push_subscriptions SET subscription = sqlc.arg(value)::bytea
WHERE id = sqlc.arg(id) AND subscription = sqlc.arg(old)::bytea;
