-- Support: seeing the application as someone else, bringing back deleted teams and notifications pushed to browsers.
BEGIN;

-- A support view is a session of the account looked at that names who is looking, and from which of their sessions.
ALTER TABLE user_sessions
    ADD COLUMN impersonator_id uuid REFERENCES users (id) ON DELETE CASCADE,
    ADD COLUMN impersonator_session_id uuid REFERENCES user_sessions (id) ON DELETE CASCADE;
ALTER TABLE user_sessions DROP CONSTRAINT user_sessions_auth_method_check;
ALTER TABLE user_sessions ADD CONSTRAINT user_sessions_auth_method_check
    CHECK (auth_method IN ('password', 'otp', 'google', 'microsoft', 'apple', 'support'));
ALTER TABLE user_sessions ADD CONSTRAINT user_sessions_support_check CHECK (
    (auth_method = 'support') = (impersonator_id IS NOT NULL) AND
    (impersonator_id IS NULL) = (impersonator_session_id IS NULL));
CREATE INDEX user_sessions_impersonator_idx ON user_sessions (impersonator_id) WHERE impersonator_id IS NOT NULL;
CREATE INDEX user_sessions_impersonator_session_idx ON user_sessions (impersonator_session_id) WHERE impersonator_session_id IS NOT NULL;

-- Browsers that asked to be sent notifications, each tied to the sign-in that asked. Nothing goes to one whose sign-in
-- has ended, run out or been cleared away; signing in again on it ties it to the new one.
CREATE TABLE push_subscriptions (
    id            uuid PRIMARY KEY,
    user_id       uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    session_id    uuid REFERENCES user_sessions (id) ON DELETE SET NULL,
    -- The address works like a password, so it and the keys are encrypted; its hash finds it.
    endpoint_hash bytea       NOT NULL,
    subscription  bytea       NOT NULL,
    device        text        NOT NULL DEFAULT '' CHECK (length(device) <= 200),
    created_at    timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT push_subscriptions_endpoint_key UNIQUE (endpoint_hash)
);
CREATE INDEX push_subscriptions_user_idx ON push_subscriptions (user_id);
CREATE INDEX push_subscriptions_session_idx ON push_subscriptions (session_id);

ALTER TABLE notification_preferences DROP CONSTRAINT notification_preferences_channel_check;
ALTER TABLE notification_preferences ADD CONSTRAINT notification_preferences_channel_check
    CHECK (channel IN ('in_app', 'email', 'sms', 'push'));
ALTER TABLE notification_deliveries DROP CONSTRAINT notification_deliveries_channel_check;
ALTER TABLE notification_deliveries ADD CONSTRAINT notification_deliveries_channel_check
    CHECK (channel IN ('email', 'sms', 'push'));

INSERT INTO permissions (scope, module, resource, action, label) VALUES
    ('platform', 'teams', 'team', 'restore', 'Bring back deleted teams'),
    ('platform', 'users', 'user', 'impersonate', 'See the application as another person');

-- Seeing as someone else shows what is theirs, so by default only the Super Administrator may.
INSERT INTO role_permissions (role_id, role_scope, permission_id, permission_scope)
SELECT r.id, 'platform', p.id, p.scope
FROM roles r, permissions p
WHERE p.scope = 'platform'
  AND (p.module, p.resource, p.action) IN (
      ('teams', 'team', 'restore'), ('users', 'user', 'impersonate'))
  AND (r.key = 'super_admin' OR (r.key = 'administrator' AND p.action <> 'impersonate'));

COMMIT;
