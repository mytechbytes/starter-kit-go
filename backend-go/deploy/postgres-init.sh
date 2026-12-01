#!/bin/sh
# Runs once, when PostgreSQL sets up an empty database: makes the account the application runs as. "migrate up" gives it
# its rights. For a database that exists already, or one run elsewhere, see docs/DEPLOYMENT.md.
set -eu
psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" \
  -v name="$APP_DB_USER" -v password="$APP_DB_PASSWORD" <<'SQL'
CREATE ROLE :"name" LOGIN PASSWORD :'password' NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION;
SQL
