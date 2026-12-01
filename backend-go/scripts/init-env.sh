#!/bin/sh
# Makes .env from .env.example, giving each empty value a random one. In an existing .env, only variables that are
# missing are added; nothing already there is changed.
set -eu
cd "$(dirname "$0")/.."
umask 077

# A line "NAME=" is given 32 random bytes; every other line is kept as it is.
fill() {
    case "$1" in
        [A-Z]*=) printf '%s%s\n' "$1" "$(openssl rand -hex 32)" ;;
        *) printf '%s\n' "$1" ;;
    esac
}

if [ ! -f .env ]; then
    while IFS= read -r line || [ -n "$line" ]; do fill "$line"; done < .env.example > .env
    echo "Made .env. The sample accounts' password is SEED_PASSWORD in it."
    exit 0
fi

added=""
while IFS= read -r line || [ -n "$line" ]; do
    case "$line" in
        [A-Z]*=*)
            name=${line%%=*}
            if ! grep -q "^${name}=" .env; then
                fill "$line" >> .env
                added="$added $name"
            fi
            ;;
    esac
done < .env.example
if [ -n "$added" ]; then echo "Added to .env:$added"; else echo ".env is complete; nothing changed."; fi
