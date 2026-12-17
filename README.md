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
docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm run typecheck
docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm run lint
docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm run build
# a single file
docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm test -- src/lib/jalali.test.ts
```

Integration tests read `TEST_DATABASE_URL` and create/drop a fresh database per test (`internal/testdb`).

Frontend `npm run build` checks production sources with `tsconfig.build.json` before bundling. `npm run typecheck` continues to check the whole frontend, including tests and their helpers.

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

The full data model (spec §5-1) lives in `backend/db/migrations/00002`..`00009`. Every integrity rule has a test in `backend/internal/store/*_schema_test.go` and `integrity_triggers_test.go` that deliberately violates it and asserts the PostgreSQL SQLSTATE and constraint name, so constraint names are part of the contract: if you rename one, update its test. `backend/internal/database/migrations_test.go` checks the exact table list and that every migration rolls back and re-applies cleanly. Add a violation test next to any new constraint you introduce.

## Authentication and access security

- **Create the counselor account** (there is no signup form). The password (10-72 bytes) is read from stdin so it never appears in `ps` or a compose file:

  ```bash
  printf '%s\n' 'a-long-password' | docker compose -f docker-compose.dev.yml run --rm -T backend \
    go run ./cmd/server create-counselor you@example.com "Your Name"
  # production stack: ... docker compose exec -T backend /server create-counselor you@example.com "Your Name" (see "Production deployment")
  ```

- **Sessions:** opaque 32-byte tokens in `HttpOnly; SameSite=Lax; Path=/` cookies (`cs_session` counselor, `st_session` student, 30 days; `Secure` follows `SESSION_COOKIE_SECURE`). Only the SHA-256 of a token is stored; logout deletes the row. Expired rows are purged hourly.
- **CSRF:** every request other than GET/HEAD/OPTIONS must carry an `Origin` header that matches the request host or `ALLOWED_ORIGINS`; a missing or `null` Origin is rejected with `403 origin_not_allowed`. Browsers do this automatically; scripts using curl must add `-H 'Origin: http://localhost:8080'`.
- **Client IP and `TRUSTED_PROXIES`:** the backend trusts `X-Forwarded-For` only from the IPs/CIDRs in `TRUSTED_PROXIES` (empty = trust nobody, and the server logs a warning at startup). Behind nginx you must list the nginx container's network. Two misconfigurations are dangerous: leaving it empty behind a proxy makes every client share the proxy's address, so the per-client limits (login 5/min, verify-pin 60/min) turn into a global lockout; listing `0.0.0.0/0` or `::/0` (also warned about at startup) lets any client spoof `X-Forwarded-For` and bypass them. The default in the development part of `.env.example` covers the private Docker ranges; the production block sets exactly the nginx container (`172.31.250.10`, fixed in `docker-compose.yml`). With the real client address hidden by Docker's userland proxy (for example for IPv6 visitors when the domain has an AAAA record) the same lockout happens, see "Production deployment".
- **Student PIN:** 5 failed attempts lock a student for 15 minutes (stored in `students.failed_pin_attempts` / `pin_locked_until`, so it survives restarts). A counselor unlocks the student immediately by setting a new PIN (`POST /api/v1/students/:id/pin`) or by regenerating the link (`POST /api/v1/students/:id/regenerate-token`); both reset the counter and the lock and revoke the student's sessions. `verify-pin` is additionally limited to 10 requests/minute per access token regardless of IP, and 60 requests/minute per client address across all tokens.
- **The access token never reaches nginx logs or `Referer` headers:** the token is part of the URL path (`/s/<token>`), so every `/s/` location in `nginx/snippets/app-locations.conf` sets `access_log off` and `error_log ... crit` (nginx logs upstream and rate-limit errors above `crit` together with the request line, i.e. the token; at `crit` they are not printed), the server-level access log skips every `/s/` URI (`map $uri $edge_loggable` in `nginx/snippets/edge-limits.conf`, covering the error pages those locations hand off to), and the server sends `Referrer-Policy: no-referrer`. The backend logs only the route template. CI greps the nginx logs for a smoke token to prove it (see "Student web app").
- **Rate limits** (spec §7-5): login 5/minute per client and 10/hour per email (a successful login clears the email counter), `verify-pin` as above, 120/minute per authenticated session. They are held in memory, so they reset when the backend restarts (the PIN lockout does not).

## Students, subjects and plans (counselor API)

All routes are under `/api/v1`, need the `cs_session` cookie (401 otherwise), send `Cache-Control: no-store` and, for everything except GET, an allowed `Origin` header. A resource owned by another counselor is a `404 not_found`, never a `403`. Dates are `YYYY-MM-DD` (Gregorian, years 2000-2100). List endpoints return objects (`{"students": [...]}`, `{"subjects": [...]}`, `{"plans": [...]}`), never a bare array or `null`.

| Area | Routes |
|---|---|
| Students | `GET/POST /students` (`?archived=true`), `GET/PATCH /students/:id`, `POST /students/:id/archive`, `POST /students/:id/pin`, `POST /students/:id/regenerate-token` |
| Subjects | `GET/POST /students/:id/subjects` (`?archived=true`; POST takes a JSON array, 1-50), `PATCH /subjects/:id`, `POST /subjects/:id/archive` |
| Plans | `GET/POST /students/:id/plans` (POST creates a draft), `GET/PATCH/DELETE /plans/:id`, `POST /plans/:id/approve`, `POST /plans/:id/cancel`, `POST /plans/:id/complete`, `POST /plans/:id/generate-next`, `GET /plans/:id/reports` |
| Tasks | `POST /plans/:id/tasks` (JSON array, 1-100, all-or-nothing in one transaction), `PATCH/DELETE /tasks/:id` |

**Students and subjects**
- `POST /students` returns `201` with `{"student", "pin", "access_token", "access_path"}`. The 4-digit PIN is shown **once** (only its bcrypt hash is stored); to choose a different PIN later use `POST /students/:id/pin`. `GET /students/:id` re-shows `access_token`/`access_path` (`/s/<token>`) so the link can be re-copied; the list never contains tokens. Students never expose `updated_at` (every PIN attempt changes it); `pin_locked_until` is present only while a lock is active.
- Subjects are archived, never deleted, and there is no unarchive endpoint, so an archived subject's name stays reserved for that student (creating or renaming another subject to it answers `409 subject_name_taken`). Archived students cannot receive subjects or plans (`409 student_archived`).

**Plans and tasks**
- Plan states: `draft -> active` (approve), `draft|active -> cancelled` (cancel), `active -> completed` (`POST /plans/:id/complete`, below). Only drafts can be deleted (otherwise `409 plan_not_draft`); tasks can be created, edited and deleted on a draft **or an active** plan, while a completed or cancelled plan answers `409 plan_not_editable`. On an active plan a task that already has progress entries cannot be deleted or have its subject, type or unit changed (`409 task_has_reports`), and the last remaining task cannot be deleted (`409 last_active_task`); every task write locks the plan row `FOR UPDATE` first; `PATCH` on a completed or cancelled plan is `409 plan_not_editable` and `cancel` on one is `409 plan_not_cancellable`. `PATCH /plans/:id` (dates) works on draft and active plans; on an active plan the range may not move so that an existing daily report falls outside it. A student has at most one draft and one active plan, and plan date ranges may not overlap.
- Task fields: `subject_id`, `title`, `task_type` (`study` or `test`), `target_value`, `unit` (`question` exactly for `test`, one of `page`/`session`/`chapter`/`item` for `study`), optional `weight` (integer, defaults to `1`). A missing or `null` `target_value` is treated as `0` and is reported as `must_be_positive`; a target that rounds to zero is rejected the same way. `source` is always `counselor` through the API.
- `POST /plans/:id/approve` needs at least one task. Its body is optional: absent, blank, `null` and `{}` all mean "do not replace". If the student already has an active plan it answers `409 active_plan_exists`; send `{"replace_active": true}` to close the old plan and activate the draft in one transaction. An old plan that **has started** (today is on or after its `start_date`) is completed exactly like `POST /plans/:id/complete` (below, analysis included) at the cutoff `min(today, draft.start_date - 1)`: its `end_date` becomes `min(end_date, cutoff)`, so its range ends before the draft starts and the ranges never overlap. That answers `409 plan_overlap` only when the draft starts on or before the old plan's first day (cancel the old plan instead), and `409 reports_outside_range` when a report of the old plan is dated after the cutoff (a draft starting today or in the past); in both cases everything rolls back. An old plan that **has not started yet** never ran, so it is **cancelled**, not completed: no analysis is stored, its dates are kept, and any draft range is accepted (cancelled plans never count as overlapping). Approving a draft for an archived student answers `409 student_archived` (also with `replace_active`); cancel and delete still work for such plans.
- `POST /plans/:id/complete` (empty or absent body) closes an active plan and answers `200 {"plan", "analysis"}`: the plan with `status: "completed"` and the stored analysis (shape in "Analytics and dashboard"). The cutoff is **today in Tehran**: the plan's `end_date` becomes `min(end_date, today)`. A plan that is not active is `409 plan_not_active` with `details.status` (the current status); an active plan whose `start_date` is after today is `409 plan_not_started` (it never ran: cancel it instead). Completing the plan of an archived student is allowed. The analysis is computed and stored in the same transaction as the status change. Completion is final: no report can be written for the plan afterwards, including today's and, before the cutoff, yesterday's: completion closes the window at once, even before `REPORT_CUTOFF_HOUR` (the student's `PUT /s/me/reports/:date` answers `plan_not_active`).
- **`planned_end_date`** appears in every plan response and in the analysis. It is `null` unless the plan was closed before its planned last day; then it holds the original `end_date` while `end_date` holds the last day the plan really ran. It never changes afterwards. `plan_days` and `adherence_pct` count the actual run (`start_date`..`end_date`), so days that never happened are not held against the student; `completed_at` still records when the plan was closed.
- **Recommended flow: complete -> generate-next -> approve.** Close the finished plan, draft the follow-up with `generate-next`, adjust it, then approve it. No active plan is left at that point, so no `replace_active` is needed. `replace_active` remains for approving a draft over a still-running plan.
- `POST /plans/:id/generate-next` (no body) drafts the plan after the **completed** plan `:id` and answers `201` with the draft and its tasks (the `GET /plans/:id` shape) plus `"already_existed": false`. The draft has `previous_plan_id = :id`, starts at `max(previous end_date + 1, today)`, has the same length as the previous plan's actual run (its `end_date`, not `planned_end_date`), and copies the previous plan's tasks (`title`, `task_type`, `target_value`, `unit`, `weight`, `source: "counselor"`) except those of archived subjects. When every subject of the previous plan's tasks is archived the draft is still created and comes back `201` with an empty `tasks` list; add tasks before approving it (approve refuses an empty plan with `409 plan_empty`). It is idempotent (spec §8-6): if the student already has a draft, whatever created it, that draft comes back with `200` and `"already_existed": true` and nothing is written; two requests racing create exactly one draft. Refusals, in order: another counselor's plan `404`; a plan that is not completed `409 plan_not_completed` (`details.status`); an archived student `409 student_archived`; an existing draft `200` as above; a plan that is not the student's latest (an active or completed plan of the student ends after it) `409 plan_not_latest`. Targets are copied as they are; Phase 9 will replace them with AI suggestions behind the same endpoint.
- `GET /plans/:id` shows live progress on every task: `done_so_far` (raw sum: study amounts, or the attempted count of a test task), `progress_pct`, and for test tasks `attempted` and `score_pct` (`null` for study tasks, and `score_pct` is `null`, never `0`, when nothing was attempted). The numbers follow the formulas below.
- `GET /plans/:id/reports` returns `{"reports": [...]}`: every daily report of that plan, any plan status, oldest first, each with its entries in the same shape as the student's `GET /s/me/reports` items. The list is never `null`; a plan of another counselor is `404`.

**Errors** use the spec §3-3 envelope `{"error": {"code", "message", "details"}}`:
- `400 validation_failed` with `details.fields` (`{"<field>": "<reason>"}`; batch items are reported as `tasks[<index>].<field>`, `subjects[<index>].<field>`). Malformed JSON, a wrong type or a wrong-shaped body is also a 400.
- `413 payload_too_large` for bodies over 64 KiB.
- `409` with one of: `task_has_reports`, `last_active_task`, `plan_not_draft`, `plan_not_cancellable`, `plan_not_editable`, `plan_empty`, `active_plan_exists`, `draft_plan_exists`, `plan_overlap`, `plan_referenced` (a plan that another plan builds on cannot be deleted: cancel it), `reports_outside_range`, `plan_not_active` (complete: only an active plan can be completed; `details.status`), `plan_not_started` (complete: the plan starts after today), `plan_not_completed` (generate-next and the analysis read: the plan is not completed; `details.status`), `plan_not_latest` (generate-next: a later plan of the student exists), `subject_name_taken`, `student_archived`.

## Student daily reporting (student API)

Five routes under `/api/v1/s/me`, all behind the student session: the `st_session` cookie from `POST /s/:access_token/verify-pin` (401 without a session, with an expired one, or when the student has been archived). Responses carry `Cache-Control: no-store`, and `PUT` needs an allowed `Origin` header like every other write. Nothing the client sends names a student or a plan: both come from the session, so another student's plan or task is simply "unknown" (a field error), never a 403.

| Route | Purpose |
|---|---|
| `GET /s/me/plan` | The student's active plan with each task's progress so far (`done_so_far` and `progress_pct`). |
| `GET /s/me/reports?from=&to=` | The student's reports, oldest first, each with its entries. `to` defaults to today and `from` to `to` minus 7 days; the range may span at most 366 days. Returns `{"reports": [...]}` (never `null`). |
| `PUT /s/me/reports/:date` | Create or replace the report of one day. Body: `{"note": "...", "entries": [...]}`; an absent body is an empty report. |
| `GET /s/me/plans` | The student's previous plans, read-only: `{"plans": [...]}` (never `null`), newest first (`start_date`, then `id`, descending). |
| `GET /s/me/plans/:id` | One of those plans with its tasks and every report: `{"plan", "tasks", "reports"}`. |

**Rules**
- The server decides what "today" is: the calendar date in `APP_TIMEZONE` (`Asia/Tehran`). The client never sends one; a day rolls over at Tehran midnight, not UTC midnight.
- A report for day D can be written or replaced until `REPORT_CUTOFF_HOUR`:00 (default 10) Tehran time on D+1; `0` allows only today. So at 09:59:59 on D+1 day D is still writable and at 10:00:00 it is not. A later date than today is `in_the_future`, an earlier one than the window `too_old`. `REPORT_CUTOFF_HOUR` is an integer from 0 to 23; the old `REPORT_BACKFILL_DAYS` setting is removed and ignored if it is still set.
- Reports are written only against the student's **active** plan, and the date must lie inside the plan's `start_date`..`end_date` (`outside_plan_range`).
- `PUT` is a full replacement and idempotent: the entries sent become that day's entries, entries left out are deleted, and resending the same body leaves the same entries and totals (only `updated_at` moves). A task is never double counted.
- Each entry names a `task_id` of the active plan and carries the shape of its task type: a `study` task takes `amount` (a non-negative number with at most two decimals, up to 99,999,999.99), a `test` task takes all three of `correct`, `wrong` and `blank` (integers 0-1,000,000). Mixing the shapes, an empty entry, or the wrong shape for the task's type is rejected. At most 100 entries and a note of at most 2000 characters (the note is optional). Every entry also requires `minutes`, an integer 0-1440, and the minutes of one day's entries together may not exceed 1440 (`too_many_minutes`). Unknown JSON keys (for example `student_id`) are ignored.
- Body limits are those of the counselor API: a malformed body is `400 validation_failed` (`body: invalid_json`), a body over 64 KiB is `413 payload_too_large`.

**`GET /s/me/plan` response**
- `plan`: `id`, `start_date`, `end_date`, `activated_at`.
- `tasks[]`: `id`, `subject_id`, `subject_name`, `title`, `task_type`, `target_value`, `unit`, `weight`, `done_so_far`, and `correct_total` / `wrong_total` / `blank_total` (numbers for `test` tasks, `null` for `study` tasks), and `progress_pct`. `done_so_far` is the **raw cumulative sum** of everything reported (study: the amounts; test: correct + wrong + blank). It is not capped at `target_value`, so it can exceed it; `progress_pct` is `min(done_so_far / target_value, 1) x 100` rounded to 2 decimals, so it is capped at 100. The student view carries no score and no analysis.
- `today`: the current Tehran date. `earliest_report_date` / `latest_report_date`: the dates a report may be written for right now (the plan range intersected with the cutoff window: today, plus yesterday until `REPORT_CUTOFF_HOUR`); both are `null` when there is no reportable day, for example a plan that starts in the future.
- A student without an active plan gets `409 plan_not_active` from this route.

**`GET /s/me/plans` and `GET /s/me/plans/:id`** (read-only, plain reads, no locks)
- A plan is listed only if it was ever active (`activated_at` is set), so its `status` is `active`, `completed` or `cancelled`. Drafts, and plans cancelled while still drafts, never appear and are `404` on the detail route; so is another student's plan, a missing id or a non-numeric id (never `403`).
- Each plan item has `id`, `start_date`, `end_date`, `planned_end_date` (`null` unless the plan was completed early), `status`, `activated_at`, `completed_at` (both `null` when not set) and `current`, which is `true` only for the active plan.
- The detail's `tasks[]` have the shape of `GET /s/me/plan` with each task's cumulative `done_so_far`; `reports[]` are the plan's reports oldest first with their entries (same shape as `GET /s/me/reports`; legacy entries keep `minutes: null`). The detail never offers a way to write: reports are still only written against the active plan within the cutoff window.

**`PUT /s/me/reports/:date` response, and the items of `GET /s/me/reports`** (the same shape): `plan_id`, `report_date` (`YYYY-MM-DD`), `note` (`null` when none), `entries[]` ordered by `task_id` (never `null`), `created_at`, `updated_at`.
- Each entry has `task_id`, `amount` (set for study entries), and `correct` / `wrong` / `blank` (set for test entries); the fields that do not apply to the entry's task type are `null`. Every entry also carries `minutes`: the minutes studied, which is `null` only on entries recorded before this field existed ("not recorded", never 0).

**Errors** use the same envelope as the counselor API:
- `400 validation_failed` with `details.fields`: `date` (`invalid_date`, `in_the_future`, `too_old`, `outside_plan_range`), `note` (`too_long`, `invalid`; a blank note is stored as none), `entries` (`too_many`, `too_many_minutes`), `entries[<i>].task_id` (`required`, `duplicate`, `unknown_task`), `entries[<i>].amount` (`invalid_number`: NaN, negative, more than two decimals or too large), `entries[<i>].correct|wrong|blank` (`required`, `invalid_count`), `entries[<i>].minutes` (`required`, `invalid_minutes`), and `entries[<i>]` itself (`mixed_shape`, `empty_entry`, `shape_mismatch`). For the list: `from` / `to` (`invalid_date`, `after_to`, `range_too_large`). All input problems are reported together.
- `409 plan_not_active` (no active plan; only `GET /s/me/plan` and `PUT /s/me/reports/:date` return it, while `GET /s/me/reports` lists the student's reports across all their plans, completed or cancelled ones included, and needs no active plan) and `409 student_archived` (a `PUT` racing with the archiving of the student).

**Concurrency.** Every writer takes locks in the same order so that concurrent requests cannot deadlock: student row `FOR SHARE` -> plan -> task `FOR NO KEY UPDATE` -> subject `FOR SHARE`. A report takes the plan `FOR SHARE` *before* it compares the date with the plan range, so a concurrent change of the plan's dates or a cancel is either waited for or waits for the report, and a report can never land outside the range. (Within a report, its own row is locked after the plan and before any of its entries are written; the task row is locked `FOR SHARE` by the database trigger on each entry; reporting never locks subjects.)

The counselor reads these reports with `GET /plans/:id/reports` (see "Students, subjects and plans"); the analysis is described next.

## Nightly reporting and motivation (migrations 00012 and 00013)

Each day of an active plan can carry a **report obligation** (`report_obligations`, one per plan day, state `open`, `submitted`, `waived` or `cancelled`) with a deadline in Tehran time. Both the obligation `due_at` check and the date rules assume `Asia/Tehran`, so keep `APP_TIMEZONE` at that value. A counselor sets a per-student **reporting policy** (enabled flag, deadline as minutes after midnight, 1-1439, effective from a date); a student with an overdue open obligation is blocked from the other student routes (`409 report_required`) until the report is submitted or the counselor waives it. Specification: `docs/superpowers/specs/2026-12-13-nightly-report-accountability-design.md`.

Counselor routes (under `/api/v1`, the `cs_session` cookie, `no-store`, another counselor's data is `404`):

| Route | Purpose |
|---|---|
| `GET/PUT /students/:id/reporting-policy` | Read or change the student's policy. |
| `GET /students/:id/reporting-status` | The student's reporting state and obligations as the counselor sees them. |
| `POST /students/:id/reporting-waivers` | Waive one obligation; a non-blank reason (at most 1000 characters) is required. |
| `GET/PUT /plans/:id/reports/:date/review` | Read or write the counselor's reaction (`seen`, `encourage` or `discuss`) and a message of at most 1000 characters on one report. |
| `GET/PUT /plans/:id/explanation` | Read or write the counselor's plan explanation (1-2000 characters) shown to the student. |

Student routes (under `/api/v1/s/me`, the `st_session` cookie):

| Route | Purpose |
|---|---|
| `GET /reporting-status` | The student's own obligations; reachable even while reports are overdue. |
| `GET/PUT /report-obligations/:id` | Load and submit the nightly form of one obligation. |
| `GET /report-drafts`, `GET/PUT /report-drafts/:plan_id/:date` | Autosaved server-side draft of an unsent report; a plan that was never activated is `404`, like its detail route. |
| `GET /motivation`, `PUT /motivation/goal` | Points, badges and the weekly goal (1-7 reported days). `GET` is a pure read: a read-only `REPEATABLE READ` snapshot with no student lock and no write, so it never blocks report filing. A 15-minute job (`motivation.RunSettleLoop`, one transaction per student, `lock_timeout` 2 s, archived students skipped) persists the first-write-wins rows (closed-week snapshots, default goals, points, badges) with the same computation; stored rows win over recomputed ones. The default weekly goal is therefore pinned at the first job tick, not at the first read. |
| `GET /plans/:id/reports/:date/review`, `GET /plans/:id/explanation` | What the counselor wrote. |

Draft rules: a draft is optimistic-concurrency controlled (`revision`, `base_report_revision`, `task_revision`), its `data` may not exceed 60 KiB (a validation error `data`: `invalid`, because the request body limit is 64 KiB) and each value 16 KiB; the table allows 128 KiB of stored jsonb. A draft of a cancelled or completed plan, or of a waived or cancelled obligation, expires 7 days after that event; reads hide an expired draft and an hourly background job deletes it.

New `409` codes: `report_required` (finish the overdue reports first), `report_obligations_unresolved` (a plan cannot be completed or replaced while required reports are unsettled), `report_obligations_outside_range` (a date change would drop unsettled days), `report_finalized` (the report can no longer change), `report_tasks_changed` (the plan's tasks changed since the form was loaded), `report_changed` (the report was changed elsewhere), `report_form_updated` (use the nightly form for that day instead of `PUT /s/me/reports/:date`), `draft_changed` (the draft was saved from another device) and `plan_content_changed` (the plan changed since the explanation was written).

## Analytics and dashboard (counselor API)

Every number is computed in Go from the raw reports and pinned by tests; no LLM is involved (Phase 9 adds the AI notes on top of these numbers). The routes sit behind the counselor session like the rest of the counselor API (read-only apart from `POST /plans/:id/complete`; `no-store`); another counselor's data is `404`. The formulas are those of spec §6 (`docs/superpowers/specs/2026-10-07-exam-counselor-assistant-design-v2.md`), in one line each:

- **Golden rule (§6):** always sum raw data, never average percentages; weighted averages use `tasks.weight`.
- **Test task:** `attempted = correct + wrong + blank`. **Task progress:** `done_so_far = sum(amount)` (study) or `sum(attempted)` (test); `progress_pct = min(done_so_far / target_value, 1) x 100` (§6-1, §6-2).
- **Score:** `score_pct = (sum(correct) - sum(wrong) / 3) / sum(attempted) x 100`, `null` (never `0`) when `sum(attempted) = 0`, never clamped, so it can be negative (§6-2).
- **Completion:** subject `completion_pct = sum(weight x progress_pct) / sum(weight)` over the subject's tasks in the plan (§6-3); `overall_completion_pct` is the same over all tasks of the plan (§6-4).
- **Adherence:** `adherence_pct = reported_days / plan_days x 100`, where `plan_days = end_date - start_date + 1` and `reported_days` counts distinct report dates (§6-4). **A running plan (dashboard) divides by the days elapsed so far instead of `plan_days`:** `elapsed_days = min(today - start_date + 1, plan_days)`, otherwise every plan would be red on its second day. A plan that has not started has `adherence_pct: null`, `expected_pct: 0` and `status_color: null`.
- **Trend per subject (§6-5), from `score_pct` only:** compared with the student's latest *completed* plan (by `end_date`, not by `previous_plan_id`) that ended before this plan started and has a task of that subject: no such plan -> `baseline`; a score `null` or either side under `TREND_MIN_ATTEMPTED` attempted questions -> `insufficient_data`; delta above `+TREND_DELTA_THRESHOLD` -> `improving`, below `-TREND_DELTA_THRESHOLD` -> `declining`, else `stable`.
- **Priority per subject (§6-6), first match wins:** score under 25 -> `high`; completion under 70 and declining -> `high`; declining -> `medium`; completion under 70 -> `medium`; completion under 85 or `baseline_level = weak` -> `medium`; else `low`.
- **Status color (§6-7), `"green" | "yellow" | "red"`:** running plan: `ratio = overall_completion_pct / expected_pct` with `expected_pct = elapsed_days / plan_days x 100`; `ratio >= 0.90` green, `0.60..<0.90` yellow, lower red, and adherence under 50 is always red. The ratio is the exact quotient of the two displayed (rounded) numbers and is **not** rounded itself: `12.79` against `14.29` is `0.895`, yellow. Because `elapsed_days` includes today, the spec's formulas mean that on day 1 a student who has not reported yet has adherence `0` (red), and on day 2 a student who is on track with day 1's work but has not reported today shows red (overall is half of `expected_pct`) until today's report arrives. Completed plan: completion `>= 85` green, `60..<85` yellow, lower red (the adherence override belongs to running plans only).
- **Rounding:** values are computed in floating point from raw data and rounded **once** to 2 decimals (half away from zero) for output and storage. Every threshold decision (trend, priority, color) uses the rounded values, so a number shown never contradicts its label (the color compares the rounded overall and expected exactly, see above). The spec's §6-8 worked example reproduces exactly (completion `86.67`, score `50`, adherence `100`, trend `improving` against a previous score of `38`, priority `low`).
- **Tunables:** `TREND_MIN_ATTEMPTED` (default 20) and `TREND_DELTA_THRESHOLD` (default 10, in score points) in `.env`.

| Route | Answer |
|---|---|
| `GET /dashboard` | `{"today": "YYYY-MM-DD", "students": [card, ...]}` |
| `GET /plans/:id/analysis` | The analysis of a completed plan. |
| `GET /students/:id/subjects/:sid/history` | `{"subject_id", "subject_name", "points": [...]}` |
| `POST /plans/:id/complete` | `{"plan", "analysis"}` (see above). |
| `POST /plans/:id/generate-next` | The follow-up draft with its tasks and `already_existed` (see "Students, subjects and plans"). |
| `GET /plans/:id/reports` | `{"reports": [...]}`, the plan's daily reports (see "Students, subjects and plans"). |

**Dashboard.** One card per **non-archived** student of the counselor, ordered by name then id; an archived student never appears, even with a plan still active. A card has `student_id`, `name`, `track`, `grade`, `target_rank`, `exam_date`, `days_to_exam` (`exam_date - today`, `null` without an exam date, negative once the exam has passed) and `active_plan`, which is `null` when the student has no active plan (for example right after it was completed). A non-null `active_plan` has `plan_id`, `start_date`, `end_date`, `plan_days`, `elapsed_days`, `days_to_end` (`max(end_date - today, 0)`), `ready_to_close` (`today > end_date`, spec §9 step 7), `reported_days`, `last_report_date` (the latest report date up to today, `null` without reports), `overall_completion_pct`, `expected_pct`, `adherence_pct` and `status_color`. A student with a running plan and no report at all has `overall_completion_pct: 0` and `adherence_pct: 0` (red), not `null`.

**Analysis** (`GET /plans/:id/analysis`, and `analysis` in the completion answer): `plan_id`, `overall_completion_pct`, `adherence_pct`, `reported_days`, `plan_days`, `planned_end_date`, `status_color`, `ai_status`, `ai_summary`, `generated_at`, `regenerated_count`, `stored` and `subjects[]` (one per subject with a task in the plan, archived ones included, by subject id) with `subject_id`, `subject_name`, `baseline_level`, `completion_pct`, `score_pct`, `attempted_total`, `trend`, `priority` and `ai_notes`. It never contains the student's name. The analysis is stored once, at completion: a stored analysis has `"stored": true`, a non-null `generated_at` and an `ai_status` (`skipped` when AI is off, otherwise `ok`, `failed` or `pending`; see "AI (Phase 9)"); the AI text (`ai_summary`, and `ai_notes` per subject) is `null` until notes have been written (a failed regeneration keeps the previous text). A completed plan that has no stored analysis (it was closed by `replace_active` before Phase 6) is computed on the fly and returned with `"stored": false`, `ai_status: null` and `generated_at: null`. Such a plan also keeps its original `end_date` (the old `replace_active` did not truncate it), so its `plan_days` counts days that never ran and its `adherence_pct` is understated. A plan that is not completed answers `409 plan_not_completed` with `details.status`: live numbers of an active plan are on `GET /plans/:id` and the dashboard.

**Subject history.** `points[]` has one point per completed plan of the student that has a task of the subject, oldest `end_date` first: `plan_id`, `start_date`, `end_date`, `completion_pct`, `score_pct`, `attempted_total`. An archived subject keeps its history; a subject of another student is `404`.

**Concurrency.** `complete` takes only the plan row `FOR UPDATE`, while a report upsert holds the same row `FOR SHARE` (the global lock order is student -> plan -> report obligation -> report row -> task -> subject `FOR SHARE`; the student and subject locks are `FOR SHARE`, task edits take the plan `FOR UPDATE`). A report racing a completion is therefore either committed first and counted in the stored analysis, or it waits and is refused with `plan_not_active`; it is never lost silently, and a double-clicked complete stores exactly one analysis. `replace_active` locks the draft and then the old active plan, both `FOR UPDATE`; `generate-next` takes the student `FOR SHARE` and then the subjects `FOR SHARE`.

## Study statistics (student and counselor API)

Day, week and month study statistics (spec `docs/superpowers/specs/2026-11-23-study-time-charts-weekly-report-design.md` §6-4). Every number, including percentages, averages and subject shares, is computed by the server; the web app only displays them. Both routes are plain reads, `no-store`.

| Route | Who |
|---|---|
| `GET /api/v1/s/me/stats?scale=&date=` | The student, about themselves (the id comes from the session). |
| `GET /api/v1/students/:id/stats?scale=&date=` | The counselor, about one of their students. Another counselor's student, a missing id or a non-numeric id is `404 not_found`. An **archived** student stays readable by their counselor (read-only history), while the student's own session is already refused. |

**Parameters.** `scale` is `day`, `week` (default) or `month`; `date` is the anchor `YYYY-MM-DD` (default: today in `Asia/Tehran`). A week is Saturday..Friday and a month is the **Jalali** month containing the anchor (for example `2026-11-23` gives `2026-11-22..2026-12-21`, Azar 1405). Errors are `400 validation_failed` with `details.fields`: `scale: invalid_scale`, `date: invalid_date` (not a real date) or `date: in_the_future` (after today); several can appear at once.

**Answer.** `scale`, `from`, `to`, `today`, `plan_days`, `recorded_days`, `timed_days`, `total_minutes`, `avg_minutes`, `questions`, `score_pct`, `amounts[]` (`{unit, amount}` per study unit present, in the order `page, session, chapter, item`), `days[]` (one per date of the range: `date`, `status`, `minutes`, `questions`, `score_pct`), `subjects[]` (`subject_id`, `subject_name`, `minutes`, `share_pct`, `questions`, `score_pct`, `amounts`; by minutes, most first, subjects with `minutes: null` after the others, then subject id) and `entries[]` (that day's progress rows with `minutes`, by task id; filled only for `scale=day`, otherwise `[]`). Lists are never `null`.

- **Day statuses:** `future` (after today), `no_plan` (no active or completed plan covers the date), `recorded` (a report exists in such a plan) and `missing` (inside such a plan, not after today, no report). `plan_days = recorded + missing` is the denominator of "recorded days out of N"; days before the first plan or between two plans are `no_plan` and never count against the student.
- **Cancelled plans are excluded** (they may overlap real plans and would count dates twice); drafts never count either.
- **Known time and legacy rows:** a recorded day's time is known only if every progress row of that day has `minutes`; a report with a note and no entries is recorded with known time `0`. Rows recorded before study time existed have `minutes: null`: such a day is still `recorded` (its questions and amounts still count) but its `minutes` is `null` (a gap in charts) and it is left out of `total_minutes`, `avg_minutes` (`total_minutes / timed_days`) and subject minutes. Legacy `null` is never shown or summed as `0`. `total_minutes`, `avg_minutes` and every `share_pct` are `null` when no day of the range has known time (`share_pct` also when the known total is `0`). A subject's `minutes` is the sum over its known-time days only and is `null` (with `share_pct: null`) when none of its entries falls on a known-time day: its time is unknown, not `0`. Each `share_pct` is rounded on its own to 2 decimals, so the shares may add up to slightly more or less than 100 (for example three equal subjects show `33.33` each).
- **Score:** summed raw counts as in "Analytics and dashboard" (`null` when nothing was attempted, never `0`); percentages are never averaged. Values are rounded once to 2 decimals.

## Counselor web app

A Persian, right-to-left single-page app (React, TypeScript, Vite, TanStack Query, React Router) in `frontend/`. It is the counselor's side of the product; the student's side is described in "Student web app".

**Opening it.** Development: http://localhost:5173 (Vite proxies `/api/v1` to the backend). In development, login requires `ALLOWED_ORIGINS=http://localhost:5173` in `.env` (see `.env.example`): the Vite proxy rewrites the `Host` header but keeps `Origin`, so without it login fails with `403 origin_not_allowed`; when upgrading an older `.env`, copy the "Security (Phase 3)" block from `.env.example` into it. Production-like stack: http://localhost, or `https://<your domain>` with the TLS overlay (nginx serves the built app and proxies `/api`; see "Production deployment"). Log in with the account created by `create-counselor` (see "Authentication and access security"); there is no signup. Any URL below can be opened directly or reloaded: nginx falls back to the SPA shell (`scripts/smoke.sh` step 6 checks `/plans/1`). An unauthenticated visit lands on `/login` and returns to the requested page after signing in; the logout button in the header ends the session.

**Screens and routes**

| Route | Screen |
|---|---|
| `/login` | Email and password sign-in. |
| `/` | Dashboard: one card per active student, refreshed every minute (see below). |
| `/students` | Student list with an active/archived toggle (`?archived=1`). |
| `/students/new` | Create a student; the one-time link and PIN are shown right after (see below). |
| `/students/:studentId` | Profile editing, subjects (batch creation, rename, archive), the student's plans, access management (copy the access link, set or regenerate the PIN, regenerate the link) and archiving. |
| `/students/:studentId/subjects/:subjectId/history` | Score and completion trend of one subject across the student's completed plans (chart plus table). |
| `/plans/:planId` | Plan page: dates, tasks with live progress, and the lifecycle actions. A draft has the task editor (batch add, edit, delete), approve (with a replace-active confirmation when the student already has an active plan), cancel and delete; an active plan can be closed ("complete") or cancelled; a completed plan offers "generate next draft". |
| `/plans/:planId/analysis` | The stored analysis of a completed plan (summary, per-subject completion, score, trend and priority). |
| `/plans/:planId/reports` | The plan's days, newest first, with each daily report or "not reported". |
| anything else | A Persian "not found" page. |

**Conventions**
- Everything is Persian and right-to-left (`<html lang="fa" dir="rtl">`, logical CSS properties); the Vazirmatn font is bundled, nothing is loaded from a CDN.
- The API speaks Gregorian `YYYY-MM-DD`. The UI displays Jalali dates and Persian digits; dates are chosen with Jalali day/month/year selects, and typed numbers (targets, amounts) accept Persian, Arabic-Indic or Latin digits. The client converts at the edge, so what is sent to the API is always Gregorian.
- "Today" is the calendar date in `Asia/Tehran`, the same rule the backend uses. The dashboard shows the server's own `today`; other client-side "today" decisions use Tehran time, never the browser's zone.
- All numbers and colors come from the backend (spec §6); the frontend does not recompute any formula.

**Dashboard colors.** The chip on each card is the server's `status_color`, shown as text plus a tint: green «مطابق برنامه» (overall completion is at least 90% of the expected completion up to today), yellow «کمی عقب» (at least 60% of it), red «نیاز به توجه» (below that, or adherence under 50%; adherence is the share of elapsed days with a report). A plan that has not started shows «شروع نشده» with its start date, and a plan whose last day has passed shows «آمادهٔ بستن» linking to the plan page, together with the server's colour chip (when the server sends a colour). A student whose PIN is locked gets a «PIN قفل است» badge.

**Pending-today note.** The expected completion counts today as elapsed, so a student who has not yet reported today can look behind or red until the evening report arrives. When the latest report is not today's, the card shows «گزارش امروز هنوز ثبت نشده», and for a yellow or red card also a note that the color is recalculated after today's report. The color itself is never altered by the UI.

**Security notes**
- The session is only the server's `HttpOnly` `cs_session` cookie. The app stores nothing in `localStorage`, `sessionStorage` or any other web storage; on load it asks `GET /api/v1/auth/me`, and any `401` clears all cached data and sends the counselor to `/login`. `GET /auth/me` answers `{id, email, name, ai_enabled}`; `ai_enabled` is `true` only when `AI_API_KEY` is set, and when it is `false` the UI hides the AI-only controls (the «ساخت تحلیل کیفی» / «تلاش دوباره برای تحلیل کیفی» button on the analysis page, shown as «تحلیل کیفی خاموش است؛ سرویس هوش مصنوعی تنظیم نشده.») and drops the "up to 90 seconds" wording from the plan actions. After a sign-in the app reads this profile from `GET /auth/me` (the login reply carries no flag).
- A new student's PIN (and the PIN from "set a random PIN") is shown once in a dialog and kept only in memory; it cannot be retrieved afterwards, only replaced. The access link can be copied again from the student page.
- Every state-changing request carries the browser's `Origin` header, which the backend checks (see "CSRF" above).

**Frontend commands** (also in "Tests"): `npm test` (Vitest + Testing Library), `npm run typecheck`, `npm run lint` (Biome), `npm run build` (type check, then the production bundle in `frontend/dist`). CI runs all four after `npm ci`; the production nginx image runs `npm ci && npm run build`.

## Student web app

The student's side of the product: a Persian, right-to-left, mobile-first page for logging in with the PIN and filing the daily report. It lives in the same bundle as the counselor app (`frontend/src/student/`) and talks to the student API (see "Student daily reporting (student API)").

**The link.** The counselor copies the student's link from the student page ("Access" section, «کپی پیوند») and sends it; it looks like `http://<host>/s/<token>` (43 characters of base64url). Opening it shows the PIN page. Behind nginx any single path segment of up to 128 URL-safe characters under `/s/` serves the SPA, so a mistyped or truncated link (for example one cut short by a messenger) shows the app's own invalid-link state instead of a raw JSON 404 (see "Path scheme and why"); `POST /s/logout` and `POST /s/<token>/verify-pin` still reach the backend.

**PIN and lock.** The student types the 4-digit PIN (Latin, Persian or Arabic-Indic digits are accepted; the field is cleared after every attempt). After 5 wrong PINs the backend locks the student for 15 minutes: the page shows the lock message with a countdown (from the server's `retry_after_seconds`) and the button stays disabled until it ends. The lock is the server's and survives a reload (the countdown is not remembered, the next attempt is answered `429` again). The counselor lifts a lock at once by setting a new PIN or creating a new link on the student page (the dashboard and the student page show a «PIN قفل است» badge while a lock is active). If the browser already holds a student session, the PIN page offers «ادامه» to `/me` above the form instead of forwarding automatically (a shared phone may hold another student's session).

**Pages**

| Route | Screen |
|---|---|
| `/s/<token>` | The PIN page. The only SPA path under `/s/`. |
| `/me` | The plan's Jalali date range, the server's today, one row per reportable day (newest first) marked «ثبت شده» or «ثبت نشده» with a link to its form, and a progress card per task (the API's `progress_pct`, `done_so_far` of the target, and correct/wrong/blank totals for test tasks). A plan that has not started, one whose reporting window has closed, and a student without an active plan each get an explanatory message instead of the day list. «خروج» in the header ends the session. |
| `/me/report/<date>` | The form of one day (`<date>` is Gregorian `YYYY-MM-DD`), reached from the day list. |

**Reporting rules as the student sees them**
- "Today" and the list of reportable days come from `GET /s/me/plan` (`today`, `earliest_report_date`..`latest_report_date`), never from the phone's clock: today, plus yesterday until `REPORT_CUTOFF_HOUR`:00 Tehran time (default 10), limited to the plan's date range. A day outside that window has no form ("a report cannot be filed for this day").
- Each task has its own inputs: an amount for a study task, correct / wrong / blank for a test task. **An empty field means "not reported for this task"** (no entry is sent); **`0` means "reported zero"**. A test task needs all three counts or none. A study amount takes at most two decimals; thousands separators (`,` `٬` `،`) are rejected rather than silently dropped. An optional note holds up to 2000 characters.
- Saving with no entries and no note asks for confirmation first («ثبت روز بدون مطالعه»); confirming files an empty report, so the day counts as reported.
- Editing a day replaces it: the form is prefilled from the stored report, and saving sends the whole day again. Clearing a value removes that task's entry, but the day stays «ثبت شده». After a successful save the app returns to `/me` with a confirmation and refreshed numbers.
- Progress, `done_so_far` and the totals are shown exactly as the API returns them; the student view has no score and no analysis.

**Path scheme and why**
- nginx proxies `/s/` to the backend, but the access link `/s/<token>` must serve the app. `nginx/snippets/app-locations.conf` therefore has a regex location `^/s/(?!logout/?$)[A-Za-z0-9_-]{1,128}/?$` that serves `index.html` (a mistyped or truncated link shows the app's invalid-link state, not a JSON 404); a regex location wins over the `/s/` prefix location, and it cannot shadow a backend route (`/s/logout` and `/s/<token>/verify-pin` do not match). Every page after the PIN lives under `/me`, which the normal SPA fallback already serves; after a successful PIN the app replaces `/s/<token>` with `/me`, so the token leaves the address bar and the history.
- The token is kept only in React state (the student session provider); the PIN only in the input's state. Nothing is written to `localStorage`, `sessionStorage` or a query string; the session is the httpOnly `st_session` cookie. A `401` while the token is still known (the link was opened in this tab) returns to the PIN page; after a reload of `/me` the token is gone, so an expired session shows a "session ended, open the link your counselor sent again" page. With a 30-day session this is rare.
- `src/RootSwitch.tsx` (`src/App.tsx` only wraps it in the `BrowserRouter`) loads either the counselor or the student app (both `React.lazy`) from one `index.html`, so the plan editor never loads on a student's phone and the student code never loads for the counselor.
- Vite dev server (`frontend/vite.config.ts`): `/api/v1` and the two student endpoints `^/s/[^/]+/verify-pin$` and `^/s/logout$` are proxied to the backend; `GET /s/<token>` falls through to the SPA fallback exactly as in nginx. As for the counselor app, development login needs `ALLOWED_ORIGINS=http://localhost:5173`.

**Checks.** `scripts/smoke.sh` steps 7-9 and 12 cover the nginx side of the student app: (7) `/s/<43-char token>` serves the RTL shell with `Referrer-Policy: no-referrer`, (8) `/me` serves the shell, (9) `POST /s/<token>/verify-pin` still reaches the backend (`invalid_credentials` for an unknown token), (12) a mistyped `/s/abc` serves the shell while `POST /s/logout` is answered by the backend (204). The `compose-smoke` CI job runs, in this order, `scripts/e2e-run.sh`, `scripts/check-logs.sh --self-test`, `scripts/check-logs.sh --secret-file`, `scripts/smoke.sh` and `scripts/backup-drill.sh`, and then greps the **nginx and backend** logs (`docker compose logs nginx`, `docker compose logs backend`) for the smoke's tokens, failing if one appears. `scripts/check-logs.sh` is the full audit: it checks the backend (stdout and stderr), nginx and backup logs for the real student token and PIN of the end-to-end run, for any `/s/<token>`-shaped string and for `pin` values, and that every line is structured JSON (see "End-to-end smoke and log audit"). To run the token check by hand: `docker compose logs nginx backend | grep -c "$(printf 'k%.0s' $(seq 43))"` must print `0`.

## AI (Phase 9)

The numbers are always computed in Go (see "Analytics and dashboard"); the model only words them, sizes a few targets inside clamps, and writes the intro and closing of the Copy Message. Every AI feature has a deterministic fallback, so the product works with the AI switched off.

**Configuration** (`.env`, read by the backend only; the key never reaches the frontend):

| Variable | Default | Meaning |
|---|---|---|
| `AI_API_KEY` | empty | Empty = AI disabled (the server starts with a warning and uses the fallbacks below). |
| `AI_BASE_URL` | `https://api.openai.com/v1` | An OpenAI-compatible `/v1` base; the backend calls `POST <base>/chat/completions` with `response_format: json_schema` (`strict: true`) and reads `usage`. Must be an `http(s)` URL; plain `http` to a non-local host only logs a warning. |
| `AI_MODEL` | `gpt-4.1-mini` | Model name sent to the provider and recorded in `ai_generations`. |
| `AI_TIMEOUT_SECONDS` | `90` | One bound for a whole provider call, retry included (at most 3600). nginx allows 120 s on `/api/v1/plans/`, so keep it at 110 or less (a larger value logs a startup warning). |

**Flows and routes** (all counselor-only, `no-store`; another counselor's plan is `404`):

| Route | What the AI does | Answers |
|---|---|---|
| `POST /plans/:id/complete` | After the completion commit, writes `ai_summary` and per-subject `ai_notes` of the stored analysis. | Always `200` `{plan, analysis}`: the numeric analysis is already stored, a provider problem never undoes the completion. `analysis.ai_status` is `pending` (stored, notes not finished), `ok`, `failed` or `skipped` (AI disabled, or the plan was closed by `replace_active`). |
| `POST /plans/:id/analysis/regenerate-notes` | Rewrites the notes of a completed plan's stored analysis. | `200` with the analysis (`ai_status` `failed` keeps the old text); `404`; `409 plan_not_completed` (with `details.status`); `409 analysis_not_stored` (a plan closed before analyses were stored); `503 ai_not_configured`; `429` + `Retry-After`. |
| `POST /plans/:id/generate-next` | Suggests targets for the copied tasks of the next draft (never adds a task, never approves). The draft is sized by the previous plan's planned length. | `201` new draft, or `200` with `already_existed: true` (no provider call). The new field `ai_status` is `ok`, `failed` or `skipped` (`null` when the draft already existed); a task sized by the AI has `source: "ai"`, the others keep their copied target and `source: "counselor"`. `409 plan_not_completed` / `plan_not_latest` / `student_archived`; `429` + `Retry-After`. |
| `GET /plans/:id/copy-message` | Writes the intro and closing; the task list is built in Go. | `200` `{plan_id, message, source}` with `source` `ai` or `template`; `409 plan_not_active` with `details.status`. Never `429` and never an AI error: a provider failure or a used-up budget gives the template. Built on every call, never stored. |

**Limits** (in memory, per counselor, rolling hour; they reset when the backend restarts): `generate-next` 10/hour and `regenerate-notes` 10/hour, both answered `429 rate_limited` with `Retry-After`; Copy Message 30 provider attempts/hour, then the template. Generated text is length-bounded (`max_tokens` 400 notes, 2000 next-plan targets, 300 message) and an AI target is rounded and clamped between a per-unit floor and 1.5 times the previous target, never above a per-unit maximum.

**Fallbacks**

| Situation | Complete | Generate next | Copy Message | Regenerate notes |
|---|---|---|---|---|
| `AI_API_KEY` empty | analysis stored, `ai_status: "skipped"` | previous targets copied, `ai_status: "skipped"` | template, `source: "template"` | `503 ai_not_configured` |
| Timeout, provider error or unusable/invalid output | numbers stored, `ai_status: "failed"` | previous targets copied, `ai_status: "failed"` | template | `200`, `ai_status: "failed"`, old notes kept |
| Budget or rate limit used up | n/a | `429` | template | `429` |

Each provider call is recorded in `ai_generations` (purpose, model, token counts, status `ok`/`failed`/`timeout`, a short error class). No database transaction is open while the provider is called. The graceful shutdown drains in-flight requests for `min(AI_TIMEOUT_SECONDS + 10 s, 115 s)` (never less than 10 s; the `shutting down` log line carries the value as `drain`, in nanoseconds), and the production compose file gives the backend and nginx `stop_grace_period: 120s`, so a redeploy or `docker compose restart backend` lets a running LLM call finish. Only a stop that exceeds the grace period (or a crash) can cut a call; the numeric analysis is already stored then, so regenerate the notes.

**Privacy.** Sent to the provider: track, grade, target rank, days to the exam, the per-subject numbers (subject name, baseline level, completion, score, attempted count, trend, priority, the previous targets), the student's report notes after name redaction (inside a delimited block the prompt treats as data) and, for the Copy Message only, the Jalali dates, the number of days and the task lines (subject, title after redaction, type, unit, target). Never sent: the student's name, the access token, the PIN, any id other than subject and task ids, and any counselor data. Redaction replaces every name part of three or more letters in the free text with «دانش‌آموز»; a short nickname that is not a part of the registered name is not caught, so counselors should know that notes written by a student reach the provider. Prompts, model replies and request bodies are never logged; the logs and `ai_generations.error` hold only a short class such as `timeout` or `invalid_output`.

**Monthly cost** (run against the database, for example `docker compose exec postgres psql -U app konkoor`):

```sql
SELECT date_trunc('month', created_at) AS month, purpose, model, status,
       count(*) AS calls, sum(prompt_tokens) AS prompt_tokens, sum(completion_tokens) AS completion_tokens
FROM ai_generations GROUP BY 1, 2, 3, 4 ORDER BY 1 DESC, 2;
```

**Testing against a local fake.** The automated tests never call a real provider: `backend/internal/ai/aitest` is an in-process OpenAI-compatible server, and `TestE2E_FakeAIWorkflow` (`backend/cmd/server/e2e_ai_test.go`) drives complete, regenerate-notes, generate-next and Copy Message through the real router against it (`docker compose -f docker-compose.dev.yml run --rm backend go test ./cmd/server -run TestE2E_FakeAIWorkflow -count=1`). To try the UI by hand, run any server that answers `POST /v1/chat/completions` with a `choices[0].message.content` JSON string and a `usage` object, set `AI_API_KEY=anything` and `AI_BASE_URL=http://host:port/v1` in `.env` (from the backend container the host is `host.docker.internal`)<sup>1</sup> and restart the backend; the non-local `http` warning at startup is expected for such a fake.

<sup>1</sup> Docker Desktop (Windows, macOS) resolves `host.docker.internal` by itself. On Linux Docker Engine it needs `extra_hosts: ["host.docker.internal:host-gateway"]` on the backend service; `docker-compose.dev.yml` carries that line.

**Phase 10 blocker: provider and VPS location.** The VPS location and the AI provider are still undecided (spec §8-8), and OpenAI is blocked from an Iranian VPS. Options: a VPS outside Iran, an OpenAI-compatible intermediary, or an egress proxy in front of `AI_BASE_URL`. Whatever is chosen must accept `response_format: json_schema` with `strict: true` and return `usage` (otherwise calls fail or the token counts in `ai_generations` stay empty and the cost query is blind). Until then production runs with an empty `AI_API_KEY`, which is a supported mode: `GET /auth/me` answers `ai_enabled: false` and the UI hides the AI controls (see "Counselor web app"). The roadmap's Phase 10 milestone carries the same item.

**Gateway errors.** If the backend is down or too slow, nginx itself answers `/api/v1/` with the JSON envelope (`502 backend_unavailable`, `504 gateway_timeout`) instead of its HTML page; the backend's own error responses (including `503 ai_not_configured`) pass through untouched. The `compose-smoke` CI job stops the backend and checks the `502` JSON on `/api/v1/healthz`.

## Production deployment

The production stack is `docker-compose.yml` (compose project `konkoor-prod`) plus the TLS overlay `docker-compose.tls.yml`:

| Service | What it is |
|---|---|
| `nginx` | The only public service: HTTP on `${HTTP_PORT:-80}`, plus port 443 with the TLS overlay. Serves the built frontend, proxies `/api/v1/` and `/s/` to the backend, terminates TLS, adds the security headers and the edge rate limits. Fixed address `172.31.250.10` on the network `konkoor-prod_edge` (`172.31.250.0/24`). |
| `backend` | The Go API. Publishes nothing; reachable only from nginx. Read-only filesystem, no capabilities, no `env_file`: only the variables listed in `docker-compose.yml` reach it. |
| `postgres` | PostgreSQL 16, data in the `pgdata` volume. Publishes nothing. |
| `backup` | Opt-in (profile `backup`): nightly `pg_dump` into a restic repository off the host, with a freshness healthcheck. |
| `certbot` | Opt-in (profile `letsencrypt`): Let's Encrypt renewal. |

Volumes: `pgdata` (the database), `backup_state` (backup success markers), `tls` (the certificate pair nginx serves), `letsencrypt` (the Let's Encrypt account and certificates), `acme-webroot` (HTTP-01 challenge files).

> **Never run `docker compose down -v`** (or `docker volume rm`/`docker volume prune` on these volumes). `-v` deletes `pgdata`, the whole database, together with the certificates and the backup markers. `docker compose down` (without `-v`) and `docker compose stop` keep every volume.

What has **not** been exercised yet: a real Let's Encrypt issuance (it needs a real domain; the first one happens at the launch itself), a backup to a real off-site repository, rclone-based repositories under the container's read-only filesystem, and a run on a real VPS. Everything else below was run against a local copy of this stack (see "Trying the production stack locally").

### 1. Requirements

- A Linux VPS with Docker Engine 25 or newer (the backup healthcheck uses `start_interval`) and the Compose v2 plugin, plus `git`, `curl`, `bash` and `openssl`. 2 GB RAM. The provider does not matter.
- Open inbound ports 22 (SSH), 80 and 443; keep everything else closed. Port 80 stays open even with TLS: it answers the Let's Encrypt challenge and redirects everything else to HTTPS. The stack publishes only 80 and 443.
- A DNS **A record only** pointing the domain at the VPS, **before** you request a certificate. Do not add an AAAA record: the `edge` network has no IPv6, so Docker relays every IPv6 visitor through its proxy and nginx sees them all as one address (`172.31.250.1`). All IPv6 students would then share one `verify-pin` and `/s/` budget and all IPv6 counselors one login budget (a global lockout; Iranian mobile carriers use IPv6 widely). Dual-stack phones simply use IPv4 when there is no AAAA record. Add one only after making `edge` IPv6-enabled and checking that nginx sees real IPv6 client addresses.
- Storage for the off-site backup (an S3-compatible bucket, B2, or an rclone remote such as an SFTP server) and its credentials.

### 2. Get the code and create `.env`

```bash
git clone <repository-url> konkoor && cd konkoor
# the production block of .env.example is a complete .env; its lines start with "#prod: "
sed -n 's/^#prod: \{0,1\}//p' .env.example > .env
chmod 600 .env
sed -i "s/CHANGE_ME_DB_PASSWORD/$(openssl rand -hex 24)/g" .env       # POSTGRES_PASSWORD and DATABASE_URL
sed -i "s/CHANGE_ME_RESTIC_PASSWORD/$(openssl rand -hex 24)/" .env    # encrypts the backups
grep '^RESTIC_PASSWORD=' .env                                         # copy it to a password manager now
mkdir -p backup/secrets                                                  # see the rclone note below
```

Keep a copy of `RESTIC_PASSWORD` off the VPS: without it no backup can be restored. Then edit `.env` (`nano .env`):

| Variable | Set it to |
|---|---|
| `SERVER_NAME` | your domain, e.g. `app.example.com` |
| `ACME_EMAIL` | the Let's Encrypt account address, e.g. `you@example.com` (not needed with your own certificate) |
| `RESTIC_REPOSITORY` | your backup repository: `s3:https://s3.example.com/bucket/konkoor`, `b2:bucket:konkoor` or `rclone:remote:konkoor`. Exactly one line. |
| `AWS_*` or `B2_*` | the storage credentials; leave the unused group empty |
| `COMPOSE_PROFILES` | `backup,letsencrypt`; drop `letsencrypt` (only it, keep `backup`) when you bring your own certificate (never run both: the certbot renewal would overwrite your certificate) |

The other values are already the production ones: `COMPOSE_FILE=docker-compose.yml:docker-compose.tls.yml` (so every `docker compose` command below includes the TLS overlay without `-f`), `SESSION_COOKIE_SECURE=true`, `TRUSTED_PROXIES=172.31.250.10` (the nginx container), empty `ALLOWED_ORIGINS`, `BACKEND_PORT=8080` and an empty `AI_API_KEY` (AI off, a supported mode). `HTTP_ADDR` and `TEST_DATABASE_URL` are ignored by the production stack. Check the result:

```bash
grep -n 'CHANGE_ME\|example' .env     # should list only values you left on purpose
docker compose config -q && echo config ok
```

SFTP and other targets go through rclone: put an `rclone.conf` with the remote (and any keys) in `backup/secrets/` (git-ignored, mounted read-only at `/secrets`) and use `RESTIC_REPOSITORY=rclone:<remote>:<path>`. The image has no `ssh` client, so restic's own `sftp:` backend is not available. Create `backup/secrets/` yourself first: otherwise Docker creates it owned by root. The backup container runs as root without the capability to read other users' files, so make the files root-owned: `sudo chown -R root:root backup/secrets && sudo chmod 700 backup/secrets && sudo chmod 600 backup/secrets/*` (a `600` file owned by your own user would be unreadable inside the container). rclone-based repositories have not been tried under the container's read-only filesystem.

### 3. Pre-flight on plain HTTP (recommended, optional)

`scripts/e2e-run.sh` and `scripts/check-logs.sh` talk to `http://nginx` inside the compose network and need `SESSION_COOKIE_SECURE=false`, so they cannot run against the final TLS stack (a known limitation: an `E2E_BASE_URL`/`-k` option is planned together with the launch). Run them once before TLS, against the same database, in a subshell so the overrides do not leak into your session:

```bash
(
  export COMPOSE_FILE=docker-compose.yml SESSION_COOKIE_SECURE=false COMPOSE_PROFILES=
  docker compose up -d --build --wait
  bash scripts/e2e-run.sh --secret-file /tmp/e2e-secrets    # ends with: E2E OK
  bash scripts/check-logs.sh --secret-file /tmp/e2e-secrets # ends with: LOGS OK
  rm -f /tmp/e2e-secrets
)
```

Order matters: `check-logs.sh` needs the request lines of the e2e run. Every e2e run leaves one throwaway counselor (`e2e-<unix time>@example.test`, random 36-character password nobody knows) and one **archived** student with a plan in the database. That is not a security hole: the password is discarded, and archiving revokes the student's sessions and makes `verify-pin` refuse the link. Remove them before real use:

```bash
docker compose exec -T postgres psql -U app konkoor -v ON_ERROR_STOP=1 <<'SQL'
BEGIN;
DELETE FROM study_plans WHERE student_id IN
  (SELECT s.id FROM students s JOIN counselors c ON c.id = s.counselor_id WHERE c.email LIKE 'e2e-%@example.test');
DELETE FROM subjects WHERE student_id IN
  (SELECT s.id FROM students s JOIN counselors c ON c.id = s.counselor_id WHERE c.email LIKE 'e2e-%@example.test');
DELETE FROM students WHERE counselor_id IN (SELECT id FROM counselors WHERE email LIKE 'e2e-%@example.test');
DELETE FROM counselors WHERE email LIKE 'e2e-%@example.test';
COMMIT;
SQL
```

(The plans go first; their tasks, reports and analyses are removed with them.) Skipping this step is fine: run `smoke.sh` and the rest, and clean up later.

### 4. Initialise the backup repository

Before the `backup` service starts for the first time (it takes a backup when it starts, and that fails on a repository that does not exist yet):

```bash
docker compose --profile backup run --rm backup init     # logs: "repository initialised"
```

`run` starts the database it depends on. `init` is a no-op on an existing repository. A wrong `RESTIC_PASSWORD` is reported as `wrong_repository_password`; an unreachable repository is only reported after restic's own retries, about 15 minutes. If you started the stack before `init`, run `init` and then `docker compose restart backup` (the start-up backup runs again).

### 5. TLS and start

The TLS overlay's nginx cannot start without a certificate, so a plain `docker compose up` on a fresh host leaves nginx unhealthy (`cannot load certificate`). Install a certificate first, with one of the two scripts, then bring up the rest.

**Let's Encrypt** (`COMPOSE_PROFILES` contains `letsencrypt`, DNS resolves to this VPS):

```bash
bash scripts/tls-init.sh
docker compose up -d --build --wait
```

`tls-init.sh` writes a 1-day self-signed placeholder into the `tls` volume (so nginx always boots), starts nginx, requests the certificate with certbot over the HTTP-01 challenge (running it means you accept the Let's Encrypt Subscriber Agreement), copies it into the `tls` volume, reloads nginx and starts the `certbot` renewal service. Certbot renews twice a day when due; nginx reloads every 6 hours, so a renewed certificate is live within 6 hours without a restart. If issuance fails (typically because DNS does not resolve to this VPS yet) nginx keeps serving the placeholder and browsers show a certificate warning; fix the cause and run `bash scripts/tls-init.sh` again (an existing certificate is kept). Let's Encrypt limits repeated failed requests, so check DNS before retrying.

**Your own certificate** (`letsencrypt` is not in `COMPOSE_PROFILES`):

```bash
bash scripts/tls-install-cert.sh /path/to/fullchain.pem /path/to/privkey.pem
docker compose up -d --build --wait
```

The script checks that the key matches the certificate, that it has not expired and that the key is unencrypted PEM, installs the pair and reloads nginx. To renew, run it again with the new files. If you used Let's Encrypt before, remove certbot first (`docker compose --profile letsencrypt rm -sf certbot`) and drop `letsencrypt` from `COMPOSE_PROFILES` (keep `backup`), otherwise its next renewal overwrites your certificate; the script prints a warning while a Let's Encrypt certificate for this stack exists or certbot is running.

The first start builds the images (several minutes). Afterwards `docker compose ps` should show every service `healthy` (`certbot` has no healthcheck).

### 6. Create the counselor account

There is no signup form. The password (10-72 bytes) travels on stdin only:

```bash
read -rs -p 'Password: ' pw; echo
printf '%s\n' "$pw" | docker compose exec -T backend /server create-counselor you@example.com "Your Name"
unset pw
```

### 7. Verify the deployment

```bash
bash scripts/smoke.sh https://app.example.com        # about 75 s, ends with: SMOKE OK
bash scripts/tls-check.sh https://app.example.com    # ends with: TLS CHECK OK
docker compose logs --no-log-prefix backup | grep '"backup ok"'   # wait until the start-up backup has succeeded
bash scripts/backup-drill.sh                         # ends with: backup drill passed
```

- `smoke.sh` has 16 steps: the API, the SPA shell and its deep links, the security headers, the cache rules, a mistyped `/s/` link, and the rate limits (a login with a wrong password is 401 and not 403; 20 `verify-pin` calls from one address are never answered by the edge `429`; the 6th login in a minute is `429` even when every `X-Forwarded-For` differs; 100 rapid `POST /s/logout` meet the edge limiter's JSON `429`). It spends the address's login budget: for about a minute afterwards logins from the machine that ran it are limited (and `/s/` requests for a few seconds). It sends only a made-up token and wrong PINs; it creates no data.
- `tls-check.sh` checks HTTPS, HSTS (`max-age=31536000`, no `includeSubDomains`) and the other security headers, the HTTP to HTTPS redirect and that `/.well-known/acme-challenge/` stays reachable on port 80.
- `backup-drill.sh` runs a complete backup and restore into a throwaway repository inside a one-off container, then the failure case (a wrong database password must exit non-zero, log a JSON error and leave the markers alone), and a log-redaction check. It never touches the production repository or the production freshness marker (a marker it plants because none exists yet is removed only while it still holds the drill's value), so it is safe on a live stack once the start-up backup has finished.

Run the drill only once `docker compose logs backup` shows `backup ok` (or a `backup failed` line you have dealt with): while the start-up backup is still running, the drill can mistake its fresh success marker for a change made by the drill and report a false `FAIL`.

Then check the app in a real browser (from the machine that ran `smoke.sh`, wait a minute for its login budget first): open `https://app.example.com`, sign in, and open a student's link (`/s/<token>`, copied from the student page). With the browser's developer console open, no `Content-Security-Policy` violation may be reported on any of these pages (the scripts check the headers with curl, not how the app behaves under them).

**A real off-site restore check.** The drill proves the scripts; this proves your repository, credentials and password:

```bash
docker compose --profile backup run --rm backup snapshots             # at least one snapshot, tag nightly
docker compose --profile backup run --rm backup restore-check latest  # JSON line "restore-check ok"
```

`restore-check` restores the latest snapshot into a scratch database (`konkoor_restore_check`), requires the same goose migration version as the live database and at least one table, prints the row counts of both sides and drops the scratch database. The live counts can be higher than the restored ones (data written since the snapshot); it fails on a missing repository, a wrong password, a failed restore or a version mismatch. If there is no snapshot yet: `docker compose --profile backup run --rm backup backup`.

**The real client address.** Rate limits and lockouts are per client IP, so nginx must see the visitor's public address, not Docker's gateway. Open the site once from a phone on mobile data (or any other machine), then:

```bash
docker compose logs --no-log-prefix --tail 30 nginx | grep '"remote_addr"'
```

`remote_addr` of that request must be your phone's public address (the `127.0.0.1` lines are nginx's own healthcheck). Left wrong, every client shares one address, which turns the per-client limits (login 5 per minute, `verify-pin` 60 per minute) into a global lockout. If it shows `172.31.250.1`:

- **The phone connected over IPv6** (check with `dig AAAA app.example.com`, or your phone's public address has colons): the domain has an AAAA record. Remove it (see "1. Requirements"); do **not** change Docker's userland proxy for this, because without the proxy an IPv6 visitor cannot reach the IPv4-only `edge` network at all.
- **The phone connected over IPv4** (no AAAA record): Docker's userland proxy is hiding the client, which on Linux should not happen for IPv4. Set `{"userland-proxy": false}` in `/etc/docker/daemon.json`, restart Docker (`sudo systemctl restart docker`) and check again.

(The hidden IPv4 client shows on Docker Desktop; on a Linux host neither case has been exercised yet.)

### Updating

```bash
cd konkoor
docker compose --profile backup run --rm backup backup   # a fresh restore point first
git pull
docker compose up -d --build --wait
bash scripts/smoke.sh https://app.example.com
```

Only the services whose image or configuration changed are recreated; database migrations run when the backend starts. Stopping is graceful: nginx and the backend get `stop_grace_period: 120s`, and the backend drains in-flight requests for `min(AI_TIMEOUT_SECONDS + 10 s, 115 s)`, so a counselor waiting on a slow AI call is not cut off. Compose stops nginx first and the backend after it, one after the other, so with a slow request in flight a stop or update can take up to about four minutes (two drains of up to 120 s each). Once AI is enabled, note that while the backend drains one slow AI call it accepts no new connection, so every other API request meanwhile is answered with nginx's JSON `502`; with AI off every request is short and this is not noticeable. The rate limiters are in memory and start empty after a backend restart. Migrations are not undone by checking out older code; to go back across one, restore the backup taken above (next section).

### Restoring into the live database

> **Warning: a live restore discards everything written after the chosen snapshot.** The live schema is dropped and rebuilt from the snapshot, so every change since then is lost, including student reports of up to a day with the nightly backup. If the live database is still readable, take a fresh backup first, **after** `docker compose stop backend` (a backup taken while the backend still runs misses whatever is written between the backup and the stop): `docker compose stop backend`, then `docker compose --profile backup run --rm backup backup`. If you are not sure a snapshot is the right one, restore it into a scratch database and inspect that first (`docker compose --profile backup run --rm backup restore --target-db <scratch_name> <snapshot_id>`, or `... backup restore-check <snapshot_id>` for a quick comparison with the live counts), and drop the scratch database afterwards.

```bash
docker compose stop backend                                                  # nobody may write meanwhile
docker compose --profile backup run --rm backup backup                       # the fresh backup of the warning (if readable)
docker compose --profile backup run --rm backup snapshots                    # pick the snapshot ID to go back to
docker compose --profile backup run --rm backup restore --target-db konkoor --replace-live <snapshot_id>
docker compose up -d --wait                                                  # starts the backend again
bash scripts/smoke.sh https://app.example.com
```

`konkoor` is `POSTGRES_DB`. Use `latest` instead of an ID only when the newest snapshot is the one you want (after the fresh backup above, `latest` is that fresh backup). The restore drops the whole `public` schema, including tables a newer migration added, and rebuilds it from the snapshot in one transaction (all or nothing). The goose version comes back with the data, so going back across a migration needs only the older code checked out before the final `up` (`git checkout <older commit>`, then `docker compose up -d --build --wait`); with the newer code the backend would simply apply the migration again. While the backend is stopped, nginx answers the JSON `502` for `/api/v1/`. Restoring into the live database is refused without `--replace-live`; `--target-db <new_name>` restores a copy into another database for inspection (drop it afterwards with `docker compose exec -T postgres psql -U app konkoor -c "DROP DATABASE <new_name>"`). Retention is 14 daily and 3 monthly snapshots; a repository belongs to one deployment (snapshots are tagged with the fixed host name `konkoor`). To rebuild on a new host, repeat steps 2 to 6 with the same `RESTIC_*` settings, then restore as above (a complete disaster drill on a second host has not been run).

### Monitoring

```bash
docker compose ps                                                   # health of every service
docker compose logs --no-log-prefix --since 1h backend | jq .       # structured JSON; jq is optional
docker compose logs --no-log-prefix --since 1h nginx                # access log, one JSON object per request
docker compose logs --no-log-prefix backup | grep '"level":"ERROR"' # failed backups
```

- `docker compose ps` is the health overview. The `backup` container turns `unhealthy` when the last successful backup is more than 26 hours old (a backup runs when the container starts and nightly at 03:00 Asia/Tehran; before its first success it is healthy for 10 minutes only). Nothing sends alerts: look at it regularly, or point an uptime monitor at `https://app.example.com/api/v1/healthz`. A host cron entry can watch the backup (`crontab -e`; `logger` writes to the system log, replace it with `mail` if the VPS can send mail):

  ```bash
  0 * * * * s=$(docker inspect -f '{{.State.Health.Status}}' konkoor-prod-backup-1 2>&1); [ "$s" = healthy ] || logger -t konkoor "backup container is $s"
  ```

- The backend's lines, the backup's lines and nginx's access log are JSON (a few start-up lines of nginx's entrypoint and of `crond` in the backup container are plain text); the request lines of the backend carry `request_id`, `method`, `route`, `status` and `duration_ms`, and nginx's `request_id` is the backend's. The student's access link never appears in any log by design: nginx does not log `/s/` requests and the backend logs only the route template. Each service keeps at most three 10 MB log files.
- Certificate: `echo | openssl s_client -connect app.example.com:443 -servername app.example.com 2>/dev/null | openssl x509 -noout -enddate`.
- AI cost (empty while the AI is off): the query in "AI (Phase 9)", run with `docker compose exec -T postgres psql -U app konkoor`.
- Edge limits to know about: nginx allows 30 requests per minute (burst 10) per address on `/api/v1/auth/`, which counts login, `/auth/me` and logout together, so a counselor office behind one NAT address can hit it; `/s/` allows 120 per minute (burst 60) per address. Both answer a JSON `429 rate_limited` with `Retry-After: 60`.
- A request without a `Host` header (HTTP/1.0) is answered `400` by the backend because nginx forwards `Host $http_host`.

### TLS terminated in front of nginx

The stack terminates TLS in nginx itself. If another proxy or load balancer sits in front and nginx would otherwise see only that proxy's address, tell nginx to take the client address from `X-Forwarded-For`. In `nginx/templates/tls/default.conf.template` add, inside the `server { listen 443 ssl; ... }` block (and, for correct addresses in its log, the port-80 block too):

```nginx
set_real_ip_from 10.0.0.0/8;     # the proxy's address or CIDR as nginx sees it
real_ip_header X-Forwarded-For;
real_ip_recursive on;
```

then `docker compose up -d --build --wait nginx` and check `remote_addr` in `docker compose logs nginx` as above. Keep `TRUSTED_PROXIES` at the nginx address (`172.31.250.10`): the backend trusts only nginx, and `nginx/proxy.conf` overwrites `X-Forwarded-For` with the address nginx resolved. List only the front proxy's own address in `set_real_ip_from`, never `0.0.0.0/0`: every address listed there can choose the client address that nginx logs, rate-limits and passes on. This was exercised only by making Docker's own gateway the trusted source and sending a request with a made-up `X-Forwarded-For` (nginx logged that address); a real second proxy was not run.

### End-to-end smoke and log audit

`scripts/e2e-run.sh` creates a throwaway counselor (`e2e-<time>@example.test`, random password never printed) and runs `scripts/e2e-smoke.sh` in a container on the compose network: login, `ai_enabled == false`, a student with two subjects, an approved plan, the student's link, PIN and daily report, the counselor's views, complete, analysis, generate-next and the 503 of regenerate-notes with AI off, then logout and archive. It needs the stack on `http://nginx` with `SESSION_COOKIE_SECURE=false` (plain http; the TLS overlay redirects); `E2E_NETWORK` names another compose network (default `konkoor-prod_edge`). `scripts/check-logs.sh` fails unless every backend line is a JSON object (request lines with `request_id`, `method`, `route`, `status`, `duration_ms`, at least one for `/s/:access_token/verify-pin`), every nginx access line is JSON with no `/s/` uri, and neither the student's token nor PIN (the secret file written by `e2e-run.sh --secret-file`) nor any `/s/<token>` or `pin` value is in any backend, nginx or backup log; `check-logs.sh --self-test` feeds it synthetic bad logs to prove each check can fail. On the production host run them only as the plain-HTTP pre-flight of "3. Pre-flight on plain HTTP" (its subshell switches off the TLS overlay and the `Secure` cookie; against the TLS stack they fail on the HTTPS redirect and the `Secure` cookies), and before `smoke.sh`, which uses up the login limiter. On a plain-HTTP stack such as CI's (`compose-smoke`), the order is `e2e-run.sh --secret-file`, `check-logs.sh --secret-file`, then `smoke.sh` without an argument.

### Trying the production stack locally

On a development machine (on Windows the scripts need Git Bash or WSL with curl), build a production-like `.env` outside the repository and point compose at it:

```bash
sed -n 's/^#prod: \{0,1\}//p' .env.example > ../prod-local.env
# edit it: SESSION_COOKIE_SECURE=false, SERVER_NAME=localhost, replace the CHANGE_ME_* passwords,
# RESTIC_REPOSITORY=/state/local-repo (a local repository inside the backup state volume, for drills only),
# COMPOSE_PROFILES=backup
ENV_FILE=../prod-local.env bash scripts/tls-init.sh --self-signed-only   # self-signed placeholder first, no Let's Encrypt
docker compose --env-file ../prod-local.env up -d --build --wait         # then the rest (backup)
ENV_FILE=../prod-local.env bash scripts/tls-check.sh https://localhost --cacert placeholder.pem
```

The certificate comes first because the TLS overlay's nginx cannot start without one (see "5. TLS and start").

(Every script accepts `ENV_FILE`; `placeholder.pem` is a copy of `fullchain.pem` from the `tls` volume.) Under Git Bash on Windows: set `MSYS_NO_PATHCONV=1` for the compose commands and for every script **except** `scripts/smoke.sh`, which must run without it; give `ENV_FILE`/`--env-file` as a Windows path (`C:\dir\prod-local.env`); and `COMPOSE_FILE` needs `COMPOSE_PATH_SEPARATOR=:` (Windows separates files with `;`). For `smoke.sh` over HTTPS curl must trust the self-signed certificate; a `.curlrc` with `cacert = "<path>"` (and `ssl-no-revoke` for Schannel) in a directory named by `CURL_HOME` does it. The CI job `compose-smoke` uses the plain-HTTP stack instead: `cp .env.example .env` (development values) and the base compose file only.

### Scripts

| Script | Purpose |
|---|---|
| `scripts/tls-init.sh [--self-signed-only]` | First TLS boot: placeholder certificate, nginx, then a Let's Encrypt certificate and the certbot renewal service. |
| `scripts/tls-install-cert.sh <fullchain> <privkey>` | Install (or renew) your own certificate. |
| `scripts/tls-check.sh <https_base> [--cacert FILE]` | HTTPS, HSTS, headers, redirect and ACME path checks. |
| `scripts/smoke.sh [base_url]` | 16-step smoke through nginx, including the rate limits. |
| `scripts/e2e-run.sh`, `scripts/check-logs.sh` | End-to-end flow and structured-log audit (plain-HTTP stack only). |
| `scripts/backup-drill.sh` | Backup and restore round trip into a throwaway repository, plus the failure case. |
| `scripts/wait-for.sh <seconds> <command...>` | Bounded retry used by CI. |
| `docker compose --profile backup run --rm backup <cmd>` | `init`, `backup`, `snapshots`, `restore-check [SNAP\|latest]`, `restore --target-db NAME [--replace-live] [SNAP\|latest]`, `drill`; the service's default command is `cron`. |
