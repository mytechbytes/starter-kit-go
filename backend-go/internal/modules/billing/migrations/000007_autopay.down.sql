BEGIN;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM checkouts WHERE kind = 'charge' AND status IN ('creating', 'open', 'unapplied', 'returning')) THEN
        RAISE EXCEPTION 'automatic charges are under way or hold money: let them finish first';
    END IF;
END
$$;

ALTER TABLE checkouts DROP COLUMN kind, DROP COLUMN method_id, DROP COLUMN attempt, DROP COLUMN asked_payment_id;
DROP TABLE payment_methods;

COMMIT;
