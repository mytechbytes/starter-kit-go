BEGIN;
DELETE FROM role_permissions WHERE permission_id IN
    (SELECT id FROM permissions WHERE scope = 'platform' AND module = 'notifications' AND resource = 'delivery');
DELETE FROM permissions WHERE scope = 'platform' AND module = 'notifications' AND resource = 'delivery';
DROP INDEX users_deleted_idx;
ALTER TABLE users DROP CONSTRAINT users_erased_is_deleted;
ALTER TABLE users DROP COLUMN erased_at;
COMMIT;
