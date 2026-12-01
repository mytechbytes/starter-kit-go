-- Languages the application is offered in, and the wording administrators have changed or added. The wording that
-- ships with the program is not stored here: a row only replaces or adds to it.
BEGIN;

CREATE TABLE languages (
    code        text PRIMARY KEY CHECK (code ~ '^[a-z]{2,3}(-[A-Z]{2})?$'),
    name        text        NOT NULL CHECK (name <> '' AND length(name) <= 60),
    native_name text        NOT NULL CHECK (native_name <> '' AND length(native_name) <= 60),
    enabled     boolean     NOT NULL DEFAULT false,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    -- The wording everything falls back to cannot be switched off.
    CONSTRAINT languages_english_stays CHECK (code <> 'en' OR enabled)
);
CREATE TRIGGER languages_updated_at BEFORE UPDATE ON languages FOR EACH ROW EXECUTE FUNCTION set_updated_at();

INSERT INTO languages (code, name, native_name, enabled) VALUES
    ('en', 'English', 'English', true),
    ('hi', 'Hindi', 'हिन्दी', true);

CREATE TABLE translations (
    -- Which program reads it: the web screens, a mobile application, or the server's own messages.
    platform   text        NOT NULL CHECK (platform IN ('web', 'mobile', 'server')),
    language   text        NOT NULL REFERENCES languages (code),
    key        text        NOT NULL CHECK (key <> '' AND length(key) <= 600),
    value      text        NOT NULL CHECK (value <> '' AND length(value) <= 2000),
    updated_by uuid        REFERENCES users (id) ON DELETE SET NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (platform, language, key)
);

-- Only these languages have wording now.
UPDATE user_profiles SET language = 'en' WHERE language NOT IN ('en', 'hi');
UPDATE system_settings SET value = '"en"' WHERE key = 'language' AND value NOT IN ('"en"', '"hi"');

INSERT INTO permissions (scope, module, resource, action, label) VALUES
    ('platform', 'translations', 'translation', 'read', 'View languages and wording'),
    ('platform', 'translations', 'translation', 'update', 'Change languages and wording');

INSERT INTO role_permissions (role_id, role_scope, permission_id, permission_scope)
SELECT r.id, 'platform', p.id, p.scope
FROM roles r, permissions p
WHERE r.key IN ('super_admin', 'administrator') AND p.module = 'translations';

COMMIT;
