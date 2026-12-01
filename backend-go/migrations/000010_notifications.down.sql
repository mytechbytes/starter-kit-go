BEGIN;
ALTER TABLE notification_deliveries DROP COLUMN notification_id;
DROP TABLE notification_templates;
DROP TABLE notification_preferences;
DROP TABLE notifications;
COMMIT;
