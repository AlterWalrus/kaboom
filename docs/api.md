# KABOOM API — v1 contract

REST/JSON API for the Kanban dashboard. This is the contract between the Go
backend and the frontend: every request body, response body, status code and
business rule that v1 implements.

- Base URL (development): `http://localhost:8080`
- Everything is JSON. Send `Content-Type: application/json` on requests with a
  body; the API parses every body as JSON regardless. Responses are
  `application/json` except `204 No Content`, which has no body.
- No API version prefix. Paths are `/boards`, `/stages`, `/tasks`, `/labels`,
  `/priorities`, `/users`, `/auth`, `/health`.

---

## 1. Conventions

| Topic | Rule |
|---|---|
| Field names | `snake_case` (`board_name`, `wip_limit`, `stage_id`) |
| Ids | JSON numbers, never strings |
| Dates | RFC 3339, UTC, second precision: `"2026-11-15T08:00:00Z"` |
| Booleans | `true` / `false` |
| Null | Only `assignee`, `user`, `task_id`, `from_stage`, `cycle_time.average_hours` and `completion.average_percentage` can be `null` |
| Unknown request fields | Ignored, except `stage_id` on `PUT /tasks/{id}` which is rejected (see §8) |
| Partial `PUT` | Only the fields present change. Absent = untouched. Explicit `null` clears a nullable field |
| Whitespace | `board_name`, `description`, `stage_name` and `title` are trimmed; a field that is only whitespace counts as empty |
| Pagination | None. `GET /boards`, `GET /users`, `GET /boards/{id}/movements`, `GET /tasks/{id}/movements` and `GET /boards/{id}/activity` return everything |
| Positions | Density invariant: tasks in a stage and stages in a board are always `0..n-1` with no gaps |
| Delete style | Boards and tasks are **soft deleted** and vanish from every read. Stages and labels are hard deleted under the rules in §6 and §7 |
| Server-owned fields | `id`, `board_id`, `created_at`, `updated_at`, `task_count` and `stage_count` are assigned by the server and ignored on input. Stage `position` is always computed; task `position` is a client target index |

`null` is only meaningful for a nullable field (`assignee`). Sending `null` for
one that cannot be null (`board_name`, `description`, `stage_name`, …) is treated
as if the field were absent, so it never clears anything.

### Status codes used

| Code | Meaning |
|---|---|
| `200 OK` | Read or update succeeded |
| `201 Created` | Resource created; the body is the new resource |
| `204 No Content` | Deleted, or otherwise nothing to return |
| `400 Bad Request` | Validation failed, or a reference belongs to the wrong board |
| `401 Unauthorized` | Missing, malformed or expired token; bad login credentials |
| `404 Not Found` | Resource does not exist (or was soft deleted) |
| `405 Method Not Allowed` | The path exists but not for this method; the `Allow` header lists the valid ones |
| `409 Conflict` | A business rule blocks the operation (WIP limit, duplicate name, stage still in use) |
| `500 Internal Server Error` | Unexpected failure |
| `503 Service Unavailable` | A health probe could not reach the database |

There is no `403` in v1: every authenticated user can read and write every
board (see §14).

### Endpoint index

| Method | Path | Auth |
|---|---|---|
| `POST` | `/auth/register` | no |
| `POST` | `/auth/login` | no |
| `GET` | `/auth/me` | yes |
| `GET` | `/users` | yes |
| `GET` | `/priorities` | yes |
| `GET` | `/boards` | yes |
| `POST` | `/boards` | yes |
| `GET` | `/boards/{id}` | yes |
| `PUT` | `/boards/{id}` | yes |
| `DELETE` | `/boards/{id}` | yes |
| `POST` | `/boards/{id}/stages` | yes |
| `PUT` | `/boards/{id}/stages/order` | yes |
| `PUT` | `/stages/{id}` | yes |
| `DELETE` | `/stages/{id}` | yes |
| `POST` | `/boards/{id}/labels` | yes |
| `PUT` | `/labels/{id}` | yes |
| `DELETE` | `/labels/{id}` | yes |
| `POST` | `/stages/{id}/tasks` | yes |
| `GET` | `/tasks/{id}` | yes |
| `PUT` | `/tasks/{id}` | yes |
| `POST` | `/tasks/{id}/move` | yes |
| `PUT` | `/tasks/{id}/labels` | yes |
| `DELETE` | `/tasks/{id}` | yes |
| `GET` | `/boards/{id}/movements` | yes |
| `GET` | `/tasks/{id}/movements` | yes |
| `GET` | `/boards/{id}/activity` | yes |
| `GET` | `/boards/{id}/metrics` | yes |
| `GET` | `/health` | no |
| `GET` | `/health/db` | no |

> **Implementation status.** Every endpoint in this table is part of the v1
> contract. Boards, stages, tasks, history, metrics, health, auth, users,
> priorities and labels are implemented today, and every protected route checks
> the `Authorization` header.

---

## 2. Authentication

Every endpoint except `/health`, `/health/db`, `/auth/register` and
`/auth/login` requires:

```http
Authorization: Bearer <token>
```

The token is a JWT, valid for **24 hours**, signed with HS256. Its payload
carries the identity, so the frontend can read it without a request:

```json
{
  "sub": "1",
  "user_name": "ana",
  "email": "ana@example.com",
  "iat": 1763193600,
  "exp": 1763280000
}
```

`sub` is the user id **as a string** (JWT convention). Decoding the payload is
base64 only — the signature is not verified client-side and does not need to be.

There is no refresh token. When the token expires the API answers `401` and the
frontend must send the user back to the login screen. Logout is client side:
delete the stored token.

`GET /auth/me` exists so the frontend has an authoritative "who am I" on boot
and a cheap way to check whether a stored token is still accepted.

### `POST /auth/register`

Auth: no.

```json
{
  "user_name": "ana",
  "email": "ana@example.com",
  "password": "correcthorse"
}
```

| Field | Rules |
|---|---|
| `user_name` | required, 3–50 chars, letters/digits/`.`/`-`/`_`, unique (case and accent insensitive) |
| `email` | required, max 254, valid address shape, unique (case insensitive) |
| `password` | required, 8–72 chars (bcrypt truncates past 72 bytes) |

`201 Created`:

```json
{
  "token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...",
  "user": {
    "id": 1,
    "user_name": "ana",
    "email": "ana@example.com",
    "created_at": "2026-11-15T08:00:00Z"
  }
}
```

Errors: `400 validation_error`, `409 user_name_taken`, `409 email_taken`.

### `POST /auth/login`

Auth: no.

```json
{ "email": "ana@example.com", "password": "correcthorse" }
```

`200 OK` — same body as register (`token` + `user`).

Errors: `400 validation_error`, `401 invalid_credentials`. An unknown email and
a wrong password return the **same** error, so the endpoint cannot be used to
discover which emails are registered.

### `GET /auth/me`

Auth: yes. No body.

`200 OK`:

```json
{
  "id": 1,
  "user_name": "ana",
  "email": "ana@example.com",
  "created_at": "2026-11-15T08:00:00Z"
}
```

Errors: `401 missing_token`, `401 invalid_token`.

---

## 3. Users

### `GET /users`

Auth: yes. Returns every registered user, ordered by `user_name`. Used to fill
the assignee dropdown.

`200 OK`:

```json
[
  { "id": 1, "user_name": "ana", "email": "ana@example.com", "created_at": "2026-11-15T08:00:00Z" },
  { "id": 2, "user_name": "luis", "email": "luis@example.com", "created_at": "2026-11-15T09:00:00Z" }
]
```

`email` is included because the frontend builds Gravatar URLs from it (§13).
`password_hash` is never exposed by any endpoint.

---

## 4. Priorities

### `GET /priorities`

Auth: yes. The priority catalogue, ordered by `level`.

`200 OK`:

```json
[
  { "id": 1, "priority_name": "Baja",    "level": 1, "color": "#4dabf7" },
  { "id": 2, "priority_name": "Media",   "level": 2, "color": "#fab005" },
  { "id": 3, "priority_name": "Alta",    "level": 3, "color": "#fd7e14" },
  { "id": 4, "priority_name": "Crítica", "level": 4, "color": "#e03131" }
]
```

This is a fixed catalogue: there are no endpoints to create, update or delete
priorities. `id` 2 (`Media`) is the default when a task does not specify one.

---

## 5. Boards

### Board objects

**Board summary** — used by `GET /boards`:

```json
{
  "id": 1,
  "board_name": "Sprint 1",
  "description": "Tablero del primer sprint",
  "created_at": "2026-11-15T08:00:00Z",
  "updated_at": "2026-11-15T08:00:00Z",
  "stage_count": 4,
  "task_count": 12
}
```

`stage_count` and `task_count` count live rows only.

**Board detail** — used by `POST /boards`, `GET /boards/{id}` and
`PUT /boards/{id}`. Flat, normalized: tasks are **not** nested inside stages.

```json
{
  "id": 1,
  "board_name": "Sprint 1",
  "description": "Tablero del primer sprint",
  "created_at": "2026-11-15T08:00:00Z",
  "updated_at": "2026-11-15T08:00:00Z",
  "stages": [
    { "id": 1, "board_id": 1, "stage_name": "Backlog", "position": 0, "wip_limit": 0, "task_count": 2 },
    { "id": 2, "board_id": 1, "stage_name": "En Progreso", "position": 1, "wip_limit": 3, "task_count": 1 }
  ],
  "tasks": [
    {
      "id": 10,
      "board_id": 1,
      "stage_id": 1,
      "title": "Diseñar el tablero",
      "description": "",
      "position": 0,
      "priority": { "id": 2, "priority_name": "Media", "level": 2, "color": "#fab005" },
      "assignee": { "id": 2, "user_name": "luis" },
      "labels": [ { "id": 5, "board_id": 1, "name": "bug", "color": "#e03131" } ],
      "created_at": "2026-11-15T08:00:00Z",
      "updated_at": "2026-11-15T08:10:00Z"
    }
  ],
  "labels": [ { "id": 5, "board_id": 1, "name": "bug", "color": "#e03131" } ]
}
```

Ordering is deterministic: `stages` by `position`, `tasks` by the stage
`position` then the task `position`, `labels` by `name`.

### `GET /boards`

Auth: yes. `200 OK` — array of board summaries, newest first
(`created_at DESC`). Soft-deleted boards are excluded.

### `POST /boards`

Auth: yes.

```json
{ "board_name": "Sprint 1", "description": "Tablero del primer sprint" }
```

| Field | Rules |
|---|---|
| `board_name` | required, 1–160 chars |
| `description` | optional, defaults to `""` |

`201 Created` — board detail with `"stages": []`, `"tasks": []`, `"labels": []`.
A new board is empty on purpose: the frontend creates the stages. A task cannot
be created before its stage exists.

Errors: `400 validation_error`.

### `GET /boards/{id}`

Auth: yes. `200 OK` — board detail.

Errors: `404 board_not_found` (also for soft-deleted boards).

### `PUT /boards/{id}`

Auth: yes. Partial update.

```json
{ "description": "Nueva descripción" }
```

`200 OK` — the updated board detail.

Errors: `400 validation_error`, `404 board_not_found`.

### `DELETE /boards/{id}`

Auth: yes. Soft delete: the board and everything reachable through it
disappears from every read, but the rows stay for history.

`204 No Content`. No body.

Its stages, tasks and labels are not deleted by the database; they simply become
unreachable because every query filters out soft-deleted boards. Direct access
to a child id of a deleted board returns `404`.

Errors: `404 board_not_found`.

---

## 6. Stages

### Stage object

```json
{ "id": 1, "board_id": 1, "stage_name": "Backlog", "position": 0, "wip_limit": 0, "task_count": 2 }
```

- `position` is 0-based, unique per board, dense, and defines the workflow order.
- `wip_limit` `0` means **unlimited**. There is no way to express "zero tasks allowed".
- `task_count` counts live (non-deleted) tasks in that stage.

### `POST /boards/{id}/stages`

Auth: yes.

```json
{ "stage_name": "En Progreso", "wip_limit": 3 }
```

| Field | Rules |
|---|---|
| `stage_name` | required, 1–100 chars |
| `wip_limit` | optional, integer ≥ 0, defaults to `0` (unlimited) |

`201 Created` — stage object. The stage is **appended**: `position` becomes the
current highest `position + 1` (or `0` for the first stage). A `position` sent
by a client is ignored here.

Errors: `400 validation_error`, `404 board_not_found`.

### `PUT /boards/{id}/stages/order`

Auth: yes. Reorders the stages of a board in one shot.

```json
{ "stage_ids": [4, 1, 3, 2] }
```

`stage_ids` must be **exactly** the ids of all stages of board `{id}`: no
missing, no duplicate, no id from another board. The backend renumbers
`position` to match the array (`0..n-1`) inside a single transaction.

`200 OK`:

```json
{ "stages": [ { "id": 4, "board_id": 1, "stage_name": "Listo", "position": 0, "wip_limit": 0, "task_count": 2 } ] }
```

The full ordered list is returned; the frontend can store it as-is.

Errors: `400 stage_order_invalid`, `404 board_not_found`.

### `PUT /stages/{id}`

Auth: yes. Partial update.

```json
{ "stage_name": "Pruebas", "wip_limit": 2 }
```

`200 OK` — stage object.

`position` is ignored here; use `PUT /boards/{id}/stages/order`.

Lowering `wip_limit` below the number of live tasks already in the stage is
rejected with `409 wip_limit_exceeded`:

```json
{
  "error": {
    "code": "wip_limit_exceeded",
    "message": "El límite WIP no puede ser menor que las tareas actuales de la etapa.",
    "details": { "stage_id": 2, "limit": 2, "current": 3 }
  }
}
```

Setting `wip_limit` to `0` (unlimited) is always allowed.

Errors: `400 validation_error`, `404 stage_not_found`, `409 wip_limit_exceeded`.

### `DELETE /stages/{id}`

Auth: yes. Hard delete, allowed only when nothing references the stage.

`204 No Content`. No body.

Rejected with `409 stage_in_use` when the stage has **any** task (including
soft-deleted ones, because the foreign key still points at it) or **any**
movement as source or destination (which would destroy cycle-time history):

```json
{
  "error": {
    "code": "stage_in_use",
    "message": "La etapa tiene tareas o historial asociado.",
    "details": { "stage_id": 3, "tasks": 2, "movements": 7 }
  }
}
```

When a stage is deleted, the remaining stages are renumbered to `0..n-1` in the
same transaction, so the density invariant holds. Completion percentages use
each stage's **rank**, so removing a stage only changes the percentages the way
the formula says it should.

Errors: `404 stage_not_found`, `409 stage_in_use`.

---

## 7. Labels

Labels belong to a board and are attached to tasks. The name is unique per
board (case and accent insensitive) and the color is always `#RRGGBB`.

### `POST /boards/{id}/labels`

Auth: yes.

```json
{ "name": "bug", "color": "#e03131" }
```

| Field | Rules |
|---|---|
| `name` | required, 1–50 chars, unique within the board |
| `color` | optional, `#RRGGBB`, defaults to `#888888` |

`201 Created`:

```json
{ "id": 5, "board_id": 1, "name": "bug", "color": "#e03131" }
```

Errors: `400 validation_error`, `404 board_not_found`, `409 label_name_taken`.

### `PUT /labels/{id}`

Auth: yes. Partial update.

```json
{ "color": "#fd7e14" }
```

`200 OK` — label object. Existing task links are preserved.

Errors: `400 validation_error`, `404 label_not_found`, `409 label_name_taken`.

### `DELETE /labels/{id}`

Auth: yes. Hard delete; the label is detached from every task that used it.

`204 No Content`. No body.

Errors: `404 label_not_found`.

---

## 8. Tasks

### Task object

```json
{
  "id": 10,
  "board_id": 1,
  "stage_id": 1,
  "title": "Diseñar el tablero",
  "description": "",
  "position": 0,
  "priority": { "id": 2, "priority_name": "Media", "level": 2, "color": "#fab005" },
  "assignee": { "id": 2, "user_name": "luis" },
  "labels": [ { "id": 5, "board_id": 1, "name": "bug", "color": "#e03131" } ],
  "created_at": "2026-11-15T08:00:00Z",
  "updated_at": "2026-11-15T08:10:00Z"
}
```

Note the asymmetry: tasks are **read expanded** (`priority` and `labels` as
objects, `assignee` as an object or `null`) and **written by id**
(`priority_id`, `assignee_id`, `label_ids`).

### `POST /stages/{id}/tasks`

Auth: yes. Creates a task in the stage; the board is derived from the stage.

```json
{
  "title": "Diseñar el tablero",
  "description": "",
  "priority_id": 2,
  "assignee_id": 2,
  "label_ids": [5],
  "position": 0
}
```

| Field | Rules |
|---|---|
| `title` | required, 1–200 chars |
| `description` | optional, defaults to `""` (TEXT column) |
| `priority_id` | optional, must exist, defaults to `2` (`Media`) |
| `assignee_id` | optional, must exist, `null` means unassigned |
| `label_ids` | optional, every id must belong to the task's board |
| `position` | optional; omitted = append to the end of the stage |

`position` is clamped to the number of tasks, so `99` in a three task stage lands
at the end. Duplicate `label_ids` are linked once.

`201 Created` — task object with the final `position`.

**WIP rule:** if the stage has a `wip_limit` greater than `0` and already holds
that many live tasks, creation is rejected with `409 wip_limit_reached` — same
rule as moving in, so the limit cannot be bypassed by creating directly.

Errors: `400 validation_error`, `400 invalid_priority`,
`400 label_not_in_board`, `404 stage_not_found`, `404 user_not_found`,
`409 wip_limit_reached`.

### `GET /tasks/{id}`

Auth: yes. `200 OK` — task object.

Errors: `404 task_not_found` (also for soft-deleted tasks, and for tasks whose
board was soft deleted).

### `PUT /tasks/{id}`

Auth: yes. Partial update.

```json
{ "title": "Diseñar el tablero v2", "priority_id": 3, "assignee_id": null }
```

- `assignee_id: null` unassigns the task.
- Changing `position` reorders the task inside its current stage; the value is
  clamped to the number of tasks in the stage.
- `stage_id` is **not** accepted: sending it returns `400 use_move_endpoint`.
  Changing stage always goes through `POST /tasks/{id}/move`, because only that
  path validates WIP and records the movement.

`200 OK` — task object.

Errors: `400 validation_error`, `400 invalid_priority`,
`400 use_move_endpoint`, `404 task_not_found`, `404 user_not_found`.

### `POST /tasks/{id}/move`

Auth: yes. Moves a task to a stage, or reorders it inside its current stage.

```json
{ "stage_id": 2, "position": 0 }
```

| Field | Rules |
|---|---|
| `stage_id` | required, must belong to the task's board |
| `position` | optional and clamped to the target stage length; omitted = append to the end of the stage |

Behaviour:

- **Different stage:** validated against the target stage's WIP limit, then the
  movement is recorded with the current user, the source stage and the target
  stage.
- **Same stage:** pure reorder. The WIP check is skipped, because the task is
  already counted in that stage. Without `position` it is a no-op: the stage
  order is untouched.
- Both stages have their positions renumbered to `0..n-1` afterwards.

`200 OK` — task object with its new `stage_id` and `position`.

`409 wip_limit_reached`:

```json
{
  "error": {
    "code": "wip_limit_reached",
    "message": "La etapa alcanzó su límite WIP.",
    "details": { "stage_id": 2, "limit": 3, "current": 3 }
  }
}
```

Errors: `400 validation_error`, `400 stage_not_in_board`,
`404 task_not_found`, `404 stage_not_found`, `409 wip_limit_reached`.

### `PUT /tasks/{id}/labels`

Auth: yes. Replaces the whole set of labels on the task.

```json
{ "label_ids": [5, 7] }
```

An empty array (`{"label_ids": []}`) removes every label. Every id must belong
to the task's board.

`200 OK` — task object with the new `labels`.

Errors: `400 validation_error`, `400 label_not_in_board`,
`404 task_not_found`.

### `DELETE /tasks/{id}`

Auth: yes. Soft delete: the task disappears from the board and from metrics, but
its movements and label links stay for history. The remaining tasks in the stage
are renumbered to `0..n-1`.

`204 No Content`. No body.

Errors: `404 task_not_found`.

---

## 9. History and activity

Two read-only views of what already happened on a board. Neither takes filters
or pagination in v1: the whole list arrives, newest first, and the frontend
decides what to show.

The **movement** endpoints only describe live tasks: a soft-deleted task takes
its movements out of the lists, while the rows stay in the database for cycle
time and for the stage deletion guard. The **activity log** is a historical
record and keeps the entries of tasks deleted later — `task_id` still points at
the soft-deleted row and the payload keeps the title.

Nothing here is written directly: `POST /tasks/{id}/move` appends the movement,
and every write endpoint appends its own activity entry.

### Movement object

```json
{
  "id": 12,
  "task_id": 7,
  "task_title": "Diseñar el tablero",
  "from_stage": { "id": 1, "stage_name": "Backlog" },
  "to_stage": { "id": 2, "stage_name": "En Progreso" },
  "user": { "id": 1, "user_name": "ana" },
  "moved_at": "2026-11-15T10:00:00Z"
}
```

| Field | Notes |
|---|---|
| `task_title` | read from the task when the history is fetched, so a rename shows the new title |
| `from_stage` | `null` only for rows written outside the API; the move endpoint always knows the source |
| `to_stage` | always present |
| `user` | the authenticated user who made the move: `{ "id", "user_name" }`. `null` only for rows written outside the API |
| `moved_at` | when the change happened |

### `GET /boards/{id}/movements`

Auth: yes. `200 OK` — array of movement objects for every live task of the
board, newest first (`moved_at DESC`, `id DESC`). A task that never changed
stage contributes no row.

Errors: `404 board_not_found`.

### `GET /tasks/{id}/movements`

Auth: yes. `200 OK` — array of movement objects for one task, newest first. A
task that never changed stage returns `[]`.

Errors: `404 task_not_found` (also for soft-deleted tasks and tasks of deleted
boards).

### Activity object

```json
{
  "id": 42,
  "board_id": 1,
  "task_id": 7,
  "user": { "id": 1, "user_name": "ana" },
  "action_type": "task_moved",
  "payload": { "from_stage_id": 1, "to_stage_id": 2, "position": 0 },
  "created_at": "2026-11-15T10:00:00Z"
}
```

`task_id` is `null` for board and stage actions. `payload` is the JSON object
stored with the action, so it differs per `action_type`:

| `action_type` | `payload` |
|---|---|
| `board_created` | `{ "board_name": "Sprint 1" }` |
| `board_updated` | the fields sent, e.g. `{ "description": "Nueva descripción" }` |
| `stage_created` | `{ "stage_id", "stage_name", "position", "wip_limit" }` |
| `stage_updated` | `{ "stage_id", "stage_name", "wip_limit" }` |
| `stage_deleted` | `{ "stage_id", "stage_name" }` |
| `task_created` | `{ "stage_id", "title", "position" }` |
| `task_updated` | `{ "fields": ["title", "priority_id"] }` |
| `task_moved` | `{ "from_stage_id", "to_stage_id", "position" }` |
| `task_assigned` | `{ "assignee_id": 3 }`, `null` for unassignment |
| `task_deleted` | `{ "stage_id", "title" }` |
| `label_added`, `label_removed` | written by the labels slice |

### `GET /boards/{id}/activity`

Auth: yes. `200 OK` — array of activity objects for the board, newest first
(`created_at DESC`, `id DESC`).

Errors: `404 board_not_found`.

Rules the backend keeps:

- The entry is written in the **same transaction** as the change it describes,
  so the feed can never disagree with the board.
- `PUT /tasks/{id}` with only an assignment writes `task_assigned`; any other
  edited field writes `task_updated`. A request that changes both writes two
  entries. A request with no editable fields (`{}`) writes nothing; sending a
  field with its current value still counts as an edit.
- Reordering stages writes no entry (the stage rows themselves do not change).
- Deleting a board writes no entry: the board is unreachable afterwards.
- `user` is the authenticated actor behind every entry: `{ "id", "user_name" }`.
  Rows written outside the API (for example seeded history) may carry `null`.

---

## 10. Metrics

### `GET /boards/{id}/metrics`

Auth: yes. Everything the dashboard needs in one response.

`200 OK` (the per-task arrays are abbreviated here for readability):

```json
{
  "board_id": 1,
  "stage_count": 4,
  "total_tasks": 12,
  "stages": [
    { "id": 1, "stage_name": "Backlog",     "position": 0, "wip_limit": 0, "task_count": 2, "wip_status": "unlimited" },
    { "id": 2, "stage_name": "En Progreso", "position": 1, "wip_limit": 3, "task_count": 3, "wip_status": "at_limit" },
    { "id": 3, "stage_name": "Pruebas",     "position": 2, "wip_limit": 2, "task_count": 0, "wip_status": "below_limit" },
    { "id": 4, "stage_name": "Listo",       "position": 3, "wip_limit": 0, "task_count": 7, "wip_status": "unlimited" }
  ],
  "completion": {
    "average_percentage": 58.34,
    "tasks": [
      { "task_id": 10, "stage_position": 1, "percentage": 33.33 },
      { "task_id": 11, "stage_position": 3, "percentage": 100.0 }
    ]
  },
  "cycle_time": {
    "average_hours": 9.0,
    "completed_tasks": 3,
    "tasks": [
      { "task_id": 10, "hours": 9.0, "finished_at": "2026-11-10T18:00:00Z" }
    ]
  }
}
```

**`stages[]`** — one entry per stage, ordered by `position`.

- `wip_status`: `unlimited` when `wip_limit` is `0`, `at_limit` when
  `task_count >= wip_limit`, `below_limit` otherwise.
- `task_count` counts live tasks only.

`completion.tasks[]` and `cycle_time.tasks[]` are ordered like the board screen:
by stage position, then by the task's `position` inside the stage, then by id.
Both arrays list every matching task, so the frontend can render them without
sorting.

**`completion`** — workflow progress.

- `percentage` = stage **rank** / (`stage_count` − 1) × 100, where rank is the
  0-based index of the task's stage in workflow order. Three stages give
  `0 / 50 / 100`; four give `0 / 33.33 / 66.67 / 100`. Rounded to 2 decimals.
- `stage_position` is the task's stage `position`, repeated per task so the
  frontend can group without a second lookup.
- `average_percentage` is the mean over all live tasks, `null` when the board has
  no live tasks.
- **Edge cases:** a board with a single stage defines every task as `100%`
  (rank 0, so the formula is overridden); a board with no stages has no tasks
  and reports `average_percentage: null`, `tasks: []`.

**`cycle_time`** — derived from the board's **current state**, not from history:
a task is completed when it is **currently** in the last stage (`MAX(position)`).

- `tasks` lists only tasks currently in the last stage, so a task that reached
  it and later moved back out is not completed and does not appear.
- `hours` is measured from the task's **first departure from the first stage**
  until its **most recent entry into the last stage**, rounded to 2 decimals.
  A task that went forward, back and forward again measures the whole detour.
- `finished_at` is that most recent entry. A task that was created directly in
  the last stage (and never entered it by a move) has no entry timestamp, so
  `finished_at` falls back to the task's `created_at`.
- A task that never departed the first stage — created in the last stage, or
  created further along and moved forward without ever sitting in the first
  stage — counts as `0` hours.
- `completed_tasks` is the length of `tasks`.
- `average_hours` averages those tasks and is `null` when no task is currently in
  the last stage.
- Tasks that were deleted are excluded; their history stays in the database but
  does not affect the dashboard.
- Moving tasks **backwards is allowed** (there is no forward-only mode), so the
  completed set shrinks when a task regresses. That is intended.

Errors: `404 board_not_found`.

---

## 11. Errors

Every error uses the same envelope:

```json
{
  "error": {
    "code": "wip_limit_reached",
    "message": "La etapa alcanzó su límite WIP.",
    "details": { "stage_id": 2, "limit": 3, "current": 3 }
  }
}
```

`code` is a stable English identifier meant for programmatic handling; `message`
is Spanish and meant for humans; `details` is optional and depends on the code.

| Code | Status | `details` |
|---|---|---|
| `validation_error` | 400 | `{ "field": "board_name", "reason": "..." }`; `invalid_json` omits `field` |
| `invalid_priority` | 400 | `{ "priority_id": 9 }` |
| `label_not_in_board` | 400 | `{ "label_ids": [5] }` |
| `stage_not_in_board` | 400 | `{ "stage_id": 9 }` |
| `stage_order_invalid` | 400 | `{ "reason": "..." }` |
| `use_move_endpoint` | 400 | — |
| `missing_token` | 401 | — |
| `invalid_token` | 401 | — |
| `invalid_credentials` | 401 | — |
| `not_found` | 404 | — (unmatched route) |
| `board_not_found` | 404 | `{ "board_id": 1 }` |
| `stage_not_found` | 404 | `{ "stage_id": 1 }` |
| `task_not_found` | 404 | `{ "task_id": 1 }` |
| `label_not_found` | 404 | `{ "label_id": 1 }` |
| `user_not_found` | 404 | `{ "user_id": 1 }` |
| `method_not_allowed` | 405 | — |
| `wip_limit_reached` | 409 | `{ "stage_id", "limit", "current" }` |
| `wip_limit_exceeded` | 409 | `{ "stage_id", "limit", "current" }` |
| `stage_in_use` | 409 | `{ "stage_id", "tasks", "movements" }` |
| `label_name_taken` | 409 | `{ "name": "bug" }` |
| `user_name_taken` | 409 | `{ "user_name": "ana" }` |
| `email_taken` | 409 | `{ "email": "ana@example.com" }` |
| `internal_error` | 500 | — |

A path id that is not a positive integer (for example `/boards/abc`) answers
`404 not_found`: no resource can exist there, so there is no entity id to echo.

Validation limits, all enforced server side: `board_name` 160, `description` 2000,
`stage_name` 100, `title` 200, label `name` 50, `user_name` 50, `email` 254,
`password` 8–72, label `color` `^#[0-9A-Fa-f]{6}$`, `wip_limit` 0–1,000,000,
`position` a non-negative integer capped at 1,000,000.

`details` is machine readable: `code`, `field` and `reason` are stable English
identifiers (`required`, `too_long`, `too_short`, `invalid_format`, `negative`,
`too_large`, `count_mismatch`, `duplicate_id`, `missing_id`, `invalid_json`), so
the frontend can branch on them instead of parsing `message`.

---

## 12. Business rules

1. **WIP limit** — `wip_limit = 0` means unlimited. When `wip_limit > 0`:
   - moving a task into the stage is rejected with `409` if
     `task_count >= wip_limit`;
   - creating a task in the stage is rejected with `409` on the same condition;
   - lowering the limit below the current count is rejected with `409`;
   - moving a task **within** its current stage never triggers the check;
   - soft-deleted tasks do not count.
2. **Positions are dense** — `0..n-1`, no gaps, for tasks inside a stage and for
   stages inside a board. The backend renumbers on write. Clients send a target
   index and read the final `position` back.
3. **Soft delete** — `DELETE /boards/{id}` and `DELETE /tasks/{id}` set
   `deleted_at`. The entity disappears from every read and the next `GET` returns
   `404`. There is no restore endpoint.
4. **Stage deletion** — hard delete, only when no task (live or soft-deleted)
   and no movement references it; otherwise `409 stage_in_use`.
5. **Board/stage consistency** — a task always belongs to a stage of its own
   board; the database enforces it with a composite foreign key, so a client can
   never move a task into another board's stage (`400 stage_not_in_board`).
6. **Last stage = Done** — the backend never decides what "done" means. It sends
   `position` and the highest position is whatever the team drew last.
7. **History is append-only** — movements and activity entries are never updated
   or deleted by the API. A stage that a movement references cannot be deleted
   (`409 stage_in_use`), which is what keeps the log readable.

---

## 13. Notes for the frontend

**Auth flow.** `POST /auth/login`, keep the token, then `GET /auth/me` on boot.
A `401` on any request means the token is missing or expired: wipe it and go back
to the login screen.

**CORS.** The API allows exactly one browser origin, configured with the
`CORS_ORIGIN` environment variable (default `http://localhost:5173`). It
advertises `GET`, `POST`, `PUT`, `DELETE`, `OPTIONS` and the `Authorization` and
`Content-Type` headers. Preflights answer `204 No Content`; a request from any
other origin gets no CORS headers and the browser blocks it.

**Drag and drop.**

| Gesture | Request |
|---|---|
| Move a task to another stage | `POST /tasks/{id}/move` with `{"stage_id": 2}` |
| Drop a task at an index | `POST /tasks/{id}/move` with `{"stage_id": 2, "position": 1}` |
| Reorder inside a stage | `POST /tasks/{id}/move` with `{"stage_id": <same>, "position": 1}` |
| Move a whole stage | `PUT /boards/{id}/stages/order` with the full `stage_ids` array |

Optimistic UI is safe as long as you revert on `409 wip_limit_reached`. The
response carries the final `position`, so the local state can be corrected
without refetching the board.

**Avatars (Gravatar).** No OAuth and no Google permission: hash the lowercased,
trimmed `email` from `GET /users` with MD5 and request

```
https://www.gravatar.com/avatar/<hash>?d=identicon&s=64
```

`d=identicon` gives a deterministic placeholder for users without a Gravatar, so
the UI never shows a broken image. Hash once per user and cache it.

**WIP feedback.** Compare `stage.task_count` with `stage.wip_limit` from the
board payload to grey out a stage while dragging; the same numbers arrive as
`wip_status` in the metrics endpoint.

**Spanish strings.** Social/domain labels (`Baja`, `Media`, `Alta`, `Crítica`,
error messages) arrive in Spanish and are rendered as-is. Codes
(`wip_status`, error `code`) are English on purpose: use them for logic and
translate in the UI.

**History.** `GET /boards/{id}/movements` is the timeline (who moved what,
where); `GET /boards/{id}/activity` is the feed (everything that happened,
including edits and deletions). Both arrive newest first and complete, so a
board screen can render them without paging. Refetch after a write: the
responses of the write endpoints do not carry the new entries.

---

## 14. Deferred (not in v1)

- **Activity feed.** `GET /boards/{id}/activity` exists and is populated by the
  write endpoints, but it has no filters, pagination or read state. Real-time
  delivery is below.
- **Real-time updates.** WebSockets. The REST contract does not change when it
  lands: the server would push a "board changed" event and clients refetch
  `GET /boards/{id}`.
- **Refresh tokens.** Re-login after 24 hours.
- **Board ownership / private boards.** Considered and dropped: a single shared
  workspace is what the two-user demo needs, and it removes every permission
  check from the API.
- **Google OAuth login / real profile pictures.** Gravatar covers avatars.
- **Pagination, search, filters.** Not needed at this scale.
- **Task restore.** Soft-deleted boards and tasks are gone from the API.

---

## 15. Health

Two probes for containers and uptime checks. They never require a token, not
even after authentication lands.

### `GET /health`

`200 OK` while the process is up:

```json
{ "status": "ok", "service": "kaboom-api", "time": "2026-11-15T08:00:00Z" }
```

### `GET /health/db`

Also pings MySQL, with a 2 second timeout.

`200 OK`:

```json
{ "status": "ok", "database": "up" }
```

`503 Service Unavailable` when MySQL does not answer:

```json
{ "status": "degraded", "database": "down" }
```

The underlying error is logged server-side, not returned to the caller.

---

## 16. Smoke test

> The script registers a user first because every protected route requires a
> bearer token.

Against a fresh database (`./scripts/db-reset.sh`):

```sh
B=http://localhost:8080

TOKEN=$(curl -s -X POST $B/auth/register -H 'Content-Type: application/json' \
  -d '{"user_name":"ana","email":"ana@example.com","password":"correcthorse"}' \
  | sed -E 's/.*"token":"([^"]+)".*/\1/')
AUTH="Authorization: Bearer $TOKEN"

curl -s -X POST $B/boards -H "$AUTH" -H 'Content-Type: application/json' \
  -d '{"board_name":"Sprint 1"}'                        # -> id 1, stages []
curl -s -X POST $B/boards/1/stages -H "$AUTH" -H 'Content-Type: application/json' \
  -d '{"stage_name":"Backlog"}'                          # -> position 0
curl -s -X POST $B/boards/1/stages -H "$AUTH" -H 'Content-Type: application/json' \
  -d '{"stage_name":"En Progreso","wip_limit":1}'        # -> position 1
curl -s -X POST $B/stages/1/tasks -H "$AUTH" -H 'Content-Type: application/json' \
  -d '{"title":"Primera tarea"}'                         # -> position 0
curl -s -X POST $B/tasks/1/move -H "$AUTH" -H 'Content-Type: application/json' \
  -d '{"stage_id":2}'                                    # -> 200, at limit now
curl -s -X POST $B/stages/2/tasks -H "$AUTH" -H 'Content-Type: application/json' \
  -d '{"title":"Segunda tarea"}'                         # -> 409 wip_limit_reached
curl -s $B/boards/1/movements -H "$AUTH"                 # -> the move above
curl -s $B/boards/1/activity -H "$AUTH"                  # -> the whole feed
curl -s $B/boards/1/metrics -H "$AUTH"
```

---

## 17. WebSocket real-time board updates

### `GET /ws/boards/{id}?token=<jwt>`

Upgrades to a WebSocket connection subscribed to change events on board `{id}`.
Authentication uses the `token` query parameter (or `Authorization: Bearer <token>`).

Server pushes JSON frames whenever the board or its stages, tasks, or labels mutate:

```json
{ "type": "task_moved", "board_id": 1 }
```

When a stage, task, or label is deleted by its own ID, `board_id` is `0` so any
active board client refreshes.
