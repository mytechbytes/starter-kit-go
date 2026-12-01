BEGIN;
-- Sign-ins made with a passkey mean nothing without it.
DELETE FROM user_sessions WHERE auth_method = 'passkey';
ALTER TABLE user_sessions DROP CONSTRAINT user_sessions_auth_method_check;
ALTER TABLE user_sessions ADD CONSTRAINT user_sessions_auth_method_check
    CHECK (auth_method IN ('password', 'otp', 'google', 'microsoft', 'apple', 'support'));
DELETE FROM login_history WHERE method = 'passkey';
ALTER TABLE login_history DROP CONSTRAINT login_history_method_check;
ALTER TABLE login_history ADD CONSTRAINT login_history_method_check
    CHECK (method IN ('password', 'otp', 'google', 'microsoft', 'apple'));
DROP TABLE user_passkeys;
COMMIT;
