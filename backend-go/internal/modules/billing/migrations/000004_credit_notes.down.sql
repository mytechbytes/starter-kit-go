BEGIN;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM credit_notes) THEN
        RAISE EXCEPTION 'there are credit notes: the books cannot be kept without them';
    END IF;
END
$$;

ALTER TABLE invoices DROP CONSTRAINT invoices_money;
ALTER TABLE invoices ADD CONSTRAINT invoices_money CHECK (refunded_minor >= 0 AND refunded_minor <= paid_minor AND paid_minor <= total_minor);
ALTER TABLE invoices DROP COLUMN credited_minor, DROP COLUMN converted_minor;
DROP TABLE credit_applications;
DROP TABLE credit_notes;
DROP TABLE credit_note_sequences;
DROP FUNCTION keep_credit_note;

COMMIT;
