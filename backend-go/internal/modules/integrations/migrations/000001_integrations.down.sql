BEGIN;
DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE scope = 'team' AND module = 'integrations');
DELETE FROM permissions WHERE scope = 'team' AND module = 'integrations';
DROP TABLE webhook_deliveries;
DROP TABLE webhooks;
DROP TABLE api_keys;
COMMIT;
