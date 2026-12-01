BEGIN;

-- Who a team is billed as: what its invoices say, and where it is, which decides how GST is split.
CREATE TABLE team_billing_details (
    team_id    uuid PRIMARY KEY REFERENCES teams (id),
    legal_name text        NOT NULL DEFAULT '' CHECK (char_length(legal_name) <= 100),
    address    text        NOT NULL DEFAULT '' CHECK (char_length(address) <= 300),
    country    text        NOT NULL DEFAULT '' CHECK (country ~ '^([A-Z]{2})?$'),
    -- The two digits India's GST names a state by.
    state_code text        NOT NULL DEFAULT '' CHECK (state_code ~ '^([0-9]{2})?$'),
    tax_id     text        NOT NULL DEFAULT '' CHECK (char_length(tax_id) <= 30),
    updated_by uuid REFERENCES users (id),
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- The parts a tax is made of, such as CGST and SGST; where the supply is placed; and what the tax law has said on the
-- document.
ALTER TABLE invoices
    ADD COLUMN tax_lines       jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(tax_lines) = 'array'),
    ADD COLUMN place_of_supply text  NOT NULL DEFAULT '',
    ADD COLUMN tax_code        text  NOT NULL DEFAULT '',
    ADD COLUMN tax_note        text  NOT NULL DEFAULT '';
ALTER TABLE credit_notes
    ADD COLUMN tax_lines       jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(tax_lines) = 'array'),
    ADD COLUMN place_of_supply text  NOT NULL DEFAULT '',
    ADD COLUMN tax_code        text  NOT NULL DEFAULT '';

CREATE OR REPLACE FUNCTION keep_issued_invoice() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.status = 'cancelled' AND
       (NEW.status, NEW.paid_minor, NEW.refunded_minor, NEW.credited_minor, NEW.converted_minor)
       IS DISTINCT FROM
       (OLD.status, OLD.paid_minor, OLD.refunded_minor, OLD.credited_minor, OLD.converted_minor) THEN
        RAISE EXCEPTION 'a cancelled invoice stays as it is'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'cancelled_invoices_are_closed';
    END IF;
    IF OLD.issued_at IS NOT NULL AND
       (NEW.number, NEW.team_id, NEW.currency, NEW.subtotal_minor, NEW.tax_label, NEW.tax_rate_bps, NEW.tax_minor,
        NEW.total_minor, NEW.issued_at, NEW.due_on, NEW.billed_to, NEW.billed_from, NEW.notes, NEW.discount_minor,
        NEW.discount_label, NEW.tax_lines, NEW.place_of_supply, NEW.tax_code, NEW.tax_note)
       IS DISTINCT FROM
       (OLD.number, OLD.team_id, OLD.currency, OLD.subtotal_minor, OLD.tax_label, OLD.tax_rate_bps, OLD.tax_minor,
        OLD.total_minor, OLD.issued_at, OLD.due_on, OLD.billed_to, OLD.billed_from, OLD.notes, OLD.discount_minor,
        OLD.discount_label, OLD.tax_lines, OLD.place_of_supply, OLD.tax_code, OLD.tax_note) THEN
        RAISE EXCEPTION 'an issued invoice cannot be changed'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'issued_invoices_are_fixed';
    END IF;
    RETURN NEW;
END
$$;

INSERT INTO permissions (scope, module, resource, action, label) VALUES
    ('team', 'billing', 'details', 'update', 'Change billing details and automatic payment');
INSERT INTO role_permissions (role_id, role_scope, permission_id, permission_scope)
SELECT r.id, 'team', p.id, p.scope
FROM roles r, permissions p
WHERE p.scope = 'team' AND p.module = 'billing' AND p.resource = 'details' AND p.action = 'update'
  AND r.key IN ('team_owner', 'team_admin');

COMMIT;
