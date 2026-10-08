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

The full data model (spec §5-1) lives in `backend/db/migrations/00002`..`00007`. Every integrity rule has a test in `backend/internal/store/*_schema_test.go` and `integrity_triggers_test.go` that deliberately violates it and asserts the PostgreSQL SQLSTATE and constraint name, so constraint names are part of the contract: if you rename one, update its test. `backend/internal/database/migrations_test.go` checks the exact table list and that every migration rolls back and re-applies cleanly. Add a violation test next to any new constraint you introduce.

## Authentication and access security

- **Create the counselor account** (there is no signup form). The password (10-72 bytes) is read from stdin so it never appears in `ps` or a compose file:

  ```bash
  printf '%s\n' 'a-long-password' | docker compose -f docker-compose.dev.yml run --rm -T backend \
    go run ./cmd/server create-counselor you@example.com "Your Name"
  # prod-like stack: ... docker compose exec -T backend /server create-counselor you@example.com "Your Name"
  ```

- **Sessions:** opaque 32-byte tokens in `HttpOnly; SameSite=Lax; Path=/` cookies (`cs_session` counselor, `st_session` student, 30 days; `Secure` follows `SESSION_COOKIE_SECURE`). Only the SHA-256 of a token is stored; logout deletes the row. Expired rows are purged hourly.
- **CSRF:** every request other than GET/HEAD/OPTIONS must carry an `Origin` header that matches the request host or `ALLOWED_ORIGINS`; a missing or `null` Origin is rejected with `403 origin_not_allowed`. Browsers do this automatically; scripts using curl must add `-H 'Origin: http://localhost:8080'`.
- **Client IP and `TRUSTED_PROXIES`:** the backend trusts `X-Forwarded-For` only from the IPs/CIDRs in `TRUSTED_PROXIES` (empty = trust nobody, and the server logs a warning at startup). Behind nginx you must list the nginx container's network. Two misconfigurations are dangerous: leaving it empty behind a proxy makes every client share the proxy's address, so the per-client limits (login 5/min, verify-pin 60/min) turn into a global lockout; listing `0.0.0.0/0` or `::/0` (also warned about at startup) lets any client spoof `X-Forwarded-For` and bypass them. The `.env.example` value covers the private Docker ranges for development; in production narrow it to the nginx subnet.
- **Student PIN:** 5 failed attempts lock a student for 15 minutes (stored in `students.failed_pin_attempts` / `pin_locked_until`, so it survives restarts). A counselor unlocks the student immediately by setting a new PIN (`POST /api/v1/students/:id/pin`) or by regenerating the link (`POST /api/v1/students/:id/regenerate-token`); both reset the counter and the lock and revoke the student's sessions. `verify-pin` is additionally limited to 10 requests/minute per access token regardless of IP, and 60 requests/minute per client address across all tokens.
- **Rate limits** (spec §7-5): login 5/minute per client and 10/hour per email (a successful login clears the email counter), `verify-pin` as above, 120/minute per authenticated session. They are held in memory, so they reset when the backend restarts (the PIN lockout does not).

## Production-like stack

On the deployment host, create a production `.env` (never reuse the dev one; both compose files read `./.env`, so do not run the prod-like stack from a checkout whose `.env` you use for development). Starting from `.env.example`, change:

- a strong `POSTGRES_PASSWORD`, and the same password inside `DATABASE_URL`
- remove `TEST_DATABASE_URL`
- `SESSION_COOKIE_SECURE=true` once TLS is in place (Phase 10)
- `TRUSTED_PROXIES` narrowed to the nginx subnet, and `ALLOWED_ORIGINS` without `http://localhost:5173` (see "Authentication and access security")

```bash
docker compose up -d --build --wait
bash scripts/smoke.sh
```

On Windows, `bash scripts/smoke.sh` needs Git Bash or WSL with curl.

TLS, backups, and the VPS deployment are covered in Phase 10.
