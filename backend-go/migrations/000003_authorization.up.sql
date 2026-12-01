BEGIN;

CREATE TABLE roles (
    id          uuid PRIMARY KEY,
    -- Names seeded roles for migrations and settings. Authorization never reads it.
    key         text,
    name        text        NOT NULL CHECK (btrim(name) <> '' AND char_length(name) <= 40),
    description text        NOT NULL DEFAULT '',
    scope       text        NOT NULL CHECK (scope IN ('platform', 'team')),
    team_id     uuid REFERENCES teams (id),
    is_system   boolean     NOT NULL DEFAULT false,
    is_locked   boolean     NOT NULL DEFAULT false,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT roles_key_key UNIQUE (key),
    CONSTRAINT roles_id_scope_key UNIQUE (id, scope),
    CONSTRAINT roles_only_team_roles_belong_to_a_team CHECK (scope = 'team' OR team_id IS NULL)
);

CREATE UNIQUE INDEX roles_name_key ON roles (scope, team_id, lower(name)) NULLS NOT DISTINCT;
CREATE INDEX roles_team_idx ON roles (team_id);
CREATE TRIGGER roles_updated_at BEFORE UPDATE ON roles FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Assignments are checked against a role's scope and team when made, so neither may change afterwards.
CREATE FUNCTION keep_role_ownership() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.scope IS DISTINCT FROM OLD.scope OR NEW.team_id IS DISTINCT FROM OLD.team_id THEN
        RAISE EXCEPTION 'the scope and team of a role cannot change'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'roles_ownership_is_fixed';
    END IF;
    RETURN NEW;
END
$$;
CREATE TRIGGER roles_keep_ownership BEFORE UPDATE ON roles FOR EACH ROW EXECUTE FUNCTION keep_role_ownership();

CREATE TABLE permissions (
    id       uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    module   text NOT NULL CHECK (module ~ '^[a-z_]+$'),
    resource text NOT NULL CHECK (resource ~ '^[a-z_]+$'),
    action   text NOT NULL CHECK (action ~ '^[a-z_]+$'),
    scope    text NOT NULL CHECK (scope IN ('platform', 'team', 'own')),
    label    text NOT NULL,
    CONSTRAINT permissions_identity_key UNIQUE (module, resource, action, scope),
    CONSTRAINT permissions_id_scope_key UNIQUE (id, scope)
);

-- The scopes are copied here so that the database itself refuses a role holding another scope's permission.
CREATE TABLE role_permissions (
    role_id          uuid NOT NULL,
    role_scope       text NOT NULL,
    permission_id    uuid NOT NULL,
    permission_scope text NOT NULL,
    PRIMARY KEY (role_id, permission_id),
    FOREIGN KEY (role_id, role_scope) REFERENCES roles (id, scope) ON DELETE CASCADE,
    FOREIGN KEY (permission_id, permission_scope) REFERENCES permissions (id, scope) ON DELETE CASCADE,
    CONSTRAINT role_permissions_scopes_match CHECK (
        (role_scope = 'team' AND permission_scope = 'team')
        OR (role_scope = 'platform' AND permission_scope IN ('platform', 'own'))
    )
);

CREATE INDEX role_permissions_permission_idx ON role_permissions (permission_id);

-- One platform role for each user. Dropping the primary key in favour of (user_id, role_id) would allow several.
CREATE TABLE user_roles (
    user_id     uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    role_id     uuid        NOT NULL,
    role_scope  text        NOT NULL DEFAULT 'platform' CHECK (role_scope = 'platform'),
    assigned_at timestamptz NOT NULL DEFAULT now(),
    assigned_by uuid REFERENCES users (id),
    FOREIGN KEY (role_id, role_scope) REFERENCES roles (id, scope)
);

CREATE INDEX user_roles_role_idx ON user_roles (role_id);

CREATE TABLE team_member_roles (
    member_id   uuid PRIMARY KEY,
    team_id     uuid        NOT NULL,
    role_id     uuid        NOT NULL,
    role_scope  text        NOT NULL DEFAULT 'team' CHECK (role_scope = 'team'),
    assigned_at timestamptz NOT NULL DEFAULT now(),
    assigned_by uuid REFERENCES users (id),
    FOREIGN KEY (member_id, team_id) REFERENCES team_members (id, team_id) ON DELETE CASCADE,
    FOREIGN KEY (role_id, role_scope) REFERENCES roles (id, scope)
);

CREATE INDEX team_member_roles_role_idx ON team_member_roles (role_id);
CREATE INDEX team_member_roles_team_idx ON team_member_roles (team_id);

-- A team's own role can be used only within that team.
CREATE FUNCTION check_role_belongs_to_team() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM roles WHERE id = NEW.role_id AND team_id IS NOT NULL AND team_id <> NEW.team_id) THEN
        RAISE EXCEPTION 'role % belongs to another team', NEW.role_id
            USING ERRCODE = 'check_violation', CONSTRAINT = 'role_belongs_to_team';
    END IF;
    RETURN NEW;
END
$$;
CREATE TRIGGER team_member_roles_same_team BEFORE INSERT OR UPDATE ON team_member_roles
    FOR EACH ROW EXECUTE FUNCTION check_role_belongs_to_team();

COMMIT;
