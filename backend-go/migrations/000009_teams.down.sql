BEGIN;
DELETE FROM system_settings WHERE key IN ('team_former_owner_role_id', 'team_direct_add');
DROP TABLE team_invitations;
DELETE FROM files WHERE team_id IS NOT NULL;
ALTER TABLE teams DROP COLUMN logo_file_id;
COMMIT;
