-- Announcements: notices shown to everyone, or to those with a role, until put away.
BEGIN;

CREATE TABLE announcements (
    id         uuid PRIMARY KEY,
    level      text        NOT NULL CHECK (level IN ('info', 'warning')),
    -- Who it is for: those with this platform role, or everyone when empty. It goes when the role does.
    role_id    uuid REFERENCES roles (id) ON DELETE CASCADE,
    starts_at  timestamptz NOT NULL,
    ends_at    timestamptz CHECK (ends_at > starts_at),
    -- Title and text by language: {"en": {"title": …, "body": …}}. English is always there.
    texts      jsonb       NOT NULL CHECK (jsonb_typeof(texts) = 'object' AND texts ? 'en'),
    created_by uuid REFERENCES users (id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX announcements_current_idx ON announcements (starts_at DESC);
CREATE INDEX announcements_role_idx ON announcements (role_id);
CREATE TRIGGER announcements_updated_at BEFORE UPDATE ON announcements FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE announcement_dismissals (
    announcement_id uuid        NOT NULL REFERENCES announcements (id) ON DELETE CASCADE,
    user_id         uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    dismissed_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (announcement_id, user_id)
);
CREATE INDEX announcement_dismissals_user_idx ON announcement_dismissals (user_id);

INSERT INTO permissions (scope, module, resource, action, label) VALUES
    ('platform', 'announcements', 'announcement', 'read', 'View announcements'),
    ('platform', 'announcements', 'announcement', 'update', 'Write announcements');

INSERT INTO role_permissions (role_id, role_scope, permission_id, permission_scope)
SELECT r.id, 'platform', p.id, p.scope
FROM roles r, permissions p
WHERE p.scope = 'platform' AND p.module = 'announcements' AND r.key IN ('super_admin', 'administrator');

COMMIT;
