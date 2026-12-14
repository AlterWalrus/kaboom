# Kaboom Dashboard

SOME BASIC DEV RULES

- DO NOT commit directly to the main branch (unless you know what you're doing)
- Keep commit messages consistent. All lowercase, ENGLISH ONLY
- Communicate with the team before doing anything, don't be reckless

## Stack

- **Backend:** Go 1.22 (REST API, DDD)
- **Database:** MySQL 8; baseline in `migrations/000001_init.{up,down}.sql`, development rebuild in `scripts/schema.sql`
- **Frontend:** Vanilla JS (ES modules) SPA with Cassette Futurism design (`frontend/`)
- **Containers:** Docker + docker compose

## Project layout

```text
cmd/api/                 # entry point
internal/domain/         # entities, value objects, aggregates, domain services, persistence contracts
internal/application/    # use cases
internal/infrastructure/ # MySQL repositories, configuration
internal/interfaces/http/ # router, handlers, DTOs
migrations/000001_init.up.sql   # baseline schema (golang-migrate)
migrations/000001_init.down.sql # reverts the baseline
scripts/schema.sql       # destructive development rebuild (mirror of the baseline)
scripts/seed.sql         # default data: root user, demo board, three tasks
scripts/db-reset.sh      # applies schema.sql and seed.sql
scripts/acceptance.sh    # black-box checks against docs/api.md
scripts/concurrency.sh   # parallel move/reorder checks (WIP, positions, deadlocks)
docs/api.md              # REST contract (what the frontend sends and receives)
frontend/                # SPA (ES modules, Cassette Futurism UI)
.env.example             # compose settings you can copy to .env
```

Dependencies point inward: `interfaces` → `application` → `domain` ← `infrastructure`.

## Requirements

- Docker Engine with the Compose plugin (`docker compose version`)
- Go 1.22+ to run the API outside its container or to run the unit tests
- `curl` and `jq` for `scripts/acceptance.sh` and `scripts/concurrency.sh`

## Running

From the repository root:

```sh
docker compose up --build
```

The first run builds the API image, creates the MySQL volume and applies
`scripts/schema.sql` and `scripts/seed.sql`, then serves the API on
<http://localhost:8080>. Later runs reuse the volume; to pick up schema changes
see **Resetting the database** below.

Useful endpoints:

```sh
curl http://localhost:8080/health      # liveness
curl http://localhost:8080/health/db   # also pings MySQL
```

Run it in the background with `docker compose up -d --build`, follow the logs
with `docker compose logs -f api`, and stop everything with
`docker compose down`.

### Default data

A fresh database (first volume, or `./scripts/db-reset.sh`) is seeded with:

- user `root` / `root@kaboom.local`, password `kaboom123` (development only);
- board **Tablero de ejemplo** with the stages `Backlog`, `En Progreso` (WIP
  limit 3) and `Hecho`;
- three tasks, one in each stage, all assigned to `root`.

`SEED=0 ./scripts/db-reset.sh` rebuilds the schema without that data.

### Configuration

Compose reads a `.env` file from the repository root. To change the defaults:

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
| `CORS_ORIGIN` | `http://localhost:5173` | The only browser origin allowed to call the API |
| `JWT_SECRET` | *(dev fallback)* | HMAC key for signing JWTs; required in production |

The API container always listens on `8080`; `APP_PORT` only changes the host
side. When the API runs directly it reads `APP_PORT` as its listen port and
`DB_HOST`, `DB_PORT`, `DB_NAME`, `DB_USER`, `DB_PASSWORD`. If you change
`MYSQL_PORT`, set `DB_PORT` to the same value for a host-run API.

`JWT_SECRET` is left empty by default so `docker compose up` works out of the
box on localhost, and the API falls back to a built-in development key. Set
`APP_ENV=production` and the API refuses to start without a real `JWT_SECRET` —
this is the guard that keeps a known signing key from ever reaching a deployed
instance.

### Running the API outside its container

For backend work, keep MySQL in Docker and run the Go process on the host:

```sh
docker compose up -d db
go run ./cmd/api
```

The defaults already point at `localhost:3306` with the `kanban` credentials.
If the containerised API is still running, stop it first
(`docker compose stop api`) so port 8080 is free.

### Frontend

The SPA lives in `frontend/` and is served automatically by `docker compose up`
on <http://localhost:5173> (Nginx). When running the API outside Docker, serve
`frontend/` on `http://localhost:5173` (default `CORS_ORIGIN`):

```sh
cd frontend
python3 -m http.server 5173
```

`docs/api.md` is the contract and every endpoint in it is implemented. Every
route except `/health`, `/health/db`, `/auth/register` and `/auth/login`
requires an `Authorization: Bearer <token>` header.

## Resetting the database

Schema changes go into `migrations/000001_init.up.sql` and its matching
`000001_init.down.sql`, mirrored in `scripts/schema.sql` for the development
stack. After editing them, rebuild the running database with:

```sh
./scripts/db-reset.sh
```

It applies `scripts/schema.sql` and then `scripts/seed.sql`; `SEED=0` skips the
seed. To wipe the volume and let MySQL initialize again instead:

```sh
docker compose down -v
docker compose up -d
```

Both are destructive: all data is lost.

## Verifying the API

### Domain unit tests

The pure business rules are unit tested, without a database: `WipLimit`,
`ClampPosition`, `ValidateStageOrder`, `BuildMetrics` and the `PlanMove` move
policy (the WIP decision plus both resulting stage orders). Run them with:

```sh
go test ./...          # every package
go test ./internal/domain/... -v
```

The domain has no technical dependencies, so these tests need nothing else. The
test names read as the rules they protect, which is the TDD evidence for the
domain layer.

### Acceptance checks

`docs/api.md` is the contract; `scripts/acceptance.sh` proves the running API
matches it. It rebuilds the API image, resets the schema without the demo seed
(so its own fixtures start clean) and runs black-box HTTP checks, printing one
`PASS`/`FAIL` line per assertion. It needs `curl`, `jq` and Docker; the layering
checks run only when `go` is installed.

```sh
./scripts/acceptance.sh                 # every section
./scripts/acceptance.sh boards          # one section
./scripts/acceptance.sh boards tasks    # several sections
SKIP_BUILD=1 ./scripts/acceptance.sh    # reuse the current API image
```

It is destructive, like `db-reset.sh`, and only meant for the local stack. Exit
code is non-zero when any check fails.

### Concurrency checks

`scripts/concurrency.sh` proves the locking behaviour under real parallel HTTP
requests. It asserts that:

- many moves racing into a stage with `wip_limit = 3` produce exactly three
  `200`s and the rest `409`s, and the stage never exceeds its limit;
- concurrent same-stage reorders leave dense, unique positions and lose no task;
- crossing moves between two stages finish with no deadlock and keep the API
  healthy.

```sh
./scripts/concurrency.sh
MOVERS=24 WIP_LIMIT=5 ./scripts/concurrency.sh
```

It rebuilds the API image and resets the schema, just like the acceptance suite,
so it only runs against the local stack. Exit code is non-zero if any check
fails.
