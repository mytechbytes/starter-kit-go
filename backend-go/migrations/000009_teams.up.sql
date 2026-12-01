BEGIN;

ALTER TABLE teams ADD COLUMN logo_file_id uuid REFERENCES files (id) ON DELETE SET NULL;
CREATE INDEX teams_logo_idx ON teams (logo_file_id);

-- An invitation to join a team, answered through a link sent by email. Only the hash of the link's token is kept.
-- One that is pending and past expires_at has expired: nothing needs to run for that to be so.
CREATE TABLE team_invitations (
    id           uuid PRIMARY KEY,
    team_id      uuid        NOT NULL REFERENCES teams (id),
    email        text        NOT NULL CHECK (email = lower(email) AND email <> ''),
    -- Empty once an answered invitation's role has been deleted.
    role_id      uuid,
    role_scope   text        NOT NULL DEFAULT 'team' CHECK (role_scope = 'team'),
    token_hash   bytea       NOT NULL,
    status       text        NOT NULL DEFAULT 'pending'
                             CHECK (status IN ('pending', 'accepted', 'rejected', 'cancelled')),
    invited_by   uuid REFERENCES users (id) ON DELETE SET NULL,
    expires_at   timestamptz NOT NULL,
    sent_count   integer     NOT NULL DEFAULT 1 CHECK (sent_count > 0),
    last_sent_at timestamptz NOT NULL DEFAULT now(),
    responded_at timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT team_invitations_token_key UNIQUE (token_hash),
    CONSTRAINT team_invitations_pending_has_role CHECK (status <> 'pending' OR role_id IS NOT NULL),
    FOREIGN KEY (role_id, role_scope) REFERENCES roles (id, scope) ON DELETE SET NULL (role_id)
);

-- One open invitation for an address in a team. An expired one is renewed or cancelled, not joined by another.
CREATE UNIQUE INDEX team_invitations_open_key ON team_invitations (team_id, email) WHERE status = 'pending';
CREATE INDEX team_invitations_team_idx ON team_invitations (team_id, status);
CREATE INDEX team_invitations_inviter_idx ON team_invitations (invited_by);
CREATE INDEX team_invitations_role_idx ON team_invitations (role_id);
CREATE TRIGGER team_invitations_updated_at BEFORE UPDATE ON team_invitations
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER team_invitations_same_team BEFORE INSERT OR UPDATE ON team_invitations
    FOR EACH ROW EXECUTE FUNCTION check_role_belongs_to_team();

INSERT INTO system_settings (key, value) VALUES
    -- What an owner holds after handing a team to someone else.
    ('team_former_owner_role_id', '"00000000-0000-7000-8000-000000000005"'),
    -- Whom a team may add without an invitation: "known" (people who already share a team with whoever adds them) or
    -- "any" (anyone with an account).
    ('team_direct_add', '"known"');

COMMIT;
