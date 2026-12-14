# KABOOM — Kanban Dashboard

KABOOM is a web-based Kanban project management application. Teams create
boards, model their workflow with ordered stages and WIP limits, move tasks
across the board, and read a live metrics dashboard.

This document describes **how the system is built and why**. The HTTP contract
is specified in [`docs/api.md`](docs/api.md); the rules for people and agents
working on the repository live in [`AGENTS.md`](AGENTS.md). This README
intentionally does not repeat the contributor rules: it is an architecture
document.

## Contents

1. [System at a glance](#1-system-at-a-glance)
2. [Architecture](#2-architecture)
3. [Key decisions](#3-key-decisions)
4. [Metrics model](#4-metrics-model)
5. [Data model and persistence](#5-data-model-and-persistence)
6. [HTTP and real-time interface](#6-http-and-real-time-interface)
7. [Project layout](#7-project-layout)
8. [Running and configuration](#8-running-and-configuration)
9. [Database lifecycle](#9-database-lifecycle)
10. [Testing and verification](#10-testing-and-verification)

---

## 1. System at a glance

**Core capabilities**

- Boards with an ordered workflow of stages and a WIP limit per stage.
- Tasks with priority, assignee, labels and a position inside their stage.
- A WIP rule that refuses to overfill a stage, on creation and on movement.
- Movement history and a board-scoped activity feed.
- Live metrics: WIP status, completion percentage and cycle time.
- Cookie-free auth (JWT), a vanilla JS SPA and WebSocket change notifications.

**Stack**

| Concern | Choice |
|---|---|
| Language | Go 1.22 |
| Database | MySQL 8 (InnoDB, `utf8mb4_0900_ai_ci`) |
| HTTP | `net/http` standard library, method + path mux |
| Real time | Native WebSocket upgrade, one hub per process |
| Frontend | Vanilla JS ES modules, served by Nginx |
| Packaging | Multi-stage `Dockerfile` + `docker compose` |

There is no framework and no ORM. The code that talks to MySQL is explicit SQL
in the infrastructure layer; the domain never sees a driver, a query or a
transaction.

**Scope boundaries**

- A single shared workspace: every authenticated user can read and edit every
  board. Per-board permissions and RBAC are out of scope.
- No offline mode. The WebSocket hub lives in one process; scaling the API
  horizontally would need a shared pub/sub layer.
- History is complete but not paginated or exportable in v1.
- No third-party integrations and no native mobile clients.

---

## 2. Architecture

### 2.1 Layered view

The backend follows Domain-Driven Design with the dependency rule pointing
inward. Source-code dependencies only ever point from an outer layer to an
inner one:

```text
                       HTTP / WebSocket
                              │
┌─────────────────────────────▼──────────────────────────────────────────┐
│ Interfaces                    internal/interfaces/http                 │
│ router · handlers · JSON DTOs · bearer-token middleware · WS hub       │
└─────────────────────────────┬──────────────────────────────────────────┘
                              │ calls use cases
┌─────────────────────────────▼──────────────────────────────────────────┐
│ Application                    internal/application                    │
│ one use case per file · orchestrates domain and persistence contracts  │
└─────────────────────────────┬──────────────────────────────────────────┘
                              │ calls domain types and services
┌─────────────────────────────▼──────────────────────────────────────────┐
│ Domain                         internal/domain/{board,user}            │
│ entities · value objects · aggregates · domain services · ports        │
│ only the standard library: no database/sql, net/http or infrastructure │
└─────────────────────────────▲──────────────────────────────────────────┘
                              │ implements the ports
┌─────────────────────────────┴──────────────────────────────────────────┐
│ Infrastructure                 internal/infrastructure                 │
│ MySQL repositories · environment config · JWT signing · bcrypt         │
└────────────────────────────────────────────────────────────────────────┘
```

The upward arrow is the Dependency Inversion Principle: the domain declares
repository interfaces (ports) and the MySQL package implements them (adapters).
`cmd/api/main.go` is the composition root and the only place where concrete
implementations are chosen.

### 2.2 Layer responsibilities

| Layer | Package | Responsibilities | May import |
|---|---|---|---|
| Interfaces | `internal/interfaces/http` | HTTP routing, JSON decoding/validation, auth middleware, DTOs, HTTP status/error mapping, WebSocket fan-out | Application, domain types and error values |
| Application | `internal/application` | One use case per operation: read/validate references, call domain functions, call repositories, return domain results | Domain |
| Domain | `internal/domain/board`, `internal/domain/user` | Entities, value objects, aggregates, invariants, domain services, pure metric formulas, repository contracts | Go standard library only |
| Infrastructure | `internal/infrastructure` | MySQL implementations of the contracts, connection pool, environment configuration, JWT/bcrypt | Domain, Go standard library, drivers |

### 2.3 Request lifecycle

A stage change illustrates the whole stack:

```text
POST /tasks/42/move
  → router: bearer token, method/path match
  → Tasks.Move handler: decode JSON, validate stage_id/position
  → application.MoveTask: pass task, target stage, position, actor
  → board.TaskRepository.MoveTask (MySQL implementation)
      BEGIN
        lock source and target stage rows in ascending id order
        lock the task row, read both stage orders
        board.PlanMove decides the move (domain service)
        UPDATE task, INSERT task_movement, INSERT action_log
        renumber both stages
      COMMIT
  → taskResponse DTO
  → 200 JSON, or the shared error envelope (409 when the WIP rule refuses)
  → hub.Broadcast("task_moved")
```

Reads have a similar path. `GET /boards/{id}` calls `FindBoardDetail`, which
opens a read-only transaction and reads board, stages, tasks and labels from the
same snapshot before returning one flat payload.

### 2.4 Dependency rule

- The domain has no technical imports. A unit test can exercise `PlanMove`,
  `BuildMetrics` or `WipLimit` without a database, an HTTP server or a clock.
- Use cases never import infrastructure. They depend on the narrow contracts in
  `internal/domain`.
- Handlers never reach into MySQL. They translate HTTP to use-case inputs and
  domain results back to JSON.
- Only the composition root wires implementations to contracts.

The acceptance suite enforces the rule statically: it runs `go list` and fails
if `internal/domain` imports `database/sql`, `net/http` or a sibling outer layer,
or if `internal/application` imports `internal/interfaces`.

### 2.5 Domain model

```text
Board (aggregate root)
 ├─ 1..* Stage      position 0..n-1 per board, wip_limit (0 = unlimited)
 ├─ 1..* Task       stage_id + board_id, position 0..n-1 per stage
 │       ├─ Priority    catalogue entry (Baja, Media, Alta, Crítica)
 │       ├─ Assignee    reference to a User (nullable)
 │       └─ * Label     board-scoped tag
 └─ 1..* Label

User (separate aggregate)   id, user_name, email, password_hash

Task  1..* TaskMovement     append-only transition log (cycle time, audit)
Board 1..* ActionLog        append-only activity feed
```

Design notes:

- **Board is the aggregate root** for the workflow. Stages, tasks and labels are
  only reachable through a live board; a soft-deleted board hides all of them.
- **User is its own aggregate.** A task references a user through a small
  `Assignee` value (id + name), so a password hash can never leak through a task
  payload. Users are not owned by boards.
- **Priority is a catalogue.** It is read-only through the API and referenced by
  id; `level` orders it, `priority_name` is the Spanish label the UI shows.
- **Movements and activity are read models.** They are written in the same
  transaction as the change they describe, but no workflow decision reads them.
- **The board's current state is the workflow state.** There is no `status`
  field on `Task`; see [decision D1](#d1-the-boards-current-state-is-the-source-of-truth).

### 2.6 Repository contracts

The persistence ports are split by responsibility instead of one interface with
every operation. Each use case receives only what it calls:

| Contract | Aggregate / concern | Operations |
|---|---|---|
| `board.BoardRepository` | Board | list, detail, create, partial update, soft delete, existence check |
| `board.StageRepository` | Stages | list, find, append, update, delete, reorder |
| `board.TaskRepository` | Tasks | find, create, update, move, replace labels, soft delete |
| `board.LabelRepository` | Labels | create, update, delete |
| `board.PriorityRepository` | Catalogue | find, list |
| `board.HistoryRepository` | Audit | board movements, task movements, activity feed |
| `board.MetricsRepository` | Dashboard | load the metrics source snapshot |
| `user.Repository` | User aggregate | list, find, find by email, create, find assignee |

The MySQL package mirrors that split with concrete types
(`BoardRepository`, `StageRepository`, `TaskRepository`, …), each asserted
against its contract at compile time. A use case such as `CreateTask` therefore
declares four narrow dependencies (`StageRepository`, `TaskRepository`,
`PriorityRepository`, `user.Repository`) instead of one 30-method repository.
See [decision D8](#d8-persistence-contracts-are-narrow-and-users-are-a-separate-aggregate).

### 2.7 Transactions and concurrency

MySQL is the concurrency boundary; the Go process holds no locks of its own.

- **Every multi-step write runs in one transaction.** The state change, the
  movement row and the activity entry either all commit or all roll back.
- **Structural writes lock the board row.** Creating, deleting or reordering
  stages serializes on the board, so two changes cannot pick the same position.
- **Moves lock stage rows before task rows, in ascending stage id order.** This
  global order makes deadlocks between moves impossible. The lock also makes the
  "count the tasks, then insert" sequence atomic, which is what makes the WIP
  limit hold under load.
- **The task row is locked after the stages**, then both stage orders are read.
  If the task moved between the pre-lock read and the lock, the operation is
  retried with fresh state (bounded to three attempts).
- **Dashboard, board detail and history reads use read-only transactions**, so
  every query in one response sees the same snapshot.
- **WIP counters are never cached.** They are counted from live rows inside the
  locked transaction that is about to write, so the check cannot go stale.

`scripts/concurrency.sh` proves these properties with real parallel HTTP
requests: racing moves into a limited stage, parallel reorders, and crossing
moves between two stages.

### 2.8 Quality attributes

| Attribute | How the architecture supports it |
|---|---|
| Consistency | One write path per change, stage-row locks around the WIP check, domain decisions applied inside the same transaction |
| Auditability | Append-only `task_movement` and `action_log`, written atomically with the change they describe |
| Testability | Pure domain with no technical imports; metrics and move policy tested without MySQL |
| Evolvability | Narrow repository ports, a single composition root, versioned migrations |
| Simplicity | Standard-library HTTP, explicit SQL, no ORM and no framework; one use case per file |
| Responsiveness | WebSocket invalidations plus snapshot reads, so clients refresh one consistent board payload |

---

## 3. Key decisions

The following decisions explain the shape of the code. Each one records the
context, what was chosen and what follows from it. New significant decisions
should be appended here as `D11`, `D12`, and so on, keeping the same
Context / Decision / Why / Consequences shape.

### D1. The board's current state is the source of truth

**Context.** A Kanban board already encodes workflow state in its columns. The
application could additionally store a status on each task (`todo`, `doing`,
`done`) or a `completed_at` timestamp.

**Decision.** It does not. A task's stage **is** its state. The column is not a
view of a hidden status; it is the status. A task is considered finished **if and
only if it is currently in the last stage** — the stage with `MAX(position)`.
Cycle time and completion are derived from the current board state plus the
movement log; they are never stored as a mutable flag on a task.

**Why.**

- A separate task status would create a second source of truth. The board and
  the flag can disagree, and then the product has to decide which one is lying.
- The columns are the workflow. Adding per-task states inside columns blurs what
  a column means and weakens the board as the single view of the work.
- Backward movement is legal, and it must revoke completion. A task that was in
  *Done* and is dragged back to *In Progress* is, by definition, no longer done.
  Keeping a `completed_at` flag would report a finished task sitting in the WIP
  column — a contradiction the dashboard would faithfully display.
- The rule is easy to explain to a user: look at the column. It is also easy to
  test: `BuildMetrics` only needs stages, current task placements and movement
  spans.

**Consequences.**

- `completed_tasks` and `average_hours` shrink when a task regresses, and grow
  again if it returns to the last stage. That is intended, not a bug.
- No `status` or `completed_at` column exists on `task`; the v1 schema has no
  such field and needs none.
- Historical questions such as "how many tasks were ever completed in March?"
  are not answered by the dashboard. If they are needed later, they belong in a
  read model derived from the append-only `task_movement` log, not in a mutable
  field on the task.
- The backend exposes stage `position`; the frontend decides which column to
  label *Done* (the highest position). The metrics endpoint uses the same
  highest-position stage as the completion boundary.
- The boundary is derived, not stored: adding a stage after the current last
  one, or reordering stages, redefines *Done* and the metrics follow immediately.
  No task rows need to be migrated.

The exact math and edge cases are in [section 4](#4-metrics-model).

### D2. The WIP rule is a domain rule, enforced under a lock

**Context.** "A stage cannot hold more tasks than its WIP limit" is the core
business rule. It must hold under concurrent requests and it must not be
duplicated between task creation and task movement.

**Decision.** The rule lives in the domain:

- `WipLimit.Reached` and `WipLimit.AdmissionError` decide whether one more task
  fits (zero means unlimited).
- `WipLimit.WouldExclude` decides whether lowering a limit is legal.
- `board.PlanMove` is the move policy: given the locked snapshot of both stages
  it returns the decision (allowed or `WipLimitReachedError`), the landing index
  and the new order of each affected stage.

The repository is a transactional shell. It locks, reads the snapshot, calls the
domain service and persists the returned plan. It does **not** decide.

**Why.** The rule must be atomic, which requires the lock and the write in the
same transaction, but that is an infrastructure concern. Keeping the decision in
a pure function makes it unit-testable without MySQL and keeps creation and
movement consistent. `PlanMove` is covered by focused tests for full stages,
unlimited stages, same-stage reorders and foreign stages.

**Consequences.** A refused move writes nothing: no task update, no movement, no
activity entry. The API answers `409 wip_limit_reached` with `stage_id`, `limit`
and `current`. Lowering a limit below the current count is rejected by the same
value object from the application layer.

### D3. Movement is the only stage transition

**Decision.** `PUT /tasks/{id}` is a partial edit and explicitly rejects
`stage_id` with `400 use_move_endpoint`. Changing stage goes through
`POST /tasks/{id}/move`, which also handles reordering inside the current stage.

**Why.** Cycle time and stage history depend on every transition being recorded.
If a generic update could change `stage_id`, a task could jump columns without a
`task_movement` row, silently corrupting the audit log and the metrics. A single
write path guarantees the invariant.

**Consequences.** Dragging a card is one move request; the response carries the
final position. Backwards moves are allowed and recorded exactly like forward
ones; the log is history, not a state machine.

### D4. Positions are dense and server-owned

**Decision.** Stage positions are `0..n-1` per board and unique. Task positions
are `0..n-1` per stage. Clients send a target index (or omit it) and the server
clamps it into range, renumbers the affected stage(s) and returns the final
`position`.

**Why.** A sparse order would require gap strategies and make "the last stage"
ambiguous. Dense orders make the workflow rank and drag-and-drop deterministic:
the order is defined by `position`, with `id` as a tie-break for safety.

**Consequences.** Renumbering happens inside the write transaction. Stage
positions use a two-phase offset because `(board_id, position)` is unique; task
positions do not need it because the backend is the only writer and the
invariant is maintained by the renumber routine.

### D5. Boards and tasks are soft deleted

**Decision.** `DELETE /boards/{id}` and `DELETE /tasks/{id}` set `deleted_at`.
Every read filters `deleted_at IS NULL`. Stages are hard deleted, but only when
no task (live or deleted) and no movement reference them. Labels are hard
deleted and the action is recorded in the feed.

**Why.** Metrics and audit history must survive deletion. Soft delete keeps a
deleted task's movements and activity intact while removing it from the board,
the dashboard and every list. Blocking stage deletion when referenced protects
the same history.

**Consequences.** A deleted board hides its stages, tasks, labels and history;
the rows remain for audit. "Delete twice" is a `404`. There is no restore
endpoint in v1.

### D6. Reads are snapshots

**Decision.** `FindBoardDetail`, `LoadMetrics` and the history reads run in a
read-only transaction. A write in flight cannot make a response internally
inconsistent (for example, a task moved to a stage that is missing from the same
payload).

**Why.** The frontend renders each response as one screen. Consistency inside a
response matters more than absolute freshness, and MySQL's default snapshot
isolation gives it for free.

**Consequences.** A response may be slightly stale relative to commits that land
during the read, but it is always self-consistent.

### D7. History is append-only and separate from state

**Decision.** `task_movement` records transitions (task, actor, from, to, time).
`action_log` records board activity (created, updated, assigned, moved, deleted,
labels) with a JSON payload. Both are append-only and written in the same
transaction as the change.

**Why.** The current state and the story of how it got there are different
concerns. Keeping the log append-only makes cycle time auditable and lets the
activity feed outlive the rows it describes. No endpoint updates or deletes a
history entry.

**Consequences.** Cycle time is computed from movements, not from timestamps on
the task. A stage referenced by a movement cannot be deleted. Soft-deleted tasks
leave the feed visible but disappear from movement lists, which filter on live
tasks and live boards.

### D8. Persistence contracts are narrow, and users are a separate aggregate

**Decision.** The repository ports are split per aggregate part (board, stage,
task, label, priority, history, metrics), and `User` has its own package,
errors and contract. Use cases declare only the contracts they call.

**Why.** One large interface couples every use case to every operation, makes
fakes enormous and hides which aggregate a use case actually touches. The split
documents intent at the constructor signature. Users are not owned by boards;
making them a separate aggregate keeps the task payload small (assignee id and
name only) and keeps authentication concerns out of the board model.

**Consequences.** More constructor parameters in the composition root, but no
shared mutable "god repository" and no accidental password-hash exposure. The
MySQL package mirrors the split with one concrete type per contract.

### D9. Authentication without roles

**Decision.** Users register with a username, email and password (bcrypt hash).
Login returns a 24-hour HS256 JWT. Every route except health and the auth
endpoints requires a bearer token. All authenticated users can see and edit all
boards; there is no `403` and no per-board ownership.

**Why.** v1 is a shared team board. Granular RBAC was explicitly out of scope; a
half-implemented permission model would add complexity without a contract. The
token only establishes identity, which is enough for authorship in history and
assignment.

**Consequences.** Security relies on the JWT secret and the single allowed CORS
origin. Production refuses to start without a real secret. Revoking a single
session or restoring a password is not supported.

### D10. Real-time events are invalidations, not state

**Decision.** `GET /ws/boards/{id}` pushes small `{type, board_id}` frames when
a board changes. Clients use them to refetch `GET /boards/{id}`; the WebSocket
never carries the authoritative board state.

**Why.** Keeping state in one place (the REST snapshot) avoids a second
synchronization protocol with its own ordering and conflict rules. A dropped or
duplicated notification only causes a refetch, never divergence.

**Consequences.** The hub drops messages for slow clients instead of blocking
handlers. Correctness does not depend on delivery; polling or a manual refresh
still works.

---

## 4. Metrics model

The dashboard is computed per board from one snapshot
(`MetricsRepository.LoadMetrics`). All formulas live in
`internal/domain/board/metrics.go` (`BuildMetrics`) and are unit tested.

### 4.1 WIP status

For every stage, ordered by `position`:

| Condition | `wip_status` |
|---|---|
| `wip_limit = 0` | `unlimited` |
| `wip_limit > 0` and `task_count >= wip_limit` | `at_limit` |
| `wip_limit > 0` and `task_count < wip_limit` | `below_limit` |

`task_count` counts live tasks only. In normal operation a stage never exceeds
its limit: the API refuses the move or creation that would cross it, and refuses
lowering a limit below the current count. Only direct SQL fixtures (the
acceptance suite uses them to test the limit-lowering rule) can produce a higher
count.

### 4.2 Completion percentage

For each live task, with stage rank `r` (0-based index in workflow order) and
`n` stages:

```text
percentage = r / (n - 1) * 100        when n > 1
percentage = 100                      when n = 1
```

Rounded to two decimals. Four stages produce `0 / 33.33 / 66.67 / 100`.
`average_percentage` is the mean over all live tasks and `null` when the board
has no tasks. A board with no stages has no tasks and reports `null`.

### 4.3 Cycle time

**Definition.** A task's cycle time is the elapsed time between the first time it
**departed the first stage** and the most recent time it **entered the last
stage** (`MAX(position)`).

Only tasks **currently in the last stage** are in `cycle_time.tasks`. A task
that reached the last stage and later moved back out is not completed and is
absent from the list and the average.

Edge cases, all covered by tests:

| Situation | Result |
|---|---|
| Task moved through the workflow and is in the last stage | `hours` = last entry − first departure |
| Forward, back, forward again (detour) | Measures the whole trip, from first departure to latest entry |
| Task created directly in the last stage | No entry exists: `finished_at` = `created_at`, `hours` = 0 |
| Task entered the last stage but never sat in the first | No departure exists: `hours` = 0 |
| Movement history says it entered before departing | Elapsed is clamped to 0, never negative |
| No task currently in the last stage | `average_hours` = `null`, `tasks` = `[]` |
| Task soft deleted | Excluded; its movement rows remain but do not affect the dashboard |
| Task regressed out of the last stage | Removed from `completed_tasks`, `tasks` and the average |

`finished_at` is the most recent entry into the last stage (or `created_at` when
the task was born there). `average_hours` is the mean of the per-task values,
rounded to two decimals.

### 4.4 Why cycle time is not a stored field

Cycle time is a **query**, not an attribute. The database stores transitions
(with timestamps) and the current stage; the formula reduces them on read. This
follows directly from [D1](#d1-the-boards-current-state-is-the-source-of-truth):

- A stored `completed_at` would survive a regression and contradict the column.
- A stored `cycle_time` would have to be recomputed anyway when the task moves
  backward or forward again.
- The movement log is the durable, auditable source. If the definition of
  "finished" ever changes (for example, a team treats the penultimate stage as
  done), the change is a formula change, not a data migration.

The deliberate trade-off is that the dashboard does not answer "ever completed"
questions. Those are historical analytics and, if required, should be derived
from `task_movement` without adding mutable state to `task`.

---

## 5. Data model and persistence

Canonical schema: [`migrations/000001_init.up.sql`](migrations/000001_init.up.sql)
(golang-migrate format), reverted by `000001_init.down.sql`. The development
mirror is [`scripts/schema.sql`](scripts/schema.sql).

| Table | Purpose | Deletion |
|---|---|---|
| `board` | Project container, aggregate root | Soft (`deleted_at`) |
| `user` | Account and login identity | No API deletion |
| `stage` | Ordered workflow step, WIP limit | Hard, only when unreferenced |
| `priority` | Catalogue (`Baja`…`Crítica`) | Seeded, immutable |
| `task` | Unit of work inside a stage | Soft (`deleted_at`) |
| `label` | Board-scoped tag | Hard; the feed records it |
| `task_label` | Task ↔ label links | Cascades with either side |
| `task_movement` | Append-only transition log | Survives task deletion |
| `action_log` | Append-only board activity feed | Survives task deletion |

**Constraints that encode the rules**

- `task (stage_id, board_id)` references `stage (id, board_id)`: a task can never
  point at another board's stage, even if a client sends both ids.
- `stage (id, board_id)` is unique so that composite foreign key can exist.
- `stage (board_id, position)` is unique; stage renumbering uses a temporary
  offset to avoid colliding while positions change.
- `label (board_id, name)` is unique; names are case-insensitive under the
  database collation.
- `user_name` and `email` are unique.
- `label.color` has a `#RRGGBB` check constraint.
- `wip_limit` and `position` are unsigned; `wip_limit = 0` means unlimited.

**Schema changes.** Before the first deployment, edit the baseline migration
pair and mirror it in `scripts/schema.sql`, then run `./scripts/db-reset.sh`.
Versioned migrations resume before deployment, at which point the baseline is
frozen and new changes become `000002_*`, `000003_*`, and so on.

---

## 6. HTTP and real-time interface

[`docs/api.md`](docs/api.md) is the source of truth for requests, responses,
status codes and the error catalogue. The map:

```text
POST   /auth/register, /auth/login      GET /auth/me
GET    /users, /priorities
GET    /boards                          POST   /boards
GET    /boards/{id}                     PUT    /boards/{id}    DELETE /boards/{id}
POST   /boards/{id}/stages              PUT    /boards/{id}/stages/order
PUT    /stages/{id}                     DELETE /stages/{id}
POST   /stages/{id}/tasks
GET    /tasks/{id}                      PUT    /tasks/{id}     DELETE /tasks/{id}
POST   /tasks/{id}/move                 PUT    /tasks/{id}/labels
POST   /boards/{id}/labels              PUT    /labels/{id}    DELETE /labels/{id}
GET    /boards/{id}/movements           GET    /tasks/{id}/movements
GET    /boards/{id}/activity            GET    /boards/{id}/metrics
GET    /health                          GET    /health/db
GET    /ws/boards/{id}?token=<jwt>
```

**Error envelope.** Every failure returns
`{"error": {"code", "message", "details?"}}`. `code` is a stable English
identifier for programmatic handling; `message` is Spanish for humans. Failures
use `400`, `401`, `404`, `405`, `409` and `500`; there is no `403` because all
authenticated users share every board.

**Auth.** `Authorization: Bearer <token>` on every route except `/health`,
`/health/db`, `/auth/register` and `/auth/login`. WebSocket clients pass the
token as a query parameter because browsers cannot set headers on the upgrade.

**Real time.** The server pushes `{"type": "<action>", "board_id": <id>}` frames.
Clients refetch the board; see [D10](#d10-real-time-events-are-invalidations-not-state).

---

## 7. Project layout

```text
cmd/api/main.go                  composition root and HTTP server
internal/
  domain/
    board/                       Board, Stage, Task, Label, WipLimit, Priority
      move.go                    PlanMove domain service (WIP + ordering)
      metrics.go                 BuildMetrics and its read models
      repository.go              narrow persistence contracts
    user/                        User aggregate, errors and contract
  application/                   one use case per file
  infrastructure/
    persistence/mysql/           one concrete repository per contract
    config/                      environment configuration
    security/                    JWT and bcrypt adapters
  interfaces/http/
    router.go                    routes, middleware chain
    handlers/                    HTTP handlers, DTOs, error mapping
    ws.go                        WebSocket hub
migrations/                      canonical schema (golang-migrate)
scripts/
  schema.sql                     destructive development mirror
  seed.sql                       default demo data
  db-reset.sh                    applies schema + seed
  acceptance.sh                  black-box HTTP checks
  concurrency.sh                 parallel move/reorder/deadlock checks
frontend/                        vanilla JS SPA
docs/api.md                      REST contract
Dockerfile                       multi-stage Go build
docker-compose.yml               api + db + frontend
```

Dependencies point inward: `interfaces → application → domain ← infrastructure`.
The domain package has no imports outside the standard library and its sibling
`internal/domain/user`.

---

## 8. Running and configuration

### Requirements

- Docker Engine with the Compose plugin (`docker compose version`).
- Go 1.22+ to run the API outside its container or to run the unit tests.
- `curl` and `jq` for the acceptance and concurrency scripts.

### Start the stack

```sh
docker compose up --build
```

The first run builds the API image, creates the MySQL volume, applies
`scripts/schema.sql` and `scripts/seed.sql`, and serves:

- API: <http://localhost:8080>
- Frontend: <http://localhost:5173>

Useful probes:

```sh
curl http://localhost:8080/health      # liveness
curl http://localhost:8080/health/db   # readiness, pings MySQL
```

Run detached with `docker compose up -d --build`, follow logs with
`docker compose logs -f api`, stop with `docker compose down`.

### Default data

A fresh volume (or `./scripts/db-reset.sh`) is seeded with:

- user `root` / `root@kaboom.local`, password `kaboom123` (development only);
- board **Tablero de ejemplo** with `Backlog`, `En Progreso` (WIP limit 3) and
  `Hecho`;
- three tasks, one in each stage, all assigned to `root`.

`SEED=0 ./scripts/db-reset.sh` rebuilds the schema without that data.

### Configuration

Compose reads `.env` from the repository root. Copy `.env.example` to start:

```sh
cp .env.example .env
```

| Variable | Default | Effect |
|---|---|---|
| `APP_PORT` | `8080` | Host port for the API; listen port when running with `go run` |
| `APP_ENV` | `development` | `development` or `production`; production requires `JWT_SECRET` |
| `MYSQL_DATABASE` | `kanban` | Database created on first start |
| `MYSQL_USER` / `MYSQL_PASSWORD` | `kanban` | Application database credentials |
| `MYSQL_ROOT_PASSWORD` | `root` | Root password, also used by `db-reset.sh` |
| `MYSQL_PORT` | `3306` | Host port MySQL is published on |
| `FRONTEND_PORT` | `5173` | Host port the Nginx frontend container is published on |
| `CORS_ORIGIN` | `http://localhost:5173` | The only browser origin allowed to call the API |
| `JWT_SECRET` | *(dev fallback)* | HMAC key for signing JWTs; required in production |

The API container always listens on `8080`; `APP_PORT` only changes the host
side. A host-run API reads `APP_PORT` plus `DB_HOST`, `DB_PORT`, `DB_NAME`,
`DB_USER` and `DB_PASSWORD`.

### Run the API outside its container

```sh
docker compose up -d db
go run ./cmd/api
```

The defaults already point at `localhost:3306` with the `kanban` credentials.
Stop the containerised API first (`docker compose stop api`) so port 8080 is
free.

### Frontend

The SPA lives in `frontend/` and is served by Nginx on port 5173. To serve it by
hand while the API runs outside Docker:

```sh
cd frontend
python3 -m http.server 5173
```

`CORS_ORIGIN` must match the origin the browser uses.

---

## 9. Database lifecycle

```sh
./scripts/db-reset.sh           # schema + demo seed
SEED=0 ./scripts/db-reset.sh    # schema only
docker compose down -v          # wipe the volume; MySQL re-initialises on next up
```

Both reset paths are destructive: all data is lost. The volume is initialised
from `scripts/schema.sql` and `scripts/seed.sql` mounted into
`/docker-entrypoint-initdb.d`, so a fresh clone needs no manual SQL.

---

## 10. Testing and verification

| Layer | Tool | What it proves |
|---|---|---|
| Domain | `go test ./...` | Pure rules: WIP, positions, stage order, metrics, move planning |
| Static | `go vet ./...` | Suspicious constructs and type errors |
| API contract | `scripts/acceptance.sh` | Black-box HTTP behaviour against `docs/api.md` |
| Concurrency | `scripts/concurrency.sh` | WIP under parallel moves, dense positions, no deadlocks |
| Architecture | `acceptance.sh` layering section | Domain has no technical imports; application ignores interfaces |

### Unit tests

```sh
go test ./...
go test ./internal/domain/... -v
go test -cover ./internal/domain/...
```

The domain is pure, so these tests need no MySQL, no Docker and no HTTP. They
cover `WipLimit` boundaries, `ClampPosition`, `InsertAt`/`RemoveID`,
`ValidateStageOrder`, `BuildMetrics` (including every cycle-time edge case) and
`PlanMove` (WIP, limits, same-stage reorders, foreign stages, no mutation).

### Acceptance checks

```sh
./scripts/acceptance.sh                 # every section
./scripts/acceptance.sh boards          # one section
./scripts/acceptance.sh boards tasks    # several sections
SKIP_BUILD=1 ./scripts/acceptance.sh    # reuse the current API image
```

It rebuilds the API image, resets the schema without the demo seed, and prints
one `PASS`/`FAIL` line per assertion. Needs `curl`, `jq` and Docker; the layering
checks run only when `go` is installed.

### Concurrency checks

```sh
./scripts/concurrency.sh
MOVERS=24 WIP_LIMIT=5 ./scripts/concurrency.sh
```

It races `MOVERS` tasks into a stage with `WIP_LIMIT`, then fires parallel
same-stage reorders and crossing moves. It asserts the exact `200`/`409` split,
dense unique positions, intact movement rows and a healthy API after the storm.

The reset, acceptance and concurrency scripts are destructive and only meant for
the local stack. Exit code is non-zero when any check fails.
