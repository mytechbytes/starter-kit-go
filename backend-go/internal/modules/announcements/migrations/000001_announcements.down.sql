BEGIN;
DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE module = 'announcements');
DELETE FROM permissions WHERE module = 'announcements';
DROP TABLE announcement_dismissals;
DROP TABLE announcements;
COMMIT;
