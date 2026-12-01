#!/bin/sh
# Makes .env.production from .env.production.example with new random passwords and keys. It never touches a file that
# exists: replacing ENCRYPTION_KEY would lose what is stored encrypted, and the database keeps its first password.
set -eu
cd "$(dirname "$0")/.."
umask 077

if [ -e .env.production ]; then
    echo ".env.production exists already; nothing changed." >&2
    exit 1
fi

while IFS= read -r line || [ -n "$line" ]; do
    case "$line" in
        POSTGRES_PASSWORD= | APP_DB_PASSWORD= | REDIS_PASSWORD= | AUTH_SECRET= | ENCRYPTION_KEY=)
            printf '%s%s\n' "$line" "$(openssl rand -hex 32)"
            ;;
        *) printf '%s\n' "$line" ;;
    esac
done < .env.production.example > .env.production
echo "Made .env.production. Fill in APP_DOMAIN, APP_ORIGIN and the mail settings, and keep a copy of the file somewhere safe."
