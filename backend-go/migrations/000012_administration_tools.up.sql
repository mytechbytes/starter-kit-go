BEGIN;

-- A person an administrator added: a link, sent to their address, by which they choose a password and take up the
-- account. Only a hash of its token is kept.
CREATE TABLE user_invitations (
    id          uuid PRIMARY KEY,
    user_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    invited_by  uuid REFERENCES users (id),
    token_hash  bytea       NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    expires_at  timestamptz NOT NULL,
    accepted_at timestamptz,
    revoked_at  timestamptz,
    CONSTRAINT user_invitations_hash_key UNIQUE (token_hash),
    CONSTRAINT user_invitations_one_end CHECK (accepted_at IS NULL OR revoked_at IS NULL)
);
CREATE UNIQUE INDEX user_invitations_one_open_key ON user_invitations (user_id)
    WHERE accepted_at IS NULL AND revoked_at IS NULL;
CREATE INDEX user_invitations_user_idx ON user_invitations (user_id, created_at DESC);

-- What the dashboard counts by day.
CREATE INDEX users_created_idx ON users (created_at) WHERE deleted_at IS NULL;
CREATE INDEX login_history_success_idx ON login_history (created_at) WHERE success;
CREATE INDEX audit_logs_category_idx ON audit_logs (category, created_at DESC);

COMMIT;
