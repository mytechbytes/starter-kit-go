BEGIN;
DELETE FROM system_settings WHERE key IN ('registration_required_fields', 'terms_version', 'privacy_version');
DROP TABLE consents;
DROP TABLE login_history;
DROP TABLE password_resets;
DROP TABLE email_verifications;
DROP TABLE otp_verifications;
DROP TABLE refresh_tokens;
DROP TABLE user_sessions;
DROP TABLE user_identities;
ALTER TABLE user_credentials
    ADD COLUMN failed_attempts integer NOT NULL DEFAULT 0 CHECK (failed_attempts >= 0),
    ADD COLUMN locked_until timestamptz;
COMMIT;
