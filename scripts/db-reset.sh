#!/usr/bin/env sh
# Rebuild the development database from scripts/schema.sql and scripts/seed.sql.
# Destructive: every table and all data are dropped and recreated.
#
# SEED=0 skips the default data and leaves the schema empty. The acceptance
# suite uses it because it builds its own fixtures.

set -eu

cd "$(dirname "$0")/.."

if ! docker compose ps --status running --services | grep -qx db; then
    echo "db container is not running; start the stack with: docker compose up -d" >&2
    exit 1
fi

run_sql() {
    docker compose exec -T db sh -c \
        'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" exec mysql --default-character-set=utf8mb4 -uroot "$MYSQL_DATABASE"' \
        < "$1"
}

run_sql scripts/schema.sql

if [ "${SEED:-1}" = "1" ]; then
    run_sql scripts/seed.sql
    echo "database rebuilt from scripts/schema.sql and scripts/seed.sql"
else
    echo "database rebuilt from scripts/schema.sql (seed skipped)"
fi
