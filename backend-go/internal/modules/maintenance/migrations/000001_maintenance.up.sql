-- Maintenance mode: a switch that stops changes, and the notice people are shown.
BEGIN;

-- One row at most: there is one switch.
CREATE TABLE maintenance (
    one         boolean PRIMARY KEY DEFAULT true CHECK (one),
    enabled     boolean     NOT NULL,
    -- What the notice says, by language; empty for the program's own words.
    messages    jsonb       NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(messages) = 'object'),
    -- When it is expected to be over. Only told to people: nothing switches itself off.
    expected_end timestamptz,
    -- Since when it has been on.
    started_at  timestamptz,
    updated_by  uuid REFERENCES users (id) ON DELETE SET NULL,
    updated_at  timestamptz NOT NULL DEFAULT now()
);

INSERT INTO permissions (scope, module, resource, action, label) VALUES
    ('platform', 'maintenance', 'mode', 'update', 'Switch maintenance mode'),
    ('platform', 'maintenance', 'mode', 'bypass', 'Keep making changes during maintenance');

INSERT INTO role_permissions (role_id, role_scope, permission_id, permission_scope)
SELECT r.id, 'platform', p.id, p.scope
FROM roles r, permissions p
WHERE p.scope = 'platform' AND p.module = 'maintenance' AND r.key IN ('super_admin', 'administrator');

COMMIT;
