-- Reference data: the permissions the code checks, the built-in roles and the starting settings.
-- A later migration that adds a permission must also grant it, to the locked roles at least.
BEGIN;

INSERT INTO permissions (scope, module, resource, action, label) VALUES
    ('platform', 'dashboard', 'dashboard', 'read', 'View the platform dashboard'),
    ('platform', 'users', 'user', 'create', 'Add users'),
    ('platform', 'users', 'user', 'read', 'View users'),
    ('platform', 'users', 'user', 'update', 'Edit users'),
    ('platform', 'users', 'user', 'delete', 'Delete users'),
    ('platform', 'teams', 'team', 'read', 'View all teams'),
    ('platform', 'teams', 'team', 'update', 'Edit any team'),
    ('platform', 'teams', 'team', 'delete', 'Delete any team'),
    ('platform', 'authorization', 'role', 'create', 'Add platform roles'),
    ('platform', 'authorization', 'role', 'read', 'View roles'),
    ('platform', 'authorization', 'role', 'update', 'Edit roles and their permissions'),
    ('platform', 'authorization', 'role', 'delete', 'Delete platform roles'),
    ('platform', 'authorization', 'permission', 'read', 'View permissions'),
    ('platform', 'notifications', 'template', 'read', 'View notification templates'),
    ('platform', 'notifications', 'template', 'update', 'Edit notification templates'),
    ('platform', 'settings', 'settings', 'read', 'View platform settings'),
    ('platform', 'settings', 'settings', 'update', 'Change platform settings'),
    ('platform', 'audit', 'log', 'read', 'View the audit log'),
    ('own', 'profile', 'profile', 'read', 'View own profile'),
    ('own', 'profile', 'profile', 'update', 'Edit own profile'),
    ('own', 'profile', 'account', 'delete', 'Delete own account'),
    ('own', 'security', 'security', 'read', 'View own sessions and sign-in history'),
    ('own', 'security', 'security', 'update', 'Change own password and sign-in methods'),
    ('own', 'teams', 'team', 'create', 'Create teams'),
    ('own', 'notifications', 'notification', 'read', 'View own notifications'),
    ('own', 'notifications', 'notification', 'update', 'Manage own notifications and preferences'),
    ('team', 'teams', 'team', 'read', 'View the team'),
    ('team', 'teams', 'team', 'update', 'Edit the team and its settings'),
    ('team', 'teams', 'team', 'delete', 'Archive or delete the team'),
    ('team', 'teams', 'ownership', 'update', 'Transfer ownership'),
    ('team', 'members', 'member', 'read', 'View members and invitations'),
    ('team', 'members', 'member', 'create', 'Add members'),
    ('team', 'members', 'member', 'invite', 'Invite members'),
    ('team', 'members', 'member', 'update', 'Change roles and suspend members'),
    ('team', 'members', 'member', 'remove', 'Remove members'),
    ('team', 'authorization', 'role', 'create', 'Add team roles'),
    ('team', 'authorization', 'role', 'read', 'View team roles'),
    ('team', 'authorization', 'role', 'update', 'Edit team roles'),
    ('team', 'authorization', 'role', 'delete', 'Delete team roles');

INSERT INTO roles (id, key, name, description, scope, is_system, is_locked) VALUES
    ('00000000-0000-7000-8000-000000000001', 'super_admin', 'Super Administrator', 'Everything on the platform.', 'platform', true, true),
    ('00000000-0000-7000-8000-000000000002', 'administrator', 'Administrator', 'Looks after users and teams.', 'platform', true, false),
    ('00000000-0000-7000-8000-000000000003', 'user', 'User', 'Their own account and the teams they belong to. Given to people who register.', 'platform', true, false),
    ('00000000-0000-7000-8000-000000000004', 'team_owner', 'Team Owner', 'Everything in the team.', 'team', true, true),
    ('00000000-0000-7000-8000-000000000005', 'team_admin', 'Team Admin', 'Looks after the team and its members.', 'team', true, false),
    ('00000000-0000-7000-8000-000000000006', 'member', 'Member', 'Takes part in the team.', 'team', true, false);

INSERT INTO role_permissions (role_id, role_scope, permission_id, permission_scope)
SELECT '00000000-0000-7000-8000-000000000001', 'platform', p.id, p.scope
FROM permissions p
WHERE p.scope IN ('platform', 'own');

INSERT INTO role_permissions (role_id, role_scope, permission_id, permission_scope)
SELECT '00000000-0000-7000-8000-000000000002', 'platform', p.id, p.scope
FROM permissions p
WHERE (p.scope, p.module, p.resource, p.action) IN (
    ('platform', 'dashboard', 'dashboard', 'read'),
    ('platform', 'users', 'user', 'create'),
    ('platform', 'users', 'user', 'read'),
    ('platform', 'users', 'user', 'update'),
    ('platform', 'users', 'user', 'delete'),
    ('platform', 'teams', 'team', 'read'),
    ('platform', 'teams', 'team', 'update'),
    ('platform', 'teams', 'team', 'delete'),
    ('platform', 'authorization', 'role', 'read'),
    ('platform', 'authorization', 'permission', 'read'),
    ('platform', 'notifications', 'template', 'read'),
    ('platform', 'notifications', 'template', 'update'),
    ('platform', 'settings', 'settings', 'read'),
    ('platform', 'audit', 'log', 'read'),
    ('own', 'profile', 'profile', 'read'),
    ('own', 'profile', 'profile', 'update'),
    ('own', 'profile', 'account', 'delete'),
    ('own', 'security', 'security', 'read'),
    ('own', 'security', 'security', 'update'),
    ('own', 'teams', 'team', 'create'),
    ('own', 'notifications', 'notification', 'read'),
    ('own', 'notifications', 'notification', 'update')
);

INSERT INTO role_permissions (role_id, role_scope, permission_id, permission_scope)
SELECT '00000000-0000-7000-8000-000000000003', 'platform', p.id, p.scope
FROM permissions p
WHERE p.scope = 'own';

INSERT INTO role_permissions (role_id, role_scope, permission_id, permission_scope)
SELECT '00000000-0000-7000-8000-000000000004', 'team', p.id, p.scope
FROM permissions p
WHERE p.scope = 'team';

INSERT INTO role_permissions (role_id, role_scope, permission_id, permission_scope)
SELECT '00000000-0000-7000-8000-000000000005', 'team', p.id, p.scope
FROM permissions p
WHERE (p.scope, p.module, p.resource, p.action) IN (
    ('team', 'teams', 'team', 'read'),
    ('team', 'teams', 'team', 'update'),
    ('team', 'members', 'member', 'read'),
    ('team', 'members', 'member', 'create'),
    ('team', 'members', 'member', 'invite'),
    ('team', 'members', 'member', 'update'),
    ('team', 'members', 'member', 'remove'),
    ('team', 'authorization', 'role', 'read')
);

INSERT INTO role_permissions (role_id, role_scope, permission_id, permission_scope)
SELECT '00000000-0000-7000-8000-000000000006', 'team', p.id, p.scope
FROM permissions p
WHERE (p.scope, p.module, p.resource, p.action) IN (
    ('team', 'teams', 'team', 'read'),
    ('team', 'members', 'member', 'read'),
    ('team', 'authorization', 'role', 'read')
);

INSERT INTO system_settings (key, value) VALUES
    ('workspace_name', '"Starter Kit"'),
    ('support_email', '"support@example.com"'),
    ('timezone', '"UTC"'),
    ('language', '"en"'),
    ('allow_registration', 'true'),
    ('require_email_verification', 'true'),
    ('create_personal_team', 'true'),
    ('session_timeout_minutes', '60'),
    ('default_platform_role_id', '"00000000-0000-7000-8000-000000000003"'),
    ('team_owner_role_id', '"00000000-0000-7000-8000-000000000004"'),
    ('default_team_role_id', '"00000000-0000-7000-8000-000000000006"');

COMMIT;
