BEGIN;

-- Messages to be sent. Written in the same transaction as the change they tell of, and sent by the worker.
CREATE TABLE notification_deliveries (
    id                uuid PRIMARY KEY,
    user_id           uuid REFERENCES users (id) ON DELETE SET NULL,
    channel           text        NOT NULL CHECK (channel IN ('email', 'sms')),
    destination       text        NOT NULL,
    event_type        text        NOT NULL,
    -- Encrypted, as it can hold a link or a code; erased once the message is sent or given up.
    content_encrypted bytea,
    status            text        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'sending', 'sent', 'failed', 'skipped')),
    attempts          integer     NOT NULL DEFAULT 0,
    next_attempt_at   timestamptz NOT NULL DEFAULT now(),
    -- Not worth sending after this, as the link or code in it no longer works.
    expires_at        timestamptz,
    last_error        text,
    sent_at           timestamptz,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX notification_deliveries_due_idx ON notification_deliveries (next_attempt_at) WHERE status IN ('pending', 'sending');
CREATE INDEX notification_deliveries_user_idx ON notification_deliveries (user_id, created_at DESC);
CREATE TRIGGER notification_deliveries_updated_at BEFORE UPDATE ON notification_deliveries
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

COMMIT;
