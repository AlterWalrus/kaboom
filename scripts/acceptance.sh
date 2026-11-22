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
SECTIONS=${SECTIONS:-auth boards boardwrite stages labels tasks move history metrics health routing layering}

TMP=$(mktemp)
AUTH_FILE=$(mktemp)
trap 'rm -f "$TMP" "$AUTH_FILE"' EXIT INT TERM

TOKEN=""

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
            -H "@$AUTH_FILE" -H 'Content-Type: application/json' -d "$_data" "$BASE_URL$_path")
    else
        code=$(curl -s -o "$TMP" -w '%{http_code}' -X "$_method" \
            -H "@$AUTH_FILE" "$BASE_URL$_path")
    fi
    body=$(cat "$TMP")
}

# jq against the last response body.
j() { printf '%s' "$body" | jq -r "$1"; }

# sql runs a statement batch inside the db container, as the application user.
# -N -B keep reads as raw tab separated rows so they can be compared directly.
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

# authenticate registers the user every other section runs as and writes its
# token to AUTH_FILE, which call() sends on every request.
authenticate() {
    code=$(curl -s -o "$TMP" -w '%{http_code}' -X POST "$BASE_URL/auth/register" \
        -H 'Content-Type: application/json' \
        -d '{"user_name":"acceptance","email":"acceptance@example.com","password":"correcthorse"}')
    if [ "$code" != "201" ]; then
        echo "could not register the acceptance user (HTTP $code)" >&2
        cat "$TMP" >&2
        exit 1
    fi

    TOKEN=$(sed -E 's/.*"token":"([^"]+)".*/\1/' "$TMP")
    AUTH_USER_ID=$(jq -r '.user.id' "$TMP")
    printf 'Authorization: Bearer %s\n' "$TOKEN" > "$AUTH_FILE"
}

# ---------------------------------------------------------------------------
# auth
# ---------------------------------------------------------------------------

section_auth() {
    printf '\n== auth ==\n'

    # The acceptance user is registered before the sections run.
    call GET /auth/me
    check 'GET /auth/me -> 200' 200 "$code"
    check 'GET /auth/me returns the token user' acceptance "$(j '.user_name')"
    check 'GET /auth/me exposes the documented keys' \
        'created_at,email,id,user_name' "$(j 'keys | join(",")')"

    code=$(curl -s -o "$TMP" -w '%{http_code}' "$BASE_URL/auth/me")
    body=$(cat "$TMP")
    check 'GET /auth/me without a token -> 401' 401 "$code"
    check 'a missing token is missing_token' missing_token "$(j '.error.code')"

    code=$(curl -s -o "$TMP" -w '%{http_code}' "$BASE_URL/auth/me" \
        -H 'Authorization: Bearer garbage')
    body=$(cat "$TMP")
    check 'GET /auth/me with a bad token -> 401' 401 "$code"
    check 'a bad token is invalid_token' invalid_token "$(j '.error.code')"

    code=$(curl -s -o "$TMP" -w '%{http_code}' "$BASE_URL/boards")
    body=$(cat "$TMP")
    check 'a protected endpoint without a token -> 401' 401 "$code"
    check 'the protected route reports missing_token' missing_token "$(j '.error.code')"

    code=$(curl -s -o "$TMP" -w '%{http_code}' "$BASE_URL/boards" \
        -H 'Authorization: Bearer garbage')
    body=$(cat "$TMP")
    check 'a protected endpoint with a bad token -> 401' 401 "$code"
    check 'the protected route reports invalid_token' invalid_token "$(j '.error.code')"

    code=$(curl -s -o "$TMP" -w '%{http_code}' "$BASE_URL/health")
    body=$(cat "$TMP")
    check 'health still needs no token' 200 "$code"

    code=$(curl -s -o "$TMP" -w '%{http_code}' -X POST "$BASE_URL/auth/register" \
        -H 'Content-Type: application/json' \
        -d '{"user_name":"authuser","email":"authuser@example.com","password":"correcthorse"}')
    body=$(cat "$TMP")
    check 'register needs no token' 201 "$code"
    check 'register returns a token' string "$(j '.token | type')"
    authuser_token=$(j '.token')

    code=$(curl -s -o "$TMP" -w '%{http_code}' "$BASE_URL/auth/me" \
        -H "Authorization: Bearer $authuser_token")
    body=$(cat "$TMP")
    check 'a token identifies its own user' authuser "$(j '.user_name')"

    code=$(curl -s -o "$TMP" -w '%{http_code}' -X POST "$BASE_URL/auth/login" \
        -H 'Content-Type: application/json' \
        -d '{"email":"authuser@example.com","password":"correcthorse"}')
    body=$(cat "$TMP")
    check 'login needs no token' 200 "$code"
    check 'login returns a token' string "$(j '.token | type')"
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
# board write: POST /boards and the single-board endpoints
# ---------------------------------------------------------------------------

section_boardwrite() {
    printf '\n== board write ==\n'

    call POST /boards '{"board_name":"Sprint 1","description":"Tablero del sprint"}'
    check 'POST /boards -> 201' 201 "$code"
    check 'the created board echoes its name' 'Sprint 1' "$(j '.board_name')"
    check 'the created board echoes its description' 'Tablero del sprint' "$(j '.description')"
    check 'a new board has no stages' 0 "$(j '.stages | length')"
    check 'a new board has no tasks' 0 "$(j '.tasks | length')"
    check 'a new board has no labels' 0 "$(j '.labels | length')"
    check 'empty collections are arrays, not null' 'array,array,array' \
        "$(j '[(.stages|type),(.tasks|type),(.labels|type)] | join(",")')"
    check 'board detail exposes exactly the documented keys' \
        'board_name,created_at,description,id,labels,stages,tasks,updated_at' \
        "$(j 'keys | join(",")')"
    board_id=$(j '.id')

    call POST /boards '{"board_name":"Solo nombre"}'
    check 'a board without description gets an empty one' '' "$(j '.description')"
    solo=$(j '.id')

    call POST /boards '{"board_name":"Campos extra","bogus":true,"stage_count":7}'
    check 'unknown request fields are ignored' 'Campos extra' "$(j '.board_name')"
    check 'server-owned fields on input are ignored' 0 "$(j '.stages | length')"

    call POST /boards '{"board_name":"   "}'
    check 'a blank board_name is rejected' 400 "$code"
    check 'the blank name reports its field' board_name "$(j '.error.details.field')"
    check 'the blank name reports required' required "$(j '.error.details.reason')"

    long=$(printf '%0161d' 0 | tr '0' 'a')
    call POST /boards "{\"board_name\":\"$long\"}"
    check 'a 161 character board_name is rejected' too_long "$(j '.error.details.reason')"

    long=$(printf '%02001d' 0 | tr '0' 'a')
    call POST /boards "{\"board_name\":\"x\",\"description\":\"$long\"}"
    check 'a 2001 character description is rejected' too_long "$(j '.error.details.reason')"

    call POST /boards 'not json'
    check 'a malformed body is a validation error' invalid_json "$(j '.error.details.reason')"

    call GET "/boards/$board_id"
    check 'GET /boards/{id} -> 200' 200 "$code"
    check 'GET returns the board' 'Sprint 1' "$(j '.board_name')"

    call POST "/boards/$board_id/stages" '{"stage_name":"Backlog"}'
    stage_backlog=$(j '.id')
    call POST "/boards/$board_id/stages" '{"stage_name":"Hecho"}'
    stage_done=$(j '.id')

    call GET "/boards/$board_id"
    check 'board detail lists its stages by position' 'Backlog,Hecho' \
        "$(j '[.stages[].stage_name] | join(",")')"
    check 'board detail exposes stage positions' '0,1' \
        "$(j '[.stages[].position] | join(",")')"

    # Labels have no endpoints yet, and tasks are seeded directly to control
    # their ids, priority and assignee.
    printf "INSERT INTO label (id, board_id, name, color) VALUES (900,$board_id,'zeta','#e03131'),(901,$board_id,'alfa','#4dabf7');" | sql
    printf "INSERT INTO \`user\` (id, user_name, email, password_hash) VALUES (900,'ana','ana@example.com','x');" | sql
    printf "INSERT INTO task (id, board_id, stage_id, title, description, priority_id, assignee_id, position) VALUES (900,$board_id,$stage_backlog,'Primera','',2,NULL,0),(901,$board_id,$stage_backlog,'Segunda','',3,900,1),(902,$board_id,$stage_done,'Tercera','',2,NULL,0);" | sql
    printf "INSERT INTO task_label (task_id, label_id) VALUES (900,901),(900,900);" | sql

    call GET "/boards/$board_id"
    check 'board detail orders tasks by stage then position' 'Primera,Segunda,Tercera' \
        "$(j '[.tasks[].title] | join(",")')"
    check 'board detail expands the priority' 'Media' "$(j '.tasks[0].priority.priority_name')"
    check 'a priority exposes exactly the documented keys' 'color,id,level,priority_name' \
        "$(j '.tasks[0].priority | keys | join(",")')"
    check 'an unassigned task has a null assignee' null "$(j '.tasks[0].assignee')"
    check 'an assigned task is expanded to id and name' '900,ana' \
        "$(j '.tasks[1].assignee | "\(.id),\(.user_name)"')"
    check 'task labels are expanded and ordered by name' 'alfa,zeta' \
        "$(j '[.tasks[0].labels[].name] | join(",")')"
    check 'a task exposes exactly the documented keys' \
        'assignee,board_id,created_at,description,id,labels,position,priority,stage_id,title,updated_at' \
        "$(j '.tasks[0] | keys | join(",")')"
    check 'board labels are listed once, ordered by name' 'alfa,zeta' \
        "$(j '[.labels[].name] | join(",")')"
    check 'stage task_count matches the live tasks' '2,1' \
        "$(j '[.stages[].task_count] | join(",")')"

    printf "UPDATE task SET deleted_at = NOW(6) WHERE id = 900;" | sql
    call GET "/boards/$board_id"
    check 'a soft-deleted task leaves the board detail' 'Segunda,Tercera' \
        "$(j '[.tasks[].title] | join(",")')"
    check 'its stage task_count drops too' '1,1' \
        "$(j '[.stages[].task_count] | join(",")')"

    call PUT "/boards/$board_id" '{"board_name":"Sprint 2"}'
    check 'PUT /boards/{id} -> 200' 200 "$code"
    check 'a partial update renames the board' 'Sprint 2' "$(j '.board_name')"
    check 'a partial update keeps the description' 'Tablero del sprint' "$(j '.description')"
    check 'the update returns the remaining tasks' 2 "$(j '.tasks | length')"
    check 'the update returns the stages' 2 "$(j '.stages | length')"

    call PUT "/boards/$board_id" '{"description":"Nueva"}'
    check 'a description-only update keeps the name' 'Sprint 2' "$(j '.board_name')"
    check 'a description-only update stores the description' 'Nueva' "$(j '.description')"

    call PUT "/boards/$board_id" '{}'
    check 'an empty update answers 200' 200 "$code"
    check 'an empty update changes nothing' 'Sprint 2' "$(j '.board_name')"

    call PUT "/boards/$board_id" '{"board_name":"  "}'
    check 'an empty rename is rejected' 400 "$code"
    check 'the empty rename reports required' required "$(j '.error.details.reason')"

    call PUT /boards/999 '{"description":"x"}'
    check 'PUT of an unknown board answers 404' board_not_found "$(j '.error.code')"

    call GET /boards/999
    check 'GET of an unknown board answers 404' board_not_found "$(j '.error.code')"
    check 'the 404 echoes the board id' 999 "$(j '.error.details.board_id')"

    call GET /boards/abc
    check 'a non numeric board id answers 404' not_found "$(j '.error.code')"

    call GET /boards
    listed=$(j 'length')
    call DELETE "/boards/$solo"
    check 'DELETE /boards/{id} -> 204' 204 "$code"
    check 'DELETE has no body' '' "$body"
    check 'the board row is only soft deleted' 1 \
        "$(printf "SELECT COUNT(*) FROM board WHERE id = %s AND deleted_at IS NOT NULL;" "$solo" | sql)"
    call GET "/boards/$solo"
    check 'a deleted board is not readable' board_not_found "$(j '.error.code')"
    call DELETE "/boards/$solo"
    check 'deleting twice answers 404' board_not_found "$(j '.error.code')"
    call GET /boards
    check 'a deleted board leaves the list' "$((listed - 1))" "$(j 'length')"
    call POST "/boards/$solo/stages" '{"stage_name":"x"}'
    check 'a deleted board cannot receive stages' board_not_found "$(j '.error.code')"

    call DELETE "/boards/$board_id"
    check 'a board with stages and tasks can be deleted' 204 "$code"
    call PUT "/stages/$stage_backlog" '{"stage_name":"x"}'
    check 'stages of a deleted board are unreachable' stage_not_found "$(j '.error.code')"
    call GET "/boards/$board_id"
    check 'the deleted board detail is gone' board_not_found "$(j '.error.code')"
}

# ---------------------------------------------------------------------------
# stages
# ---------------------------------------------------------------------------

# Position of every stage of a board, in order, as a comma separated string.
positions() {
    printf 'SELECT GROUP_CONCAT(position ORDER BY position) FROM stage WHERE board_id = %s;' "$1" | sql
}

section_stages() {
    printf '\n== stages ==\n'

    # Boards can be created over HTTP now, so this section builds its own.
    call POST /boards '{"board_name":"Stages"}'
    stage_board=$(j '.id')

    call POST /boards/$stage_board/stages '{"stage_name":"Backlog"}'
    check 'POST /boards/{id}/stages -> 201' 201 "$code"
    check 'the first stage is appended at position 0' 0 "$(j '.position')"
    check 'a new stage defaults to unlimited WIP' 0 "$(j '.wip_limit')"
    check 'a new stage counts no tasks' 0 "$(j '.task_count')"
    check 'a stage exposes exactly the documented keys' \
        'board_id,id,position,stage_name,task_count,wip_limit' "$(j 'keys | join(",")')"
    stage_a=$(j '.id')

    call POST /boards/$stage_board/stages '{"stage_name":"En Progreso","wip_limit":2}'
    check 'the second stage is appended at position 1' 1 "$(j '.position')"
    check 'wip_limit is stored as sent' 2 "$(j '.wip_limit')"
    stage_b=$(j '.id')

    call POST /boards/$stage_board/stages '{"stage_name":"Listo"}'
    check 'the third stage is appended at position 2' 2 "$(j '.position')"
    stage_c=$(j '.id')

    call POST /boards/$stage_board/stages '{"stage_name":"   "}'
    check 'a blank stage_name is rejected' 400 "$code"
    check 'the blank name reports its field' stage_name "$(j '.error.details.field')"
    check 'the blank name reports required' required "$(j '.error.details.reason')"

    long=$(printf '%0101d' 0 | tr '0' 'a')
    call POST /boards/$stage_board/stages "{\"stage_name\":\"$long\"}"
    check 'a 101 character stage_name is rejected' too_long "$(j '.error.details.reason')"

    call POST /boards/999/stages '{"stage_name":"x"}'
    check 'an unknown board answers 404' board_not_found "$(j '.error.code')"

    call POST /boards/abc/stages '{"stage_name":"x"}'
    check 'a non numeric board id answers 404' not_found "$(j '.error.code')"

    # Three live tasks in En Progreso, seeded directly to bypass the WIP limit.
    printf "INSERT INTO task (board_id, stage_id, title, description) VALUES ($stage_board,%s,'W1',''),($stage_board,%s,'W2',''),($stage_board,%s,'W3','');" \
        "$stage_b" "$stage_b" "$stage_b" | sql

    call PUT "/stages/$stage_b" '{"wip_limit":2}'
    check 'lowering WIP below the task count is a conflict' 409 "$code"
    check 'the conflict uses wip_limit_exceeded' wip_limit_exceeded "$(j '.error.code')"
    check 'the conflict reports the requested limit' 2 "$(j '.error.details.limit')"
    check 'the conflict reports the current count' 3 "$(j '.error.details.current')"

    call PUT "/stages/$stage_b" '{"wip_limit":3}'
    check 'lowering WIP to exactly the task count is allowed' 200 "$code"
    check 'the update returns the live task count' 3 "$(j '.task_count')"

    call PUT "/stages/$stage_b" '{"wip_limit":0}'
    check 'WIP can always be lifted to unlimited' 0 "$(j '.wip_limit')"

    call PUT "/stages/$stage_b" '{"stage_name":"En curso"}'
    check 'a partial update changes the name' 'En curso' "$(j '.stage_name')"
    check 'a partial update keeps the position' 1 "$(j '.position')"
    check 'a partial update keeps the WIP limit' 0 "$(j '.wip_limit')"

    call PUT "/stages/$stage_b" '{"position":0}'
    check 'a position sent to a stage is ignored' 1 "$(j '.position')"

    call PUT "/stages/$stage_b" '{"wip_limit":-1}'
    check 'a negative wip_limit is rejected' 400 "$code"

    call PUT /stages/999 '{"stage_name":"x"}'
    check 'an unknown stage answers 404' stage_not_found "$(j '.error.code')"

    call DELETE "/stages/$stage_c"
    check 'DELETE of an empty stage answers 204' 204 "$code"
    check 'the remaining positions stay dense' '0,1' "$(positions "$stage_board")"

    call DELETE "/stages/$stage_b"
    check 'DELETE of a stage with tasks is a conflict' 409 "$code"
    check 'the conflict reports the task count' 3 "$(j '.error.details.tasks')"

    printf "INSERT INTO task (board_id, stage_id, title, description) VALUES ($stage_board,%s,'A1','');" "$stage_a" | sql
    printf "INSERT INTO task_movement (task_id, to_stage_id) SELECT id, %s FROM task WHERE title = 'A1';" "$stage_a" | sql

    call DELETE "/stages/$stage_a"
    check 'movement history blocks deletion too' 1 "$(j '.error.details.movements')"

    call DELETE /stages/999
    check 'DELETE of an unknown stage answers 404' stage_not_found "$(j '.error.code')"

    call POST /boards/$stage_board/stages '{"stage_name":"Pruebas"}'
    check 'a stage created after a delete takes the last position' 2 "$(j '.position')"
    stage_d=$(j '.id')

    call PUT /boards/$stage_board/stages/order "{\"stage_ids\":[$stage_d,$stage_a,$stage_b]}"
    check 'reorder answers 200' 200 "$code"
    check 'reorder returns the stages in the new order' "$stage_d,$stage_a,$stage_b" \
        "$(j '[.stages[].id] | join(",")')"
    check 'reorder renumbers from zero' '0,1,2' "$(j '[.stages[].position] | join(",")')"
    check 'the database agrees with the new order' '0,1,2' "$(positions "$stage_board")"

    call PUT /boards/$stage_board/stages/order "{\"stage_ids\":[$stage_d,$stage_a]}"
    check 'a short stage_ids list is rejected' stage_order_invalid "$(j '.error.code')"
    check 'a short list reports count_mismatch' count_mismatch "$(j '.error.details.reason')"

    call PUT /boards/$stage_board/stages/order "{\"stage_ids\":[$stage_d,$stage_a,$stage_a]}"
    check 'a duplicated id is rejected' duplicate_id "$(j '.error.details.reason')"

    call PUT /boards/$stage_board/stages/order "{\"stage_ids\":[$stage_d,$stage_a,999]}"
    check 'an unknown id is rejected' missing_id "$(j '.error.details.reason')"

    call PUT /boards/$stage_board/stages/order '{}'
    check 'reorder without stage_ids is rejected' required "$(j '.error.details.reason')"

    call PUT /boards/$stage_board/stages/order '{"stage_ids":[]}'
    check 'an empty order is rejected' count_mismatch "$(j '.error.details.reason')"

    call PUT /boards/999/stages/order '{"stage_ids":[]}'
    check 'reorder on an unknown board answers 404' board_not_found "$(j '.error.code')"
}

# ---------------------------------------------------------------------------
# labels: create, update and delete
# ---------------------------------------------------------------------------

section_labels() {
    printf '\n== labels ==\n'

    call POST /boards '{"board_name":"Labels"}'
    label_board=$(j '.id')

    call POST /boards/$label_board/labels '{"name":"bug","color":"#e03131"}'
    check 'POST /boards/{id}/labels -> 201' 201 "$code"
    check 'the created label echoes its name' bug "$(j '.name')"
    check 'the created label echoes its color' '#e03131' "$(j '.color')"
    check 'the created label echoes its board' "$label_board" "$(j '.board_id')"
    check 'a label exposes exactly the documented keys' \
        'board_id,color,id,name' "$(j 'keys | join(",")')"
    bug=$(j '.id')

    call POST /boards/$label_board/labels '{"name":"mejora"}'
    check 'a label defaults its color' '#888888' "$(j '.color')"
    mejora=$(j '.id')

    call GET /boards/$label_board
    check 'board detail lists labels ordered by name' 'bug,mejora' \
        "$(j '[.labels[].name] | join(",")')"

    call POST /boards/$label_board/labels '{"name":"BUG"}'
    check 'a duplicate label name is a conflict' 409 "$code"
    check 'the conflict reports label_name_taken' label_name_taken "$(j '.error.code')"
    check 'the conflict echoes the name' BUG "$(j '.error.details.name')"

    call POST /boards '{"board_name":"Otra junta"}'
    other_labels=$(j '.id')
    call POST /boards/$other_labels/labels '{"name":"bug"}'
    check 'the same name is allowed on another board' 201 "$code"
    other_bug=$(j '.id')

    call POST /boards/$label_board/labels '{"name":""}'
    check 'a blank label name is rejected' 400 "$code"
    check 'the blank name reports its field' name "$(j '.error.details.field')"
    check 'the blank name reports required' required "$(j '.error.details.reason')"

    call POST /boards/$label_board/labels '{"color":"#e03131"}'
    check 'a missing label name is rejected' required "$(j '.error.details.reason')"

    long=$(printf '%051d' 0 | tr '0' 'a')
    call POST /boards/$label_board/labels "{\"name\":\"$long\"}"
    check 'a 51 character label name is rejected' too_long "$(j '.error.details.reason')"

    call POST /boards/$label_board/labels '{"name":"ok","color":"red"}'
    check 'a non hex color is rejected' invalid_format "$(j '.error.details.reason')"
    check 'the color error names its field' color "$(j '.error.details.field')"

    call POST /boards/999/labels '{"name":"x"}'
    check 'labels on an unknown board answer 404' board_not_found "$(j '.error.code')"

    call POST /boards/abc/labels '{"name":"x"}'
    check 'a non numeric board id answers 404' not_found "$(j '.error.code')"

    call DELETE "/boards/$other_labels"
    call POST /boards/$other_labels/labels '{"name":"x"}'
    check 'labels on a soft-deleted board answer 404' board_not_found "$(j '.error.code')"

    call PUT "/labels/$other_bug" '{"color":"#000000"}'
    check 'a label of a soft-deleted board is unreachable' label_not_found "$(j '.error.code')"

    call DELETE "/labels/$other_bug"
    check 'a label of a soft-deleted board cannot be deleted' label_not_found "$(j '.error.code')"

    call PUT "/labels/$bug" '{"color":"#fd7e14"}'
    check 'PUT /labels/{id} -> 200' 200 "$code"
    check 'a label update keeps the name' bug "$(j '.name')"
    check 'a label update stores the color' '#fd7e14' "$(j '.color')"

    call PUT "/labels/$bug" '{"name":"mejora"}'
    check 'renaming onto a taken name is a conflict' label_name_taken "$(j '.error.code')"
    check 'the rename conflict echoes the name' mejora "$(j '.error.details.name')"

    call PUT /labels/999 '{"color":"#000000"}'
    check 'an unknown label update answers 404' label_not_found "$(j '.error.code')"
    check 'the update error echoes the id' 999 "$(j '.error.details.label_id')"

    call DELETE "/labels/$mejora"
    check 'DELETE /labels/{id} -> 204' 204 "$code"

    call DELETE /labels/999
    check 'an unknown label delete answers 404' label_not_found "$(j '.error.code')"

    call GET /boards/$label_board/activity
    check 'the feed records label_added and label_removed' \
        'label_removed,label_added,label_added,board_created' \
        "$(j '[.[].action_type] | join(",")')"
    check 'the removal keeps the label name' mejora "$(j '.[0].payload.name')"
    check 'the removal keeps the label id' "$mejora" "$(j '.[0].payload.label_id')"
    check 'the label entries carry their names' 'mejora,mejora,bug,' \
        "$(j '[.[] | (.payload.name // "")] | join(",")')"
}

# ---------------------------------------------------------------------------
# tasks: create, read, update and soft delete
# ---------------------------------------------------------------------------

section_tasks() {
    printf '\n== tasks ==\n'

    call POST /boards '{"board_name":"Tasks"}'
    task_board=$(j '.id')
    call POST "/boards/$task_board/stages" '{"stage_name":"Todo"}'
    todo=$(j '.id')
    call POST "/boards/$task_board/stages" '{"stage_name":"WIP","wip_limit":2}'
    wip=$(j '.id')

    # Fixtures are seeded directly to control their ids: user 950 for
    # assignment, labels 950/951 for this board and 952 on another board to
    # prove the scope check.
    printf "INSERT INTO \`user\` (id, user_name, email, password_hash) VALUES (950,'bea','bea@example.com','x');" | sql
    printf "INSERT INTO label (id, board_id, name, color) VALUES (950,$task_board,'bug','#e03131'),(951,$task_board,'ui','#4dabf7');" | sql
    call POST /boards '{"board_name":"Otro"}'
    other_board=$(j '.id')
    printf "INSERT INTO label (id, board_id, name, color) VALUES (952,$other_board,'ajena','#888888');" | sql

    call POST "/stages/$todo/tasks" '{"title":"Primera","description":"una"}'
    check 'POST /stages/{id}/tasks -> 201' 201 "$code"
    check 'a task starts at position 0' 0 "$(j '.position')"
    check 'the board is derived from the stage' "$task_board" "$(j '.board_id')"
    check 'a task defaults to the Media priority' 'Media' "$(j '.priority.priority_name')"
    check 'a new task is unassigned' null "$(j '.assignee')"
    check 'a new task has no labels' 0 "$(j '.labels | length')"
    check 'a task exposes exactly the documented keys' \
        'assignee,board_id,created_at,description,id,labels,position,priority,stage_id,title,updated_at' \
        "$(j 'keys | join(",")')"
    first=$(j '.id')

    call POST "/stages/$todo/tasks" '{"title":"Segunda"}'
    check 'the second task is appended' 1 "$(j '.position')"
    second=$(j '.id')

    call POST "/stages/$todo/tasks" '{"title":"Cero","position":0,"priority_id":3,"assignee_id":950,"label_ids":[951,950]}'
    check 'a task can be inserted at position 0' 0 "$(j '.position')"
    check 'priority_id is expanded in the response' 'Alta' "$(j '.priority.priority_name')"
    check 'assignee_id is expanded in the response' 'bea' "$(j '.assignee.user_name')"
    check 'labels are expanded and ordered by name' 'bug,ui' "$(j '[.labels[].name] | join(",")')"
    check 'a duplicated label id is linked once' 2 "$(j '.labels | length')"
    zero=$(j '.id')

    call PUT "/tasks/$zero/labels" '{"label_ids":[950]}'
    check 'PUT /tasks/{id}/labels -> 200' 200 "$code"
    check 'label replacement returns the task' 'Cero' "$(j '.title')"
    check 'the new label set replaces the old' 'bug' "$(j '[.labels[].name] | join(",")')"

    call PUT "/tasks/$zero/labels" '{"label_ids":[]}'
    check 'an empty label_ids removes every label' 0 "$(j '.labels | length')"

    call PUT "/tasks/$zero/labels" '{"label_ids":[950,950,951]}'
    check 'a duplicated id is linked once' 2 "$(j '.labels | length')"
    check 'labels come back ordered by name' 'bug,ui' "$(j '[.labels[].name] | join(",")')"

    call PUT "/tasks/$zero/labels" '{"label_ids":[952]}'
    check 'a label from another board is a 400' 400 "$code"
    check 'the error is label_not_in_board' label_not_in_board "$(j '.error.code')"
    check 'the error echoes the offending label' 952 "$(j '.error.details.label_ids | join(",")')"

    call PUT "/tasks/$zero/labels" '{}'
    check 'a missing label_ids is rejected' required "$(j '.error.details.reason')"

    call PUT "/tasks/$zero/labels" '{"label_ids":[-1]}'
    check 'a non-positive label id is rejected' negative "$(j '.error.details.reason')"

    call PUT /tasks/999/labels '{"label_ids":[]}'
    check 'label replacement on an unknown task is a 404' task_not_found "$(j '.error.code')"

    call GET "/boards/$task_board"
    check 'inserting at 0 shifts the whole stage' 'Cero,Primera,Segunda' \
        "$(j '[.tasks[].title] | join(",")')"
    check 'positions stay dense after an insert' '0,1,2' "$(j '[.tasks[].position] | join(",")')"
    check 'the stage task_count follows' 3 "$(j '.stages[0].task_count')"

    call POST "/stages/$todo/tasks" '{"title":"   "}'
    check 'a blank title is rejected' 400 "$code"
    check 'the blank title reports its field' title "$(j '.error.details.field')"
    check 'the blank title reports required' required "$(j '.error.details.reason')"

    long=$(printf '%0201d' 0 | tr '0' 'a')
    call POST "/stages/$todo/tasks" "{\"title\":\"$long\"}"
    check 'a 201 character title is rejected' too_long "$(j '.error.details.reason')"

    call POST "/stages/$todo/tasks" '{"title":"x","priority_id":999}'
    check 'an unknown priority is a 400' 400 "$code"
    check 'the error is invalid_priority' invalid_priority "$(j '.error.code')"
    check 'the error echoes the priority id' 999 "$(j '.error.details.priority_id')"

    call POST "/stages/$todo/tasks" '{"title":"x","assignee_id":999}'
    check 'an unknown assignee is a 404' 404 "$code"
    check 'the error is user_not_found' user_not_found "$(j '.error.code')"

    call POST "/stages/$todo/tasks" '{"title":"x","label_ids":[952]}'
    check 'a label from another board is a 400' 400 "$code"
    check 'the error is label_not_in_board' label_not_in_board "$(j '.error.code')"
    check 'the error echoes the offending label' 952 "$(j '.error.details.label_ids | join(",")')"

    call POST /stages/999/tasks '{"title":"x"}'
    check 'an unknown stage is a 404' stage_not_found "$(j '.error.code')"

    # WIP on creation: the WIP stage takes two tasks, the third is a conflict.
    call POST "/stages/$wip/tasks" '{"title":"W1"}'
    check 'the WIP stage accepts its first task' 201 "$code"
    call POST "/stages/$wip/tasks" '{"title":"W2","board_id":999,"stage_id":999}'
    check 'the WIP stage accepts its second task' 201 "$code"
    check 'server-owned ids in the body are ignored' "$task_board" "$(j '.board_id')"
    check 'the stage always comes from the path' "$wip" "$(j '.stage_id')"
    call POST "/stages/$wip/tasks" '{"title":"W3"}'
    check 'the third task hits the WIP limit' 409 "$code"
    check 'the conflict is wip_limit_reached' wip_limit_reached "$(j '.error.code')"
    check 'the conflict reports the limit' 2 "$(j '.error.details.limit')"
    check 'the conflict reports the current count' 2 "$(j '.error.details.current')"

    call GET "/tasks/$zero"
    check 'GET /tasks/{id} -> 200' 200 "$code"
    check 'GET returns the task expanded' 'Cero' "$(j '.title')"
    check 'the priority object exposes the documented keys' 'color,id,level,priority_name' \
        "$(j '.priority | keys | join(",")')"
    check 'the assignee object exposes id and user_name' 'id,user_name' \
        "$(j '.assignee | keys | join(",")')"
    check 'the label object exposes the documented keys' 'board_id,color,id,name' \
        "$(j '.labels[0] | keys | join(",")')"

    call GET /tasks/999
    check 'GET of an unknown task is a 404' task_not_found "$(j '.error.code')"

    call PUT "/tasks/$first" '{"title":"Primera v2"}'
    check 'PUT /tasks/{id} -> 200' 200 "$code"
    check 'a partial update renames the task' 'Primera v2' "$(j '.title')"
    check 'a partial update keeps the priority' 'Media' "$(j '.priority.priority_name')"
    check 'a partial update keeps the position' 1 "$(j '.position')"

    call PUT "/tasks/$first" '{"priority_id":4,"assignee_id":950}'
    check 'the priority can be changed' 'Crítica' "$(j '.priority.priority_name')"
    check 'the task can be assigned' 'bea' "$(j '.assignee.user_name')"

    call PUT "/tasks/$first" '{"assignee_id":null}'
    check 'an explicit null unassigns' null "$(j '.assignee')"

    call PUT "/tasks/$first" '{"position":0}'
    check 'position 0 moves the task to the front' 0 "$(j '.position')"
    call GET "/boards/$task_board"
    check 'the stage reflects the reorder' 'Primera v2,Cero,Segunda' \
        "$(j "[.tasks[] | select(.stage_id == $todo) | .title] | join(\",\")")"
    check 'the reorder keeps positions dense' '0,1,2' \
        "$(j "[.tasks[] | select(.stage_id == $todo) | .position] | join(\",\")")"

    call PUT "/tasks/$first" '{"stage_id":2}'
    check 'changing stage through PUT is rejected' 400 "$code"
    check 'the error points at the move endpoint' use_move_endpoint "$(j '.error.code')"

    call PUT /tasks/999 '{"title":"x"}'
    check 'PUT of an unknown task is a 404' task_not_found "$(j '.error.code')"

    call PUT "/tasks/$first" '{"title":""}'
    check 'an empty rename is rejected' required "$(j '.error.details.reason')"

    call DELETE "/tasks/$zero"
    check 'DELETE /tasks/{id} -> 204' 204 "$code"
    check 'the task row is only soft deleted' 1 \
        "$(printf "SELECT COUNT(*) FROM task WHERE id = %s AND deleted_at IS NOT NULL;" "$zero" | sql)"
    call GET "/tasks/$zero"
    check 'a deleted task is not readable' task_not_found "$(j '.error.code')"
    call GET "/boards/$task_board"
    check 'a deleted task leaves the board' 'Primera v2,Segunda' \
        "$(j "[.tasks[] | select(.stage_id == $todo) | .title] | join(\",\")")"
    check 'the remaining positions close the gap' '0,1' \
        "$(j "[.tasks[] | select(.stage_id == $todo) | .position] | join(\",\")")"
    call DELETE "/tasks/$zero"
    check 'deleting twice is a 404' task_not_found "$(j '.error.code')"

    call DELETE "/boards/$task_board"
    call GET "/tasks/$first"
    check 'tasks of a deleted board are unreachable' task_not_found "$(j '.error.code')"
    call POST "/stages/$todo/tasks" '{"title":"x"}'
    check 'a deleted board cannot receive tasks' stage_not_found "$(j '.error.code')"
}

# ---------------------------------------------------------------------------
# move: stage changes, same-stage reorder, WIP and movement history
# ---------------------------------------------------------------------------

section_move() {
    printf '\n== move ==\n'

    call POST /boards '{"board_name":"Movimientos"}'
    move_board=$(j '.id')
    call POST "/boards/$move_board/stages" '{"stage_name":"Todo"}'
    todo=$(j '.id')
    call POST "/boards/$move_board/stages" '{"stage_name":"En curso","wip_limit":2}'
    doing=$(j '.id')
    call POST "/boards/$move_board/stages" '{"stage_name":"Hecho"}'
    final=$(j '.id')

    call POST "/stages/$todo/tasks" '{"title":"A"}'
    a=$(j '.id')
    call POST "/stages/$todo/tasks" '{"title":"B"}'
    b=$(j '.id')
    call POST "/stages/$todo/tasks" '{"title":"C"}'
    c=$(j '.id')

    # Forward move to a stage with capacity. No position: append.
    call POST "/tasks/$a/move" "{\"stage_id\":$doing}"
    check 'POST /tasks/{id}/move -> 200' 200 "$code"
    check 'the task reports its new stage' "$doing" "$(j '.stage_id')"
    check 'an omitted position appends' 0 "$(j '.position')"

    call GET "/boards/$move_board"
    check 'the source stage closes the gap' 'B,C' \
        "$(j "[.tasks[] | select(.stage_id == $todo) | .title] | join(\",\")")"
    check 'the source positions stay dense' '0,1' \
        "$(j "[.tasks[] | select(.stage_id == $todo) | .position] | join(\",\")")"
    check 'the target stage takes the task' 'A' \
        "$(j "[.tasks[] | select(.stage_id == $doing) | .title] | join(\",\")")"
    check 'the target stage counts the task' 1 \
        "$(j ".stages[] | select(.id == $doing) | .task_count")"
    check 'the source stage counts what is left' 2 \
        "$(j ".stages[] | select(.id == $todo) | .task_count")"

    check 'the move is recorded once' 1 \
        "$(printf 'SELECT COUNT(*) FROM task_movement WHERE task_id = %s;' "$a" | sql)"
    check 'the movement keeps both stages and the actor' "$todo|$doing|$AUTH_USER_ID" \
        "$(printf "SELECT CONCAT_WS('|', from_stage_id, to_stage_id, IF(user_id IS NULL,'NULL',user_id)) FROM task_movement WHERE task_id = %s;" "$a" | sql)"

    # Insert at the head of the target stage.
    call POST "/tasks/$b/move" "{\"stage_id\":$doing,\"position\":0}"
    check 'a move can pick the target position' 0 "$(j '.position')"
    call GET "/boards/$move_board"
    check 'the target stage respects the position' 'B,A' \
        "$(j "[.tasks[] | select(.stage_id == $doing) | .title] | join(\",\")")"

    # The target is full: two tasks, wip_limit 2.
    call POST "/tasks/$c/move" "{\"stage_id\":$doing}"
    check 'a full target stage answers 409' 409 "$code"
    check 'the conflict is wip_limit_reached' wip_limit_reached "$(j '.error.code')"
    check 'the conflict reports the limit' 2 "$(j '.error.details.limit')"
    check 'the conflict reports the current count' 2 "$(j '.error.details.current')"
    check 'the refused move records nothing' 0 \
        "$(printf 'SELECT COUNT(*) FROM task_movement WHERE task_id = %s;' "$c" | sql)"
    call GET "/tasks/$c"
    check 'the refused move leaves the stage alone' "$todo" "$(j '.stage_id')"
    check 'the refused move leaves the position alone' 0 "$(j '.position')"

    # Reorder inside the full stage: the task is already counted, so no WIP.
    call POST "/tasks/$b/move" "{\"stage_id\":$doing,\"position\":1}"
    check 'a same-stage reorder ignores the WIP limit' 200 "$code"
    check 'the reorder reports the new position' 1 "$(j '.position')"
    check 'a same-stage reorder records no movement' 1 \
        "$(printf 'SELECT COUNT(*) FROM task_movement WHERE task_id = %s;' "$b" | sql)"
    call GET "/boards/$move_board"
    check 'the reordered stage is in order' 'A,B' \
        "$(j "[.tasks[] | select(.stage_id == $doing) | .title] | join(\",\")")"
    check 'the reordered positions are dense' '0,1' \
        "$(j "[.tasks[] | select(.stage_id == $doing) | .position] | join(\",\")")"

    # Same stage and no position: nothing to reorder, nothing to rewrite.
    call POST "/tasks/$a/move" "{\"stage_id\":$doing}"
    check 'a same-stage move without position is a 200' 200 "$code"
    check 'it keeps the current position' 0 "$(j '.position')"
    check 'it records no movement' 1 \
        "$(printf 'SELECT COUNT(*) FROM task_movement WHERE task_id = %s;' "$a" | sql)"

    # Rewriting the current position is a no-op, not an error nor a movement.
    call POST "/tasks/$a/move" "{\"stage_id\":$doing,\"position\":0}"
    check 'a no-op reorder is still a 200' 200 "$code"
    check 'a no-op reorder records no movement' 1 \
        "$(printf 'SELECT COUNT(*) FROM task_movement WHERE task_id = %s;' "$a" | sql)"

    # Backwards moves are allowed: the log is a history, not a state machine.
    call POST "/tasks/$a/move" "{\"stage_id\":$todo,\"position\":0}"
    check 'a task can move backwards' 200 "$code"
    check 'the backwards move lands in the source stage' "$todo" "$(j '.stage_id')"
    check 'both moves are recorded' 2 \
        "$(printf 'SELECT COUNT(*) FROM task_movement WHERE task_id = %s;' "$a" | sql)"
    check 'the newest movement points backwards' "$doing|$todo" \
        "$(printf "SELECT CONCAT_WS('|', from_stage_id, to_stage_id) FROM task_movement WHERE task_id = %s ORDER BY id DESC LIMIT 1;" "$a" | sql)"
    call GET "/boards/$move_board"
    check 'the backwards move lands at the requested index' 'A,C' \
        "$(j "[.tasks[] | select(.stage_id == $todo) | .title] | join(\",\")")"

    # Past the end: clamped, like a drag past the last task.
    call POST "/tasks/$b/move" "{\"stage_id\":$todo,\"position\":99}"
    check 'a position past the end is clamped' 2 "$(j '.position')"
    call GET "/boards/$move_board"
    check 'the clamped task is last in its stage' 'A,C,B' \
        "$(j "[.tasks[] | select(.stage_id == $todo) | .title] | join(\",\")")"

    # A stage without a limit (wip_limit 0) accepts any number of tasks.
    call POST "/tasks/$c/move" "{\"stage_id\":$final}"
    check 'a stage without a WIP limit accepts tasks' 200 "$code"
    check 'the stage reports the new task' 1 \
        "$(printf 'SELECT COUNT(*) FROM task WHERE stage_id = %s AND deleted_at IS NULL;' "$final" | sql)"

    # Another board's stage is a bad request, not a 404: the stage exists.
    call POST /boards '{"board_name":"Ajeno"}'
    foreign_board=$(j '.id')
    call POST "/boards/$foreign_board/stages" '{"stage_name":"Ajena"}'
    foreign_stage=$(j '.id')
    call POST "/tasks/$b/move" "{\"stage_id\":$foreign_stage}"
    check 'a stage from another board is rejected' 400 "$code"
    check 'the error is stage_not_in_board' stage_not_in_board "$(j '.error.code')"
    check 'the error echoes the stage' "$foreign_stage" "$(j '.error.details.stage_id')"

    call POST /tasks/999/move "{\"stage_id\":$todo}"
    check 'moving an unknown task is a 404' task_not_found "$(j '.error.code')"

    call POST "/tasks/$b/move" '{"stage_id":999}'
    check 'moving to an unknown stage is a 404' stage_not_found "$(j '.error.code')"

    call POST "/tasks/$b/move" '{}'
    check 'a missing stage_id is rejected' 400 "$code"
    check 'the missing stage reports its field' stage_id "$(j '.error.details.field')"
    check 'the missing stage reports required' required "$(j '.error.details.reason')"

    call POST "/tasks/$b/move" '{"stage_id":-1}'
    check 'a negative stage_id is rejected' negative "$(j '.error.details.reason')"

    call POST "/tasks/$b/move" "{\"stage_id\":$todo,\"position\":-1}"
    check 'a negative position is rejected' negative "$(j '.error.details.reason')"

    call POST "/tasks/$b/move" '{"stage_id":"dos"}'
    check 'a non numeric stage_id is invalid json' invalid_json "$(j '.error.details.reason')"

    # Soft-deleted boards take their tasks with them.
    call DELETE "/boards/$move_board"
    call POST "/tasks/$b/move" "{\"stage_id\":$todo}"
    check 'a task of a deleted board cannot move' task_not_found "$(j '.error.code')"
}

# ---------------------------------------------------------------------------
# history: movement lists and the board activity feed
# ---------------------------------------------------------------------------

section_history() {
    printf '\n== history ==\n'

    call POST /boards '{"board_name":"Historial","description":"inicio"}'
    history_board=$(j '.id')

    # Creating a board is the first entry of its own feed.
    call GET "/boards/$history_board/activity"
    check 'GET /boards/{id}/activity -> 200' 200 "$code"
    check 'creating a board writes one entry' 1 "$(j 'length')"
    check 'the entry is board_created' board_created "$(j '.[0].action_type')"
    check 'a board action has no task' null "$(j '.[0].task_id')"
    check 'a board action records the actor' "$AUTH_USER_ID" "$(j '.[0].user.id')"
    check 'the actor object exposes id and user_name' 'id,user_name' \
        "$(j '.[0].user | keys | join(",")')"
    check 'the actor is the token user' acceptance "$(j '.[0].user.user_name')"
    check 'the payload carries the name' 'Historial' "$(j '.[0].payload.board_name')"
    check 'the payload is an object, not a string' object "$(j '.[0].payload | type')"
    check 'the activity object exposes the documented keys' \
        'action_type,board_id,created_at,id,payload,task_id,user' \
        "$(j '.[0] | keys | join(",")')"

    call POST "/boards/$history_board/stages" '{"stage_name":"Backlog"}'
    backlog=$(j '.id')
    call POST "/boards/$history_board/stages" '{"stage_name":"En curso","wip_limit":2}'
    doing=$(j '.id')
    call POST "/boards/$history_board/stages" '{"stage_name":"Listo"}'
    listo=$(j '.id')

    call POST "/stages/$backlog/tasks" '{"title":"Primera"}'
    first=$(j '.id')
    call POST "/stages/$backlog/tasks" '{"title":"Segunda"}'
    second=$(j '.id')

    call GET "/boards/$history_board/movements"
    check 'GET /boards/{id}/movements -> 200' 200 "$code"
    check 'a board without moves has no movements' '[]' "$(j -c '.')"

    call GET "/tasks/$first/movements"
    check 'GET /tasks/{id}/movements -> 200' 200 "$code"
    check 'a task that never moved has no history' 0 "$(j 'length')"

    call POST "/tasks/$first/move" "{\"stage_id\":$doing}"
    call POST "/tasks/$second/move" "{\"stage_id\":$listo}"
    call POST "/tasks/$first/move" "{\"stage_id\":$listo}"

    call GET "/boards/$history_board/movements"
    check 'the board history lists every move' 3 "$(j 'length')"
    check 'the history is newest first' 'Primera,Segunda,Primera' \
        "$(j '[.[].task_title] | join(",")')"
    check 'the movement exposes the documented keys' \
        'from_stage,id,moved_at,task_id,task_title,to_stage,user' \
        "$(j '.[0] | keys | join(",")')"
    check 'the source stage is expanded' 'En curso' "$(j '.[0].from_stage.stage_name')"
    check 'the target stage is expanded' 'Listo' "$(j '.[0].to_stage.stage_name')"
    check 'the stage object exposes id and name' 'id,stage_name' \
        "$(j '.[0].to_stage | keys | join(",")')"
    check 'the movement records the actor' "$AUTH_USER_ID" "$(j '.[0].user.id')"
    check 'the actor exposes id and user_name' 'id,user_name' \
        "$(j '.[0].user | keys | join(",")')"

    call GET "/tasks/$first/movements"
    check 'the task history holds its own moves' 2 "$(j 'length')"
    check 'the task history is newest first' 'Listo,En curso' \
        "$(j '[.[].to_stage.stage_name] | join(",")')"

    # The feed now holds board, stage, task and movement entries.
    call GET "/boards/$history_board/activity"
    check 'every stage creation is logged' 3 \
        "$(j '[.[] | select(.action_type == "stage_created")] | length')"
    check 'every task creation is logged' 2 \
        "$(j '[.[] | select(.action_type == "task_created")] | length')"
    check 'every move is logged' 3 \
        "$(j '[.[] | select(.action_type == "task_moved")] | length')"
    check 'the newest entry is the last move' task_moved "$(j '.[0].action_type')"
    check 'the move entry keeps both stages' "$doing" \
        "$(j '[.[] | select(.action_type == "task_moved")][0].payload.from_stage_id')"
    check 'the move entry points at the task' "$first" \
        "$(j '[.[] | select(.action_type == "task_moved")][0].task_id')"
    check 'a task entry carries the stage' "$backlog" \
        "$(j '[.[] | select(.action_type == "task_created")][0].payload.stage_id')"

    # Edits, assignments and no-ops.
    printf "INSERT INTO \`user\` (id, user_name, email, password_hash) VALUES (960,'carla','carla@example.com','x');" | sql

    call PUT "/tasks/$second" '{"title":"Segunda v2"}'
    call GET "/boards/$history_board/activity"
    check 'an edit writes task_updated' task_updated "$(j '.[0].action_type')"
    check 'the edit reports the changed field' 'title' "$(j '.[0].payload.fields | join(",")')"

    call PUT "/tasks/$second" '{"assignee_id":960}'
    call GET "/boards/$history_board/activity"
    check 'an assignment writes task_assigned' task_assigned "$(j '.[0].action_type')"
    check 'the assignment echoes the user' 960 "$(j '.[0].payload.assignee_id')"

    call PUT "/tasks/$second" '{"assignee_id":null}'
    call GET "/boards/$history_board/activity"
    check 'an unassignment writes task_assigned' task_assigned "$(j '.[0].action_type')"
    check 'the unassignment payload is null' null "$(j '.[0].payload.assignee_id')"

    entries=$(j 'length')
    call PUT "/tasks/$second" '{}'
    call GET "/boards/$history_board/activity"
    check 'an empty update writes nothing' "$entries" "$(j 'length')"

    # Stage and board edits.
    call PUT "/stages/$listo" '{"stage_name":"Hecho"}'
    call GET "/boards/$history_board/activity"
    check 'a stage update writes stage_updated' stage_updated "$(j '.[0].action_type')"
    check 'the stage entry carries the new name' 'Hecho' "$(j '.[0].payload.stage_name')"
    check 'a stage action has no task' null "$(j '.[0].task_id')"

    entries=$(j 'length')
    call PUT "/stages/$listo" '{}'
    check 'an empty stage update still answers 200' 200 "$code"
    call GET "/boards/$history_board/activity"
    check 'an empty stage update writes nothing' "$entries" "$(j 'length')"

    call POST "/boards/$history_board/stages" '{"stage_name":"Temporal"}'
    temporal=$(j '.id')
    call DELETE "/stages/$temporal"
    check 'an empty stage can still be deleted' 204 "$code"
    call GET "/boards/$history_board/activity"
    check 'a stage deletion writes stage_deleted' stage_deleted "$(j '.[0].action_type')"
    check 'the deletion keeps the stage name' 'Temporal' "$(j '.[0].payload.stage_name')"

    call PUT "/boards/$history_board" '{"description":"segunda"}'
    call GET "/boards/$history_board/activity"
    check 'a board update writes board_updated' board_updated "$(j '.[0].action_type')"
    check 'the board payload carries the field' 'segunda' "$(j '.[0].payload.description')"

    entries=$(j 'length')
    call PUT "/boards/$history_board" '{}'
    check 'an empty board update still answers 200' 200 "$code"
    call GET "/boards/$history_board/activity"
    check 'an empty board update writes nothing' "$entries" "$(j 'length')"

    # A reorder changes no stage row, so it writes no entry.
    entries=$(j 'length')
    call PUT "/boards/$history_board/stages/order" "{\"stage_ids\":[$listo,$doing,$backlog]}"
    check 'reordering stages still works' 200 "$code"
    call GET "/boards/$history_board/activity"
    check 'reordering stages writes no entry' "$entries" "$(j 'length')"

    # Deleting a task keeps the feed but removes its movements.
    call DELETE "/tasks/$second"
    call GET "/boards/$history_board/activity"
    check 'a task deletion writes task_deleted' task_deleted "$(j '.[0].action_type')"
    check 'the deletion keeps the title' 'Segunda v2' "$(j '.[0].payload.title')"
    call GET "/boards/$history_board/movements"
    check 'a deleted task leaves the board history' 2 "$(j 'length')"
    call GET "/tasks/$second/movements"
    check 'a deleted task has no readable history' task_not_found "$(j '.error.code')"

    call GET /boards/999/movements
    check 'movements of an unknown board are a 404' board_not_found "$(j '.error.code')"
    call GET /tasks/999/movements
    check 'movements of an unknown task are a 404' task_not_found "$(j '.error.code')"
    call GET /boards/999/activity
    check 'activity of an unknown board is a 404' board_not_found "$(j '.error.code')"

    call DELETE "/boards/$history_board"
    call GET "/boards/$history_board/activity"
    check 'a deleted board loses its activity' board_not_found "$(j '.error.code')"
    call GET "/boards/$history_board/movements"
    check 'a deleted board loses its movements' board_not_found "$(j '.error.code')"
}

# ---------------------------------------------------------------------------
# metrics: WIP table, completion ranks and current-state cycle time
# ---------------------------------------------------------------------------

# Seeds fixed ids and timestamps, because cycle time is a difference between
# timestamps and the checks below assert exact hours.
seed_metrics() {
    sql <<'SQL'
INSERT INTO board (id, board_name, description) VALUES
    (900, 'Metricas', 'tablero principal'),
    (901, 'Metricas detour', 'desvios y regresiones'),
    (902, 'Metricas una etapa', 'flujo de una sola etapa'),
    (903, 'Metricas vacio', 'sin etapas'),
    (904, 'Metricas borrado', 'tablero eliminado');
UPDATE board SET deleted_at = NOW(6) WHERE id = 904;

INSERT INTO stage (id, board_id, stage_name, position, wip_limit) VALUES
    (9001, 900, 'Backlog',  0, 0),
    (9002, 900, 'En curso', 1, 3),
    (9003, 900, 'Pruebas',  2, 1),
    (9004, 900, 'Hecho',    3, 0),
    (9011, 901, 'Uno',  0, 0),
    (9012, 901, 'Dos',  1, 0),
    (9013, 901, 'Tres', 2, 0),
    (9021, 902, 'Solo', 0, 0);

INSERT INTO task (id, board_id, stage_id, title, description, position, created_at) VALUES
    (9101, 900, 9001, 'A', '', 0, '2026-11-10 07:00:00'),
    (9102, 900, 9002, 'B', '', 0, '2026-11-10 07:00:00'),
    (9103, 900, 9002, 'C', '', 1, '2026-11-10 07:00:00'),
    (9104, 900, 9003, 'D', '', 0, '2026-11-10 07:00:00'),
    (9105, 900, 9004, 'E', '', 0, '2026-11-10 07:00:00'),
    (9106, 900, 9004, 'F', '', 1, '2026-11-10 09:30:00'),
    (9107, 900, 9004, 'G', '', 2, '2026-11-10 07:00:00'),
    (9201, 901, 9013, 'H', '', 0, '2026-11-10 06:00:00'),
    (9202, 901, 9012, 'I', '', 0, '2026-11-10 06:00:00'),
    (9203, 901, 9013, 'J', '', 1, '2026-11-10 08:00:00'),
    (9301, 902, 9021, 'K', '', 0, '2026-11-12 10:00:00'),
    (9302, 902, 9021, 'L', '', 1, '2026-11-12 10:00:00');
UPDATE task SET deleted_at = NOW(6) WHERE id = 9107;

-- E: a clean run through the workflow, 08:00 to 17:00.
INSERT INTO task_movement (task_id, from_stage_id, to_stage_id, moved_at) VALUES
    (9105, 9001, 9002, '2026-11-10 08:00:00'),
    (9105, 9002, 9003, '2026-11-10 12:00:00'),
    (9105, 9003, 9004, '2026-11-10 17:00:00'),
-- H: forward, back, forward again. 08:00 until the next day 10:00 = 26h.
    (9201, 9011, 9012, '2026-11-10 08:00:00'),
    (9201, 9012, 9013, '2026-11-10 10:00:00'),
    (9201, 9013, 9012, '2026-11-10 12:00:00'),
    (9201, 9012, 9013, '2026-11-11 10:00:00'),
-- I: reached the last stage and regressed, so it is not completed.
    (9202, 9012, 9013, '2026-11-10 12:00:00'),
    (9202, 9013, 9012, '2026-11-10 13:00:00'),
-- J: created past the first stage, so it never departed it.
    (9203, 9012, 9013, '2026-11-10 09:00:00');
SQL
}

section_metrics() {
    printf '\n== metrics ==\n'
    seed_metrics

    call GET /boards/900/metrics
    check 'GET /boards/{id}/metrics -> 200' 200 "$code"
    check 'the dashboard exposes the documented keys' \
        'board_id,completion,cycle_time,stage_count,stages,total_tasks' \
        "$(j 'keys | join(",")')"
    check 'board_id echoes the board' 900 "$(j '.board_id')"
    check 'stage_count counts the stages' 4 "$(j '.stage_count')"
    check 'total_tasks ignores soft-deleted tasks' 6 "$(j '.total_tasks')"
    check 'stages lists one entry per stage' 4 "$(j '.stages | length')"
    check 'stages are ordered by position' 'Backlog,En curso,Pruebas,Hecho' \
        "$(j '[.stages[].stage_name] | join(",")')"
    check 'the stage object exposes the documented keys' \
        'id,position,stage_name,task_count,wip_limit,wip_status' \
        "$(j '.stages[0] | keys | join(",")')"
    check 'the stage ids are the real ids' 9003 "$(j '.stages[2].id')"
    check 'the stage position is the real position' 2 "$(j '.stages[2].position')"
    check 'an unlimited stage reports unlimited' unlimited "$(j '.stages[0].wip_status')"
    check 'a stage below its limit reports below_limit' below_limit \
        "$(j '.stages[1].wip_status')"
    check 'a stage at its limit reports at_limit' at_limit "$(j '.stages[2].wip_status')"
    check 'task_count follows the live tasks' 2 "$(j '.stages[1].task_count')"
    check 'task_count ignores the deleted task' 2 "$(j '.stages[3].task_count')"

    check 'completion exposes the documented keys' \
        'average_percentage,tasks' "$(j '.completion | keys | join(",")')"
    check 'completion lists every live task' 6 "$(j '.completion.tasks | length')"
    check 'completion follows the board order' '9101,9102,9103,9104,9105,9106' \
        "$(j '[.completion.tasks[].task_id] | join(",")')"
    check 'a task in the first stage is 0%' 0 "$(j '.completion.tasks[0].percentage')"
    check 'the second stage of four is 33.33%' 33.33 \
        "$(j '.completion.tasks[1].percentage')"
    check 'the third stage of four is 66.67%' 66.67 \
        "$(j '.completion.tasks[3].percentage')"
    check 'a task in the last stage is 100%' 100 "$(j '.completion.tasks[4].percentage')"
    check 'stage_position repeats the stage position' 1 \
        "$(j '.completion.tasks[1].stage_position')"
    check 'the completion task exposes the documented keys' \
        'percentage,stage_position,task_id' \
        "$(j '.completion.tasks[0] | keys | join(",")')"
    check 'average_percentage averages every live task' 55.56 \
        "$(j '.completion.average_percentage')"

    check 'cycle_time exposes the documented keys' \
        'average_hours,completed_tasks,tasks' "$(j '.cycle_time | keys | join(",")')"
    check 'only tasks in the last stage are completed' 2 \
        "$(j '.cycle_time.completed_tasks')"
    check 'cycle_time lists the completed tasks in board order' '9105,9106' \
        "$(j '[.cycle_time.tasks[].task_id] | join(",")')"
    check 'the cycle task exposes the documented keys' \
        'finished_at,hours,task_id' "$(j '.cycle_time.tasks[0] | keys | join(",")')"
    check 'cycle time spans first departure to last entry' 9 \
        "$(j '.cycle_time.tasks[0].hours')"
    check 'finished_at is the last entry into the last stage' \
        '2026-11-10T17:00:00Z' "$(j '.cycle_time.tasks[0].finished_at')"
    check 'a task created in the last stage is 0 hours' 0 \
        "$(j '.cycle_time.tasks[1].hours')"
    check 'a task created in the last stage falls back to created_at' \
        '2026-11-10T09:30:00Z' "$(j '.cycle_time.tasks[1].finished_at')"
    check 'average_hours averages the completed tasks' 4.5 \
        "$(j '.cycle_time.average_hours')"

    # The dashboard reads current state: one move updates counts and averages.
    call POST /tasks/9101/move '{"stage_id":9002}'
    check 'moving a task still works' 200 "$code"
    call GET /boards/900/metrics
    check 'the source stage count drops' 0 "$(j '.stages[0].task_count')"
    check 'the target stage count grows' 3 "$(j '.stages[1].task_count')"
    check 'the target stage is now at its limit' at_limit \
        "$(j '.stages[1].wip_status')"
    check 'the moved task is now 33.33%' 33.33 "$(j '.completion.tasks[0].percentage')"
    check 'the completion average follows the move' 61.11 \
        "$(j '.completion.average_percentage')"
    check 'moving into the middle does not complete a task' 2 \
        "$(j '.cycle_time.completed_tasks')"

    # Detour, regression and a task created past the first stage.
    call GET /boards/901/metrics
    check 'the detour board -> 200' 200 "$code"
    check 'a detour measures the whole round trip' 26 \
        "$(j '.cycle_time.tasks[0].hours')"
    check 'the detour finishes at the last entry' '2026-11-11T10:00:00Z' \
        "$(j '.cycle_time.tasks[0].finished_at')"
    check 'a regressed task is not completed' 2 "$(j '.cycle_time.completed_tasks')"
    check 'a regressed task is absent from cycle_time' '9201,9203' \
        "$(j '[.cycle_time.tasks[].task_id] | join(",")')"
    check 'a task created past the first stage is 0 hours' 0 \
        "$(j '.cycle_time.tasks[1].hours')"
    check 'its finished_at is the entry, not the creation' '2026-11-10T09:00:00Z' \
        "$(j '.cycle_time.tasks[1].finished_at')"
    check 'the detour average skips the regressed task' 13 \
        "$(j '.cycle_time.average_hours')"
    check 'a regressed task still counts for completion' 50 \
        "$(j '.completion.tasks[] | select(.task_id == 9202) | .percentage')"
    check 'the detour completion average includes it' 83.33 \
        "$(j '.completion.average_percentage')"

    # A board with a single stage treats every task as done.
    call GET /boards/902/metrics
    check 'a single stage board -> 200' 200 "$code"
    check 'a single stage board has one stage' 1 "$(j '.stage_count')"
    check 'the single stage is 100% per task' 100 \
        "$(j '.completion.tasks[0].percentage')"
    check 'the single stage averages 100%' 100 "$(j '.completion.average_percentage')"
    check 'the single stage completes every task' 2 "$(j '.cycle_time.completed_tasks')"
    check 'the single stage reports 0 hours' 0 "$(j '.cycle_time.tasks[0].hours')"
    check 'the single stage averages 0 hours' 0 "$(j '.cycle_time.average_hours')"

    # An empty board still answers with the full shape.
    call GET /boards/903/metrics
    check 'an empty board -> 200' 200 "$code"
    check 'an empty board has no stages' 0 "$(j '.stage_count')"
    check 'an empty board has no tasks' 0 "$(j '.total_tasks')"
    check 'an empty board sends an empty stage list' '[]' "$(j '.stages')"
    check 'an empty board has no completion average' null \
        "$(j '.completion.average_percentage')"
    check 'an empty board sends an empty completion list' '[]' \
        "$(j '.completion.tasks')"
    check 'an empty board has no cycle average' null "$(j '.cycle_time.average_hours')"
    check 'an empty board completes nothing' 0 "$(j '.cycle_time.completed_tasks')"
    check 'an empty board sends an empty cycle list' '[]' "$(j '.cycle_time.tasks')"

    call GET /boards/999/metrics
    check 'metrics of an unknown board are a 404' 404 "$code"
    check 'an unknown board uses the envelope' board_not_found "$(j '.error.code')"
    call GET /boards/904/metrics
    check 'metrics of a deleted board are a 404' board_not_found "$(j '.error.code')"
}

# ---------------------------------------------------------------------------
# health: liveness and readiness probes
# ---------------------------------------------------------------------------

section_health() {
    printf '\n== health ==\n'

    call GET /health
    check 'GET /health -> 200' 200 "$code"
    check 'liveness reports ok' ok "$(j '.status')"
    check 'liveness names the service' kaboom-api "$(j '.service')"
    check 'liveness exposes the documented keys' 'service,status,time' \
        "$(j 'keys | join(",")')"
    check 'liveness time is second precision RFC 3339' true \
        "$(j '.time | test("^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$")')"

    call GET /health/db
    check 'GET /health/db -> 200' 200 "$code"
    check 'readiness reports the database up' up "$(j '.database')"
    check 'readiness exposes the documented keys' 'database,status' \
        "$(j 'keys | join(",")')"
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

    # CORS: the configured dev origin is allowed, other origins get nothing.
    origin='http://localhost:5173'
    check 'a preflight answers 204' 204 \
        "$(curl -s -o /dev/null -w '%{http_code}' -X OPTIONS "$BASE_URL/boards" \
            -H "Origin: $origin" -H 'Access-Control-Request-Method: GET')"
    check 'the preflight allows the dev origin' "$origin" \
        "$(curl -s -o /dev/null -D - -X OPTIONS "$BASE_URL/boards" -H "Origin: $origin" \
            -H 'Access-Control-Request-Method: GET' \
            | tr -d '\r' | awk -F': ' 'tolower($1) == "access-control-allow-origin" { print $2 }')"
    check 'the preflight advertises the methods' 'GET, POST, PUT, DELETE, OPTIONS' \
        "$(curl -s -o /dev/null -D - -X OPTIONS "$BASE_URL/boards" -H "Origin: $origin" \
            -H 'Access-Control-Request-Method: GET' \
            | tr -d '\r' | awk -F': ' 'tolower($1) == "access-control-allow-methods" { print $2 }')"
    check 'the preflight advertises the headers' 'Authorization, Content-Type' \
        "$(curl -s -o /dev/null -D - -X OPTIONS "$BASE_URL/boards" -H "Origin: $origin" \
            -H 'Access-Control-Request-Method: GET' \
            | tr -d '\r' | awk -F': ' 'tolower($1) == "access-control-allow-headers" { print $2 }')"
    check 'a real response carries the allowed origin' "$origin" \
        "$(curl -s -o /dev/null -D - "$BASE_URL/boards" -H "Origin: $origin" \
            | tr -d '\r' | awk -F': ' 'tolower($1) == "access-control-allow-origin" { print $2 }')"
    check 'another origin gets no CORS header' '' \
        "$(curl -s -o /dev/null -D - "$BASE_URL/boards" -H 'Origin: http://evil.example' \
            | tr -d '\r' | awk -F': ' 'tolower($1) == "access-control-allow-origin" { print $2 }')"

    # Body and path strictness.
    call POST /boards '{"board_name":"Trailing"} x'
    check 'a body with trailing data is rejected' 400 "$code"
    check 'trailing data reports invalid_json' invalid_json \
        "$(j '.error.details.reason')"

    call GET /boards/abc
    check 'a non-numeric id is a 404' 404 "$code"
    check 'a non-numeric id uses not_found' not_found "$(j '.error.code')"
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
# The checks build their own fixtures, so the default seed would add boards,
# users and ids that collide with them. Reset the schema only.
SEED=0 ./scripts/db-reset.sh >/dev/null
authenticate

for section in $SECTIONS; do
    "section_$section"
done

printf '\n%d passed, %d failed\n' "$passed" "$failed"
[ "$failed" -eq 0 ]
