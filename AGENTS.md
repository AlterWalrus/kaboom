# System Design Context: KABOOM (Kanban Dashboard)

## 0. Rules for Backend
The frontend might operate under different rules and should be contained within its own folder and stack. These rules here will apply to the Go backend development.
- Everything must be in English. Anything the end-user will see **should** be in Spanish, but, internally, there must NOT be any mix of languages. English only. Including comments.
- No git commits by default unless asked to. Default workflow will involve a petition (or prompt) to ask for changes, and these, besides from complying with this document, must also be reviewed, edited (as needed), tested and then commited by the developer.
- No tests. Every change before any commit must be reviewed and tested by the developer first. It is each dev responsability to verify the code they ask their agents to generate.
- Agents should only implement and offer advice. It is up to the developer to accept or not anything.

## 1. System Overview
A web-based Kanban project management application designed to manage project lifecycles using boards, columns with Work-In-Progress (WIP) limits, workflow cards, and a real-time metrics dashboard.

---

## 2. Functional Requirements (MoSCoW)

### MUST (Core MVP, bare minimum bruh)
- **Boards:** Create, list, update, and delete boards (projects).
- **Columns:** Belong to a board; defined by `name`, `position/order`, and `wip_limit`. Represent workflow stages (e.g., *Backlog → To Do → In Progress → Testing → Done*).
- **Cards:** Create, update, delete, and **move** across columns. Attributes: `title`, `description`, `priority`, `created_at`, and `position`.
- **WIP Limit Enforcement (Core Business Rule):** The system **must prevent** moving a card into a target column if that column has already reached its `wip_limit` (return HTTP `409 Conflict`).
- **Metrics Dashboard:** Per-board metrics including:
  - Card count per column and **Current WIP vs. WIP Limit**.
  - **Cycle Time:** Elapsed time from when a card enters the "In Progress" stage until it reaches "Done".
  - Total cards per status.

### SHOULD (Secondary Features, we'll have this for sure)
- **Users & Assignment:** Basic authentication and card assignment to specific users.
- **Movement History:** Audit log of card transitions between columns to accurately compute cycle time.
- **Labels/Tags:** Color-coded tags on cards.

### COULD (Future / Optional)
- **Real-time Updates:** Multi-user synchronization via WebSockets. (We are NOT doin' this)
- **Advanced Charts:** Cumulative Flow Diagram (CFD) or burndown charts. (We can leave this feature for the end if we have enough time, we'll see tho)

### WON'T (Out of Scope)
- Native mobile apps, third-party integrations, granular role-based access control (RBAC). (Not a chance)

---

## 3. Technical Stack
- **Backend / API:** Go (Golang) — RESTful API
- **Database:** MySQL 8
- **Database Migrations:** Versioned SQL migration files (e.g., `golang-migrate`). Never modify schemas manually.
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
   - **Entities:** Objects with distinct identities (`Board`, `Column`, `Card`).
   - **Value Objects:** Immutable values without identity (`WipLimit`, `Priority`).
   - **Aggregates:** Cluster of entities treated as a single unit (`Board` as the aggregate root managing `Column` and `Card`).
   - **Repository Interfaces:** Persistence contracts (e.g., `BoardRepository`) defined without implementation details.
   - **Domain Services:** Business logic spanning multiple entities (e.g., `MoveCard` validating WIP limits).
2. **Application Layer (`internal/application`):**
   - **Use Cases:** Orchestrates domain objects to fulfill application flows (e.g., `CreateBoard`, `MoveCard`, `GetMetrics`). Contains no core business rules.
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
│   │   │   ├── column.go           # Column entity (+ WipLimit value object)
│   │   │   ├── card.go             # Card entity
│   │   │   └── repository.go       # BoardRepository interface
│   │   └── service/
│   │       └── move_card.go        # Domain service (WIP limit validation)
│   ├── application/                # USE CASES
│   │   ├── create_board.go
│   │   ├── move_card.go
│   │   └── get_metrics.go
│   ├── infrastructure/             # TECHNICAL DETAILS
│   │   ├── persistence/mysql/
│   │   │   └── board_repository.go # MySQL 8 implementation of BoardRepository
│   │   └── config/
│   └── interfaces/http/            # ENTRYPOINT (REST API)
│       ├── handlers/
│       └── router.go
├── migrations/                     # Versioned SQL migrations
│   ├── 000001_init.up.sql
│   └── 000001_init.down.sql
├── frontend/                       # Frontend client application
├── Dockerfile                      # Multi-stage Go backend build
├── docker-compose.yml              # Orchestrates api, db, (migrate, frontend)
└── README.md
```

---

## 5. Data Model (MySQL 8)

All schemas must be generated via versioned migration files.

- **`boards`**: `id`, `name`, `description`, `created_at`
- **`columns`**: `id`, `board_id` (FK), `name`, `position`, `wip_limit`
- **`cards`**: `id`, `column_id` (FK), `title`, `description`, `priority`, `assignee`, `created_at`, `position`
- **`card_movements`**: `id`, `card_id` (FK), `from_column_id`, `to_column_id`, `moved_at` *(used for cycle time calculation)*
- **`users`** *(optional)*: `id`, `name`, `email`, `password_hash`

---

## 6. REST API Specification

```http
GET    /boards                 # List all boards
POST   /boards                 # Create a new board
GET    /boards/{id}            # Retrieve board with its columns and cards
PUT    /boards/{id}            # Update board details
DELETE /boards/{id}            # Delete a board

POST   /boards/{id}/columns    # Create a column (includes wip_limit)
PUT    /columns/{id}           # Update column details or wip_limit

POST   /columns/{id}/cards     # Create a card inside a column
PUT    /cards/{id}             # Update card details
POST   /cards/{id}/move        # Move card to target column (validates WIP; returns 409 Conflict if exceeded)
DELETE /cards/{id}             # Delete a card

GET    /boards/{id}/metrics    # Retrieve dashboard metrics (WIP status, cycle time, card counts)
```

---

## 7. Containerization & Deployment
- **Backend `Dockerfile`:** Must use a **multi-stage build** (compile the Go binary in a builder stage, copy binary to a minimal runtime image like `alpine` or `scratch`).
- **`docker-compose.yml` Services:**
  - `db`: `mysql:8` image with persistent volume and environment variables for credentials/database.
  - `api`: Go backend container; depends on `db`.
  - `migrate` *(optional)*: Runs database migrations on startup.
  - `frontend` *(optional)*: Serves the frontend application.
- **Goal:** Running `docker-compose up` must bring up the entire functional stack with zero host dependencies.