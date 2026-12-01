-- Integrations: keys programs call the API with, and webhooks that tell other systems what happens in a team.
BEGIN;

CREATE TABLE api_keys (
    id              uuid PRIMARY KEY,
    team_id         uuid        NOT NULL REFERENCES teams (id),
    name            text        NOT NULL CHECK (btrim(name) <> '' AND length(name) <= 80),
    -- The first characters of the key, to tell keys apart. The key itself is never stored: only its hash.
    prefix          text        NOT NULL CHECK (length(prefix) <= 16),
    secret_hash     bytea       NOT NULL,
    -- The most the key may do in its team; at each use it may also do no more than its maker still can.
    permissions     text[]      NOT NULL CHECK (cardinality(permissions) > 0),
    rate_per_minute integer     NOT NULL CHECK (rate_per_minute BETWEEN 1 AND 1000),
    created_by      uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at      timestamptz NOT NULL DEFAULT now(),
    expires_at      timestamptz NOT NULL,
    last_used_at    timestamptz,
    revoked_at      timestamptz,
    revoked_by      uuid REFERENCES users (id) ON DELETE SET NULL,
    CONSTRAINT api_keys_secret_key UNIQUE (secret_hash),
    CONSTRAINT api_keys_expiry CHECK (expires_at > created_at)
);
CREATE INDEX api_keys_team_idx ON api_keys (team_id, created_at DESC);
CREATE INDEX api_keys_created_by_idx ON api_keys (created_by);

CREATE TABLE webhooks (
    id          uuid PRIMARY KEY,
    team_id     uuid        NOT NULL REFERENCES teams (id),
    url         text        NOT NULL CHECK (length(url) <= 1000),
    description text        NOT NULL DEFAULT '' CHECK (length(description) <= 200),
    events      text[]      NOT NULL CHECK (cardinality(events) > 0),
    -- What deliveries are signed with, encrypted.
    secret      bytea       NOT NULL,
    enabled     boolean     NOT NULL DEFAULT true,
    -- Who last set it up: it sends only while that person could still set it up.
    kept_by     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX webhooks_team_idx ON webhooks (team_id);
CREATE INDEX webhooks_kept_by_idx ON webhooks (kept_by);
CREATE TRIGGER webhooks_updated_at BEFORE UPDATE ON webhooks FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE webhook_deliveries (
    id              uuid PRIMARY KEY,
    webhook_id      uuid        NOT NULL REFERENCES webhooks (id) ON DELETE CASCADE,
    event           text        NOT NULL CHECK (event ~ '^[a-z_]+(\.[a-z_]+)+$'),
    -- What is sent, as it was when the event happened.
    payload         jsonb       NOT NULL,
    status          text        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'sending', 'sent', 'failed', 'skipped')),
    attempts        integer     NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    -- What the receiver answered the last time, if it answered.
    response_status integer,
    last_error      text,
    created_at      timestamptz NOT NULL DEFAULT now(),
    sent_at         timestamptz
);
CREATE INDEX webhook_deliveries_webhook_idx ON webhook_deliveries (webhook_id, created_at DESC);
CREATE INDEX webhook_deliveries_due_idx ON webhook_deliveries (next_attempt_at) WHERE status IN ('pending', 'sending');
CREATE INDEX webhook_deliveries_created_idx ON webhook_deliveries (created_at);

INSERT INTO permissions (scope, module, resource, action, label) VALUES
    ('team', 'integrations', 'key', 'read', 'View API keys'),
    ('team', 'integrations', 'key', 'update', 'Create and revoke API keys'),
    ('team', 'integrations', 'webhook', 'read', 'View webhooks'),
    ('team', 'integrations', 'webhook', 'update', 'Set up webhooks');

INSERT INTO role_permissions (role_id, role_scope, permission_id, permission_scope)
SELECT r.id, 'team', p.id, p.scope
FROM roles r, permissions p
WHERE p.scope = 'team' AND p.module = 'integrations' AND r.key IN ('team_owner', 'team_admin');

COMMIT;
