BEGIN;

-- Passkeys: what is needed to check their answers is public. The secret never leaves the person's device.
CREATE TABLE user_passkeys (
    id            uuid PRIMARY KEY,
    user_id       uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name          text        NOT NULL CHECK (btrim(name) <> '' AND char_length(name) <= 60),
    -- The passkey's name for itself.
    credential_id bytea       NOT NULL CHECK (length(credential_id) BETWEEN 1 AND 1023),
    credential    jsonb       NOT NULL,
    synced        boolean     NOT NULL DEFAULT false,
    created_at    timestamptz NOT NULL DEFAULT now(),
    last_used_at  timestamptz,
    CONSTRAINT user_passkeys_credential_key UNIQUE (credential_id)
);
CREATE INDEX user_passkeys_user_idx ON user_passkeys (user_id);

ALTER TABLE user_sessions DROP CONSTRAINT user_sessions_auth_method_check;
ALTER TABLE user_sessions ADD CONSTRAINT user_sessions_auth_method_check
    CHECK (auth_method IN ('password', 'otp', 'google', 'microsoft', 'apple', 'support', 'passkey'));
ALTER TABLE login_history DROP CONSTRAINT login_history_method_check;
ALTER TABLE login_history ADD CONSTRAINT login_history_method_check
    CHECK (method IN ('password', 'otp', 'google', 'microsoft', 'apple', 'passkey'));

COMMIT;
