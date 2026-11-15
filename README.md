# Kaboom Dashboard

SOME BASIC DEV RULES

- DO NOT commit directly to the main branch (unless you know what you're doing)
- Keep commit messages consistent. All lowercase, ENGLISH ONLY
- Communicate with the team before doing anything, don't be reckless

## Stack

- **Backend:** Go (REST API, DDD)
- **Database:** MySQL 8, rebuilt from `migrations/schema.sql` (versioned migrations before deployment)
- **Frontend:** React or something, idk
- **Containers:** Docker + docker-compose

## Project layout

```text
cmd/api/                 # entry point
internal/domain/         # entities, value objects, aggregate, repository contracts (no tech deps)
internal/application/    # use cases
internal/infrastructure/ # MySQL repositories, configuration
internal/interfaces/http/# router, handlers, DTOs
migrations/schema.sql    # development schema (drops and rebuilds everything)
migrations/archive/      # parked golang-migrate files
scripts/db-reset.sh      # re-applies the schema
docs/api.md              # REST contract (what the frontend sends and receives)
frontend/                # client application
```

Dependencies point inward: `interfaces` → `application` → `domain` ← `infrastructure`.

## Running

```sh
docker compose up --build
```

This starts MySQL, applies `migrations/schema.sql` the first time the volume is
created, and runs the API on <http://localhost:8080>.

Useful endpoints:

```sh
curl http://localhost:8080/health      # liveness
curl http://localhost:8080/health/db   # also pings MySQL
```

## Resetting the database

After editing `migrations/schema.sql`, rebuild the running database with:

```sh
./scripts/db-reset.sh
```

Or wipe the volume and let MySQL initialize again:

```sh
docker compose down -v
docker compose up -d
```

Both are destructive: all data is lost.

## Verifying the API

`docs/api.md` is the contract; `scripts/acceptance.sh` proves the running API
matches it. It rebuilds the API image, resets the database and runs black-box
HTTP checks, printing one `PASS`/`FAIL` line per assertion:

```sh
./scripts/acceptance.sh              # every section
./scripts/acceptance.sh boards       # a single section
```

It is destructive, like `db-reset.sh`, and only meant for the local stack. Exit
code is non-zero when any check fails.
