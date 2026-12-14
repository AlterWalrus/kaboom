#!/usr/bin/env sh
# Concurrency checks for the KABOOM API.
#
#   ./scripts/concurrency.sh
#
# Proves three properties that only show up under load:
#   1. the WIP limit holds when many moves race into the same stage;
#   2. parallel reorders leave dense, unique positions;
#   3. crossing moves between two stages do not deadlock.
#
# Destructive: rebuilds the API image and resets the development database
# before running. Never point it at anything but the local stack. Needs `curl`,
# `jq` and Docker; the SQL checks use the db container.
#
# Environment:
#   MOVERS     tasks that race for the WIP stage (default 12)
#   WIP_LIMIT  limit of that stage, must be positive (default 3)
#   BASE_URL   API base url (default http://localhost:8080)

set -eu

cd "$(dirname "$0")/.."

BASE_URL=${BASE_URL:-http://localhost:8080}
MOVERS=${MOVERS:-12}
WIP_LIMIT=${WIP_LIMIT:-3}

if [ "$WIP_LIMIT" -le 0 ]; then
    echo "WIP_LIMIT must be positive (0 means unlimited in the domain)" >&2
    exit 2
fi

if [ "$MOVERS" -lt 1 ]; then
    echo "MOVERS must be at least 1" >&2
    exit 2
fi

TMPDIR=$(mktemp -d)
AUTH_FILE="$TMPDIR/auth"
trap 'rm -rf "$TMPDIR"' EXIT INT TERM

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
        code=$(curl -s -o "$TMPDIR/body" -w '%{http_code}' -X "$_method" \
            -H "@$AUTH_FILE" -H 'Content-Type: application/json' -d "$_data" "$BASE_URL$_path")
    else
        code=$(curl -s -o "$TMPDIR/body" -w '%{http_code}' -X "$_method" \
            -H "@$AUTH_FILE" "$BASE_URL$_path")
    fi
    body=$(cat "$TMPDIR/body")
}

# jq against the last response body.
j() { printf '%s' "$body" | jq -r "$1"; }

# sql runs a statement batch inside the db container, as the application user.
sql() {
    docker compose exec -T db sh -c \
        'MYSQL_PWD="$MYSQL_PASSWORD" exec mysql --default-character-set=utf8mb4 -N -B -u"$MYSQL_USER" "$MYSQL_DATABASE"'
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

authenticate() {
    code=$(curl -s -o "$TMPDIR/body" -w '%{http_code}' -X POST "$BASE_URL/auth/register" \
        -H 'Content-Type: application/json' \
        -d '{"user_name":"concurrency","email":"concurrency@example.com","password":"correcthorse"}')
    if [ "$code" != "201" ]; then
        echo "could not register the concurrency user (HTTP $code)" >&2
        cat "$TMPDIR/body" >&2
        exit 1
    fi

    TOKEN=$(sed -E 's/.*"token":"([^"]+)".*/\1/' "$TMPDIR/body")
    printf 'Authorization: Bearer %s\n' "$TOKEN" > "$AUTH_FILE"
}

# move_in_background TASK_ID STAGE_ID [POSITION] SLOT
# Sends one move request without blocking. SLOT names the result files, so
# concurrent requests never overwrite each other.
move_in_background() {
    _task=$1
    _stage=$2
    _position=${3-}
    _slot=$4

    if [ -n "$_position" ]; then
        _data="{\"stage_id\":$_stage,\"position\":$_position}"
    else
        _data="{\"stage_id\":$_stage}"
    fi

    (
        _code=$(curl -s --max-time 30 -o "$TMPDIR/body.$_slot" -w '%{http_code}' \
            -X POST -H "@$AUTH_FILE" -H 'Content-Type: application/json' \
            -d "$_data" "$BASE_URL/tasks/$_task/move") || _code=000
        printf '%s' "$_code" > "$TMPDIR/code.$_slot"
    ) &
}

# count_codes classifies the finished requests into the code_* globals.
count_codes() {
    code_ok=0
    code_conflict=0
    code_other=0

    for _file in "$TMPDIR"/code.*; do
        [ -e "$_file" ] || continue
        _value=$(cat "$_file")
        case "$_value" in
            200) code_ok=$((code_ok + 1)) ;;
            409) code_conflict=$((code_conflict + 1)) ;;
            *) code_other=$((code_other + 1)) ;;
        esac
    done
}

reset_results() { rm -f "$TMPDIR"/code.* "$TMPDIR"/body.*; }

# scenario_wip races every task into one stage and proves the limit holds.
scenario_wip() {
    printf '\n== wip limit under parallel moves ==\n'

    call POST /boards '{"board_name":"Concurrencia WIP"}'
    board=$(j '.id')
    call POST "/boards/$board/stages" '{"stage_name":"Todo"}'
    todo=$(j '.id')
    call POST "/boards/$board/stages" "{\"stage_name\":\"WIP\",\"wip_limit\":$WIP_LIMIT}"
    wip=$(j '.id')

    : > "$TMPDIR/tasks"
    created=0
    while [ "$created" -lt "$MOVERS" ]; do
        created=$((created + 1))
        call POST "/stages/$todo/tasks" "{\"title\":\"T$created\"}"
        check "task $created is created" 201 "$code"
        j '.id' >> "$TMPDIR/tasks"
    done

    reset_results
    slot=0
    while read -r task; do
        slot=$((slot + 1))
        move_in_background "$task" "$wip" "" "$slot"
    done < "$TMPDIR/tasks"
    wait

    expected=$WIP_LIMIT
    if [ "$expected" -gt "$MOVERS" ]; then
        expected=$MOVERS
    fi
    remaining=$((MOVERS - expected))

    count_codes
    check "exactly $expected moves won the free slots" "$expected" "$code_ok"
    check "the rest were refused with 409" "$remaining" "$code_conflict"
    check 'no move failed with another status' 0 "$code_other"
    check 'the WIP stage never exceeds its limit' "$expected" \
        "$(printf 'SELECT COUNT(*) FROM task WHERE stage_id = %s AND deleted_at IS NULL;' "$wip" | sql)"
    check 'the movement log matches the winning moves' "$expected" \
        "$(printf 'SELECT COUNT(*) FROM task_movement WHERE to_stage_id = %s;' "$wip" | sql)"
    check 'the WIP stage keeps dense, unique positions' "0,$((expected - 1)),$expected,$expected" \
        "$(printf 'SELECT CONCAT_WS(",", MIN(position), MAX(position), COUNT(*), COUNT(DISTINCT position)) FROM task WHERE stage_id = %s AND deleted_at IS NULL;' "$wip" | sql)"

    if [ "$remaining" -gt 0 ]; then
        check 'the source stage keeps the refused tasks' "$remaining" \
            "$(printf 'SELECT COUNT(*) FROM task WHERE stage_id = %s AND deleted_at IS NULL;' "$todo" | sql)"
        check 'the source stage keeps dense, unique positions' "0,$((remaining - 1)),$remaining,$remaining" \
            "$(printf 'SELECT CONCAT_WS(",", MIN(position), MAX(position), COUNT(*), COUNT(DISTINCT position)) FROM task WHERE stage_id = %s AND deleted_at IS NULL;' "$todo" | sql)"
    fi

    check 'no task was lost or duplicated' "$MOVERS" \
        "$(printf 'SELECT COUNT(*) FROM task WHERE stage_id IN (%s, %s) AND deleted_at IS NULL;' "$todo" "$wip" | sql)"
}

# scenario_reorder fires parallel same-stage reorders and proves the positions
# stay dense and every task survives.
scenario_reorder() {
    printf '\n== parallel reorders ==\n'

    remaining=$(printf 'SELECT COUNT(*) FROM task WHERE stage_id = %s AND deleted_at IS NULL;' "$todo" | sql)
    if [ "$remaining" -eq 0 ]; then
        printf 'SKIP  the WIP stage took every task; nothing left to reorder\n'
        return 0
    fi

    printf 'SELECT id FROM task WHERE stage_id = %s AND deleted_at IS NULL ORDER BY position, id;\n' \
        "$todo" | sql > "$TMPDIR/reorder_tasks"

    before=$(printf 'SELECT GROUP_CONCAT(id ORDER BY id) FROM task WHERE stage_id = %s AND deleted_at IS NULL;' "$todo" | sql)

    reset_results
    round=0
    while [ "$round" -lt 3 ]; do
        round=$((round + 1))
        index=0
        while read -r task; do
            index=$((index + 1))
            if [ $((index % 2)) -eq 0 ]; then
                position=0
            else
                position=99
            fi
            move_in_background "$task" "$todo" "$position" "$round.$index"
        done < "$TMPDIR/reorder_tasks"
    done
    wait

    count_codes
    check 'every concurrent reorder is a 200' "$((3 * remaining))" "$code_ok"
    check 'no reorder failed with another status' 0 "$code_other"
    check 'reordering loses no task' "$before" \
        "$(printf 'SELECT GROUP_CONCAT(id ORDER BY id) FROM task WHERE stage_id = %s AND deleted_at IS NULL;' "$todo" | sql)"
    check 'reordering keeps dense, unique positions' "0,$((remaining - 1)),$remaining,$remaining" \
        "$(printf 'SELECT CONCAT_WS(",", MIN(position), MAX(position), COUNT(*), COUNT(DISTINCT position)) FROM task WHERE stage_id = %s AND deleted_at IS NULL;' "$todo" | sql)"
}

# scenario_crossing moves two groups in opposite directions at the same time.
# Stage locks are taken in ascending id order, so this must not deadlock.
scenario_crossing() {
    printf '\n== crossing moves ==\n'

    call POST /boards '{"board_name":"Concurrencia cruce"}'
    board=$(j '.id')
    call POST "/boards/$board/stages" '{"stage_name":"A"}'
    stage_a=$(j '.id')
    call POST "/boards/$board/stages" '{"stage_name":"B"}'
    stage_b=$(j '.id')

    : > "$TMPDIR/from_a"
    : > "$TMPDIR/from_b"
    created=0
    while [ "$created" -lt 6 ]; do
        created=$((created + 1))
        call POST "/stages/$stage_a/tasks" "{\"title\":\"A$created\"}"
        j '.id' >> "$TMPDIR/from_a"
        call POST "/stages/$stage_b/tasks" "{\"title\":\"B$created\"}"
        j '.id' >> "$TMPDIR/from_b"
    done

    reset_results
    slot=0
    while read -r task; do
        slot=$((slot + 1))
        move_in_background "$task" "$stage_b" "" "a$slot"
    done < "$TMPDIR/from_a"
    slot=0
    while read -r task; do
        slot=$((slot + 1))
        move_in_background "$task" "$stage_a" "" "b$slot"
    done < "$TMPDIR/from_b"
    wait

    count_codes
    check 'every crossing move is a 200' 12 "$code_ok"
    check 'no crossing move failed with another status' 0 "$code_other"

    call GET /health
    check 'the API is still alive after crossing moves' 200 "$code"
    check 'stage A ends with six tasks' 6 \
        "$(printf 'SELECT COUNT(*) FROM task WHERE stage_id = %s AND deleted_at IS NULL;' "$stage_a" | sql)"
    check 'stage B ends with six tasks' 6 \
        "$(printf 'SELECT COUNT(*) FROM task WHERE stage_id = %s AND deleted_at IS NULL;' "$stage_b" | sql)"
    check 'stage A positions are dense and unique' '0,5,6,6' \
        "$(printf 'SELECT CONCAT_WS(",", MIN(position), MAX(position), COUNT(*), COUNT(DISTINCT position)) FROM task WHERE stage_id = %s AND deleted_at IS NULL;' "$stage_a" | sql)"
    check 'stage B positions are dense and unique' '0,5,6,6' \
        "$(printf 'SELECT CONCAT_WS(",", MIN(position), MAX(position), COUNT(*), COUNT(DISTINCT position)) FROM task WHERE stage_id = %s AND deleted_at IS NULL;' "$stage_b" | sql)"
}

# ---------------------------------------------------------------------------

if [ "${SKIP_BUILD:-0}" = "1" ]; then
    docker compose up -d --wait api >/dev/null
else
    docker compose up -d --build --wait api >/dev/null
fi
wait_for_api
# The checks build their own fixtures, so the default seed would add rows that
# only make the counts harder to read. Reset the schema only.
SEED=0 ./scripts/db-reset.sh >/dev/null
authenticate

scenario_wip
scenario_reorder
scenario_crossing

printf '\n%d passed, %d failed\n' "$passed" "$failed"
[ "$failed" -eq 0 ]
