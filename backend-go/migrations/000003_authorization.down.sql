BEGIN;
DROP TABLE team_member_roles;
DROP TABLE user_roles;
DROP TABLE role_permissions;
DROP TABLE permissions;
DROP TABLE roles;
DROP FUNCTION check_role_belongs_to_team();
DROP FUNCTION keep_role_ownership();
COMMIT;
