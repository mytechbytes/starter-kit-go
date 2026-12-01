BEGIN;
DROP TABLE user_credentials;
DROP TABLE user_profiles;
DROP TABLE users;
DROP FUNCTION set_updated_at();
DROP EXTENSION IF EXISTS pg_trgm;
COMMIT;
