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

The full data model (spec §5-1) lives in `backend/db/migrations/00002`..`00008`. Every integrity rule has a test in `backend/internal/store/*_schema_test.go` and `integrity_triggers_test.go` that deliberately violates it and asserts the PostgreSQL SQLSTATE and constraint name, so constraint names are part of the contract: if you rename one, update its test. `backend/internal/database/migrations_test.go` checks the exact table list and that every migration rolls back and re-applies cleanly. Add a violation test next to any new constraint you introduce.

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

## Students, subjects and plans (counselor API)

All routes are under `/api/v1`, need the `cs_session` cookie (401 otherwise), send `Cache-Control: no-store` and, for everything except GET, an allowed `Origin` header. A resource owned by another counselor is a `404 not_found`, never a `403`. Dates are `YYYY-MM-DD` (Gregorian, years 2000-2100). List endpoints return objects (`{"students": [...]}`, `{"subjects": [...]}`, `{"plans": [...]}`), never a bare array or `null`.

| Area | Routes |
|---|---|
| Students | `GET/POST /students` (`?archived=true`), `GET/PATCH /students/:id`, `POST /students/:id/archive`, `POST /students/:id/pin`, `POST /students/:id/regenerate-token` |
| Subjects | `GET/POST /students/:id/subjects` (`?archived=true`; POST takes a JSON array, 1-50), `PATCH /subjects/:id`, `POST /subjects/:id/archive` |
| Plans | `GET/POST /students/:id/plans` (POST creates a draft), `GET/PATCH/DELETE /plans/:id`, `POST /plans/:id/approve`, `POST /plans/:id/cancel` |
| Tasks | `POST /plans/:id/tasks` (JSON array, 1-100, all-or-nothing in one transaction), `PATCH/DELETE /tasks/:id` |

**Students and subjects**
- `POST /students` returns `201` with `{"student", "pin", "access_token", "access_path"}`. The 4-digit PIN is shown **once** (only its bcrypt hash is stored); to choose a different PIN later use `POST /students/:id/pin`. `GET /students/:id` re-shows `access_token`/`access_path` (`/s/<token>`) so the link can be re-copied; the list never contains tokens. Students never expose `updated_at` (every PIN attempt changes it); `pin_locked_until` is present only while a lock is active.
- Subjects are archived, never deleted, and there is no unarchive endpoint, so an archived subject's name stays reserved for that student (creating or renaming another subject to it answers `409 subject_name_taken`). Archived students cannot receive subjects or plans (`409 student_archived`).

**Plans and tasks**
- Plan states: `draft -> active` (approve), `draft|active -> cancelled` (cancel), `active -> completed` (the complete endpoint arrives with the analysis in Phase 6). Only drafts can be deleted or have tasks created, edited or deleted (otherwise `409 plan_not_draft`); `PATCH` on a completed or cancelled plan is `409 plan_not_editable` and `cancel` on one is `409 plan_not_cancellable`. `PATCH /plans/:id` (dates) works on draft and active plans; on an active plan the range may not move so that an existing daily report falls outside it. A student has at most one draft and one active plan, and plan date ranges may not overlap.
- Task fields: `subject_id`, `title`, `task_type` (`study` or `test`), `target_value`, `unit` (`question` exactly for `test`, one of `page`/`session`/`chapter`/`item` for `study`), optional `weight` (integer, defaults to `1`). A missing or `null` `target_value` is treated as `0` and is reported as `must_be_positive`; a target that rounds to zero is rejected the same way. `source` is always `counselor` through the API.
- `POST /plans/:id/approve` needs at least one task. Its body is optional: absent, blank, `null` and `{}` all mean "do not replace". If the student already has an active plan it answers `409 active_plan_exists`; send `{"replace_active": true}` to complete the old plan and activate the draft in one transaction. **Caveat:** `replace_active` completes the old plan with its *original* `end_date`, so it only works when the draft starts after the old plan ends. An overlapping replacement answers `409 plan_overlap` and rolls everything back; cancel the old plan first, then approve. Approving a draft for an archived student answers `409 student_archived` (also with `replace_active`); cancel and delete still work for such plans.

**Errors** use the spec §3-3 envelope `{"error": {"code", "message", "details"}}`:
- `400 validation_failed` with `details.fields` (`{"<field>": "<reason>"}`; batch items are reported as `tasks[<index>].<field>`, `subjects[<index>].<field>`). Malformed JSON, a wrong type or a wrong-shaped body is also a 400.
- `413 payload_too_large` for bodies over 64 KiB.
- `409` with one of: `plan_not_draft`, `plan_not_cancellable`, `plan_not_editable`, `plan_empty`, `active_plan_exists`, `draft_plan_exists`, `plan_overlap`, `plan_referenced` (a plan that another plan builds on cannot be deleted: cancel it), `reports_outside_range`, `subject_name_taken`, `student_archived`.

## Student daily reporting (student API)

Three routes under `/api/v1/s/me`, all behind the student session: the `st_session` cookie from `POST /s/:access_token/verify-pin` (401 without a session, with an expired one, or when the student has been archived). Responses carry `Cache-Control: no-store`, and `PUT` needs an allowed `Origin` header like every other write. Nothing the client sends names a student or a plan: both come from the session, so another student's plan or task is simply "unknown" (a field error), never a 403.

| Route | Purpose |
|---|---|
| `GET /s/me/plan` | The student's active plan with each task's progress so far. |
| `GET /s/me/reports?from=&to=` | The student's reports, oldest first, each with its entries. `to` defaults to today and `from` to `to` minus `REPORT_BACKFILL_DAYS`; the range may span at most 366 days. Returns `{"reports": [...]}` (never `null`). |
| `PUT /s/me/reports/:date` | Create or replace the report of one day. Body: `{"note": "...", "entries": [...]}`; an absent body is an empty report. |

**Rules**
- The server decides what "today" is: the calendar date in `APP_TIMEZONE` (`Asia/Tehran`). The client never sends one; a day rolls over at Tehran midnight, not UTC midnight.
- A report may be written for a date from today minus `REPORT_BACKFILL_DAYS` (default 7) up to today. A later date is `in_the_future`, an earlier one `too_old`.
- Reports are written only against the student's **active** plan, and the date must lie inside the plan's `start_date`..`end_date` (`outside_plan_range`).
- `PUT` is a full replacement and idempotent: the entries sent become that day's entries, entries left out are deleted, and resending the same body leaves the same entries and totals (only `updated_at` moves). A task is never double counted.
- Each entry names a `task_id` of the active plan and carries the shape of its task type: a `study` task takes `amount` (a non-negative number with at most two decimals, up to 99,999,999.99), a `test` task takes all three of `correct`, `wrong` and `blank` (integers 0-1,000,000). Mixing the shapes, an empty entry, or the wrong shape for the task's type is rejected. At most 100 entries and a note of at most 2000 characters (the note is optional). Unknown JSON keys (for example `student_id`) are ignored.
- Body limits are those of the counselor API: a malformed body is `400 validation_failed` (`body: invalid_json`), a body over 64 KiB is `413 payload_too_large`.

**`GET /s/me/plan` response**
- `plan`: `id`, `start_date`, `end_date`, `activated_at`.
- `tasks[]`: `id`, `subject_id`, `subject_name`, `title`, `task_type`, `target_value`, `unit`, `weight`, `done_so_far`, and `correct_total` / `wrong_total` / `blank_total` (numbers for `test` tasks, `null` for `study` tasks). `done_so_far` is the **raw cumulative sum** of everything reported (study: the amounts; test: correct + wrong + blank). It is not capped at `target_value`, so it can exceed it; percentages and analysis are not computed here.
- `today`: the current Tehran date. `earliest_report_date` / `latest_report_date`: the dates a report may be written for right now (the plan range intersected with the backfill window); both are `null` when there is no reportable day, for example a plan that starts in the future.
- A student without an active plan gets `409 plan_not_active` from this route.

**`PUT /s/me/reports/:date` response, and the items of `GET /s/me/reports`** (the same shape): `plan_id`, `report_date` (`YYYY-MM-DD`), `note` (`null` when none), `entries[]` ordered by `task_id` (never `null`), `created_at`, `updated_at`.
- Each entry has `task_id`, `amount` (set for study entries), and `correct` / `wrong` / `blank` (set for test entries); the fields that do not apply to the entry's task type are `null`.

**Errors** use the same envelope as the counselor API:
- `400 validation_failed` with `details.fields`: `date` (`invalid_date`, `in_the_future`, `too_old`, `outside_plan_range`), `note` (`too_long`, `invalid`; a blank note is stored as none), `entries` (`too_many`), `entries[<i>].task_id` (`required`, `duplicate`, `unknown_task`), `entries[<i>].amount` (`invalid_number`: NaN, negative, more than two decimals or too large), `entries[<i>].correct|wrong|blank` (`required`, `invalid_count`), and `entries[<i>]` itself (`mixed_shape`, `empty_entry`, `shape_mismatch`). For the list: `from` / `to` (`invalid_date`, `after_to`, `range_too_large`). All input problems are reported together.
- `409 plan_not_active` (no active plan; only `GET /s/me/plan` and `PUT /s/me/reports/:date` return it, while `GET /s/me/reports` lists the student's reports across all their plans, completed or cancelled ones included, and needs no active plan) and `409 student_archived` (a `PUT` racing with the archiving of the student).

**Concurrency.** Every writer takes locks in the same order so that concurrent requests cannot deadlock: student row `FOR SHARE` -> plan -> task `FOR NO KEY UPDATE` -> subject `FOR SHARE`. A report takes the plan `FOR SHARE` *before* it compares the date with the plan range, so a concurrent change of the plan's dates or a cancel is either waited for or waits for the report, and a report can never land outside the range. (Within a report, its own row is locked after the plan and before any of its entries are written; the task row is locked `FOR SHARE` by the database trigger on each entry; reporting never locks subjects.)

The counselor's view of these reports (reading them, the analysis) arrives in Phase 6; there are no counselor-side report routes yet.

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
