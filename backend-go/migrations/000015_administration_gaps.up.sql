-- Deleted accounts that can be brought back or erased, and who may look at what was sent.
BEGIN;

-- An erased account keeps its row for what refers to it, but nothing says whose it was: it cannot be brought back.
ALTER TABLE users ADD COLUMN erased_at timestamptz;
ALTER TABLE users ADD CONSTRAINT users_erased_is_deleted CHECK (erased_at IS NULL OR deleted_at IS NOT NULL);
-- Those erased before this was noted: erasing leaves no address, no number and this name.
UPDATE users u SET erased_at = u.deleted_at
FROM user_profiles p
WHERE p.user_id = u.id AND u.deleted_at IS NOT NULL AND u.email IS NULL AND u.phone IS NULL AND p.display_name = 'Deleted user';

CREATE INDEX users_deleted_idx ON users (deleted_at DESC) WHERE deleted_at IS NOT NULL AND erased_at IS NULL;

INSERT INTO permissions (scope, module, resource, action, label) VALUES
    ('platform', 'notifications', 'delivery', 'read', 'View sent messages');

INSERT INTO role_permissions (role_id, role_scope, permission_id, permission_scope)
SELECT r.id, 'platform', p.id, p.scope
FROM roles r, permissions p
WHERE r.key IN ('super_admin', 'administrator') AND p.scope = 'platform' AND p.module = 'notifications' AND p.resource = 'delivery';

COMMIT;
