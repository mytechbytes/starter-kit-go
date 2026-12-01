BEGIN;
DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE module = 'maintenance');
DELETE FROM permissions WHERE module = 'maintenance';
DROP TABLE maintenance;
COMMIT;
