BEGIN;

-- A free trial before the first period of a plan that is paid for again and again.
ALTER TABLE plans ADD COLUMN trial_days integer NOT NULL DEFAULT 0 CHECK (trial_days BETWEEN 0 AND 365);
ALTER TABLE plans ADD CONSTRAINT plans_trial CHECK (trial_days = 0 OR (price_minor > 0 AND interval <> 'once'));

-- A discount an administrator gives when putting a team on a plan.
CREATE TABLE coupons (
    id           uuid PRIMARY KEY,
    code         text        NOT NULL CHECK (code ~ '^[A-Z0-9][A-Z0-9-]{1,29}$'),
    description  text        NOT NULL DEFAULT '' CHECK (char_length(description) <= 200),
    -- One of the two: a share of the price in hundredths of a percent, or an amount of a currency.
    percent_bps  integer CHECK (percent_bps BETWEEN 1 AND 10000),
    amount_minor bigint CHECK (amount_minor > 0),
    currency     text CHECK (currency ~ '^[A-Z]{3}$'),
    -- How many invoices of a subscription it takes something off; empty for every one.
    periods      integer CHECK (periods BETWEEN 1 AND 120),
    -- How many subscriptions may use it; empty for no limit.
    max_uses     integer CHECK (max_uses BETWEEN 1 AND 100000),
    valid_until  date,
    is_active    boolean     NOT NULL DEFAULT true,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT coupons_code_key UNIQUE (code),
    CONSTRAINT coupons_discount CHECK ((percent_bps IS NULL) <> (amount_minor IS NULL)),
    CONSTRAINT coupons_amount CHECK ((amount_minor IS NULL) = (currency IS NULL))
);
CREATE TRIGGER coupons_updated_at BEFORE UPDATE ON coupons FOR EACH ROW EXECUTE FUNCTION set_updated_at();

ALTER TABLE subscriptions
    -- The day the free trial ends and the first period that is paid for begins.
    ADD COLUMN trial_ends_on   date,
    ADD COLUMN trial_told_at   timestamptz,
    -- The discount as it was agreed: changing the coupon changes nothing here.
    ADD COLUMN coupon_id       uuid REFERENCES coupons (id),
    ADD COLUMN coupon_code     text    NOT NULL DEFAULT '',
    ADD COLUMN discount_bps    integer CHECK (discount_bps BETWEEN 1 AND 10000),
    ADD COLUMN discount_minor  bigint CHECK (discount_minor > 0),
    -- How many invoices it still takes something off; empty for every one.
    ADD COLUMN discount_left   integer CHECK (discount_left >= 0);
-- A team has one trial, ever.
CREATE UNIQUE INDEX subscriptions_one_trial_key ON subscriptions (team_id) WHERE trial_ends_on IS NOT NULL;
CREATE INDEX subscriptions_coupon_idx ON subscriptions (coupon_id) WHERE coupon_id IS NOT NULL;
CREATE INDEX subscriptions_trial_idx ON subscriptions (trial_ends_on) WHERE status = 'active' AND trial_told_at IS NULL;

ALTER TABLE invoices
    ADD COLUMN discount_minor bigint NOT NULL DEFAULT 0,
    ADD COLUMN discount_label text   NOT NULL DEFAULT '';
ALTER TABLE invoices DROP CONSTRAINT invoices_total;
ALTER TABLE invoices ADD CONSTRAINT invoices_total
    CHECK (discount_minor >= 0 AND discount_minor <= subtotal_minor AND total_minor = subtotal_minor - discount_minor + tax_minor);

CREATE OR REPLACE FUNCTION keep_issued_invoice() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.status = 'cancelled' AND
       (NEW.status, NEW.paid_minor, NEW.refunded_minor) IS DISTINCT FROM (OLD.status, OLD.paid_minor, OLD.refunded_minor) THEN
        RAISE EXCEPTION 'a cancelled invoice stays as it is'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'cancelled_invoices_are_closed';
    END IF;
    IF OLD.issued_at IS NOT NULL AND
       (NEW.number, NEW.team_id, NEW.currency, NEW.subtotal_minor, NEW.tax_label, NEW.tax_rate_bps, NEW.tax_minor,
        NEW.total_minor, NEW.issued_at, NEW.due_on, NEW.billed_to, NEW.billed_from, NEW.notes, NEW.discount_minor,
        NEW.discount_label)
       IS DISTINCT FROM
       (OLD.number, OLD.team_id, OLD.currency, OLD.subtotal_minor, OLD.tax_label, OLD.tax_rate_bps, OLD.tax_minor,
        OLD.total_minor, OLD.issued_at, OLD.due_on, OLD.billed_to, OLD.billed_from, OLD.notes, OLD.discount_minor,
        OLD.discount_label) THEN
        RAISE EXCEPTION 'an issued invoice cannot be changed'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'issued_invoices_are_fixed';
    END IF;
    RETURN NEW;
END
$$;

COMMIT;
