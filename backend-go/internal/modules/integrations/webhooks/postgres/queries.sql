-- name: ListWebhooks :many
SELECT w.id, w.team_id, w.url, w.description, w.events, w.secret, w.enabled, w.kept_by, w.created_at, w.updated_at,
       COALESCE(p.display_name, '') AS kept_by_name
FROM webhooks w
LEFT JOIN user_profiles p ON p.user_id = w.kept_by
WHERE w.team_id = $1
ORDER BY w.created_at, w.id;

-- name: LockWebhook :one
SELECT id, team_id, url, description, events, secret, enabled, kept_by, created_at, updated_at
FROM webhooks WHERE id = $1 AND team_id = $2
FOR UPDATE;

-- name: GetWebhook :one
SELECT w.id, w.team_id, w.url, w.description, w.events, w.secret, w.enabled, w.kept_by, w.created_at, w.updated_at
FROM webhooks w
JOIN teams t ON t.id = w.team_id AND t.deleted_at IS NULL
WHERE w.id = $1;

-- name: InsertWebhook :exec
INSERT INTO webhooks (id, team_id, url, description, events, secret, enabled, kept_by) VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: SaveWebhook :exec
UPDATE webhooks SET url = $2, description = $3, events = $4, secret = $5, enabled = $6, kept_by = $7 WHERE id = $1;

-- name: DeleteWebhook :exec
DELETE FROM webhooks WHERE id = $1;

-- name: SubscribedWebhooks :many
SELECT id FROM webhooks WHERE team_id = sqlc.arg(team_id) AND enabled AND sqlc.arg(event)::text = ANY (events) ORDER BY id;

-- name: InsertWebhookDelivery :exec
INSERT INTO webhook_deliveries (id, webhook_id, event, payload) VALUES ($1, $2, $3, $4);

-- name: ListWebhookDeliveries :many
SELECT id, webhook_id, event, payload, status, attempts, next_attempt_at, response_status, last_error, created_at, sent_at
FROM webhook_deliveries
WHERE webhook_id = sqlc.arg(webhook_id)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(max_rows)::int OFFSET sqlc.arg(skip)::int;

-- name: CountWebhookDeliveries :one
SELECT count(*) FROM webhook_deliveries WHERE webhook_id = $1;

-- name: GetWebhookDelivery :one
SELECT id, webhook_id, event, payload, status, attempts, next_attempt_at, response_status, last_error, created_at, sent_at
FROM webhook_deliveries WHERE id = $1 AND webhook_id = $2;

-- name: ClaimWebhookDeliveries :many
-- Taken up by one worker at a time: those another holds are passed over.
UPDATE webhook_deliveries d
SET status = 'sending', attempts = d.attempts + 1, next_attempt_at = now() + make_interval(secs => sqlc.arg(lease_seconds)::int)
WHERE d.id IN (
    SELECT due.id FROM webhook_deliveries due
    WHERE due.status IN ('pending', 'sending') AND due.next_attempt_at <= now()
    ORDER BY due.next_attempt_at, due.id
    LIMIT sqlc.arg(max_rows)::int
    FOR UPDATE SKIP LOCKED
)
RETURNING d.id, d.webhook_id, d.event, d.payload, d.status, d.attempts, d.next_attempt_at, d.response_status, d.last_error,
          d.created_at, d.sent_at;

-- name: FinishWebhookDelivery :exec
UPDATE webhook_deliveries
SET status = sqlc.arg(status)::text, response_status = sqlc.narg(response_status), last_error = sqlc.narg(last_error),
    sent_at = CASE WHEN sqlc.arg(status)::text = 'sent' THEN now() END
WHERE id = sqlc.arg(id);

-- name: RetryWebhookDelivery :exec
UPDATE webhook_deliveries
SET status = 'pending', next_attempt_at = sqlc.arg(next_attempt_at), response_status = sqlc.narg(response_status),
    last_error = sqlc.narg(last_error)
WHERE id = sqlc.arg(id);

-- name: PruneWebhookDeliveries :execrows
DELETE FROM webhook_deliveries WHERE created_at < sqlc.arg(before)::timestamptz AND status NOT IN ('pending', 'sending');

-- name: ListSealedWebhookSecrets :many
SELECT id, secret FROM webhooks WHERE id > sqlc.arg(after)::uuid ORDER BY id LIMIT sqlc.arg(max_rows)::int;

-- name: ReplaceWebhookSecret :execrows
UPDATE webhooks SET secret = sqlc.arg(value)::bytea WHERE id = sqlc.arg(id) AND secret = sqlc.arg(old)::bytea;
