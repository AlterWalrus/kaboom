# System Design Context: KABOOM (Kanban Dashboard)

## 0. Rules for Backend
The frontend might operate under different rules and should be contained within its own folder and stack. These rules here will apply to the Go backend development.
- Everything must be in English. Anything the end-user will see **should** be in Spanish, but, internally, there must NOT be any mix of languages. English only. Including comments.
- No git commits by default unless asked to. Default workflow will involve a petition (or prompt) to ask for changes, and these, besides from complying with this document, must also be reviewed, edited (as needed), tested and then commited by the developer.
- Tests: the domain layer carries Go unit tests (`go test ./...`), because the course requires TDD evidence for pure business logic. There are no Go integration tests: the HTTP contract is verified black-box by `scripts/acceptance.sh`, and the locking behaviour by `scripts/concurrency.sh`. Every change must still be reviewed and tested by the developer before committing; agents only implement and offer advice, and the developer accepts or rejects anything.
- Verification before every commit: `go test ./...` and `go vet ./...`; then `scripts/acceptance.sh`, plus `scripts/concurrency.sh` whenever the move or locking path changed. Both scripts are derived from `docs/api.md`, need no Go knowledge to read, and rebuild/reset the local stack (destructive).
- KISS: the simplest thing that works wins. No speculative generality, no clever tricks, no extra layers or abstractions a feature does not actually need. When two designs both satisfy the contract, pick the one with less code and fewer moving parts.

## 1. System Overview
A web-based Kanban project management application designed to manage project lifecycles using boards, stages with Work-In-Progress (WIP) limits, workflow tasks, and a real-time metrics dashboard.

---

## 2. Functional Requirements (MoSCoW)

### MUST (Core MVP, bare minimum bruh)
- **Boards:** Create, list, update, and delete boards (projects).
- **Stages:** Belong to a board; defined by `stage_name`, `position` (unique per board), and `wip_limit`. Represent workflow stages (e.g., *Backlog → To Do → In Progress → Testing → Done*).
- **Tasks:** Create, update, delete, and **move** across stages. Attributes: `title`, `description`, `priority`, `assignee`, `created_at`, and `position`.
- **WIP Limit Enforcement (Core Business Rule):** The system **must prevent** moving a task into a target stage if that stage has already reached its `wip_limit` (return HTTP `409 Conflict`). Lowering a `wip_limit` below the number of tasks currently in the stage is rejected with the same `409 Conflict`.
- **Metrics Dashboard:** Per-board metrics including:
  - Task count per stage and **Current WIP vs. WIP Limit**.
  - **Cycle Time:** Elapsed time from when a task leaves the first stage until it reaches the last stage.
  - **Completion percentage:** 0-based rank of the task's stage divided by `stage_count - 1`.
  - Total tasks per stage.

### SHOULD (Secondary Features, we'll have this for sure)
- **Users & Assignment:** Basic authentication (email + username + password) and task assignment to specific users.
- **Movement History:** Audit log of task transitions between stages, including who moved the task, to accurately compute cycle time.
- **Labels/Tags:** Color-coded tags on tasks.
- **Activity Feed:** Board scoped action log (assignments, edits, deletions, moves).

### COULD (Future / Optional)
- **Real-time Updates:** Multi-user synchronization via WebSockets.
- **Advanced Charts:** Cumulative Flow Diagram (CFD) or burndown charts. (We can leave this feature for the end if we have enough time, we'll see tho)

### WON'T (Out of Scope)
- Native mobile apps, third-party integrations, granular role-based access control (RBAC). (Not a chance)

### Business rules worth remembering
- `wip_limit = 0` means **unlimited**. There is no way to express "zero tasks allowed".
- The WIP rule is decided in the domain (`WipLimit.AdmissionError` for entry, `PlanMove` for movement). The repository only locks, reads the snapshot and persists the decision.
- Boards and tasks use **soft delete** (`deleted_at`); deleting them keeps their history. Every read must filter `deleted_at IS NULL`.
- A stage can only be deleted when no task or movement references it, otherwise history would be lost.
- A task's `board_id` and `stage_id` must always agree; the database enforces it with a composite foreign key.
- The last stage of a board (`MAX(position)`) is what the frontend shows as *Done*; the backend sends the stage `position` and the team derives the rest.

---

## 3. Technical Stack
- **Backend / API:** Go (Golang) — RESTful API
- **Database:** MySQL 8
- **Database schema (pre-release):** The baseline lives in `migrations/000001_init.up.sql` and `migrations/000001_init.down.sql`, in golang-migrate format. `scripts/schema.sql` is the destructive development mirror: MySQL applies it when the data volume is created, and `scripts/db-reset.sh` re-applies it together with `scripts/seed.sql`, which inserts the default state. Schema changes go into the init pair and are mirrored in `schema.sql` until versioned migrations resume before the first deployment.
- **Frontend:** Framework-agnostic SPA or plain HTML/JS consuming the REST API.
- **Containerization:** Fully Dockerized (`Dockerfile` + `docker-compose.yml`).
- **Architecture:** Domain-Driven Design (DDD).

---

## 4. Architecture: Domain-Driven Design (DDD)

### Core Architectural Rule (Dependency Inversion)
Dependencies must strictly point **inward**:
`Interfaces` → `Application` → `Domain` ← `Infrastructure`
- The **Domain layer** is the core and **must have zero external/technical dependencies** (no MySQL, HTTP, or framework imports).

### Layer Responsibilities
1. **Domain Layer (`internal/domain`):**
   - **Entities:** Objects with distinct identities (`Board`, `Stage`, `Task`).
   - **Value Objects:** Immutable values without identity (`WipLimit`, `Priority`).
   - **Aggregates:** Cluster of entities treated as a single unit (`Board` as the aggregate root managing `Stage` and `Task`).
   - **Repository Interfaces:** Persistence contracts split per responsibility (`BoardRepository`, `StageRepository`, `TaskRepository`, `LabelRepository`, `PriorityRepository`, `HistoryRepository`, `MetricsRepository`) plus `user.Repository`. A use case receives only the contracts it actually calls, never one 30-method interface.
   - **Domain Services:** Business logic spanning multiple entities. `board.PlanMove` is the move policy: given the locked snapshot of both stages it decides whether the WIP rule allows the move, where the task lands and the resulting order of each stage. `WipLimit.AdmissionError` is the shared entry check for creation and movement. The repository keeps only the transactional shell (locks, reads, persists), so the rule is unit tested without a database.
2. **Application Layer (`internal/application`):**
   - **Use Cases:** Orchestrates domain objects to fulfill application flows (e.g., `CreateBoard`, `MoveTask`, `GetMetrics`). Contains no core business rules.
3. **Infrastructure Layer (`internal/infrastructure`):**
   - Technical implementations: MySQL 8 repository implementations, database connections, and environment configurations.
4. **Interfaces / Presentation Layer (`internal/interfaces/http`):**
   - Entry/exit points: HTTP handlers, REST routing, and JSON DTOs translating HTTP requests into Application use cases.

### Directory Structure (Go)
```text
kanban-dashboard/
├── cmd/
│   └── api/
│       └── main.go                 # Application entry point
├── internal/
│   ├── domain/                     # CORE (zero technical dependencies)
│   │   ├── board/
│   │   │   ├── board.go            # Board entity/aggregate root
│   │   │   ├── stage.go            # Stage entity (+ WipLimit value object)
│   │   │   ├── task.go             # Task entity (+ Priority value object)
│   │   │   ├── move.go             # PlanMove domain service (WIP + ordering)
│   │   │   ├── metrics.go          # BuildMetrics and its read models
│   │   │   └── repository.go       # persistence contracts, split per part
│   │   └── user/                   # user aggregate, errors and repository
│   │       ├── user.go
│   │       └── errors.go
│   ├── application/                # USE CASES
│   │   ├── create_board.go
│   │   ├── move_task.go
│   │   └── get_metrics.go
│   ├── infrastructure/             # TECHNICAL DETAILS
│   │   ├── persistence/mysql/
│   │   │   └── board_repository.go # MySQL 8 implementation of BoardRepository
│   │   └── config/
│   └── interfaces/http/            # ENTRYPOINT (REST API)
│       ├── handlers/
│       └── router.go
├── docs/
│   └── api.md                      # REST contract (source of truth for the frontend)
├── migrations/
│   ├── 000001_init.up.sql          # Baseline schema (golang-migrate)
│   └── 000001_init.down.sql        # Reverts the baseline
├── scripts/
│   ├── schema.sql                  # Development schema (destructive rebuild)
│   ├── seed.sql                    # Default data (root user, demo board)
│   ├── db-reset.sh                 # Applies schema.sql + seed.sql
│   ├── acceptance.sh               # Black-box HTTP checks
│   └── concurrency.sh              # Parallel moves, reorders and deadlock check
├── frontend/                       # Frontend client application
├── Dockerfile                      # Multi-stage Go backend build
├── docker-compose.yml              # Orchestrates api, db, (frontend)
└── README.md
```

---

## 5. Data Model (MySQL 8)

`migrations/000001_init.up.sql` is the source of truth; `scripts/schema.sql` mirrors it for the development stack.

- **`board`**: `id`, `board_name`, `description`, `created_at`, `updated_at`, `deleted_at` *(soft delete)*
- **`user`**: `id`, `user_name`, `email`, `password_hash`, `created_at`, `updated_at`
- **`stage`**: `id`, `board_id` (FK), `stage_name`, `position` *(unique per board)*, `wip_limit` *(0 = unlimited)*, `created_at`, `updated_at`
- **`priority`**: `id`, `priority_name` *(Spanish, user facing)*, `level` *(ordering, 1..4)*, `color`; seeded with `Baja`, `Media`, `Alta`, `Crítica`
- **`task`**: `id`, `board_id`, `stage_id` *(composite FK with `board_id`)*, `title`, `description`, `priority_id` (FK), `assignee_id` (FK, nullable), `position`, `created_at`, `updated_at`, `deleted_at` *(soft delete)*
- **`label`**: `id`, `board_id` (FK), `name` *(unique per board)*, `color` *(#RRGGBB)*
- **`task_label`**: `task_id`, `label_id` *(composite PK)*
- **`task_movement`**: `id`, `task_id` (FK), `user_id` (FK, nullable), `from_stage_id`, `to_stage_id`, `moved_at` *(cycle time and stage history)*
- **`action_log`**: `id`, `board_id` (FK), `task_id` (nullable), `user_id` (nullable), `action_type` (ENUM), `payload` (JSON), `created_at` *(board activity feed)*

---

## 6. REST API Specification

The full contract (request/response JSON, status codes, error catalogue and
metrics shape) lives in `docs/api.md`. That file is the source of truth for the
frontend; this list is only the map.

```http
POST   /auth/register               # {user_name,email,password} -> {token,user}
POST   /auth/login                  # {email,password} -> {token,user}
GET    /auth/me                     # current user
GET    /users                       # for assignment (never exposes password_hash)
GET    /priorities                  # priority catalogue

GET    /boards                      # summaries, newest first
POST   /boards                      # empty board, no default stages
GET    /boards/{id}                 # board + stages + tasks + labels (flat)
PUT    /boards/{id}                 # partial update
DELETE /boards/{id}                 # soft delete

POST   /boards/{id}/stages          # appends at MAX(position)+1
PUT    /boards/{id}/stages/order    # {stage_ids:[...]} batch reorder
PUT    /stages/{id}                 # 409 if lowering wip_limit below task count
DELETE /stages/{id}                 # 409 if tasks or movements reference it

POST   /boards/{id}/labels
PUT    /labels/{id}
DELETE /labels/{id}

POST   /stages/{id}/tasks           # 409 if the stage reached its WIP limit
GET    /tasks/{id}
PUT    /tasks/{id}                  # partial; stage changes rejected (use move)
POST   /tasks/{id}/move             # {stage_id, position?} -> 409 if WIP exceeded
PUT    /tasks/{id}/labels           # {label_ids:[...]} replace-all
DELETE /tasks/{id}                  # soft delete

GET    /boards/{id}/movements       # task transition history (audit log)
GET    /tasks/{id}/movements        # one task's transition history
GET    /boards/{id}/activity        # board scoped action feed

GET    /boards/{id}/metrics         # WIP status, cycle time, completion, counts

GET    /health                      # liveness probe (no auth)
GET    /health/db                   # readiness probe (no auth)
```

Rules the contract pins down: positions are dense (`0..n-1`), `PUT` is partial,
soft-deleted rows are invisible everywhere, and there is no `403` (all users share
every board).

---

## 7. Containerization & Deployment
- **Backend `Dockerfile`:** Must use a **multi-stage build** (compile the Go binary in a builder stage, copy binary to a minimal runtime image like `alpine` or `scratch`).
- **`docker-compose.yml` Services:**
  - `db`: `mysql:8` image with persistent volume, credentials from the environment, and `scripts/schema.sql` plus `scripts/seed.sql` mounted into `/docker-entrypoint-initdb.d` so a fresh volume is initialized automatically.
  - `api`: Go backend container; depends on `db`.
  - `frontend` *(optional)*: Serves the frontend application.
- **Schema changes:** edit `migrations/000001_init.up.sql` and `000001_init.down.sql`, mirror the change in `scripts/schema.sql`, then run `./scripts/db-reset.sh` (or `docker compose down -v` to wipe the volume).
- **Goal:** Running `docker-compose up` must bring up the entire functional stack with zero host dependencies.
