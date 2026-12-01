BEGIN;

-- Numbers of credit notes, taken as invoice numbers are, so that there are no gaps.
CREATE TABLE credit_note_sequences (
    year        integer PRIMARY KEY,
    last_number integer NOT NULL CHECK (last_number > 0)
);

-- A document that takes back part of what an issued invoice asked. What of it the team still owed is no longer owed
-- (forgiven); what they had paid becomes credit against their later invoices (balance).
CREATE TABLE credit_notes (
    id             uuid PRIMARY KEY,
    number         text        NOT NULL,
    team_id        uuid        NOT NULL,
    invoice_id     uuid        NOT NULL,
    currency       text        NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    subtotal_minor bigint      NOT NULL CHECK (subtotal_minor >= 0),
    tax_label      text        NOT NULL DEFAULT '',
    tax_rate_bps   integer     NOT NULL DEFAULT 0,
    tax_minor      bigint      NOT NULL CHECK (tax_minor >= 0),
    total_minor    bigint      NOT NULL CHECK (total_minor > 0),
    forgiven_minor bigint      NOT NULL CHECK (forgiven_minor >= 0),
    balance_minor  bigint      NOT NULL CHECK (balance_minor >= 0),
    reason         text        NOT NULL,
    issued_at      timestamptz NOT NULL,
    billed_to      jsonb       NOT NULL,
    billed_from    jsonb       NOT NULL,
    created_by     uuid REFERENCES users (id),
    created_at     timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT credit_notes_number_key UNIQUE (number),
    CONSTRAINT credit_notes_id_team_key UNIQUE (id, team_id),
    CONSTRAINT credit_notes_invoice FOREIGN KEY (invoice_id, team_id) REFERENCES invoices (id, team_id),
    CONSTRAINT credit_notes_total CHECK (total_minor = subtotal_minor + tax_minor AND total_minor = forgiven_minor + balance_minor)
);
CREATE INDEX credit_notes_invoice_idx ON credit_notes (invoice_id);
CREATE INDEX credit_notes_team_idx ON credit_notes (team_id, created_at);

-- A credit note's balance used against an invoice. One released, as the invoice was cancelled, counts no more.
CREATE TABLE credit_applications (
    id             uuid PRIMARY KEY,
    credit_note_id uuid        NOT NULL,
    invoice_id     uuid        NOT NULL,
    team_id        uuid        NOT NULL,
    amount_minor   bigint      NOT NULL CHECK (amount_minor > 0),
    created_at     timestamptz NOT NULL DEFAULT now(),
    released_at    timestamptz,
    CONSTRAINT credit_applications_note FOREIGN KEY (credit_note_id, team_id) REFERENCES credit_notes (id, team_id),
    CONSTRAINT credit_applications_invoice FOREIGN KEY (invoice_id, team_id) REFERENCES invoices (id, team_id)
);
CREATE INDEX credit_applications_note_idx ON credit_applications (credit_note_id) WHERE released_at IS NULL;
CREATE INDEX credit_applications_invoice_idx ON credit_applications (invoice_id);

CREATE TRIGGER credit_notes_kept BEFORE DELETE ON credit_notes FOR EACH ROW EXECUTE FUNCTION keep_financial_records();
CREATE TRIGGER credit_notes_no_truncate BEFORE TRUNCATE ON credit_notes FOR EACH STATEMENT EXECUTE FUNCTION keep_financial_records();
CREATE TRIGGER credit_applications_kept BEFORE DELETE ON credit_applications FOR EACH ROW EXECUTE FUNCTION keep_financial_records();
CREATE TRIGGER credit_applications_no_truncate BEFORE TRUNCATE ON credit_applications FOR EACH STATEMENT EXECUTE FUNCTION keep_financial_records();

CREATE FUNCTION keep_credit_note() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'a credit note cannot be changed'
        USING ERRCODE = 'check_violation', CONSTRAINT = 'credit_notes_are_fixed';
END
$$;
CREATE TRIGGER credit_notes_fixed BEFORE UPDATE ON credit_notes FOR EACH ROW EXECUTE FUNCTION keep_credit_note();

-- credited: what credit notes took off, of its own and brought from others. converted: money paid on it that has
-- become credit, and so cannot also be refunded.
ALTER TABLE invoices
    ADD COLUMN credited_minor  bigint NOT NULL DEFAULT 0,
    ADD COLUMN converted_minor bigint NOT NULL DEFAULT 0;
ALTER TABLE invoices DROP CONSTRAINT invoices_money;
ALTER TABLE invoices ADD CONSTRAINT invoices_money CHECK (
    refunded_minor >= 0 AND converted_minor >= 0 AND credited_minor >= 0
    AND refunded_minor + converted_minor <= paid_minor AND paid_minor + credited_minor <= total_minor);

COMMIT;
