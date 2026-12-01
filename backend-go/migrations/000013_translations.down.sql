BEGIN;
DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE module = 'translations');
DELETE FROM permissions WHERE module = 'translations';
DROP TABLE translations;
DROP TABLE languages;
COMMIT;
