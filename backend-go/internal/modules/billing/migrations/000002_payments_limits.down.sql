BEGIN;
DELETE FROM role_permissions WHERE permission_id IN
    (SELECT id FROM permissions WHERE scope = 'team' AND module = 'billing' AND resource = 'payment' AND action = 'create');
DELETE FROM permissions WHERE scope = 'team' AND module = 'billing' AND resource = 'payment' AND action = 'create';
DELETE FROM system_settings WHERE key = 'billing_free_limits';
ALTER TABLE plans DROP COLUMN limits;
DROP INDEX payments_reference_idx;
ALTER TABLE payments DROP COLUMN check_at;
-- Payments made online stay in the books; the pages they were made on are forgotten.
DROP TABLE checkouts;
COMMIT;
