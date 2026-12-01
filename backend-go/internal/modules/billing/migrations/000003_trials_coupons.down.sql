BEGIN;

-- Invoices that took something off cannot be described without these columns, so going back is refused while there
-- are any.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM invoices WHERE discount_minor > 0) THEN
        RAISE EXCEPTION 'there are discounted invoices: they cannot be kept without their discounts';
    END IF;
END
$$;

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

ALTER TABLE invoices DROP CONSTRAINT invoices_total;
ALTER TABLE invoices ADD CONSTRAINT invoices_total CHECK (total_minor = subtotal_minor + tax_minor);
ALTER TABLE invoices DROP COLUMN discount_minor, DROP COLUMN discount_label;
ALTER TABLE subscriptions DROP COLUMN trial_ends_on, DROP COLUMN trial_told_at, DROP COLUMN coupon_id,
    DROP COLUMN coupon_code, DROP COLUMN discount_bps, DROP COLUMN discount_minor, DROP COLUMN discount_left;
DROP TABLE coupons;
ALTER TABLE plans DROP CONSTRAINT plans_trial;
ALTER TABLE plans DROP COLUMN trial_days;

COMMIT;
