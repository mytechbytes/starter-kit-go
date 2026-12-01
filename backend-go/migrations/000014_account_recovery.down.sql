BEGIN;
DELETE FROM role_permissions WHERE permission_id IN
    (SELECT id FROM permissions WHERE scope = 'platform' AND module = 'users' AND action = 'recover');
DELETE FROM permissions WHERE scope = 'platform' AND module = 'users' AND action = 'recover';
DROP TABLE role_announcements;
DELETE FROM email_verifications WHERE purpose = 'recover';
ALTER TABLE email_verifications DROP CONSTRAINT email_verifications_purpose_check;
ALTER TABLE email_verifications ADD CONSTRAINT email_verifications_purpose_check CHECK (purpose IN ('register', 'add', 'change'));
COMMIT;
