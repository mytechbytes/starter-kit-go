BEGIN;
DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE scope = 'platform'
    AND (module, resource, action) IN (('teams', 'team', 'restore'), ('users', 'user', 'impersonate')));
DELETE FROM permissions WHERE scope = 'platform'
    AND (module, resource, action) IN (('teams', 'team', 'restore'), ('users', 'user', 'impersonate'));

DELETE FROM notification_preferences WHERE channel = 'push';
DELETE FROM notification_deliveries WHERE channel = 'push';
ALTER TABLE notification_preferences DROP CONSTRAINT notification_preferences_channel_check;
ALTER TABLE notification_preferences ADD CONSTRAINT notification_preferences_channel_check CHECK (channel IN ('in_app', 'email', 'sms'));
ALTER TABLE notification_deliveries DROP CONSTRAINT notification_deliveries_channel_check;
ALTER TABLE notification_deliveries ADD CONSTRAINT notification_deliveries_channel_check CHECK (channel IN ('email', 'sms'));
DROP TABLE push_subscriptions;

-- A support view means nothing without what marks it.
DELETE FROM user_sessions WHERE auth_method = 'support';
ALTER TABLE user_sessions DROP CONSTRAINT user_sessions_support_check;
ALTER TABLE user_sessions DROP CONSTRAINT user_sessions_auth_method_check;
ALTER TABLE user_sessions ADD CONSTRAINT user_sessions_auth_method_check
    CHECK (auth_method IN ('password', 'otp', 'google', 'microsoft', 'apple'));
ALTER TABLE user_sessions DROP COLUMN impersonator_id, DROP COLUMN impersonator_session_id;

COMMIT;
