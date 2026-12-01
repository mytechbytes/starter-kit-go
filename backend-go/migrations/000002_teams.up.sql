BEGIN;

CREATE TABLE teams (
    id            uuid PRIMARY KEY,
    name          text        NOT NULL CHECK (btrim(name) <> '' AND char_length(name) <= 80),
    slug          text        NOT NULL CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND char_length(slug) <= 80),
    description   text,
    owner_user_id uuid        NOT NULL REFERENCES users (id),
    is_personal   boolean     NOT NULL DEFAULT false,
    settings      jsonb       NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(settings) = 'object'),
    archived_at   timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    deleted_at    timestamptz
);

CREATE UNIQUE INDEX teams_slug_key ON teams (slug) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX teams_one_personal_per_owner_key ON teams (owner_user_id) WHERE is_personal AND deleted_at IS NULL;
CREATE INDEX teams_owner_idx ON teams (owner_user_id);
CREATE TRIGGER teams_updated_at BEFORE UPDATE ON teams FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE team_members (
    id           uuid PRIMARY KEY,
    team_id      uuid        NOT NULL REFERENCES teams (id),
    user_id      uuid        NOT NULL REFERENCES users (id),
    status       text        NOT NULL CHECK (status IN ('active', 'suspended', 'removed')),
    joined_at    timestamptz NOT NULL DEFAULT now(),
    suspended_at timestamptz,
    removed_at   timestamptz,
    added_by     uuid REFERENCES users (id),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    -- One membership for each person in a team; someone who returns reuses it.
    CONSTRAINT team_members_team_user_key UNIQUE (team_id, user_id),
    -- Lets other tables refer to a membership together with its team.
    CONSTRAINT team_members_id_team_key UNIQUE (id, team_id)
);

CREATE INDEX team_members_user_idx ON team_members (user_id, status);
CREATE INDEX team_members_added_by_idx ON team_members (added_by);
CREATE TRIGGER team_members_updated_at BEFORE UPDATE ON team_members FOR EACH ROW EXECUTE FUNCTION set_updated_at();

COMMIT;
