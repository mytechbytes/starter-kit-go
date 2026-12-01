BEGIN;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM invoices WHERE issued_at IS NOT NULL AND (tax_lines <> '[]' OR place_of_supply <> '')) THEN
        RAISE EXCEPTION 'there are invoices with GST on them: they cannot be kept without its parts';
    END IF;
END
$$;

DELETE FROM role_permissions WHERE permission_id IN
    (SELECT id FROM permissions WHERE scope = 'team' AND module = 'billing' AND resource = 'details');
DELETE FROM permissions WHERE scope = 'team' AND module = 'billing' AND resource = 'details';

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

ALTER TABLE credit_notes DROP COLUMN tax_lines, DROP COLUMN place_of_supply, DROP COLUMN tax_code;
ALTER TABLE invoices DROP COLUMN tax_lines, DROP COLUMN place_of_supply, DROP COLUMN tax_code, DROP COLUMN tax_note;
DROP TABLE team_billing_details;

COMMIT;
