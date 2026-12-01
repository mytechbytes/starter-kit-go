BEGIN;

CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE FUNCTION set_updated_at() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    NEW.updated_at := now();
    RETURN NEW;
END
$$;

CREATE TABLE users (
    id                uuid PRIMARY KEY,
    email             text,
    email_verified_at timestamptz,
    phone             text,
    phone_verified_at timestamptz,
    status            text        NOT NULL CHECK (status IN ('pending', 'invited', 'active', 'suspended', 'deactivated')),
    last_active_at    timestamptz,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    deleted_at        timestamptz,
    CONSTRAINT users_email_format CHECK (email IS NULL OR (email = btrim(email) AND email <> '' AND char_length(email) <= 254)),
    CONSTRAINT users_phone_e164 CHECK (phone IS NULL OR phone ~ '^\+[1-9][0-9]{6,14}$')
);

-- An address belongs to one account at a time; a deleted account gives it up.
CREATE UNIQUE INDEX users_email_key ON users (lower(email)) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX users_phone_key ON users (phone) WHERE deleted_at IS NULL;
CREATE INDEX users_status_created_idx ON users (status, created_at);
CREATE INDEX users_email_search_idx ON users USING gin (email gin_trgm_ops);
CREATE TRIGGER users_updated_at BEFORE UPDATE ON users FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE user_profiles (
    user_id       uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    first_name    text        NOT NULL DEFAULT '',
    last_name     text        NOT NULL DEFAULT '',
    display_name  text        NOT NULL CHECK (btrim(display_name) <> '' AND char_length(display_name) <= 80),
    designation   text,
    company       text,
    timezone      text        NOT NULL DEFAULT 'UTC',
    language      text        NOT NULL DEFAULT 'en',
    country       text CHECK (country IS NULL OR country ~ '^[A-Z]{2}$'),
    address       text,
    city          text,
    postcode      text,
    date_of_birth date,
    custom_fields jsonb       NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(custom_fields) = 'object'),
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX user_profiles_name_search_idx ON user_profiles USING gin (display_name gin_trgm_ops);
CREATE TRIGGER user_profiles_updated_at BEFORE UPDATE ON user_profiles FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE user_credentials (
    user_id         uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    password_hash   text        NOT NULL,
    changed_at      timestamptz NOT NULL DEFAULT now(),
    failed_attempts integer     NOT NULL DEFAULT 0 CHECK (failed_attempts >= 0),
    locked_until    timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);

CREATE TRIGGER user_credentials_updated_at BEFORE UPDATE ON user_credentials FOR EACH ROW EXECUTE FUNCTION set_updated_at();

COMMIT;
