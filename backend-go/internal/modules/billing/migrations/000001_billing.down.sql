BEGIN;
UPDATE roles SET description = 'Looks after users and teams.'
WHERE key = 'administrator' AND description = 'Looks after users, teams and billing.';
DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE module = 'billing');
DELETE FROM permissions WHERE module = 'billing';
-- The record keeps what it holds, so the narrower rule is for what is added from now on.
ALTER TABLE audit_logs DROP CONSTRAINT audit_logs_category_check;
ALTER TABLE audit_logs ADD CONSTRAINT audit_logs_category_check
    CHECK (category IN ('security', 'account', 'team', 'admin')) NOT VALID;
DELETE FROM system_settings WHERE key IN ('billing_currency', 'billing_due_days', 'billing_tax', 'billing_seller');
DROP TABLE payments;
DROP TABLE invoice_items;
DROP TABLE invoices;
DROP TABLE invoice_sequences;
DROP TABLE subscriptions;
DROP TABLE plans;
DROP FUNCTION keep_issued_lines();
DROP FUNCTION keep_issued_invoice();
DROP FUNCTION keep_payment_facts();
DROP FUNCTION keep_financial_records();
COMMIT;
