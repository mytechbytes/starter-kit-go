BEGIN;

-- Money is a whole number of a currency's smallest unit, beside the currency's ISO 4217 code.

CREATE TABLE plans (
    id          uuid PRIMARY KEY,
    code        text        NOT NULL CHECK (code ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND char_length(code) <= 40),
    name        text        NOT NULL CHECK (btrim(name) <> '' AND char_length(name) <= 60),
    description text        NOT NULL DEFAULT '',
    price_minor bigint      NOT NULL CHECK (price_minor >= 0),
    currency    text        NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    interval    text        NOT NULL CHECK (interval IN ('month', 'year', 'once')),
    -- What the plan includes, in words. Feature flags would start here.
    features    jsonb       NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(features) = 'array'),
    is_active   boolean     NOT NULL DEFAULT true,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT plans_code_key UNIQUE (code)
);
CREATE TRIGGER plans_updated_at BEFORE UPDATE ON plans FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE subscriptions (
    id           uuid PRIMARY KEY,
    team_id      uuid        NOT NULL REFERENCES teams (id),
    plan_id      uuid        NOT NULL REFERENCES plans (id),
    status       text        NOT NULL CHECK (status IN ('active', 'cancelled')),
    -- The price agreed: changing the plan's does not change what a team already pays.
    price_minor  bigint      NOT NULL CHECK (price_minor >= 0),
    currency     text        NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    interval     text        NOT NULL CHECK (interval IN ('month', 'year', 'once')),
    -- Periods are counted from this day, so that a month starting on the 31st returns to it.
    started_on   date        NOT NULL,
    period_start date        NOT NULL,
    -- The first day after the period; empty for a plan paid once.
    period_end   date,
    cancelled_at timestamptz,
    created_by   uuid REFERENCES users (id),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT subscriptions_id_team_key UNIQUE (id, team_id),
    CONSTRAINT subscriptions_period CHECK (
        (interval = 'once' AND period_end IS NULL) OR (interval <> 'once' AND period_end > period_start)
    )
);
CREATE UNIQUE INDEX subscriptions_one_running_key ON subscriptions (team_id) WHERE status = 'active';
CREATE INDEX subscriptions_team_idx ON subscriptions (team_id, created_at DESC);
CREATE INDEX subscriptions_plan_idx ON subscriptions (plan_id);
CREATE INDEX subscriptions_due_idx ON subscriptions (period_end) WHERE status = 'active';
CREATE TRIGGER subscriptions_updated_at BEFORE UPDATE ON subscriptions FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Numbers of issued invoices. The row is locked while a number is taken, so that there are no gaps.
CREATE TABLE invoice_sequences (
    year        integer PRIMARY KEY,
    last_number integer NOT NULL CHECK (last_number > 0)
);

CREATE TABLE invoices (
    id              uuid PRIMARY KEY,
    -- Given when the invoice is issued; a draft has none.
    number          text,
    team_id         uuid        NOT NULL REFERENCES teams (id),
    subscription_id uuid,
    period_start    date,
    period_end      date,
    status          text        NOT NULL CHECK (status IN ('draft', 'pending', 'partially_paid', 'paid', 'refunded', 'cancelled')),
    currency        text        NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    subtotal_minor  bigint      NOT NULL CHECK (subtotal_minor >= 0),
    tax_label       text        NOT NULL DEFAULT '',
    -- Hundredths of a percent: 1800 is 18%.
    tax_rate_bps    integer     NOT NULL DEFAULT 0 CHECK (tax_rate_bps BETWEEN 0 AND 10000),
    tax_minor       bigint      NOT NULL CHECK (tax_minor >= 0),
    total_minor     bigint      NOT NULL CHECK (total_minor >= 0),
    -- What was received, and what of it was given back.
    paid_minor      bigint      NOT NULL DEFAULT 0,
    refunded_minor  bigint      NOT NULL DEFAULT 0,
    issued_at       timestamptz,
    due_on          date,
    -- Who billed whom, as it was when the invoice was issued.
    billed_to       jsonb       NOT NULL DEFAULT '{}',
    billed_from     jsonb       NOT NULL DEFAULT '{}',
    notes           text        NOT NULL DEFAULT '',
    cancelled_at    timestamptz,
    -- When those concerned were told it is overdue.
    overdue_told_at timestamptz,
    created_by      uuid REFERENCES users (id),
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT invoices_number_key UNIQUE (number),
    CONSTRAINT invoices_id_team_key UNIQUE (id, team_id),
    -- A subscription's invoice belongs to the team that subscribed.
    CONSTRAINT invoices_subscription FOREIGN KEY (subscription_id, team_id) REFERENCES subscriptions (id, team_id),
    CONSTRAINT invoices_total CHECK (total_minor = subtotal_minor + tax_minor),
    CONSTRAINT invoices_money CHECK (refunded_minor >= 0 AND refunded_minor <= paid_minor AND paid_minor <= total_minor),
    -- A draft has not been issued; whatever else is not cancelled has been.
    CONSTRAINT invoices_issued CHECK (CASE status
        WHEN 'draft' THEN number IS NULL AND issued_at IS NULL
        WHEN 'cancelled' THEN true
        ELSE number IS NOT NULL AND issued_at IS NOT NULL
    END)
);
-- One invoice for each period of a subscription, however often the billing run is made.
CREATE UNIQUE INDEX invoices_period_key ON invoices (subscription_id, period_start) WHERE subscription_id IS NOT NULL;
CREATE INDEX invoices_team_idx ON invoices (team_id, created_at DESC);
CREATE INDEX invoices_open_idx ON invoices (due_on) WHERE status IN ('pending', 'partially_paid');
CREATE TRIGGER invoices_updated_at BEFORE UPDATE ON invoices FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE invoice_items (
    id                uuid PRIMARY KEY,
    invoice_id        uuid    NOT NULL REFERENCES invoices (id),
    position          integer NOT NULL,
    description       text    NOT NULL CHECK (btrim(description) <> '' AND char_length(description) <= 200),
    quantity          integer NOT NULL CHECK (quantity > 0),
    unit_amount_minor bigint  NOT NULL CHECK (unit_amount_minor >= 0),
    amount_minor      bigint  NOT NULL CHECK (amount_minor = quantity * unit_amount_minor),
    CONSTRAINT invoice_items_position_key UNIQUE (invoice_id, position)
);

CREATE TABLE payments (
    id                  uuid PRIMARY KEY,
    invoice_id          uuid        NOT NULL,
    team_id             uuid        NOT NULL,
    kind                text        NOT NULL CHECK (kind IN ('payment', 'refund')),
    refunds_payment_id  uuid REFERENCES payments (id),
    provider            text        NOT NULL,
    status              text        NOT NULL CHECK (status IN ('pending', 'paid', 'failed', 'refunded', 'cancelled')),
    amount_minor        bigint      NOT NULL CHECK (amount_minor > 0),
    currency            text        NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    reference           text        NOT NULL DEFAULT '',
    paid_on             date        NOT NULL,
    notes               text        NOT NULL DEFAULT '',
    -- Why it was cancelled.
    cancel_reason       text        NOT NULL DEFAULT '',
    recorded_by         uuid REFERENCES users (id),
    -- Sent with the request that records it, so that a request repeated records it once.
    idempotency_key     uuid        NOT NULL,
    -- What a payment provider keeps about it.
    provider_data       jsonb       NOT NULL DEFAULT '{}',
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT payments_idempotency_key UNIQUE (idempotency_key),
    -- A payment cannot belong to another team than its invoice.
    CONSTRAINT payments_invoice FOREIGN KEY (invoice_id, team_id) REFERENCES invoices (id, team_id),
    CONSTRAINT payments_refund CHECK ((kind = 'refund') = (refunds_payment_id IS NOT NULL))
);
CREATE INDEX payments_invoice_idx ON payments (invoice_id, created_at);
CREATE INDEX payments_team_idx ON payments (team_id, created_at DESC);
CREATE INDEX payments_refunds_idx ON payments (refunds_payment_id);
CREATE TRIGGER payments_updated_at BEFORE UPDATE ON payments FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Records of money are corrected by further records, never removed or rewritten. These stop a mistake in the program
-- from doing it.
CREATE FUNCTION keep_financial_records() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION '% rows are kept', TG_TABLE_NAME
        USING ERRCODE = 'check_violation', CONSTRAINT = 'financial_records_are_kept';
END
$$;
CREATE TRIGGER invoices_kept BEFORE DELETE ON invoices FOR EACH ROW EXECUTE FUNCTION keep_financial_records();
CREATE TRIGGER payments_kept BEFORE DELETE ON payments FOR EACH ROW EXECUTE FUNCTION keep_financial_records();
CREATE TRIGGER invoices_no_truncate BEFORE TRUNCATE ON invoices FOR EACH STATEMENT EXECUTE FUNCTION keep_financial_records();
CREATE TRIGGER payments_no_truncate BEFORE TRUNCATE ON payments FOR EACH STATEMENT EXECUTE FUNCTION keep_financial_records();

CREATE FUNCTION keep_payment_facts() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.status IN ('failed', 'cancelled') AND NEW.status <> OLD.status THEN
        RAISE EXCEPTION 'a record no longer counted stays so'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'payment_facts_are_fixed';
    END IF;
    IF (NEW.invoice_id, NEW.team_id, NEW.kind, NEW.refunds_payment_id, NEW.amount_minor, NEW.currency, NEW.idempotency_key)
       IS DISTINCT FROM
       (OLD.invoice_id, OLD.team_id, OLD.kind, OLD.refunds_payment_id, OLD.amount_minor, OLD.currency, OLD.idempotency_key) THEN
        RAISE EXCEPTION 'what a payment records cannot be changed'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'payment_facts_are_fixed';
    END IF;
    RETURN NEW;
END
$$;
CREATE TRIGGER payments_facts BEFORE UPDATE ON payments FOR EACH ROW EXECUTE FUNCTION keep_payment_facts();

-- Once an invoice is issued, what it asks for stays as it was.
CREATE FUNCTION keep_issued_invoice() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.status = 'cancelled' AND
       (NEW.status, NEW.paid_minor, NEW.refunded_minor) IS DISTINCT FROM (OLD.status, OLD.paid_minor, OLD.refunded_minor) THEN
        RAISE EXCEPTION 'a cancelled invoice stays as it is'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'cancelled_invoices_are_closed';
    END IF;
    IF OLD.issued_at IS NOT NULL AND
       (NEW.number, NEW.team_id, NEW.currency, NEW.subtotal_minor, NEW.tax_label, NEW.tax_rate_bps, NEW.tax_minor,
        NEW.total_minor, NEW.issued_at, NEW.due_on, NEW.billed_to, NEW.billed_from, NEW.notes)
       IS DISTINCT FROM
       (OLD.number, OLD.team_id, OLD.currency, OLD.subtotal_minor, OLD.tax_label, OLD.tax_rate_bps, OLD.tax_minor,
        OLD.total_minor, OLD.issued_at, OLD.due_on, OLD.billed_to, OLD.billed_from, OLD.notes) THEN
        RAISE EXCEPTION 'an issued invoice cannot be changed'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'issued_invoices_are_fixed';
    END IF;
    RETURN NEW;
END
$$;
CREATE TRIGGER invoices_issued_kept BEFORE UPDATE ON invoices FOR EACH ROW EXECUTE FUNCTION keep_issued_invoice();

CREATE FUNCTION keep_issued_lines() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM invoices
        WHERE id = COALESCE(NEW.invoice_id, OLD.invoice_id) AND issued_at IS NOT NULL
    ) THEN
        RAISE EXCEPTION 'the lines of an issued invoice cannot be changed'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'issued_invoices_are_fixed';
    END IF;
    RETURN COALESCE(NEW, OLD);
END
$$;
CREATE TRIGGER invoice_items_issued_kept BEFORE INSERT OR UPDATE OR DELETE ON invoice_items
    FOR EACH ROW EXECUTE FUNCTION keep_issued_lines();

INSERT INTO system_settings (key, value) VALUES
    ('billing_currency', '"USD"'),
    ('billing_due_days', '14'),
    ('billing_tax', '{"label": "Tax", "rateBps": 0}'),
    ('billing_seller', '{"name": "", "address": "", "taxId": ""}');

-- Billing's permissions, and who is given them to start with: the locked roles every one of their kind.
INSERT INTO permissions (scope, module, resource, action, label) VALUES
    ('platform', 'billing', 'plan', 'create', 'Add plans'),
    ('platform', 'billing', 'plan', 'read', 'View plans'),
    ('platform', 'billing', 'plan', 'update', 'Edit plans'),
    ('platform', 'billing', 'subscription', 'read', 'View all subscriptions'),
    ('platform', 'billing', 'subscription', 'update', 'Change subscriptions'),
    ('platform', 'billing', 'invoice', 'create', 'Create invoices'),
    ('platform', 'billing', 'invoice', 'read', 'View all invoices'),
    ('platform', 'billing', 'invoice', 'update', 'Change invoices'),
    ('platform', 'billing', 'payment', 'create', 'Record payments'),
    ('platform', 'billing', 'payment', 'read', 'View all payments'),
    ('platform', 'billing', 'payment', 'update', 'Correct and refund payments'),
    ('team', 'billing', 'subscription', 'read', 'View the team''s plan'),
    ('team', 'billing', 'invoice', 'read', 'View and download invoices'),
    ('team', 'billing', 'payment', 'read', 'View payments');

INSERT INTO role_permissions (role_id, role_scope, permission_id, permission_scope)
SELECT r.id, r.scope, p.id, p.scope
FROM roles r, permissions p
WHERE p.module = 'billing'
  AND ((p.scope = 'platform' AND r.key IN ('super_admin', 'administrator'))
    OR (p.scope = 'team' AND r.key IN ('team_owner', 'team_admin')));

-- What happens in billing is recorded under a category of its own.
ALTER TABLE audit_logs DROP CONSTRAINT audit_logs_category_check;
ALTER TABLE audit_logs ADD CONSTRAINT audit_logs_category_check
    CHECK (category IN ('security', 'account', 'team', 'billing', 'admin'));

-- The application is not given the right to delete these rows: granting its rights reads this comment.
COMMENT ON TABLE invoices IS 'kept: the application may not delete these rows';
COMMENT ON TABLE payments IS 'kept: the application may not delete these rows';

-- Whoever looks after users and teams looks after billing too.
UPDATE roles SET description = 'Looks after users, teams and billing.'
WHERE key = 'administrator' AND description = 'Looks after users and teams.';

COMMIT;
