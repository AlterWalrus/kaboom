#!/usr/bin/env sh
# Black-box acceptance checks for the KABOOM API.
#
# docs/api.md is the specification; this script proves the running API matches
# it. It talks HTTP only, so no Go knowledge is needed to read or extend it.
#
#   ./scripts/acceptance.sh              # every section
#   ./scripts/acceptance.sh boards       # a single section
#
# Destructive: rebuilds the API image and resets the development database
# before running. Never point it at anything but the local stack.

set -eu

cd "$(dirname "$0")/.."

BASE_URL=${BASE_URL:-http://localhost:8080}
SECTIONS=${SECTIONS:-boards routing layering}

TMP=$(mktemp)
trap 'rm -f "$TMP"' EXIT INT TERM

passed=0
failed=0

ok() { passed=$((passed + 1)); printf 'PASS  %s\n' "$1"; }
ko() {
    failed=$((failed + 1))
    printf 'FAIL  %s\n        expected: %s\n        actual:   %s\n' "$1" "$2" "$3"
}
check() { if [ "$2" = "$3" ]; then ok "$1"; else ko "$1" "$2" "$3"; fi; }

# call METHOD PATH [JSON_BODY] -> sets $code and $body
call() {
    _method=$1
    _path=$2
    _data=${3-}

    if [ -n "$_data" ]; then
        code=$(curl -s -o "$TMP" -w '%{http_code}' -X "$_method" \
            -H 'Content-Type: application/json' -d "$_data" "$BASE_URL$_path")
    else
        code=$(curl -s -o "$TMP" -w '%{http_code}' -X "$_method" "$BASE_URL$_path")
    fi
    body=$(cat "$TMP")
}

# jq against the last response body.
j() { printf '%s' "$body" | jq -r "$1"; }

# sql runs a statement batch inside the db container, as the application user.
sql() {
    docker compose exec -T db sh -c \
        'MYSQL_PWD="$MYSQL_PASSWORD" exec mysql -u"$MYSQL_USER" "$MYSQL_DATABASE"'
}

wait_for_api() {
    _tries=0
    while [ "$_tries" -lt 60 ]; do
        if curl -sf "$BASE_URL/health" >/dev/null 2>&1; then
            return 0
        fi
        _tries=$((_tries + 1))
        sleep 1
    done
    echo "api is not reachable at $BASE_URL" >&2
    exit 1
}

# ---------------------------------------------------------------------------
# boards
# ---------------------------------------------------------------------------

# Seeds rows directly, so these checks read the database without depending on
# the write endpoints. Alpha has 2 stages and 3 live tasks, Beta has 1 stage and
# 1 live task plus 1 soft-deleted task, Gone is a soft-deleted board.
seed_boards() {
    sql <<'SQL'
INSERT INTO board (id, board_name, description, created_at) VALUES
    (1, 'Alpha', 'primer tablero', '2026-01-01 10:00:00'),
    (2, 'Beta',  'segundo tablero', '2026-01-02 10:00:00'),
    (3, 'Gone',  'tablero borrado', '2026-01-03 10:00:00');
UPDATE board SET deleted_at = NOW(6) WHERE board_name = 'Gone';

INSERT INTO stage (id, board_id, stage_name, position) VALUES
    (1, 1, 'Backlog', 0), (2, 1, 'Done', 1), (3, 2, 'Backlog', 0);

INSERT INTO task (board_id, stage_id, title, description) VALUES
    (1, 1, 'T1', ''), (1, 1, 'T2', ''), (1, 2, 'T3', ''),
    (2, 3, 'T4', ''), (2, 3, 'T5', '');
UPDATE task SET deleted_at = NOW(6) WHERE title = 'T5';
SQL
}

section_boards() {
    printf '\n== boards ==\n'
    seed_boards

    call GET /boards
    check 'GET /boards -> 200' 200 "$code"
    check 'GET /boards returns an array' array "$(j 'type')"
    check 'GET /boards hides soft-deleted boards' 2 "$(j 'length')"
    check 'GET /boards orders newest first' Beta "$(j '.[0].board_name')"
    check 'GET /boards keeps the older board second' Alpha "$(j '.[1].board_name')"

    check 'stage_count counts stages of Beta' 1 "$(j '.[0].stage_count')"
    check 'task_count ignores soft-deleted tasks' 1 "$(j '.[0].task_count')"
    check 'stage_count counts stages of Alpha' 2 "$(j '.[1].stage_count')"
    check 'task_count counts live tasks of Alpha' 3 "$(j '.[1].task_count')"

    check 'summary exposes exactly the documented keys' \
        'board_name,created_at,description,id,stage_count,task_count,updated_at' \
        "$(j '.[0] | keys | join(",")')"
    check 'ids are JSON numbers' number "$(j '.[0].id | type')"
    check 'created_at is RFC 3339 UTC' true \
        "$(j '.[0].created_at | test("^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$")')"
    check 'responses are JSON' 'application/json; charset=utf-8' \
        "$(curl -s -o /dev/null -D - "$BASE_URL/boards" \
            | tr -d '\r' | awk -F': ' 'tolower($1) == "content-type" { print $2 }')"
}

# ---------------------------------------------------------------------------
# routing: unmatched paths and wrong methods still return the error envelope
# ---------------------------------------------------------------------------

section_routing() {
    printf '\n== routing ==\n'

    call GET /nope
    check 'unknown route -> 404' 404 "$code"
    check 'unknown route uses the envelope' not_found "$(j '.error.code')"
    check 'unknown route message is Spanish' 'El recurso no existe.' "$(j '.error.message')"

    call POST /health
    check 'wrong method -> 405' 405 "$code"
    check 'wrong method uses the envelope' method_not_allowed "$(j '.error.code')"
    check 'wrong method advertises the allowed methods' 'GET, HEAD' \
        "$(curl -s -o /dev/null -D - -X POST "$BASE_URL/health" \
            | tr -d '\r' | awk -F': ' 'tolower($1) == "allow" { print $2 }')"
}

# ---------------------------------------------------------------------------
# layering: the dependency rule from AGENTS.md, checked statically
# ---------------------------------------------------------------------------

section_layering() {
    printf '\n== layering ==\n'

    if ! command -v go >/dev/null 2>&1; then
        printf 'SKIP  go toolchain not installed; layering checks need it\n'
        return 0
    fi

    check 'domain imports no technical packages' '' \
        "$(go list -f '{{join .Imports "\n"}}' ./internal/domain/... \
            | grep -E 'database/sql|net/http|internal/(infrastructure|interfaces)' || true)"
    check 'application does not import the interfaces layer' '' \
        "$(go list -f '{{join .Imports "\n"}}' ./internal/application/... \
            | grep 'internal/interfaces' || true)"
}

# ---------------------------------------------------------------------------

if [ $# -gt 0 ]; then
    SECTIONS=$*
fi

# SKIP_BUILD=1 reuses the current image when only the checks changed.
if [ "${SKIP_BUILD:-0}" = "1" ]; then
    docker compose up -d --wait api >/dev/null
else
    docker compose up -d --build --wait api >/dev/null
fi
wait_for_api
./scripts/db-reset.sh >/dev/null

for section in $SECTIONS; do
    "section_$section"
done

printf '\n%d passed, %d failed\n' "$passed" "$failed"
[ "$failed" -eq 0 ]
