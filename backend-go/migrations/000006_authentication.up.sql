BEGIN;

-- Failed sign-ins are counted in Redis, for addresses with and without an account alike.
ALTER TABLE user_credentials DROP COLUMN failed_attempts, DROP COLUMN locked_until;

CREATE TABLE user_identities (
    id             uuid PRIMARY KEY,
    user_id        uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    provider       text        NOT NULL CHECK (provider IN ('google', 'microsoft', 'apple')),
    -- Who the person is to the provider. The email below is only what the provider said, never a key.
    issuer         text        NOT NULL,
    subject        text        NOT NULL,
    email          text,
    email_verified boolean     NOT NULL DEFAULT false,
    created_at     timestamptz NOT NULL DEFAULT now(),
    last_used_at   timestamptz,
    CONSTRAINT user_identities_subject_key UNIQUE (issuer, subject),
    CONSTRAINT user_identities_user_provider_key UNIQUE (user_id, provider)
);

CREATE TABLE user_sessions (
    id             uuid PRIMARY KEY,
    user_id        uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    auth_method    text        NOT NULL CHECK (auth_method IN ('password', 'otp', 'google', 'microsoft', 'apple')),
    remember       boolean     NOT NULL,
    ip             inet,
    user_agent     text,
    browser        text        NOT NULL DEFAULT '',
    os             text        NOT NULL DEFAULT '',
    device         text        NOT NULL DEFAULT '',
    active_team_id uuid REFERENCES teams (id),
    created_at     timestamptz NOT NULL DEFAULT now(),
    last_active_at timestamptz NOT NULL DEFAULT now(),
    expires_at     timestamptz NOT NULL,
    revoked_at     timestamptz,
    revoke_reason  text
);

CREATE INDEX user_sessions_live_idx ON user_sessions (user_id) WHERE revoked_at IS NULL;
CREATE INDEX user_sessions_team_idx ON user_sessions (active_team_id);

CREATE TABLE refresh_tokens (
    id          uuid PRIMARY KEY,
    session_id  uuid        NOT NULL REFERENCES user_sessions (id) ON DELETE CASCADE,
    token_hash  bytea       NOT NULL,
    previous_id uuid REFERENCES refresh_tokens (id) ON DELETE CASCADE,
    created_at  timestamptz NOT NULL DEFAULT now(),
    expires_at  timestamptz NOT NULL,
    used_at     timestamptz,
    CONSTRAINT refresh_tokens_hash_key UNIQUE (token_hash)
);

-- A session has one token that can still be used.
CREATE UNIQUE INDEX refresh_tokens_one_unused_key ON refresh_tokens (session_id) WHERE used_at IS NULL;
CREATE INDEX refresh_tokens_previous_idx ON refresh_tokens (previous_id);

-- A record of codes asked for. The live code is in Redis and never here.
CREATE TABLE otp_verifications (
    id          uuid PRIMARY KEY,
    user_id     uuid REFERENCES users (id) ON DELETE SET NULL,
    purpose     text        NOT NULL CHECK (purpose IN ('sign_in')),
    phone       text        NOT NULL,
    status      text        NOT NULL CHECK (status IN ('sent', 'verified', 'locked')),
    attempts    integer     NOT NULL DEFAULT 0,
    ip          inet,
    created_at  timestamptz NOT NULL DEFAULT now(),
    expires_at  timestamptz NOT NULL,
    verified_at timestamptz
);

CREATE INDEX otp_verifications_phone_idx ON otp_verifications (phone, created_at DESC);
CREATE INDEX otp_verifications_user_idx ON otp_verifications (user_id);

CREATE TABLE email_verifications (
    id         uuid PRIMARY KEY,
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    email      text        NOT NULL,
    -- 'register' confirms a new account; 'add' attaches an address to an account that exists.
    purpose    text        NOT NULL CHECK (purpose IN ('register', 'add')),
    token_hash bytea       NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    used_at    timestamptz,
    CONSTRAINT email_verifications_hash_key UNIQUE (token_hash)
);

CREATE UNIQUE INDEX email_verifications_one_open_key ON email_verifications (user_id, purpose) WHERE used_at IS NULL;

CREATE TABLE password_resets (
    id         uuid PRIMARY KEY,
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash bytea       NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    used_at    timestamptz,
    CONSTRAINT password_resets_hash_key UNIQUE (token_hash)
);

CREATE UNIQUE INDEX password_resets_one_open_key ON password_resets (user_id) WHERE used_at IS NULL;

CREATE TABLE login_history (
    id              uuid PRIMARY KEY,
    user_id         uuid REFERENCES users (id) ON DELETE SET NULL,
    -- A keyed hash of what was typed, so that attempts can be counted without keeping addresses of strangers.
    identifier_hash bytea,
    method          text        NOT NULL CHECK (method IN ('password', 'otp', 'google', 'microsoft', 'apple')),
    success         boolean     NOT NULL,
    failure_reason  text,
    ip              inet,
    user_agent      text,
    created_at      timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX login_history_user_idx ON login_history (user_id, created_at DESC);
CREATE INDEX login_history_identifier_idx ON login_history (identifier_hash, created_at DESC);

CREATE TABLE consents (
    id          uuid PRIMARY KEY,
    user_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    document    text        NOT NULL CHECK (document IN ('terms', 'privacy')),
    version     text        NOT NULL,
    accepted_at timestamptz NOT NULL DEFAULT now(),
    ip          inet,
    CONSTRAINT consents_once_key UNIQUE (user_id, document, version)
);

INSERT INTO system_settings (key, value) VALUES
    ('registration_required_fields', '[]'),
    ('terms_version', '"1"'),
    ('privacy_version', '"1"');

COMMIT;
