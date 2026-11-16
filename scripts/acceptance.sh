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
SECTIONS=${SECTIONS:-boards boardwrite stages tasks routing layering}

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

    # Labels and tasks have no endpoints yet, so this payload is proved with rows
    # seeded directly.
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

    # Three live tasks in En Progreso, seeded directly: the task endpoints do
    # not exist yet.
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

    # Users and labels have no endpoints yet, so their fixtures are seeded
    # directly. The second board proves the label scope check.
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

    call GET "/boards/$task_board"
    check 'inserting at 0 shifts the whole column' 'Cero,Primera,Segunda' \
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
    check 'the column reflects the reorder' 'Primera v2,Cero,Segunda' \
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
