#!/bin/sh
# Puts a backup made by backup.sh in place of what a production installation holds. EVERYTHING there now is replaced.
#   scripts/restore.sh backups/20260101T000000Z --replace-everything
set -eu
cd "$(dirname "$0")/.."

from=${1:-}
if [ ! -f "$from/database.dump" ] || [ ! -f "$from/uploads.tar" ] || [ "${2:-}" != "--replace-everything" ]; then
    echo "usage: scripts/restore.sh <backup folder> --replace-everything" >&2
    exit 1
fi
env_file=${ENV_FILE:-.env.production}
compose() { docker compose --env-file "$env_file" -f compose.production.yml "$@"; }

compose up --detach --wait postgres redis
# Both are read through before anything is removed, so that a damaged backup changes nothing.
compose exec -T postgres pg_restore --list < "$from/database.dump" > /dev/null
compose run --rm --no-deps -T files 'tar -tf - > /dev/null' < "$from/uploads.tar"

compose stop proxy web api worker
# A fresh database, so that nothing newer than the backup stays behind.
compose exec -T postgres sh -c '
    set -e
    dropdb --force --username "$POSTGRES_USER" "$POSTGRES_DB"
    createdb --username "$POSTGRES_USER" "$POSTGRES_DB"
    exec pg_restore --exit-on-error --no-owner --no-privileges --username "$POSTGRES_USER" --dbname "$POSTGRES_DB"
' < "$from/database.dump"
# Sign-in marks, limits and queued work belong to the database being replaced.
compose exec -T redis redis-cli flushall > /dev/null
compose run --rm --no-deps -T files 'find /data -mindepth 1 -delete && tar -xpf - -C /' < "$from/uploads.tar"
# Brings the tables up to date if the program is newer than the backup, and gives the application its rights again.
compose up --detach --wait
echo "Restored from $from"
if grep -q '^STORAGE_DRIVER=s3' "$env_file"; then
    echo "NOT restored: the uploaded files, which are in your bucket. Restore it with your provider to the same time." >&2
fi
