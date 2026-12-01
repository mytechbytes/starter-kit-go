-- Help for people who cannot sign in, and news to people whose role was edited.
BEGIN;

-- A link that moves an account to a new address and takes a new password, for someone who cannot sign in.
ALTER TABLE email_verifications DROP CONSTRAINT email_verifications_purpose_check;
ALTER TABLE email_verifications ADD CONSTRAINT email_verifications_purpose_check
    CHECK (purpose IN ('register', 'add', 'change', 'recover'));

-- Roles whose holders are still to be told that what the role may do has changed. One row for a role: editing it again
-- before everyone is told starts over, so that nobody is told twice for edits made close together.
CREATE TABLE role_announcements (
    role_id    uuid PRIMARY KEY REFERENCES roles (id) ON DELETE CASCADE,
    -- Who made the edit, and so need not be told.
    editor_id  uuid REFERENCES users (id) ON DELETE SET NULL,
    -- The last holder told: they are told in the order of this identifier.
    after_id   uuid        NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000',
    created_at timestamptz NOT NULL DEFAULT now()
);

INSERT INTO permissions (scope, module, resource, action, label) VALUES
    ('platform', 'users', 'user', 'recover', 'Help someone who cannot sign in');

INSERT INTO role_permissions (role_id, role_scope, permission_id, permission_scope)
SELECT r.id, 'platform', p.id, p.scope
FROM roles r, permissions p
WHERE r.key IN ('super_admin', 'administrator') AND p.scope = 'platform' AND p.module = 'users' AND p.action = 'recover';

COMMIT;
