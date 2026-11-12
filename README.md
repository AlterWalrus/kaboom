# Kaboom Dashboard

SOME BASIC DEV RULES

- DO NOT commit directly to the main branch (unless you know what you're doing)
- Keep commit messages consistent. All lowercase, ENGLISH ONLY
- Communicate with the team before doing anything, don't be reckless

## Stack

- **Backend:** Go (REST API, DDD)
- **Database:** MySQL 8 with versioned SQL migrations
- **Frontend:** React or something, idk
- **Containers:** Docker + docker-compose

## Project layout

```text
cmd/api/                 # entry point
internal/domain/         # entities, value objects, aggregate, repository contracts (no tech deps)
internal/application/    # use cases
internal/infrastructure/ # MySQL repositories, configuration
internal/interfaces/http/# router, handlers, DTOs
migrations/              # versioned SQL migrations
frontend/                # client application
```

Dependencies point inward: `interfaces` → `application` → `domain` ← `infrastructure`.

## Running

```sh
docker compose up --build
```

This starts the database, applies the migrations and runs the API on
<http://localhost:8080>.
