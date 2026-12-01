BEGIN;
DELETE FROM system_settings;
DELETE FROM user_roles;
DELETE FROM team_member_roles;
DELETE FROM role_permissions;
DELETE FROM roles;
DELETE FROM permissions;
COMMIT;
