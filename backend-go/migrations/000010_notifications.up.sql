BEGIN;

-- What a person is told inside the application. Written in the same transaction as the change it tells of.
CREATE TABLE notifications (
    id          uuid PRIMARY KEY,
    user_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    team_id     uuid REFERENCES teams (id),
    category    text        NOT NULL CHECK (category ~ '^[a-z_]+$'),
    event_type  text        NOT NULL,
    title       text        NOT NULL,
    body        text        NOT NULL,
    -- Where it leads, always within the application.
    link        text CHECK (link LIKE '/%' AND link NOT LIKE '//%'),
    read_at     timestamptz,
    archived_at timestamptz,
    deleted_at  timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX notifications_list_idx ON notifications (user_id, created_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX notifications_unread_idx ON notifications (user_id)
    WHERE read_at IS NULL AND archived_at IS NULL AND deleted_at IS NULL;
CREATE INDEX notifications_team_idx ON notifications (team_id);
CREATE TRIGGER notifications_updated_at BEFORE UPDATE ON notifications
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- A person's choices. A missing row means the default.
CREATE TABLE notification_preferences (
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    category   text        NOT NULL CHECK (category ~ '^[a-z_]+$'),
    channel    text        NOT NULL CHECK (channel IN ('in_app', 'email', 'sms')),
    enabled    boolean     NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, category, channel)
);

-- Wording an administrator has put in place of the built-in one.
CREATE TABLE notification_templates (
    event_type text        NOT NULL,
    channel    text        NOT NULL CHECK (channel IN ('in_app', 'email', 'sms')),
    locale     text        NOT NULL DEFAULT 'en',
    subject    text        NOT NULL DEFAULT '',
    body       text        NOT NULL CHECK (btrim(body) <> ''),
    updated_by uuid REFERENCES users (id),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (event_type, channel, locale)
);

ALTER TABLE notification_deliveries ADD COLUMN notification_id uuid REFERENCES notifications (id) ON DELETE SET NULL;
CREATE INDEX notification_deliveries_notification_idx ON notification_deliveries (notification_id);

COMMIT;
