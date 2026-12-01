BEGIN;
DROP TABLE system_settings;
DROP TABLE audit_logs;
DROP FUNCTION refuse_audit_change();
COMMIT;
