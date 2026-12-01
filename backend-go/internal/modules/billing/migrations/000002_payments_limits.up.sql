BEGIN;

-- A page at a payment provider on which an invoice can be paid, and the money that came of it.
CREATE TABLE checkouts (
    id                  uuid PRIMARY KEY,
    invoice_id          uuid        NOT NULL,
    team_id             uuid        NOT NULL,
    provider            text        NOT NULL,
    -- creating, open: waiting to be paid. paid: the money is on the invoice. expired, cancelled, failed: nothing came.
    -- unapplied: money came that the invoice cannot take; returning, returned: it is being or has been given back.
    status              text        NOT NULL CHECK (status IN
        ('creating', 'open', 'paid', 'expired', 'cancelled', 'failed', 'unapplied', 'returning', 'returned')),
    amount_minor        bigint      NOT NULL CHECK (amount_minor > 0),
    currency            text        NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    link_id             text,
    url                 text        NOT NULL DEFAULT '',
    expires_at          timestamptz NOT NULL,
    -- The money received, once the provider says so.
    provider_payment_id text,
    received_minor      bigint CHECK (received_minor > 0),
    received_currency   text,
    received_at         timestamptz,
    -- Why money received is not on the invoice, or could not be given back.
    note                text        NOT NULL DEFAULT '',
    payment_id          uuid REFERENCES payments (id),
    started_by          uuid REFERENCES users (id),
    -- The provider is still to be told that this can no longer be paid.
    cancel_wanted       boolean     NOT NULL DEFAULT false,
    -- When the provider was last asked about it, and when it is to be looked at next.
    checked_at          timestamptz,
    check_at            timestamptz NOT NULL DEFAULT now(),
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT checkouts_invoice FOREIGN KEY (invoice_id, team_id) REFERENCES invoices (id, team_id),
    CONSTRAINT checkouts_link_key UNIQUE (provider, link_id),
    -- Money the provider received is counted once.
    CONSTRAINT checkouts_money_key UNIQUE (provider, provider_payment_id),
    CONSTRAINT checkouts_received CHECK ((provider_payment_id IS NULL) = (received_minor IS NULL))
);
-- One page at a time for an invoice, so that it cannot be paid twice over by mistake.
CREATE UNIQUE INDEX checkouts_one_open_key ON checkouts (invoice_id) WHERE status IN ('creating', 'open');
CREATE INDEX checkouts_invoice_idx ON checkouts (invoice_id, created_at DESC);
CREATE INDEX checkouts_due_idx ON checkouts (check_at) WHERE status IN ('creating', 'open', 'returning') OR cancel_wanted;
CREATE INDEX checkouts_unapplied_idx ON checkouts (received_at) WHERE status IN ('unapplied', 'returning');
CREATE TRIGGER checkouts_updated_at BEFORE UPDATE ON checkouts FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER checkouts_kept BEFORE DELETE ON checkouts FOR EACH ROW EXECUTE FUNCTION keep_financial_records();
CREATE TRIGGER checkouts_no_truncate BEFORE TRUNCATE ON checkouts FOR EACH STATEMENT EXECUTE FUNCTION keep_financial_records();

-- When a refund the provider is making is to be asked about again.
ALTER TABLE payments ADD COLUMN check_at timestamptz;
CREATE INDEX payments_awaited_idx ON payments (check_at) WHERE status = 'pending' AND check_at IS NOT NULL;
CREATE INDEX payments_reference_idx ON payments (provider, reference) WHERE reference <> '';

-- How many members, keys and the like a team on a plan may have. What is not named is not limited.
ALTER TABLE plans ADD COLUMN limits jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(limits) = 'object');
INSERT INTO system_settings (key, value) VALUES ('billing_free_limits', '{}');

INSERT INTO permissions (scope, module, resource, action, label) VALUES
    ('team', 'billing', 'payment', 'create', 'Pay invoices online');
INSERT INTO role_permissions (role_id, role_scope, permission_id, permission_scope)
SELECT r.id, 'team', p.id, p.scope
FROM roles r, permissions p
WHERE p.scope = 'team' AND p.module = 'billing' AND p.resource = 'payment' AND p.action = 'create'
  AND r.key IN ('team_owner', 'team_admin');

COMMIT;
