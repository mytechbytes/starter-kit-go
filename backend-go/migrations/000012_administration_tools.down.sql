BEGIN;
DROP INDEX audit_logs_category_idx;
DROP INDEX login_history_success_idx;
DROP INDEX users_created_idx;
DROP TABLE user_invitations;
COMMIT;
