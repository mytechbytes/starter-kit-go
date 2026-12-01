BEGIN;

-- Uploaded files. The bytes are in file storage under storage_key; this says whose they are.
CREATE TABLE files (
    id            uuid PRIMARY KEY,
    owner_user_id uuid REFERENCES users (id),
    team_id       uuid REFERENCES teams (id),
    kind          text        NOT NULL CHECK (kind IN ('avatar', 'team_logo')),
    storage_key   text        NOT NULL,
    content_type  text        NOT NULL,
    size_bytes    bigint      NOT NULL CHECK (size_bytes > 0),
    created_at    timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT files_storage_key_key UNIQUE (storage_key),
    CONSTRAINT files_one_owner CHECK ((owner_user_id IS NULL) <> (team_id IS NULL))
);

CREATE INDEX files_owner_idx ON files (owner_user_id);
CREATE INDEX files_team_idx ON files (team_id);

ALTER TABLE user_profiles ADD COLUMN avatar_file_id uuid REFERENCES files (id) ON DELETE SET NULL;
CREATE INDEX user_profiles_avatar_idx ON user_profiles (avatar_file_id);

CREATE TABLE user_security_settings (
    user_id               uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    -- Encrypted with the application's key, bound to the user.
    totp_secret_encrypted bytea       NOT NULL,
    totp_enabled_at       timestamptz NOT NULL DEFAULT now(),
    -- The time step of the last code accepted, so that no code works twice.
    totp_last_step        bigint      NOT NULL,
    created_at            timestamptz NOT NULL DEFAULT now(),
    updated_at            timestamptz NOT NULL DEFAULT now()
);

CREATE TRIGGER user_security_settings_updated_at BEFORE UPDATE ON user_security_settings
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE mfa_recovery_codes (
    id         uuid PRIMARY KEY,
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    code_hash  bytea       NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    used_at    timestamptz,
    CONSTRAINT mfa_recovery_codes_user_code_key UNIQUE (user_id, code_hash)
);

ALTER TABLE user_sessions ADD COLUMN mfa_verified_at timestamptz;

-- 'change' replaces the address of an account; 'add' only confirms or attaches one.
ALTER TABLE email_verifications DROP CONSTRAINT email_verifications_purpose_check;
ALTER TABLE email_verifications ADD CONSTRAINT email_verifications_purpose_check
    CHECK (purpose IN ('register', 'add', 'change'));

ALTER TABLE otp_verifications DROP CONSTRAINT otp_verifications_purpose_check;
ALTER TABLE otp_verifications ADD CONSTRAINT otp_verifications_purpose_check
    CHECK (purpose IN ('sign_in', 'change_phone'));

-- Further profile fields an installation asks for: [{"key","label","type","options","required"}].
INSERT INTO system_settings (key, value) VALUES ('profile_fields', '[]');

COMMIT;
