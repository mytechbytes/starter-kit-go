BEGIN;

CREATE TABLE audit_logs (
    id            uuid PRIMARY KEY,
    actor_user_id uuid REFERENCES users (id),
    team_id       uuid REFERENCES teams (id),
    category      text        NOT NULL CHECK (category IN ('security', 'account', 'team', 'admin')),
    action        text        NOT NULL CHECK (action <> ''),
    target_type   text        NOT NULL CHECK (target_type <> ''),
    target_id     uuid,
    ip            inet,
    user_agent    text,
    metadata      jsonb       NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(metadata) = 'object'),
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX audit_logs_created_idx ON audit_logs (created_at DESC);
CREATE INDEX audit_logs_actor_idx ON audit_logs (actor_user_id, created_at DESC);
CREATE INDEX audit_logs_team_idx ON audit_logs (team_id, created_at DESC);
CREATE INDEX audit_logs_target_idx ON audit_logs (target_type, target_id);

-- The record of what happened cannot be rewritten by the application.
CREATE FUNCTION refuse_audit_change() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'audit_logs is append-only'
        USING ERRCODE = 'check_violation', CONSTRAINT = 'audit_logs_append_only';
END
$$;
CREATE TRIGGER audit_logs_no_change BEFORE UPDATE OR DELETE ON audit_logs
    FOR EACH ROW EXECUTE FUNCTION refuse_audit_change();
CREATE TRIGGER audit_logs_no_truncate BEFORE TRUNCATE ON audit_logs
    FOR EACH STATEMENT EXECUTE FUNCTION refuse_audit_change();

CREATE TABLE system_settings (
    key        text PRIMARY KEY,
    value      jsonb       NOT NULL,
    updated_by uuid REFERENCES users (id),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TRIGGER system_settings_updated_at BEFORE UPDATE ON system_settings
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

COMMIT;
