#!/bin/sh
# Saves a production installation's database and uploaded files under backups/<time>/. Run it from anywhere, as often as
# you can afford to lose work. .env.production is not copied: keep it, ENCRYPTION_KEY above all, somewhere else.
set -eu
cd "$(dirname "$0")/.."
umask 077

env_file=${ENV_FILE:-.env.production}
[ -f "$env_file" ] || { echo "$env_file is missing." >&2; exit 1; }
compose() { docker compose --env-file "$env_file" -f compose.production.yml "$@"; }

into="${BACKUP_DIR:-backups}/$(date -u +%Y%m%dT%H%M%SZ)"
mkdir -p "$into"
# Written under another name first, so that a backup cut short is never taken for a whole one.
compose exec -T postgres sh -c 'exec pg_dump --format=custom --username "$POSTGRES_USER" --dbname "$POSTGRES_DB"' > "$into/database.part"
mv "$into/database.part" "$into/database.dump"
compose run --rm --no-deps -T files 'tar -cf - -C / data' > "$into/uploads.part"
mv "$into/uploads.part" "$into/uploads.tar"
echo "Saved to $into"
if grep -q '^STORAGE_DRIVER=s3' "$env_file"; then
    echo "NOT saved: the uploaded files, which are in your bucket. Keep versions or a copy of it with your provider." >&2
fi
