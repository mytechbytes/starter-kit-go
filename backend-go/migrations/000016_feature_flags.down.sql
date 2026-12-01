BEGIN;
DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE scope = 'platform' AND module = 'features');
DELETE FROM permissions WHERE scope = 'platform' AND module = 'features';
DROP TABLE feature_flags;
COMMIT;
