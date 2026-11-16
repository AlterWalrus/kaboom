#!/usr/bin/env sh
# Rebuild the development database from migrations/schema.sql.
# Destructive: every table and all data are dropped and recreated.

set -eu

cd "$(dirname "$0")/.."

if ! docker compose ps --status running --services | grep -qx db; then
    echo "db container is not running; start the stack with: docker compose up -d" >&2
    exit 1
fi

docker compose exec -T db sh -c 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" exec mysql --default-character-set=utf8mb4 -uroot "$MYSQL_DATABASE"' \
    < migrations/schema.sql

echo "database rebuilt from migrations/schema.sql"
