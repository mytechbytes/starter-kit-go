BEGIN;

-- A way of paying that a team has agreed may be charged without them: a card saved at the payment provider. The
-- application holds the provider's names for it, never the card.
CREATE TABLE payment_methods (
    id               uuid PRIMARY KEY,
    team_id          uuid        NOT NULL REFERENCES teams (id),
    provider         text        NOT NULL,
    -- creating, pending: the team has yet to agree on the provider's page. active: it can be charged. removing: the
    -- provider is still to be told to forget it. failed, removed: nothing more happens.
    status           text        NOT NULL CHECK (status IN ('creating', 'pending', 'active', 'removing', 'failed', 'removed')),
    link_id          text,
    url              text        NOT NULL DEFAULT '',
    customer_id      text        NOT NULL DEFAULT '',
    token_id         text        NOT NULL DEFAULT '',
    label            text        NOT NULL DEFAULT '',
    -- The most that may be taken at once.
    max_amount_minor bigint      NOT NULL CHECK (max_amount_minor > 0),
    currency         text        NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    payer_name       text        NOT NULL,
    payer_email      text        NOT NULL,
    contact          text        NOT NULL,
    -- The small sum taken to prove the card, which is given back.
    proof_payment_id text        NOT NULL DEFAULT '',
    proof_returned   boolean     NOT NULL DEFAULT false,
    note             text        NOT NULL DEFAULT '',
    expires_at       timestamptz NOT NULL,
    started_by       uuid REFERENCES users (id),
    checked_at       timestamptz,
    -- When it is to be looked at next; empty when there is nothing to do.
    check_at         timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT payment_methods_link_key UNIQUE (provider, link_id)
);
CREATE UNIQUE INDEX payment_methods_one_active_key ON payment_methods (team_id) WHERE status = 'active';
CREATE UNIQUE INDEX payment_methods_one_pending_key ON payment_methods (team_id) WHERE status IN ('creating', 'pending');
CREATE INDEX payment_methods_due_idx ON payment_methods (check_at) WHERE check_at IS NOT NULL;
CREATE INDEX payment_methods_token_idx ON payment_methods (provider, token_id) WHERE token_id <> '';
CREATE TRIGGER payment_methods_updated_at BEFORE UPDATE ON payment_methods FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- An attempt to take money is either a page the team pays on, or a charge to a saved method. Both are kept with the
-- checkouts, so that an invoice has one under way at a time, and money counts once. For a charge, link_id is the
-- provider's order.
ALTER TABLE checkouts
    ADD COLUMN kind       text    NOT NULL DEFAULT 'link' CHECK (kind IN ('link', 'charge')),
    ADD COLUMN method_id  uuid REFERENCES payment_methods (id),
    ADD COLUMN attempt    integer NOT NULL DEFAULT 0,
    -- The payment asked of the provider, before any money is known to have moved.
    ADD COLUMN asked_payment_id text NOT NULL DEFAULT '';

COMMIT;
