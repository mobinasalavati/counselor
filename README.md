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
  # prod-like stack: ... docker compose exec -T backend /server create-counselor you@example.com "Your Name"
  ```

- **Sessions:** opaque 32-byte tokens in `HttpOnly; SameSite=Lax; Path=/` cookies (`cs_session` counselor, `st_session` student, 30 days; `Secure` follows `SESSION_COOKIE_SECURE`). Only the SHA-256 of a token is stored; logout deletes the row. Expired rows are purged hourly.
- **CSRF:** every request other than GET/HEAD/OPTIONS must carry an `Origin` header that matches the request host or `ALLOWED_ORIGINS`; a missing or `null` Origin is rejected with `403 origin_not_allowed`. Browsers do this automatically; scripts using curl must add `-H 'Origin: http://localhost:8080'`.
- **Client IP and `TRUSTED_PROXIES`:** the backend trusts `X-Forwarded-For` only from the IPs/CIDRs in `TRUSTED_PROXIES` (empty = trust nobody, and the server logs a warning at startup). Behind nginx you must list the nginx container's network. Two misconfigurations are dangerous: leaving it empty behind a proxy makes every client share the proxy's address, so the per-client limits (login 5/min, verify-pin 60/min) turn into a global lockout; listing `0.0.0.0/0` or `::/0` (also warned about at startup) lets any client spoof `X-Forwarded-For` and bypass them. The `.env.example` value covers the private Docker ranges for development; in production narrow it to the nginx subnet.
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
- Plan states: `draft -> active` (approve), `draft|active -> cancelled` (cancel), `active -> completed` (`POST /plans/:id/complete`, below). Only drafts can be deleted or have tasks created, edited or deleted (otherwise `409 plan_not_draft`); `PATCH` on a completed or cancelled plan is `409 plan_not_editable` and `cancel` on one is `409 plan_not_cancellable`. `PATCH /plans/:id` (dates) works on draft and active plans; on an active plan the range may not move so that an existing daily report falls outside it. A student has at most one draft and one active plan, and plan date ranges may not overlap.
- Task fields: `subject_id`, `title`, `task_type` (`study` or `test`), `target_value`, `unit` (`question` exactly for `test`, one of `page`/`session`/`chapter`/`item` for `study`), optional `weight` (integer, defaults to `1`). A missing or `null` `target_value` is treated as `0` and is reported as `must_be_positive`; a target that rounds to zero is rejected the same way. `source` is always `counselor` through the API.
- `POST /plans/:id/approve` needs at least one task. Its body is optional: absent, blank, `null` and `{}` all mean "do not replace". If the student already has an active plan it answers `409 active_plan_exists`; send `{"replace_active": true}` to close the old plan and activate the draft in one transaction. An old plan that **has started** (today is on or after its `start_date`) is completed exactly like `POST /plans/:id/complete` (below, analysis included) at the cutoff `min(today, draft.start_date - 1)`: its `end_date` becomes `min(end_date, cutoff)`, so its range ends before the draft starts and the ranges never overlap. That answers `409 plan_overlap` only when the draft starts on or before the old plan's first day (cancel the old plan instead), and `409 reports_outside_range` when a report of the old plan is dated after the cutoff (a draft starting today or in the past); in both cases everything rolls back. An old plan that **has not started yet** never ran, so it is **cancelled**, not completed: no analysis is stored, its dates are kept, and any draft range is accepted (cancelled plans never count as overlapping). Approving a draft for an archived student answers `409 student_archived` (also with `replace_active`); cancel and delete still work for such plans.
- `POST /plans/:id/complete` (empty or absent body) closes an active plan and answers `200 {"plan", "analysis"}`: the plan with `status: "completed"` and the stored analysis (shape in "Analytics and dashboard"). The cutoff is **today in Tehran**: the plan's `end_date` becomes `min(end_date, today)`. A plan that is not active is `409 plan_not_active` with `details.status` (the current status); an active plan whose `start_date` is after today is `409 plan_not_started` (it never ran: cancel it instead). Completing the plan of an archived student is allowed. The analysis is computed and stored in the same transaction as the status change. Completion is final: no report can be written for the plan afterwards, including today's and the backfill window's (the student's `PUT /s/me/reports/:date` answers `plan_not_active`).
- **`planned_end_date`** appears in every plan response and in the analysis. It is `null` unless the plan was closed before its planned last day; then it holds the original `end_date` while `end_date` holds the last day the plan really ran. It never changes afterwards. `plan_days` and `adherence_pct` count the actual run (`start_date`..`end_date`), so days that never happened are not held against the student; `completed_at` still records when the plan was closed.
- **Recommended flow: complete -> generate-next -> approve.** Close the finished plan, draft the follow-up with `generate-next`, adjust it, then approve it. No active plan is left at that point, so no `replace_active` is needed. `replace_active` remains for approving a draft over a still-running plan.
- `POST /plans/:id/generate-next` (no body) drafts the plan after the **completed** plan `:id` and answers `201` with the draft and its tasks (the `GET /plans/:id` shape) plus `"already_existed": false`. The draft has `previous_plan_id = :id`, starts at `max(previous end_date + 1, today)`, has the same length as the previous plan's actual run (its `end_date`, not `planned_end_date`), and copies the previous plan's tasks (`title`, `task_type`, `target_value`, `unit`, `weight`, `source: "counselor"`) except those of archived subjects. When every subject of the previous plan's tasks is archived the draft is still created and comes back `201` with an empty `tasks` list; add tasks before approving it (approve refuses an empty plan with `409 plan_empty`). It is idempotent (spec §8-6): if the student already has a draft, whatever created it, that draft comes back with `200` and `"already_existed": true` and nothing is written; two requests racing create exactly one draft. Refusals, in order: another counselor's plan `404`; a plan that is not completed `409 plan_not_completed` (`details.status`); an archived student `409 student_archived`; an existing draft `200` as above; a plan that is not the student's latest (an active or completed plan of the student ends after it) `409 plan_not_latest`. Targets are copied as they are; Phase 9 will replace them with AI suggestions behind the same endpoint.
- `GET /plans/:id` shows live progress on every task: `done_so_far` (raw sum: study amounts, or the attempted count of a test task), `progress_pct`, and for test tasks `attempted` and `score_pct` (`null` for study tasks, and `score_pct` is `null`, never `0`, when nothing was attempted). The numbers follow the formulas below.
- `GET /plans/:id/reports` returns `{"reports": [...]}`: every daily report of that plan, any plan status, oldest first, each with its entries in the same shape as the student's `GET /s/me/reports` items. The list is never `null`; a plan of another counselor is `404`.

**Errors** use the spec §3-3 envelope `{"error": {"code", "message", "details"}}`:
- `400 validation_failed` with `details.fields` (`{"<field>": "<reason>"}`; batch items are reported as `tasks[<index>].<field>`, `subjects[<index>].<field>`). Malformed JSON, a wrong type or a wrong-shaped body is also a 400.
- `413 payload_too_large` for bodies over 64 KiB.
- `409` with one of: `plan_not_draft`, `plan_not_cancellable`, `plan_not_editable`, `plan_empty`, `active_plan_exists`, `draft_plan_exists`, `plan_overlap`, `plan_referenced` (a plan that another plan builds on cannot be deleted: cancel it), `reports_outside_range`, `plan_not_active` (complete: only an active plan can be completed; `details.status`), `plan_not_started` (complete: the plan starts after today), `plan_not_completed` (generate-next and the analysis read: the plan is not completed; `details.status`), `plan_not_latest` (generate-next: a later plan of the student exists), `subject_name_taken`, `student_archived`.

## Student daily reporting (student API)

Three routes under `/api/v1/s/me`, all behind the student session: the `st_session` cookie from `POST /s/:access_token/verify-pin` (401 without a session, with an expired one, or when the student has been archived). Responses carry `Cache-Control: no-store`, and `PUT` needs an allowed `Origin` header like every other write. Nothing the client sends names a student or a plan: both come from the session, so another student's plan or task is simply "unknown" (a field error), never a 403.

| Route | Purpose |
|---|---|
| `GET /s/me/plan` | The student's active plan with each task's progress so far (`done_so_far` and `progress_pct`). |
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
- `tasks[]`: `id`, `subject_id`, `subject_name`, `title`, `task_type`, `target_value`, `unit`, `weight`, `done_so_far`, and `correct_total` / `wrong_total` / `blank_total` (numbers for `test` tasks, `null` for `study` tasks), and `progress_pct`. `done_so_far` is the **raw cumulative sum** of everything reported (study: the amounts; test: correct + wrong + blank). It is not capped at `target_value`, so it can exceed it; `progress_pct` is `min(done_so_far / target_value, 1) x 100` rounded to 2 decimals, so it is capped at 100. The student view carries no score and no analysis.
- `today`: the current Tehran date. `earliest_report_date` / `latest_report_date`: the dates a report may be written for right now (the plan range intersected with the backfill window); both are `null` when there is no reportable day, for example a plan that starts in the future.
- A student without an active plan gets `409 plan_not_active` from this route.

**`PUT /s/me/reports/:date` response, and the items of `GET /s/me/reports`** (the same shape): `plan_id`, `report_date` (`YYYY-MM-DD`), `note` (`null` when none), `entries[]` ordered by `task_id` (never `null`), `created_at`, `updated_at`.
- Each entry has `task_id`, `amount` (set for study entries), and `correct` / `wrong` / `blank` (set for test entries); the fields that do not apply to the entry's task type are `null`.

**Errors** use the same envelope as the counselor API:
- `400 validation_failed` with `details.fields`: `date` (`invalid_date`, `in_the_future`, `too_old`, `outside_plan_range`), `note` (`too_long`, `invalid`; a blank note is stored as none), `entries` (`too_many`), `entries[<i>].task_id` (`required`, `duplicate`, `unknown_task`), `entries[<i>].amount` (`invalid_number`: NaN, negative, more than two decimals or too large), `entries[<i>].correct|wrong|blank` (`required`, `invalid_count`), and `entries[<i>]` itself (`mixed_shape`, `empty_entry`, `shape_mismatch`). For the list: `from` / `to` (`invalid_date`, `after_to`, `range_too_large`). All input problems are reported together.
- `409 plan_not_active` (no active plan; only `GET /s/me/plan` and `PUT /s/me/reports/:date` return it, while `GET /s/me/reports` lists the student's reports across all their plans, completed or cancelled ones included, and needs no active plan) and `409 student_archived` (a `PUT` racing with the archiving of the student).

**Concurrency.** Every writer takes locks in the same order so that concurrent requests cannot deadlock: student row `FOR SHARE` -> plan -> task `FOR NO KEY UPDATE` -> subject `FOR SHARE`. A report takes the plan `FOR SHARE` *before* it compares the date with the plan range, so a concurrent change of the plan's dates or a cancel is either waited for or waits for the report, and a report can never land outside the range. (Within a report, its own row is locked after the plan and before any of its entries are written; the task row is locked `FOR SHARE` by the database trigger on each entry; reporting never locks subjects.)

The counselor reads these reports with `GET /plans/:id/reports` (see "Students, subjects and plans"); the analysis is described next.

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

**Concurrency.** `complete` takes only the plan row `FOR UPDATE`, while a report upsert holds the same row `FOR SHARE` (the global lock order is student `FOR SHARE` -> plan -> report row -> task -> subject `FOR SHARE`). A report racing a completion is therefore either committed first and counted in the stored analysis, or it waits and is refused with `plan_not_active`; it is never lost silently, and a double-clicked complete stores exactly one analysis. `replace_active` locks the draft and then the old active plan, both `FOR UPDATE`; `generate-next` takes the student `FOR SHARE` and then the subjects `FOR SHARE`.

## Counselor web app

A Persian, right-to-left single-page app (React, TypeScript, Vite, TanStack Query, React Router) in `frontend/`. It is the counselor's side of the product; the student's side is described in "Student web app".

**Opening it.** Development: http://localhost:5173 (Vite proxies `/api/v1` to the backend). In development, login requires `ALLOWED_ORIGINS=http://localhost:5173` in `.env` (see `.env.example`): the Vite proxy rewrites the `Host` header but keeps `Origin`, so without it login fails with `403 origin_not_allowed`; when upgrading an older `.env`, copy the "Security (Phase 3)" block from `.env.example` into it. Production-like stack: http://localhost (nginx serves the built app and proxies `/api`). Log in with the account created by `create-counselor` (see "Authentication and access security"); there is no signup. Any URL below can be opened directly or reloaded: nginx falls back to the SPA shell (`scripts/smoke.sh` step 6 checks `/plans/1`). An unauthenticated visit lands on `/login` and returns to the requested page after signing in; the logout button in the header ends the session.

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

**The link.** The counselor copies the student's link from the student page ("Access" section, «کپی پیوند») and sends it; it looks like `http://<host>/s/<token>` (43 characters of base64url). Opening it shows the PIN page. The SPA shows an "invalid link" message for a malformed token only in the Vite dev server; behind nginx, only exactly 43 base64url characters are served the SPA, so any other `/s/<x>` (for example a link cut short by a messenger) is proxied to the backend and the student sees its raw JSON 404. A friendlier fallback for truncated links is planned for Phase 10 (nginx).

**PIN and lock.** The student types the 4-digit PIN (Latin, Persian or Arabic-Indic digits are accepted; the field is cleared after every attempt). After 5 wrong PINs the backend locks the student for 15 minutes: the page shows the lock message with a countdown (from the server's `retry_after_seconds`) and the button stays disabled until it ends. The lock is the server's and survives a reload (the countdown is not remembered, the next attempt is answered `429` again). The counselor lifts a lock at once by setting a new PIN or creating a new link on the student page (the dashboard and the student page show a «PIN قفل است» badge while a lock is active). If the browser already holds a student session, the PIN page offers «ادامه» to `/me` above the form instead of forwarding automatically (a shared phone may hold another student's session).

**Pages**

| Route | Screen |
|---|---|
| `/s/<token>` | The PIN page. The only SPA path under `/s/`. |
| `/me` | The plan's Jalali date range, the server's today, one row per reportable day (newest first) marked «ثبت شده» or «ثبت نشده» with a link to its form, and a progress card per task (the API's `progress_pct`, `done_so_far` of the target, and correct/wrong/blank totals for test tasks). A plan that has not started, one whose reporting window has closed, and a student without an active plan each get an explanatory message instead of the day list. «خروج» in the header ends the session. |
| `/me/report/<date>` | The form of one day (`<date>` is Gregorian `YYYY-MM-DD`), reached from the day list. |

**Reporting rules as the student sees them**
- "Today" and the list of reportable days come from `GET /s/me/plan` (`today`, `earliest_report_date`..`latest_report_date`), never from the phone's clock: the days from today minus `REPORT_BACKFILL_DAYS` (default 7) up to today, limited to the plan's date range. A day outside that window has no form ("a report cannot be filed for this day").
- Each task has its own inputs: an amount for a study task, correct / wrong / blank for a test task. **An empty field means "not reported for this task"** (no entry is sent); **`0` means "reported zero"**. A test task needs all three counts or none. A study amount takes at most two decimals; thousands separators (`,` `٬` `،`) are rejected rather than silently dropped. An optional note holds up to 2000 characters.
- Saving with no entries and no note asks for confirmation first («ثبت روز بدون مطالعه»); confirming files an empty report, so the day counts as reported.
- Editing a day replaces it: the form is prefilled from the stored report, and saving sends the whole day again. Clearing a value removes that task's entry, but the day stays «ثبت شده». After a successful save the app returns to `/me` with a confirmation and refreshed numbers.
- Progress, `done_so_far` and the totals are shown exactly as the API returns them; the student view has no score and no analysis.

**Path scheme and why**
- nginx proxies `/s/` to the backend, but the access link `/s/<token>` must serve the app. `nginx/snippets/app-locations.conf` therefore has a regex location `^/s/(?!logout/?$)[A-Za-z0-9_-]{1,128}/?$` that serves `index.html` (a mistyped or truncated link shows the app's invalid-link state, not a JSON 404); a regex location wins over the `/s/` prefix location, and it cannot shadow a backend route (`/s/logout` and `/s/<token>/verify-pin` do not match). Every page after the PIN lives under `/me`, which the normal SPA fallback already serves; after a successful PIN the app replaces `/s/<token>` with `/me`, so the token leaves the address bar and the history.
- The token is kept only in React state (the student session provider); the PIN only in the input's state. Nothing is written to `localStorage`, `sessionStorage` or a query string; the session is the httpOnly `st_session` cookie. A `401` while the token is still known (the link was opened in this tab) returns to the PIN page; after a reload of `/me` the token is gone, so an expired session shows a "session ended, open the link your counselor sent again" page. With a 30-day session this is rare.
- `src/RootSwitch.tsx` (`src/App.tsx` only wraps it in the `BrowserRouter`) loads either the counselor or the student app (both `React.lazy`) from one `index.html`, so the plan editor never loads on a student's phone and the student code never loads for the counselor.
- Vite dev server (`frontend/vite.config.ts`): `/api/v1` and the two student endpoints `^/s/[^/]+/verify-pin$` and `^/s/logout$` are proxied to the backend; `GET /s/<token>` falls through to the SPA fallback exactly as in nginx. As for the counselor app, development login needs `ALLOWED_ORIGINS=http://localhost:5173`.

**Checks.** `scripts/smoke.sh` steps 7-9 cover the nginx side: (7) `/s/<43-char token>` serves the RTL shell with `Referrer-Policy: no-referrer`, (8) `/me` serves the shell, (9) `POST /s/<token>/verify-pin` still reaches the backend (`invalid_credentials` for an unknown token). The `compose-smoke` CI job then runs `docker compose logs nginx | grep` for the smoke token and fails if it appears. To run the same check by hand: `docker compose logs nginx | grep -c "$(printf 'k%.0s' $(seq 43))"` must print `0`.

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

Each provider call is recorded in `ai_generations` (purpose, model, token counts, status `ok`/`failed`/`timeout`, a short error class). No database transaction is open while the provider is called. The graceful shutdown waits at most 10 s, so an in-flight LLM call can be cut by a restart (the numeric analysis is already stored; regenerate the notes).

**Privacy.** Sent to the provider: track, grade, target rank, days to the exam, the per-subject numbers (subject name, baseline level, completion, score, attempted count, trend, priority, the previous targets), the student's report notes after name redaction (inside a delimited block the prompt treats as data) and, for the Copy Message only, the Jalali dates, the number of days and the task lines (subject, title after redaction, type, unit, target). Never sent: the student's name, the access token, the PIN, any id other than subject and task ids, and any counselor data. Redaction replaces every name part of three or more letters in the free text with «دانش‌آموز»; a short nickname that is not a part of the registered name is not caught, so counselors should know that notes written by a student reach the provider. Prompts, model replies and request bodies are never logged; the logs and `ai_generations.error` hold only a short class such as `timeout` or `invalid_output`.

**Monthly cost** (run against the database, for example `docker compose exec postgres psql -U app konkoor`):

```sql
SELECT date_trunc('month', created_at) AS month, purpose, model, status,
       count(*) AS calls, sum(prompt_tokens) AS prompt_tokens, sum(completion_tokens) AS completion_tokens
FROM ai_generations GROUP BY 1, 2, 3, 4 ORDER BY 1 DESC, 2;
```

**Testing against a local fake.** The automated tests never call a real provider: `backend/internal/ai/aitest` is an in-process OpenAI-compatible server, and `TestE2E_FakeAIWorkflow` (`backend/cmd/server/e2e_ai_test.go`) drives complete, regenerate-notes, generate-next and Copy Message through the real router against it (`docker compose -f docker-compose.dev.yml run --rm backend go test ./cmd/server -run TestE2E_FakeAIWorkflow -count=1`). To try the UI by hand, run any server that answers `POST /v1/chat/completions` with a `choices[0].message.content` JSON string and a `usage` object, set `AI_API_KEY=anything` and `AI_BASE_URL=http://host:port/v1` in `.env` (from the backend container the host is `host.docker.internal`) and restart the backend; the non-local `http` warning at startup is expected for such a fake.

**Phase 10 blocker: provider and VPS location.** The VPS location and the AI provider are still undecided (spec §8-8), and OpenAI is blocked from an Iranian VPS. Options: a VPS outside Iran, an OpenAI-compatible intermediary, or an egress proxy in front of `AI_BASE_URL`. Whatever is chosen must accept `response_format: json_schema` with `strict: true` and return `usage` (otherwise calls fail or the token counts in `ai_generations` stay empty and the cost query is blind). Until then production runs with an empty `AI_API_KEY`, which is a supported mode. The roadmap's Phase 10 milestone carries the same item.

**Gateway errors.** If the backend is down or too slow, nginx itself answers `/api/v1/` with the JSON envelope (`502 backend_unavailable`, `504 gateway_timeout`) instead of its HTML page; the backend's own error responses (including `503 ai_not_configured`) pass through untouched. The `compose-smoke` CI job stops the backend and checks the `502` JSON on `/api/v1/healthz`.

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

**End-to-end smoke and log audit.** On a fresh stack run, in this order (the smoke uses up the login limiter):

```bash
bash scripts/e2e-run.sh --secret-file /tmp/e2e-secrets   # E2E OK
bash scripts/check-logs.sh --secret-file /tmp/e2e-secrets # LOGS OK
bash scripts/smoke.sh                                     # SMOKE OK
rm -f /tmp/e2e-secrets
```

`e2e-run.sh` creates a throwaway counselor (`e2e-<time>@example.test`, random password never printed) and runs `scripts/e2e-smoke.sh` in a container on the compose network: login, `ai_enabled == false`, a student with two subjects, an approved plan, the student's link, PIN and daily report, the counselor's views, complete, analysis, generate-next and the 503 of regenerate-notes with AI off, then logout and archive. It needs the stack on `http://nginx` with `SESSION_COOKIE_SECURE=false` (plain http; the TLS overlay redirects). `check-logs.sh` fails unless every backend line is a JSON object (request lines with `request_id`, `method`, `route`, `status`, `duration_ms`), every nginx access line is JSON with no `/s/` uri, and neither the student's token nor PIN (the secret file written by `e2e-run.sh`) nor any `/s/<token>` or `pin` value is in any backend, nginx or backup log; `check-logs.sh --self-test` feeds it synthetic bad logs to prove each check can fail. With a compose env file other than `.env` pass `--env-file FILE` (or set `COMPOSE_ENV_FILES`); under Git Bash that must be a Windows path such as `C:\dir\prod.env`.

TLS, backups, and the VPS deployment are covered in Phase 10.
