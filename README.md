# Konkoor Exam Counselor Assistant

Design: `docs/superpowers/specs/2026-10-07-exam-counselor-assistant-design-v2.md`.
Delivery roadmap: `docs/superpowers/plans/2026-10-07-exam-counselor-assistant-roadmap.md`.

## Prerequisites

Docker with Compose v2 and git. No Go or Node installation is needed on the host.

## First run (development)

```bash
cp .env.example .env
docker compose -f docker-compose.dev.yml up --build
```

- Frontend (Vite HMR): http://localhost:5173
- Backend (air hot-reload): http://localhost:8080/api/v1/healthz
- Postgres: `localhost:5432` (credentials in `.env`)

Migrations in `backend/db/migrations/` run automatically when the backend starts.

Dev Postgres binds `127.0.0.1:5432`; stop any local Postgres first or the ports will clash.

## Stopping / resetting

```bash
docker compose -f docker-compose.dev.yml down      # stop, keep data
docker compose -f docker-compose.dev.yml down -v   # also wipe the dev database and caches
```

## Tests

```bash
# backend: unit + integration (needs the compose postgres; creates throwaway databases)
docker compose -f docker-compose.dev.yml run --rm backend go test ./... -count=1
# frontend
docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm test
```

Integration tests read `TEST_DATABASE_URL` and create/drop a fresh database per test (`internal/testdb`).

## Database workflow

```bash
# new migration (-s = sequential numbering, e.g. 00002_...; goose is pinned to the
# version in backend/go.mod because @latest needs a newer Go toolchain)
docker compose -f docker-compose.dev.yml run --rm --no-deps backend \
  go run github.com/pressly/goose/v3/cmd/goose@v3.27.0 -dir db/migrations -s create <name> sql
# regenerate sqlc code after changing migrations or db/queries
docker compose -f docker-compose.dev.yml run --rm --no-deps backend \
  go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.27.0 generate
```

Commit the regenerated `backend/internal/store/`; CI fails if it is stale.

### Schema and integrity tests

The full data model (spec §5-1) lives in `backend/db/migrations/00002`..`00006`. Every integrity rule has a test in `backend/internal/store/*_schema_test.go` and `integrity_triggers_test.go` that deliberately violates it and asserts the PostgreSQL SQLSTATE and constraint name, so constraint names are part of the contract: if you rename one, update its test. `backend/internal/database/migrations_test.go` checks the exact table list and that every migration rolls back and re-applies cleanly. Add a violation test next to any new constraint you introduce.

## Production-like stack

On the deployment host, create a production `.env` (never reuse the dev one; both compose files read `./.env`, so do not run the prod-like stack from a checkout whose `.env` you use for development). Starting from `.env.example`, change:

- a strong `POSTGRES_PASSWORD`, and the same password inside `DATABASE_URL`
- remove `TEST_DATABASE_URL`
- `SESSION_COOKIE_SECURE=true` once TLS is in place (Phase 10)

```bash
docker compose up -d --build --wait
bash scripts/smoke.sh
```

On Windows, `bash scripts/smoke.sh` needs Git Bash or WSL with curl.

TLS, backups, and the VPS deployment are covered in Phase 10.
