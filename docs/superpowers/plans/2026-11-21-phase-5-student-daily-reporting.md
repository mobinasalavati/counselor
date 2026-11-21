# Phase 5 — Student Daily Reporting Implementation Plan
> phased-delivery: stage=phase-plan phase=5 roadmap=docs/superpowers/plans/2026-10-07-exam-counselor-assistant-roadmap.md planning_baseline=3e416bd86cacd86c8c3bb8c6cd36b2e67692029e status=complete

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A logged-in student can view their active plan (tasks plus raw cumulative progress) and submit, correct or back-fill daily reports for it, with the report date always decided by the server in Tehran time, the range and backfill rules enforced inside the write path, and no double counting; and approving a draft for an archived student is refused.

**Architecture:** One new service package `internal/reporting` (student-facing; every query is scoped by the session's `student_id`) sits on the sqlc store, beside the counselor-facing `students` and `plans` packages. `PUT /s/me/reports/:date` is a single transaction that takes `FOR SHARE` on the student row, then on the student's active plan row, validates the date against the locked plan, upserts the `daily_reports` row (its `ON CONFLICT` row lock serialises two submissions for one day) and then replaces that day's `task_progress` rows. The `httpapi` layer adds three routes behind the existing `RequireStudent` middleware. A small Phase 4 follow-up (approve refused for archived students) and the deferred `bindJSON` trailing-data hardening ride along because they are cheap and adjacent.

**Tech Stack:** Go 1.25, Gin v1.12, pgx v5, sqlc v1.27.0, PostgreSQL 16. No new Go modules and no new migration. Tests run only through Docker.

**Spec:** `docs/superpowers/specs/2026-10-07-exam-counselor-assistant-design-v2.md` (§3-1 time, §3-2 backfill, §3-3 errors, §3-4 authorization, §5-1 `daily_reports`/`task_progress`, §10 student endpoints). Roadmap: `docs/superpowers/plans/2026-10-07-exam-counselor-assistant-roadmap.md` (Phase 5). Style reference: `docs/superpowers/plans/2026-10-08-phase-4-students-subjects-and-plan-lifecycle.md`.

## Global Constraints

Every task's requirements include these (values copied from the spec, the roadmap and the user's decisions).

- Domain time zone is **`Asia/Tehran`**, fixed. `report_date` is decided by the server: the client never sends "today"; the `:date` path segment is validated against it. All dates are Gregorian `YYYY-MM-DD` (years 2000-2100) on the API; Jalali is a frontend concern.
- Backfill (spec §3-2): at most `REPORT_BACKFILL_DAYS` days back (default **7**, `config.Config.ReportBackfillDays`), never in the future, only inside the plan's `[start_date, end_date]`, only for the student's **active** plan; a plan that is no longer active accepts no report (409). Submitting a day twice **updates** it (upsert, idempotent); `UNIQUE (plan_id, report_date)` and `UNIQUE (task_id, daily_report_id)` are the integrity backstops.
- Error envelope `{"error": {"code", "message", "details"}}` with Persian messages: field problems are `400 validation_failed` with `details.fields`; no/expired session is `401`; resources of other users are `404` (never `403`); state conflicts are `409` with a code; oversized bodies are `413 payload_too_large` through `bindJSON`/`bindOptionalJSON`; rate limits are `429`.
- Authorization (spec §3-4): ownership is part of the SQL `WHERE`, never a separate `SELECT`. The student id comes from the `st_session` session (`StudentFrom(c).ID`) and nothing else: `student_id`, `plan_id` or any other ownership id in a request body is ignored, unknown body fields are ignored. Global `OriginCheck` (non-GET) and the 120/min session limiter apply to the new routes because they sit behind `RequireStudent`.
- Numeric columns are `numeric(10,2)`: use `internal/numeric` (`FromFloat` rejects NaN, Inf, negatives and more than two decimals; PostgreSQL itself would accept NaN). Counts are `int` columns.
- Lock order for every writer, from the carry-over in `backend/db/queries/plans.sql`: **student `FOR SHARE` -> plan -> task `FOR NO KEY UPDATE` -> subject `FOR SHARE`.** The plan lock is `FOR UPDATE` for status/date changes and `FOR SHARE` for task edits and report upserts. A report upsert takes the plan `FOR SHARE` **before** it compares the date with the plan's range, because `daily_reports` has no database range CHECK and plan edits/cancels take `FOR UPDATE`.
- Default `READ COMMITTED` transactions only (`txn.Run`). The `tasks_task_type_locked` / `task_progress_matches_task_type` triggers are race-free there; if a future change uses REPEATABLE READ or SERIALIZABLE, re-check the `tasks_task_type_locked` side (roadmap carry-over).
- Generated sqlc code is committed and CI diffs it: never hand-edit `backend/internal/store/*.sql.go`; regenerate with `docker compose -f docker-compose.dev.yml run --rm --no-deps backend go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.27.0 generate`.
- Host has no Go toolchain: run tests only as `docker compose -f docker-compose.dev.yml run --rm backend go test <pkg> -count=1` from the repo root `<repo root>`. Never `down -v`; never run compose commands concurrently. Run `gofmt -w` on every Go file you edit.
- Out of scope: counselor-side report reads (`GET /plans/:id/reports` is under the spec's analysis group and the Phase 5 roadmap text names only the student side; it lands with Phase 6), progress percentages and scores (Phase 6), any UI (Phases 7-8).

## Review Focus

Inputs and conditions the spec implies but does not spell out, most likely to bite first; each has a test in the named task.

1. A report filed at 00:30 Tehran time (still the previous day in UTC) must land on the Tehran date, and 23:59 must not roll over early. Tasks 3 and 4.
2. A student re-submits the same day (double click, two tabs, a retry after a timeout): one report row, one progress row per task, totals unchanged, and a task left out of the second submission is removed (PUT is full replacement). Task 4.
3. A `task_id` that belongs to another student, another plan or nothing at all must give the same `400 unknown_task` answer (no existence oracle). Tasks 4 and 6.
4. Hostile numbers: negative, three-decimal, absurdly large or fractional-JSON amounts and counts, an amount sent for a test task and counts for a study task, an entry with neither, duplicate task ids. Tasks 3, 4 and 6.
5. The counselor moves the plan dates, cancels the plan or archives the student while the student is submitting: no report may land outside the final range or on a non-active plan. Task 4 (deterministic lock tests).
6. A plan that has not started yet or whose days are all older than the backfill window: the student can still read the plan, with no reportable days, and every PUT is refused with a field error rather than a 500. Tasks 4 and 5.

## Ground truth at the start of Phase 5 (from `git log a580b8db925d9187f9d7bd3e84d0b41670c112fd..HEAD --stat`, HEAD `3e416bd`)

Phase 4 is complete: the range holds the Phase 4 plan, then 19 implementation/fix/docs commits.

- **Schema:** migrations `00001`-`00008`; `daily_reports` and `task_progress` exist (migration `00004`) with the composite FKs through `plan_id`, `UNIQUE (plan_id, report_date)`, `UNIQUE (task_id, daily_report_id)`, `chk_progress_shape`, `chk_progress_nonneg`; `00006` adds the triggers that tie progress shape to `tasks.task_type` (the matches-type trigger takes `FOR SHARE` on the task). No writer or reader of either table exists yet. No migration is needed in this phase.
- **Services:** `internal/students` (profiles, credentials, subjects), `internal/plans` (`Service{pool, q}`, `lockPlan`, `Approve` in `lifecycle.go`, `Detail` in `tasks.go`, conflict sentinels in `errors.go`), `internal/domain` (`ErrNotFound`, `ErrStudentArchived`, `FieldErrors`, `ValidationError`, `Conflict(code, msg).With(details)`, `ParseDate`, `PgDate`, `DateString`, `CleanText`/`CleanOptional`, `Opt[T]`, `PgError`), `internal/numeric` (`FromFloat`, `ToFloat`), `internal/txn` (`txn.Run(ctx, pool, func(q *store.Queries) error)`), `internal/config` (`Location`, `ReportBackfillDays` already parsed; `time/tzdata` embedded).
- **Locks already in the SQL:** `CreateDraftPlanForCounselor` and subject creation take the student row `FOR SHARE`; `LockPlanForCounselor` is `FOR UPDATE OF p` and carries the "Phase 5 must `FOR SHARE` the plan row" comment this phase fulfils; task mutations take the plan `FOR SHARE`, `GetTaskInPlan` takes the task `FOR NO KEY UPDATE`, `ListSubjectsByIDsForStudent` takes subjects `FOR SHARE`. `UpdatePlanDates` refuses a range that excludes an existing report (`reports_outside_range`).
- **HTTP:** `httpapi.Deps{Logger, DB, TrustedProxies, AllowedOrigins, Auth, Students, Plans, Limits, CookieSecure}`; `NewRouter` panics when `Students`/`Plans` come without `Auth`; `registerAuthRoutes` creates `requireCounselor` and `requireStudent` and registers `GET /api/v1/s/me`; `RequireStudent` (`student_auth.go`) puts `auth.Student{ID, Name, Track, Grade}` in the context for `StudentFrom(c)` and rejects archived students; `bindJSON`/`bindOptionalJSON` (`bind.go`) use `c.ShouldBindJSON` (413 on `*http.MaxBytesError`, else `400 invalid_json`); `writeServiceError` maps `ErrNotFound` -> 404, `*ValidationError` -> 400, `*ConflictError` -> 409; `NoStore()`.
- **Test patterns to reuse:** `httpapi_test`: `newAuthEnv`/`newAuthEnvWith` (real migrated DB, `fakeClock` fixed at 2026-10-08 09:00 UTC feeding the rate limiter), `e.call`, `e.seedCounselor`, `e.seedStudent(cid, token, pin)`, `tok(label)`, `verifyURL`, `pinBody`, `withCookie`, `rawJSON`, `decodeJSON[T]`, `errEnvelope`, `errorCode`, `counselorClient` (`newCounselor`, `createStudent`, `createSubject`, `createPlan`, `planStatus`), `e.insertPlan`, `e.insertTask`; `route_guard_test.go` (`publicRoutes`, `requiredRoutes`, `studentRoutes`, the anonymous-401 and wrong-session walkers); `wire_drift_test.go` (JSON-name drift guards); `cmd/server/router_test.go` (`TestBuildRouter_RegistersStudentAndPlanRoutes`). `plans_test`: `newEnv`, `env.counselor/student/subject/plan/task/report`, `waitForLockWaiter` (polls `pg_stat_activity`), `assertLifecycleColumns`, deterministic lock tests that hold a transaction open.
- **Deferred Phase 4 minors:** `bindJSON`/`bindOptionalJSON` accept trailing JSON after the first value (Task 1 fixes it; cheap, same file). The verify-pin and login handlers call `ShouldBindJSON` directly and are left alone.

## Design decisions (recorded so reviewers can challenge them)

1. **User decision, approve and archived students:** `Approve` answers `409 student_archived` (existing sentinel `domain.ErrStudentArchived`, no details) for a draft whose student is archived, including `replace_active`. Precedence: not found -> `plan_not_draft` (with `details.status`) -> `student_archived` -> `plan_empty` -> database conflicts. The archived read is not locked: archiving is a single UPDATE with no plan lock, so "archive commits just after the check" is indistinguishable from "approve first, archive second". Cancel and delete stay allowed for archived students (the counselor must be able to clean up).
2. **Package `internal/reporting`**, constructed as `reporting.New(pool, reporting.Options{Location, BackfillDays, Now})`. `Now` defaults to `time.Now` and exists so tests can pin the Tehran clock; `New` panics on a nil `Location` or `BackfillDays < 1` (config guarantees both).
3. **Today is computed in Go** from `Now().In(Location)` and passed to SQL as `today`/`earliest` date arguments, so the same instant decides the service-level checks and the SQL guard. It is never read from the client.
4. **Endpoints** (all behind `RequireStudent`, all `Cache-Control: no-store`): `GET /api/v1/s/me/plan`, `GET /api/v1/s/me/reports?from=&to=`, `PUT /api/v1/s/me/reports/:date`.
5. **`GET /s/me/plan`** returns the student's single active plan with its tasks and **raw cumulative sums** only: `done_so_far` (study: sum of `amount`; test: sum of correct+wrong+blank) and, for test tasks, `correct_total`/`wrong_total`/`blank_total`. No percentages, scores or colors (Phase 6). It also returns `today` and the reportable window (`earliest_report_date`, `latest_report_date`; both `null` when no day is reportable) so the client never computes Tehran time. It contains no counselor data (`student_id`, `source`, `previous_plan_id`, `updated_at` are absent). No active plan is `409 plan_not_active` (the spec's own example code).
6. **`PUT /s/me/reports/:date` is full replacement.** Body `{"note": string|null, "entries": [{"task_id", "amount"} | {"task_id", "correct", "wrong", "blank"}]}`. An absent note clears the note; the day's `task_progress` rows for tasks not in `entries` are deleted; `entries` may be empty or absent (a note-only or cleared day). At most 100 entries; note at most 2000 runes. `200` with the saved report. A study task takes `amount` only, a test task takes all three counts only.
7. **Error precedence:** (a) `:date` not a valid date, outside the backfill window, or the body malformed -> `400 validation_failed` (all pure-input problems reported together, no database work); (b) archived student -> `409 student_archived`; (c) no active plan -> `409 plan_not_active`; (d) date outside the locked plan's range, or entries not matching the plan's tasks -> `400 validation_failed`. Field codes: `date`: `invalid_date`, `in_the_future`, `too_old`, `outside_plan_range`; `note`: `too_long`, `invalid`; `entries`: `too_many`; `entries[i].task_id`: `required`, `duplicate`, `unknown_task`; `entries[i].amount`: `invalid_number`; `entries[i].correct|wrong|blank`: `invalid_count` (negative or above 1,000,000) or `required` (a partial set of counts); `entries[i]`: `empty_entry`, `mixed_shape`, `shape_mismatch`.
8. **Tasks of archived subjects remain reportable**; the spec only forbids new subjects/tasks for archived ones.
9. **`GET /s/me/reports`** lists the student's reports across all their plans, ascending by `report_date`, each with its entries, as `{"reports": [...]}` (never `null`). `from`/`to` are optional: `to` defaults to today, `from` defaults to `to` minus `REPORT_BACKFILL_DAYS`; `from > to` is `from: after_to`, a span over 366 days is `to: range_too_large`, a bad date is `from|to: invalid_date`. The query reaches reports through the student's plans, so it needs no new index.
10. **Counselor-facing report reads are not built** (see Global Constraints).

## API added by this phase

```
GET  /api/v1/s/me/plan                    -> active plan + tasks + raw cumulative sums + today/window
GET  /api/v1/s/me/reports?from=&to=       -> {"reports": [...]}
PUT  /api/v1/s/me/reports/:date           -> 200 saved report (upsert, full replacement)
POST /api/v1/plans/:id/approve            -> now also 409 student_archived
```

## File structure

Create:
- `backend/internal/reporting/{service.go,errors.go,window.go,validate.go,upsert.go,read.go}` and `{helpers_test.go,window_test.go,validate_test.go,upsert_test.go,upsert_lock_test.go,read_test.go}`
- `backend/db/queries/reports.sql` (+ generated `backend/internal/store/reports.sql.go`)
- `backend/internal/httpapi/{student_work_api.go,student_work_routes.go}` and `{student_work_env_test.go,student_work_api_test.go}`

Modify:
- `backend/internal/httpapi/bind.go`, `bind_internal_test.go`, `plans_api_test.go` (Tasks 1, 2)
- `backend/internal/plans/lifecycle.go`, `lifecycle_test.go` (Task 2)
- `backend/db/queries/plans.sql` (comment only; regenerates `plans.sql.go`) (Task 4)
- `backend/internal/httpapi/{router.go,auth_routes.go,authenv_test.go,route_guard_test.go,wire_drift_test.go}` (Task 6)
- `backend/cmd/server/{main.go,router_test.go}`, `README.md` (Tasks 2, 7)

---

### Task 1: bindJSON and bindOptionalJSON reject trailing JSON values

Deferred Phase 4 minor, taken because every new student write goes through the same binder and the fix is one helper in the file this phase already touches.

**Files:**
- Modify: `backend/internal/httpapi/bind.go`
- Test: `backend/internal/httpapi/bind_internal_test.go`, `backend/internal/httpapi/plans_api_test.go`

**Interfaces:**
- Consumes: `bindFailed(c, err)` (413 for `*http.MaxBytesError`, else `400 invalid_json`), `ValidationFailed`.
- Produces: unchanged signatures `bindJSON(c *gin.Context, dst any) bool` and `bindOptionalJSON(c *gin.Context, dst any) bool`; new behavior: after the first JSON value only whitespace may follow, otherwise `400 invalid_json`.

- [ ] **Step 1: Write the failing tests**

In `bind_internal_test.go` add `TestBindJSON_TrailingData` (table over `bindJSON` and `bindOptionalJSON`, each run with a `gin.CreateTestContext` whose request body is the literal text and `dst` a `struct{ A int \`json:"a"\` }`). Assertions: `{"a":1}` -> true; `{"a":1}` + `"\n  \t"` -> true; `{"a":1} garbage` -> false with 400 `invalid_json`; `{"a":1}{"b":2}` -> false 400; `{"a":1} {"a":2}` -> false 400 and `dst.A` is not trusted by callers (assert only the status). `bindOptionalJSON` only: empty body -> true, whitespace-only body -> true, `null` -> true, `{} {}` -> false 400. A body whose first value is within `http.MaxBytesReader`'s limit but whose trailing padding exceeds it (use `http.MaxBytesReader(rec, body, 16)` with `{"a":1}` + 40 spaces + `x`) -> false with 413 `payload_too_large`.

In `plans_api_test.go` add `TestApprove_TrailingJSONIsRejectedAndChangesNothing`: a draft with a task, `cn.cookieOpt()` + `rawJSON(\`{"replace_active":false} {"x":1}\`)` on `POST /api/v1/plans/:id/approve` -> 400 `invalid_json` and `cn.planStatus(id) == "draft"`.

- [ ] **Step 2: Run them to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/httpapi/ -run 'TestBindJSON_TrailingData|TestApprove_TrailingJSONIsRejectedAndChangesNothing' -count=1`
Expected: FAIL (trailing data is accepted today).

- [ ] **Step 3: Implement `decodeBody(c *gin.Context, dst any) error` in `bind.go` and route both binders through it**

`json.NewDecoder(c.Request.Body)`; a nil body counts as `io.EOF`; `Decode(dst)` first; then a second `Decode(&struct{}{})` must return `io.EOF` (a nil result or any other error means trailing data: return a sentinel `errTrailingData`, or the second error itself when it is a `*http.MaxBytesError`). `bindJSON` sends any error to `bindFailed`; `bindOptionalJSON` still lets a first-decode `io.EOF` through. The project uses no `binding:"..."` struct tags, so dropping gin's validator pass loses nothing; leave `auth_api.go` and `student_auth.go` on `ShouldBindJSON`.

- [ ] **Step 4: Run the full httpapi package**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/httpapi/ -count=1`
Expected: PASS (existing 413 and approve body-handling tests still pass).

- [ ] **Step 5: Commit**

```bash
git add backend/internal/httpapi/bind.go backend/internal/httpapi/bind_internal_test.go backend/internal/httpapi/plans_api_test.go
git commit -m "fix(httpapi): reject trailing JSON values after the first one in bindJSON and bindOptionalJSON"
```

---

### Task 2: block approving a draft for an archived student (service, HTTP and README)

User decision: approve for an archived student is `409 student_archived`. The existing test pins the opposite behavior and must change.

**Files:**
- Modify: `backend/internal/plans/lifecycle.go`
- Test: `backend/internal/plans/lifecycle_test.go`, `backend/internal/httpapi/plans_api_test.go`
- Modify: `README.md`

**Interfaces:**
- Consumes: `domain.ErrStudentArchived`, `store.Queries.GetOwnedStudentState(ctx, store.GetOwnedStudentStateParams{ID, CounselorID}) (bool, error)` (existing, counselor-scoped), `plans.ErrPlanNotDraft`, `plans.ErrPlanEmpty`.
- Produces: `(*plans.Service).Approve` additionally returns `domain.ErrStudentArchived` (HTTP 409 `student_archived` through `writeServiceError`, no `details`); signature unchanged.

- [ ] **Step 1: Rewrite the pinned test and add the cases (service)**

In `lifecycle_test.go` replace `TestApprove_AnExistingDraftOfAnArchivedStudentCanStillBeApproved` (and its "OPEN PRODUCT DECISION" comment) with `TestApprove_ArchivedStudentIsRefused`, using `e.draftWithTask`, then `UPDATE students SET is_archived = true`:
  - `Approve(ctx, cid, draft, false)` -> `errors.Is(err, domain.ErrStudentArchived)`; `e.status(draft) == "draft"`; `e.assertLifecycleColumns()`.
  - `replaceActive=true` with an active plan for the same student (non-overlapping ranges): same error, the old plan is still `active` and the draft still `draft`.
  - Precedence: a completed plan of an archived student -> `errors.Is(err, plans.ErrPlanNotDraft)` with `Details["status"] == "completed"`; an archived student's empty draft (no task) -> `ErrStudentArchived`, not `ErrPlanEmpty`.
  - A foreign counselor approving it -> `domain.ErrNotFound` (not `ErrStudentArchived`).
  - `Cancel` of that archived student's draft and of an archived student's active plan still succeed; `Delete` of a draft still succeeds (add as `TestCancelAndDelete_StillWorkForArchivedStudents`).

- [ ] **Step 2: Write the failing HTTP test**

In `plans_api_test.go` add `TestApprove_ArchivedStudentIs409StudentArchived`: counselor client creates a student, subject, draft plan with a task (existing helpers), archives the student via `POST /api/v1/students/:id/archive`, then `POST /api/v1/plans/:id/approve` -> 409, `errorCode == "student_archived"`, `Error.Details` empty, `cn.planStatus(id) == "draft"`; the same request with `{"replace_active": true}` is also `student_archived`; another counselor's request is 404 `not_found`.

- [ ] **Step 3: Run them to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/plans/ ./internal/httpapi/ -run 'ArchivedStudent|StillWorkForArchived' -count=1`
Expected: FAIL (approve currently succeeds).

- [ ] **Step 4: Implement the check in `Approve` (`lifecycle.go`)**

After the `CanTransition` check and before `CountTasksForPlan`, call `q.GetOwnedStudentState` with `p.StudentID` and the counselor id; `true` -> `return domain.ErrStudentArchived`; any error (including no rows, which cannot happen for an owned plan) -> `fmt.Errorf("check student: %w", err)`. Rewrite the doc comment paragraph that says the archived flag is "deliberately not consulted" to state the new rule and the precedence from design decision 1, including why the read is not locked.

- [ ] **Step 5: README**

In the `Plans and tasks` bullet about approve add: approving a draft for an archived student answers `409 student_archived` (also with `replace_active`); cancel and delete still work. The `409` list already names `student_archived`; no other README change here.

- [ ] **Step 6: Run both packages**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/plans/ ./internal/httpapi/ -count=1`
Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add backend/internal/plans/lifecycle.go backend/internal/plans/lifecycle_test.go backend/internal/httpapi/plans_api_test.go README.md
git commit -m "feat(plans): refuse approving a draft for an archived student with 409 student_archived"
```

---

### Task 3: reporting package foundation — Tehran clock, date window and input validation (no database)

Pure functions and the service shell, fully unit-testable without PostgreSQL. Later tasks add the SQL.

**Files:**
- Create: `backend/internal/reporting/service.go`, `errors.go`, `window.go`, `validate.go`
- Test: `backend/internal/reporting/window_test.go`, `validate_test.go`

**Interfaces:**
- Consumes: `domain.ParseDate`, `domain.FieldErrors`, `domain.CleanOptional`, `domain.Conflict`, `numeric.FromFloat`.
- Produces (used by Tasks 4-6):
  - `type Options struct { Location *time.Location; BackfillDays int; Now func() time.Time }`
  - `type Service struct { pool *pgxpool.Pool; q *store.Queries; loc *time.Location; backfill int; now func() time.Time }`; `func New(pool *pgxpool.Pool, o Options) *Service` (panics on nil `Location` or `BackfillDays < 1`; `Now` nil -> `time.Now`); `func (s *Service) today() time.Time` (UTC-midnight `time.Time` holding the Tehran calendar date of `now()`).
  - `var ErrPlanNotActive = domain.Conflict("plan_not_active", "برنامهٔ فعالی برای ثبت گزارش وجود ندارد")`
  - `func tehranToday(now time.Time, loc *time.Location) time.Time`
  - `func dateProblem(date, today time.Time, backfillDays int) string` -> `""`, `"in_the_future"` or `"too_old"`
  - `func reportableRange(planStart, planEnd, today time.Time, backfillDays int) (earliest, latest time.Time, ok bool)` (earliest = max(planStart, today-backfillDays); latest = min(planEnd, today); `ok` false when earliest > latest)
  - `type EntryInput struct { TaskID int64 \`json:"task_id"\`; Amount *float64 \`json:"amount"\`; Correct *int \`json:"correct"\`; Wrong *int \`json:"wrong"\`; Blank *int \`json:"blank"\` }`
  - `type UpsertInput struct { Note *string \`json:"note"\`; Entries []EntryInput \`json:"entries"\` }`
  - `type cleanedEntry struct { taskID int64; amount pgtype.Numeric; hasAmount bool; correct, wrong, blank int32; hasCounts bool }` and `type cleanedReport struct { note pgtype.Text; entries []cleanedEntry }`
  - `func cleanInput(in UpsertInput, fe domain.FieldErrors) cleanedReport` (records field errors with the codes of design decision 7; `maxEntries = 100`, `maxNoteRunes = 2000`, `maxCount = 1_000_000`)

- [ ] **Step 1: Write the failing window tests (`window_test.go`, package `reporting`)**

`TestTehranToday`: `2026-10-08T20:29:59Z` -> `2026-10-08`; `2026-10-08T20:30:00Z` (00:00 next day in Tehran, UTC+03:30) -> `2026-10-09`; `2026-10-08T21:00:00Z` (00:30 Tehran) -> `2026-10-09`; a UTC instant on 2026-01-01 00:10 -> `2026-01-01`. Results are UTC midnights (`t.Equal(time.Date(y, m, d, 0, 0, 0, 0, time.UTC))`).
`TestDateProblem` with today `2026-10-09`, backfill 7: `2026-10-09` -> `""`; `2026-10-10` -> `in_the_future`; `2026-10-02` -> `""` (exactly 7 days back); `2026-10-01` -> `too_old`.
`TestReportableRange`: plan `2026-10-01..2026-10-31`, today `2026-10-09`, backfill 7 -> `2026-10-02..2026-10-09`; plan starting `2026-10-08` -> earliest `2026-10-08`; plan ending `2026-10-05` -> latest `2026-10-05`; a plan that starts tomorrow -> `ok == false`; a plan that ended 8+ days ago -> `ok == false`.

- [ ] **Step 2: Write the failing validation tests (`validate_test.go`)**

`TestCleanInput` table (each case builds `UpsertInput`, calls `cleanInput(in, fe)` and compares `fe` to the expected map; a valid case compares the cleaned values):
  - valid: study `{task_id:1, amount: 2.5}` plus test `{task_id:2, correct:5, wrong:3, blank:2}` plus note `"  خوب بود  "` -> no errors, note trimmed, amount stored as `2.50`, counts int32.
  - note: 2000 runes ok, 2001 -> `note: too_long`, NUL or invalid UTF-8 -> `note: invalid`, `"   "` and nil -> NULL note, no error.
  - `entries` of length 101 -> `entries: too_many`; empty and nil entries -> ok.
  - `task_id` 0 or negative -> `entries[0].task_id: required`; the same id twice -> `entries[1].task_id: duplicate`.
  - amounts `math.NaN()`, `math.Inf(1)`, `-1`, `1.005`, `1e9` -> `entries[0].amount: invalid_number`; `0` and `0.5` ok.
  - counts: `-1` -> `entries[0].correct: invalid_count`; `1_000_001` -> `invalid_count`; `1_000_000` ok; only `correct` and `wrong` present -> `entries[0].blank: required`.
  - `amount` together with any count -> `entries[0]: mixed_shape`; nothing at all -> `entries[0]: empty_entry`.
  - several problems in different entries are all reported (first problem per key wins, per `FieldErrors.Add`).
`TestNew_PanicsOnBadOptions`: nil `Location` and `BackfillDays: 0` both panic (pass a nil pool).
`TestEntryInputWireNames`: reflection check that `EntryInput` JSON names are exactly `task_id, amount, correct, wrong, blank` and `UpsertInput`'s are `note, entries` (pins the wire contract; unknown client keys such as `student_id` are simply not fields).

- [ ] **Step 3: Run them to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/reporting/ -count=1`
Expected: FAIL to compile (package does not exist).

- [ ] **Step 4: Implement the files listed under Produces**

`service.go` holds `Options`, `Service`, `New`, `today`, and the package doc: it describes the student-facing scope and the lock order from Global Constraints (student `FOR SHARE` -> plan -> daily_report row -> task rows via the progress trigger -> subject; the report row comes after the plan lock and before any `task_progress` write, and nothing takes a task lock and then a report row, so there is no cycle with `UpdateTask`, which locks plan -> task -> subject). `tehranToday` converts `now.In(loc)` to `time.Date(y, m, d, 0,0,0,0, time.UTC)`. `cleanInput` mirrors the table constraints (`chk_progress_shape`, `chk_progress_nonneg`) so the student gets field errors, not database errors; amounts go through `numeric.FromFloat` and any error is `invalid_number`.

- [ ] **Step 5: Run the package, gofmt and vet**

Run: `docker compose -f docker-compose.dev.yml run --rm backend sh -c "gofmt -l ./internal/reporting && go vet ./internal/reporting/ && go test ./internal/reporting/ -count=1"`
Expected: no gofmt output, `ok  	konkoor/internal/reporting`.

- [ ] **Step 6: Commit**

```bash
git add backend/internal/reporting
git commit -m "feat(reporting): add the Tehran clock, report date window and input validation"
```

---

### Task 4: report queries (sqlc) + upsert service with the lock order proven

The write path. The SQL carries the ownership predicate, the active-plan rule, the range and the backfill window as a second line of defence behind the service's field errors.

**Files:**
- Create: `backend/db/queries/reports.sql` (+ regenerated `backend/internal/store/reports.sql.go`)
- Modify: `backend/db/queries/plans.sql` (comment only), regenerating `backend/internal/store/plans.sql.go`
- Create: `backend/internal/reporting/upsert.go`
- Test: `backend/internal/reporting/helpers_test.go`, `upsert_test.go`, `upsert_lock_test.go`

**Interfaces:**
- Consumes: Task 3 (`Service`, `Options`, `cleanInput`, `reportableRange`, `dateProblem`, `ErrPlanNotActive`, `UpsertInput`), `txn.Run`, `domain.ErrStudentArchived`, `domain.ErrNotFound`, `domain.ValidationError`.
- Produces:
  - Queries (names are the generated method names): `LockStudentShare(ctx, id int64) (bool /*is_archived*/, error)`, `LockActivePlanShareForStudent(ctx, studentID int64) (store.StudyPlan, error)`, `ListTaskTypesForPlan(ctx, {PlanID, StudentID}) ([]{ID int64; TaskType string}, error)`, `UpsertDailyReport(ctx, {PlanID, StudentID, ReportDate, Note, Earliest, Today}) (store.DailyReport, error)`, `UpsertTaskProgress(ctx, {PlanID, TaskID, DailyReportID, StudentID, Amount, CorrectCount, WrongCount, BlankCount}) (int64 /*rows*/, error)` (`:execrows`), `DeleteTaskProgressExcept(ctx, {DailyReportID, PlanID, KeepTaskIds []int64}) (int64, error)`, `ListProgressForReports(ctx, {ReportIds []int64, StudentID}) ([]row, error)` (reused by Task 5).
  - `type Entry struct { TaskID int64 \`json:"task_id"\`; Amount *float64 \`json:"amount"\`; Correct *int32 \`json:"correct"\`; Wrong *int32 \`json:"wrong"\`; Blank *int32 \`json:"blank"\` }`
  - `type Report struct { PlanID int64 \`json:"plan_id"\`; ReportDate string \`json:"report_date"\`; Note *string \`json:"note"\`; Entries []Entry \`json:"entries"\`; CreatedAt time.Time \`json:"created_at"\`; UpdatedAt time.Time \`json:"updated_at"\` }` (`Entries` never nil, ordered by `task_id`; no ids of the student or the report row)
  - `func (s *Service) Upsert(ctx context.Context, studentID int64, date string, in UpsertInput) (Report, error)`

- [ ] **Step 1: Write the SQL (`reports.sql`)**

Comment header: every statement is scoped by `student_id` from the session; lock order student -> plan -> report row -> task rows. Statements (use `sqlc.arg`/`sqlc.narg`):
  - `LockStudentShare :one`: `SELECT s.is_archived FROM students s WHERE s.id = sqlc.arg(id) FOR SHARE OF s;` (a concurrent archive waits for the report, or the report sees the archive).
  - `LockActivePlanShareForStudent :one`: `SELECT p.* FROM study_plans p WHERE p.student_id = sqlc.arg(student_id) AND p.status = 'active' FOR SHARE OF p;` Comment: counselor edits and cancels take `FOR UPDATE` on this row, so they wait for an in-flight report, and a plan cancelled while this waits stops matching (the WHERE is re-evaluated after the wait).
  - `ListTaskTypesForPlan :many`: `SELECT t.id, t.task_type FROM tasks t WHERE t.plan_id = sqlc.arg(plan_id) AND t.student_id = sqlc.arg(student_id) ORDER BY t.id;`
  - `UpsertDailyReport :one`:
    ```sql
    INSERT INTO daily_reports (plan_id, student_id, report_date, note)
    SELECT p.id, p.student_id, sqlc.arg(report_date)::date, sqlc.narg(note)::text
    FROM study_plans p
    WHERE p.id = sqlc.arg(plan_id) AND p.student_id = sqlc.arg(student_id) AND p.status = 'active'
      AND sqlc.arg(report_date)::date BETWEEN p.start_date AND p.end_date
      AND sqlc.arg(report_date)::date BETWEEN sqlc.arg(earliest)::date AND sqlc.arg(today)::date
    ON CONFLICT (plan_id, report_date) DO UPDATE SET note = EXCLUDED.note
    RETURNING *;
    ```
    Comment: this is the roadmap's "upsert enforces range, backfill window and active-only"; the `ON CONFLICT ... DO UPDATE` row lock is what serialises two submissions of one day, so it must run before any `task_progress` write.
  - `UpsertTaskProgress :execrows`: `INSERT INTO task_progress (plan_id, task_id, daily_report_id, amount, correct_count, wrong_count, blank_count) SELECT t.plan_id, t.id, sqlc.arg(daily_report_id), sqlc.narg(amount), sqlc.narg(correct_count), sqlc.narg(wrong_count), sqlc.narg(blank_count) FROM tasks t WHERE t.id = sqlc.arg(task_id) AND t.plan_id = sqlc.arg(plan_id) AND t.student_id = sqlc.arg(student_id) ON CONFLICT (task_id, daily_report_id) DO UPDATE SET amount = EXCLUDED.amount, correct_count = EXCLUDED.correct_count, wrong_count = EXCLUDED.wrong_count, blank_count = EXCLUDED.blank_count;` (add explicit casts so sqlc types the narg parameters as `numeric`/`int`).
  - `DeleteTaskProgressExcept :execrows`: `DELETE FROM task_progress WHERE daily_report_id = sqlc.arg(daily_report_id) AND plan_id = sqlc.arg(plan_id) AND NOT (task_id = ANY(sqlc.arg(keep_task_ids)::bigint[]));` Comment: callers MUST pass a non-nil (possibly empty) slice; a NULL array makes the predicate NULL and deletes nothing.
  - `ListProgressForReports :many`: `SELECT tp.daily_report_id, tp.task_id, tp.amount, tp.correct_count, tp.wrong_count, tp.blank_count FROM task_progress tp JOIN daily_reports r ON r.id = tp.daily_report_id WHERE tp.daily_report_id = ANY(sqlc.arg(report_ids)::bigint[]) AND r.student_id = sqlc.arg(student_id) ORDER BY tp.daily_report_id, tp.task_id;`
In `plans.sql` replace the "Phase 5: the daily-report upsert must ..." paragraph of `LockPlanForCounselor` with the fulfilled statement: `reporting` takes the plan `FOR SHARE` (`LockActivePlanShareForStudent`) before comparing the report date with the range; keep the explanation of why.

- [ ] **Step 2: Regenerate sqlc and confirm it compiles**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps backend go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.27.0 generate`, then `docker compose -f docker-compose.dev.yml run --rm --no-deps backend go build ./...`
Expected: `reports.sql.go` created, `plans.sql.go` comment updated, build succeeds. If sqlc picks `interface{}` for a `narg`, add the cast in the SQL and regenerate; never edit generated files.

- [ ] **Step 3: Write the test helpers (`helpers_test.go`, package `reporting_test`)**

Same shape as `backend/internal/plans/helpers_test.go` (copy: `ctx`, `seq`, `ptr`, `day`, `insertID`, `exec`, `count`, `counselor`, `student`, `subject`, `plan`, `status`, `waitForLockWaiter`) with: `type env struct { t; pool; svc *reporting.Service; now *atomic.Pointer[time.Time] }`; `newEnv(t)` builds `reporting.New(pool, reporting.Options{Location: tehran, BackfillDays: 7, Now: ...})` with the clock set to `2026-10-08T09:00:00Z` (today 2026-10-08 in Tehran); `e.setNow(string RFC3339)`; `e.studyTask(planID, studentID, subjectID int64) int64` (study, unit `page`, target 50); `e.testTask(...)` (test, unit `question`, target 100); `e.activePlanWithTasks()` returning `{sid, planID, studyID, testID}` for plan `2026-10-01..2026-10-31`; `e.progressCount(reportDate)`.

- [ ] **Step 4: Write the failing upsert tests (`upsert_test.go`)**

  - `TestUpsert_CreatesReportAndEntries`: two entries (study amount 2.5, test 5/3/2) for `2026-10-08` -> report with `ReportDate "2026-10-08"`, note, entries ordered by task id with the right nullable fields (study: `Amount` set, counts nil; test: counts set, `Amount` nil); DB has 1 `daily_reports` row and 2 `task_progress` rows.
  - `TestUpsert_TehranMidnightBoundary`: clock `2026-10-08T21:00:00Z` (00:30 on the 9th in Tehran) -> date `2026-10-09` accepted and `2026-10-08` accepted (backfill), while at clock `2026-10-08T20:29:59Z` the date `2026-10-09` is `date: in_the_future`.
  - `TestUpsert_ResubmitUpdatesInPlace_NoDoubleCounting`: submit, then submit again with changed amounts/counts and a new note -> still 1 report row, 2 progress rows, values replaced, `updated_at` not earlier than before, `created_at` unchanged; a third identical submission changes nothing observable. Summing amounts after three submissions equals the last value, not 3x.
  - `TestUpsert_IsFullReplacement`: first submit two entries, second submit only the study entry -> the test task's progress row is gone; third submit with `Entries: []EntryInput{}` and then with `nil` removes all progress rows (this pins the non-nil `keep_task_ids` slice) while the report row and its note semantics follow the input (`Note` nil clears it).
  - `TestUpsert_ShapeSwapsAreImpossible`: a study entry for a test task and a test-shaped entry for a study task -> `ValidationError` with `entries[0]: shape_mismatch`; nothing written (`daily_reports` count unchanged, i.e. the transaction rolled back).
  - `TestUpsert_UnknownTaskIsTheSameForForeignAndMissing`: a task of another student's active plan, a task of this student's old completed plan, and id 999999 all give exactly `entries[0].task_id: unknown_task` (compare the whole `Fields` map); nothing written.
  - `TestUpsert_DateWindowAndPlanRange`: with today 2026-10-08, backfill 7, plan `2026-10-05..2026-10-31`: `2026-10-04` (before plan start but inside the window) -> `date: outside_plan_range`; `2026-10-05` ok; plan ending `2026-10-06` and date `2026-10-07` -> `outside_plan_range`; `2026-09-30`-style dates older than the window -> `too_old` and no rows are written; malformed `"2026-13-45"`, `"26-10-08"`, `""` -> `date: invalid_date`; all pure-input errors (date + note + entries) come back together in one `ValidationError`.
  - `TestUpsert_NoActivePlan`: no plan at all, only a draft, only a completed, only a cancelled plan -> `errors.Is(err, reporting.ErrPlanNotActive)` for each; and an input error (bad note) still wins over `plan_not_active` (precedence 7a before 7c).
  - `TestUpsert_ArchivedStudent`: after `UPDATE students SET is_archived = true` -> `errors.Is(err, domain.ErrStudentArchived)`; an unknown student id -> `domain.ErrNotFound`.
  - `TestUpsert_IgnoresOwnershipFromTheCaller_AndIsolatesStudents`: two students with active plans and tasks; student A submitting entries for student B's task id gets `unknown_task` and B's tables are untouched; A's report lands on A's plan only.
  - `TestUpsert_ArchivedSubjectTaskStillReportable`: archive the subject of a task, then submit -> success.
  - `TestUpsert_DatabaseGuardIsIndependentOfTheServiceChecks`: call `q.UpsertDailyReport` directly (through `store.New(pool)`) with a date outside the plan range, a date outside the window, and a non-active plan -> `pgx.ErrNoRows` each (the SQL guard, not just the service, enforces the rules); and `q.UpsertTaskProgress` with a task id of another student -> 0 rows affected.

- [ ] **Step 5: Write the failing lock tests (`upsert_lock_test.go`)**

Follow the Phase 4 deterministic style (`waitForLockWaiter`, no sleeps):
  - `TestUpsert_WaitsForPlanDateChangeAndSeesTheNewRange`: open a raw transaction that runs `SELECT ... FROM study_plans WHERE id=$1 FOR UPDATE` then `UPDATE study_plans SET end_date = '2026-10-06'` (the counselor's edit); start `Upsert` for `2026-10-07` in a goroutine; `e.waitForLockWaiter()`; commit the transaction; the goroutine returns `ValidationError` `date: outside_plan_range` and no report row exists.
  - `TestUpsert_WaitsForCancelAndReportsPlanNotActive`: same with `UPDATE study_plans SET status = 'cancelled'` -> `ErrPlanNotActive`, no report row.
  - `TestUpsert_BlocksACounselorDateChangeUntilItCommits`: hold an `Upsert` transaction open by running the queries manually (`txn`-style: `LockStudentShare`, `LockActivePlanShareForStudent`, `UpsertDailyReport`) in a raw transaction; start `plans.Service.Update` shrinking the range to exclude the report date in a goroutine (import `internal/plans`; use `plans.New(pool)`); `waitForLockWaiter`; commit; `Update` returns `plans.ErrReportsOutsideRange` (the lock makes the existing guard reliable).
  - `TestUpsert_WaitsForStudentArchive`: a raw transaction holds `UPDATE students SET is_archived = true` open; `Upsert` waits; after commit it returns `ErrStudentArchived`.
  - `TestUpsert_ConcurrentSubmissionsOfOneDayStaySerialisable`: 8 goroutines `Upsert` the same date with different amounts for the same two tasks; afterwards exactly 1 report row, exactly 2 progress rows, and the stored values equal those of one of the submissions in full (never a mix). Run it under `-race`.
  - `TestUpsert_TaskTypeTriggerSeesNoRaceUnderReadCommitted`: assert `SHOW transaction_isolation` inside a `txn.Run` callback is `read committed` (documents the roadmap carry-over; fails loudly if the default ever changes).

- [ ] **Step 6: Run them to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/reporting/ -run 'TestUpsert' -count=1`
Expected: FAIL (`Upsert` undefined).

- [ ] **Step 7: Implement `Upsert` (`upsert.go`)**

Flow, in this order (design decision 7): (1) `domain.ParseDate(date)` failure -> field `date: invalid_date`; else `dateProblem` -> `date: <code>`; (2) `cleanInput`; return one `fe.Err()` if anything is recorded; (3) inside `txn.Run`: `LockStudentShare` (`pgx.ErrNoRows` -> `domain.ErrNotFound`; archived -> `domain.ErrStudentArchived`), then `LockActivePlanShareForStudent` (`pgx.ErrNoRows` -> `ErrPlanNotActive`), then the date must lie in `[plan.StartDate, plan.EndDate]` else `date: outside_plan_range`, then `ListTaskTypesForPlan` and per-entry checks (`entries[i].task_id: unknown_task`, `entries[i]: shape_mismatch`) with all entry errors collected before returning, then `UpsertDailyReport` (`pgx.ErrNoRows` here means the guard disagreed with the checks above: return a wrapped internal error, not a conflict), then one `UpsertTaskProgress` per entry (0 rows affected -> internal error), then `DeleteTaskProgressExcept` with a non-nil `keep_task_ids`, then `ListProgressForReports` for the one report id to build the `Report` (amounts via `numeric.ToFloat`, dates via `domain.DateString`). Wrap database errors with `fmt.Errorf("...: %w", err)` (a canceled context surfaces as 500 without an error log via `writeServiceError`).

- [ ] **Step 8: Run the package with the race detector, gofmt and vet**

Run: `docker compose -f docker-compose.dev.yml run --rm backend sh -c "gofmt -l ./internal && go vet ./... && go test ./internal/reporting/ ./internal/plans/ ./internal/store/ -race -count=1"`
Expected: no gofmt output, all `ok`.

- [ ] **Step 9: Commit**

```bash
git add backend/db/queries/reports.sql backend/db/queries/plans.sql backend/internal/store backend/internal/reporting
git commit -m "feat(reporting): add the daily report upsert under the student, plan and report lock order

The upsert share-locks the student and the active plan row before comparing the report date
with the plan range (daily_reports has no range CHECK and plan edits take FOR UPDATE), enforces
range, backfill window and active-only in the SQL as well as in the service, and replaces the
day's task_progress rows so a resubmission never double counts."
```

---

### Task 5: student read services — active plan with cumulative sums, report list

**Files:**
- Modify: `backend/db/queries/reports.sql` (+ regenerated `reports.sql.go`)
- Create: `backend/internal/reporting/read.go`
- Test: `backend/internal/reporting/read_test.go`

**Interfaces:**
- Consumes: Task 3 (`tehranToday`/`today`, `reportableRange`, `ErrPlanNotActive`), Task 4 (`Report`, `Entry`, `ListProgressForReports`, helpers).
- Produces:
  - Queries: `GetActivePlanForStudentSelf(ctx, studentID int64) (store.StudyPlan, error)` (no lock; `WHERE student_id = $1 AND status = 'active'`), `ListTasksWithTotalsForPlan(ctx, {PlanID, StudentID}) ([]row, error)` (tasks joined to their subject name and `LEFT JOIN task_progress`, grouped per task: `SUM(amount)` as numeric, `SUM(correct_count)`, `SUM(wrong_count)`, `SUM(blank_count)` as `::bigint`, all `COALESCE(...,0)`), `ListReportsForStudentInRange(ctx, {StudentID, FromDate, ToDate}) ([]store.DailyReport, error)` (joins `study_plans p ON p.id = r.plan_id` with `p.student_id = $student AND r.student_id = $student`, `ORDER BY r.report_date`).
  - `type PlanSummary struct { ID int64 \`json:"id"\`; StartDate string \`json:"start_date"\`; EndDate string \`json:"end_date"\`; ActivatedAt *time.Time \`json:"activated_at"\` }`
  - `type PlanTask struct { ID int64 \`json:"id"\`; SubjectID int64 \`json:"subject_id"\`; SubjectName string \`json:"subject_name"\`; Title string \`json:"title"\`; TaskType string \`json:"task_type"\`; TargetValue float64 \`json:"target_value"\`; Unit string \`json:"unit"\`; Weight int32 \`json:"weight"\`; DoneSoFar float64 \`json:"done_so_far"\`; CorrectTotal *int64 \`json:"correct_total"\`; WrongTotal *int64 \`json:"wrong_total"\`; BlankTotal *int64 \`json:"blank_total"\` }` (the three totals are non-nil only for test tasks)
  - `type StudentPlan struct { Plan PlanSummary \`json:"plan"\`; Tasks []PlanTask \`json:"tasks"\`; Today string \`json:"today"\`; EarliestReportDate *string \`json:"earliest_report_date"\`; LatestReportDate *string \`json:"latest_report_date"\` }`
  - `func (s *Service) ActivePlan(ctx context.Context, studentID int64) (StudentPlan, error)` (no active plan -> `ErrPlanNotActive`)
  - `func (s *Service) List(ctx context.Context, studentID int64, from, to string) ([]Report, error)` (`""` = default, rules of design decision 9; never returns nil)

- [ ] **Step 1: Write the failing tests (`read_test.go`)**

  - `TestActivePlan_ReturnsTasksWithRawCumulativeSums`: active plan with a study task and a test task; reports on two days (study 2 + 3.5; test 5/3/2 + 10/1/4) -> study `DoneSoFar 5.5`, test `DoneSoFar 25`, `CorrectTotal 15`, `WrongTotal 4`, `BlankTotal 6`; the study task's three totals are nil; a task with no progress has `DoneSoFar 0` (not NaN, not missing); tasks ordered by id; `Today "2026-10-08"`, `EarliestReportDate "2026-10-01"` and `LatestReportDate "2026-10-08"` for plan `2026-10-01..2026-10-31`.
  - `TestActivePlan_NoReportableDays`: plan starting tomorrow -> both window fields nil but the plan and tasks are returned; plan that ended 20 days ago and is still `active` -> both nil.
  - `TestActivePlan_StatesAndIsolation`: only draft / completed / cancelled -> `ErrPlanNotActive`; another student's data never appears; JSON-encode the result and assert the keys `student_id`, `source`, `previous_plan_id`, `updated_at`, `counselor_id` do not occur in the output.
  - `TestActivePlan_WindowFollowsTheTehranClock`: with the clock at `2026-10-08T21:00:00Z`, `today` is `2026-10-09`.
  - `TestList_DefaultsAndRanges`: reports on 2026-10-01 (plan A, completed) and 2026-10-06/08 (plan B, active) for one student -> default call (today 2026-10-08, window 7 days) returns the 10-06 and 10-08 reports ascending with their entries; explicit `from=2026-10-01&to=2026-10-08` returns all three, across both plans; `from` only; `to` only; a range with no reports -> empty non-nil slice.
  - `TestList_Validation`: `from` after `to` -> `from: after_to`; span of 367 days -> `to: range_too_large`; 366 days ok; `from`/`to` of `"abc"` -> `from|to: invalid_date`; both errors reported together.
  - `TestList_IsolatedPerStudent`: another student's reports in the same date range never appear, nor their entries.

- [ ] **Step 2: Run them to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/reporting/ -run 'TestActivePlan|TestList' -count=1`
Expected: FAIL to compile.

- [ ] **Step 3: Add the three queries, regenerate sqlc, implement `read.go`**

Regenerate with the sqlc command from Global Constraints and `go build ./...`. `ActivePlan` computes `Today` from `s.today()` and the window from `reportableRange` (nil pointers when `ok` is false). `DoneSoFar`: study = amount total; test = correct+wrong+blank. `List` fetches reports, then entries in one `ListProgressForReports` call with all report ids and groups them in Go; empty input must not call the entries query with a NULL array (pass `[]int64{}`).

- [ ] **Step 4: Run the package, gofmt and vet**

Run: `docker compose -f docker-compose.dev.yml run --rm backend sh -c "gofmt -l ./internal && go vet ./... && go test ./internal/reporting/ -race -count=1"`
Expected: no gofmt output, `ok`.

- [ ] **Step 5: Commit**

```bash
git add backend/db/queries/reports.sql backend/internal/store backend/internal/reporting
git commit -m "feat(reporting): add the student's active plan view with raw cumulative sums and the report list"
```

---

### Task 6: HTTP layer for the student routes — handlers, route registration, route guard and wire contract

**Files:**
- Create: `backend/internal/httpapi/student_work_api.go`, `student_work_routes.go`
- Modify: `backend/internal/httpapi/router.go`, `auth_routes.go`
- Test: `backend/internal/httpapi/student_work_env_test.go`, `student_work_api_test.go`; modify `authenv_test.go`, `route_guard_test.go`, `wire_drift_test.go`

**Interfaces:**
- Consumes: Tasks 3-5 (`reporting.Service`, `UpsertInput`, `Report`, `StudentPlan`, `ErrPlanNotActive`), `RequireStudent`, `StudentFrom(c)`, `bindJSON`, `writeServiceError`, `NoStore()`.
- Produces:
  - `Deps.Reporting *reporting.Service` (`// nil disables the student plan and report routes`); `NewRouter` panics when `Reporting != nil && Auth == nil` (extend the existing guard and message).
  - `type studentWorkAPI struct { logger *slog.Logger; svc *reporting.Service }` with `plan`, `listReports`, `putReport` handlers; `func registerStudentWorkRoutes(v1 *gin.RouterGroup, d Deps, requireStudent gin.HandlerFunc)` registering a `v1.Group("/s/me", NoStore(), requireStudent)` with `GET /plan`, `GET /reports`, `PUT /reports/:date` (not `""`, which would collide with the existing `GET /s/me`); called from `registerAuthRoutes` right after the `studentMe` registration, only when `d.Reporting != nil`.
  - Responses: `GET /s/me/plan` -> `200` `StudentPlan`; `GET /s/me/reports` -> `200 {"reports": [...]}`; `PUT /s/me/reports/:date` -> `200` `Report`. Handlers pass `StudentFrom(c).ID`, `c.Param("date")`, `c.Query("from")`, `c.Query("to")` and the decoded `reporting.UpsertInput` straight to the service; nothing else from the request reaches an ownership decision.

- [ ] **Step 1: Test environment helpers (`student_work_env_test.go`)**

In `authenv_test.go` add the dependency `Reporting: reporting.New(pool, reporting.Options{Location: tehran, BackfillDays: 7, Now: clock.Now})` (`tehran, _ := time.LoadLocation("Asia/Tehran")`; the shared `fakeClock` stands at 2026-10-08 09:00 UTC, so today is 2026-10-08 in Tehran). In the new file: `type studentClient struct { e *authEnv; id int64; cookie string }`; `(e *authEnv) newStudent(counselorID int64, label string) *studentClient` (seeds with `e.seedStudent(cid, tok(label), "1234")` and logs in through `verifyURL`/`pinBody`, reading the `httpapi.StudentCookie`); `(s *studentClient) do(method, target string, body any, opts ...reqOpt)`; `(e *authEnv) insertStudyTask(planID, studentID, subjectID int64) int64` and an `insertTask` variant that returns the id (check the existing `insertTask` in `plans_api_test.go` first and extend rather than duplicate); `(e *authEnv) activePlanFor(studentID int64) (planID, studyTaskID, testTaskID int64)` for plan `2026-10-01..2026-10-31`.

- [ ] **Step 2: Write the failing HTTP tests (`student_work_api_test.go`)**

  - `TestStudentPlan_ShowsActivePlanWithoutCounselorData`: 200; JSON has `plan`, `tasks`, `today == "2026-10-08"`, window fields, the tasks' `done_so_far`; keys `student_id`, `source`, `previous_plan_id`, `updated_at` absent from the raw body; `Cache-Control: no-store`. With no active plan -> 409 `plan_not_active`.
  - `TestPutReport_CreateThenCorrect`: PUT `2026-10-08` with a study and a test entry -> 200 with entries; `GET /s/me/reports` shows it; a second PUT with changed numbers -> 200, still one report in the list, numbers replaced, `GET /s/me/plan` totals reflect only the second submission.
  - `TestPutReport_FieldErrors`: bodies for each code of design decision 7 via `rawJSON`: bad date in the path (`/reports/2026-13-01`, `/reports/abc`), future date, 8 days back, outside plan range, note too long, 101 entries, duplicate task id, negative/three-decimal amount, `1e400` (JSON overflow -> `400 invalid_json`), fractional count `1.5` (`400 invalid_json`), amount on a test task, counts on a study task, empty entry. Each is `400 validation_failed` (or `invalid_json`) with the expected `details.fields`, and nothing is written (count `daily_reports` through `e.pool`).
  - `TestPutReport_UnknownTaskForeignAndMissingAreIdentical`: another student's task id and a missing id produce byte-identical error bodies.
  - `TestPutReport_IgnoresOwnershipFieldsAndUnknownKeys`: body with `student_id`, `plan_id`, `id`, `daily_report_id`, `report_date` at top level and inside the entry -> 200; the report is stored for the session's student and plan and for the path date, not for the body's values.
  - `TestPutReport_PlanStates`: after the counselor cancels the plan (`counselorClient.do` on `/plans/:id/cancel`) -> 409 `plan_not_active`; likewise with only a completed plan (insert directly).
  - `TestStudentRoutes_ArchivedStudentLosesAccess`: counselor archives the student -> all three routes answer 401 with the same session cookie.
  - `TestStudentRoutes_RejectBadTransport`: `PUT` without an `Origin` and with a foreign `Origin` -> 403 `origin_not_allowed`, nothing written; a body above 64 KiB -> 413 `payload_too_large`; malformed JSON and trailing data (`{...} x`) -> 400 `invalid_json`; an empty body is a valid report with no entries and no note (200).
  - `TestStudentRoutes_AreNoStoreAndListsAreNeverNull`: `Cache-Control: no-store` on all three; `{"reports": []}` (not `null`) for a student with no reports.
  - `TestStudentRoutes_SharePerSessionLimit`: hitting the new routes 121 times in a minute with one session yields 429 with `Retry-After` on the 121st (the limiter is the existing `Limits.Session`).
  - `TestStudentList_Validation`: `from>to`, a 400-day range, bad dates -> `400 validation_failed` with the codes of design decision 9.
  - `TestStudentList_NeverShowsAnotherStudentsReports`: two students with reports for the same dates; each session sees only its own.

- [ ] **Step 3: Update the route-guard and wiring tests (`route_guard_test.go`, `wire_drift_test.go`)**

  - Add `"GET /api/v1/s/me/plan"`, `"GET /api/v1/s/me/reports"`, `"PUT /api/v1/s/me/reports/:date"` to `requiredRoutes` and to `studentRoutes`; add `":date"` -> `"2026-10-08"` to the `strings.NewReplacer` calls in both walkers.
  - Add `TestEveryStudentRouteRejectsACounselorSession`: a counselor cookie on every route in `studentRoutes` answers 401 (mirror of the existing wrong-session walker); the existing `TestEveryCounselorRouteRejectsAStudentSession` must keep passing without listing the new routes as counselor routes.
  - Add `TestNewRouter_PanicsWhenReportingComesWithoutAuth`.
  - `wire_drift_test.go`: no PATCH wire struct exists here (the PUT decodes straight into `reporting.UpsertInput`), so add `TestReportingWireStructsAreDecodedDirectly` asserting via `jsonTags` that `reporting.UpsertInput` and `reporting.EntryInput` keep exactly the documented names, so a rename in the service cannot silently change the API.

- [ ] **Step 4: Run them to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/httpapi/ -run 'StudentPlan|PutReport|StudentRoutes|StudentList|Reporting|EveryStudentRoute|PanicsWhenReporting' -count=1`
Expected: FAIL (routes not registered).

- [ ] **Step 5: Implement `student_work_api.go`, `student_work_routes.go` and the router edits**

Add the `Reporting` field to `Deps` and extend the panic guard in `router.go`; register in `auth_routes.go`. `putReport` binds with `bindOptionalJSON` (an absent body is a legal empty report), then calls `svc.Upsert(c.Request.Context(), StudentFrom(c).ID, c.Param("date"), in)`. Errors go through `writeServiceError` (`ErrPlanNotActive` and `ErrStudentArchived` become 409 through the `ConflictError` branch). Mention the student work routes in the `registerAuthRoutes` doc comment in `auth_routes.go`.

- [ ] **Step 6: Run the package, gofmt and vet**

Run: `docker compose -f docker-compose.dev.yml run --rm backend sh -c "gofmt -l ./internal && go vet ./... && go test ./internal/httpapi/ -race -count=1"`
Expected: no gofmt output, `ok`.

- [ ] **Step 7: Commit**

```bash
git add backend/internal/httpapi
git commit -m "feat(http): add the student plan and daily report routes behind RequireStudent"
```

---

### Task 7: server wiring, README and full verification

**Files:**
- Modify: `backend/cmd/server/main.go`, `backend/cmd/server/router_test.go`, `README.md`

**Interfaces:**
- Consumes: `reporting.New`, `reporting.Options`, `config.Config{Location, ReportBackfillDays}`.
- Produces: `buildRouter` passes `Reporting: reporting.New(pool, reporting.Options{Location: cfg.Location, BackfillDays: cfg.ReportBackfillDays})`; a README section for the student API.

- [ ] **Step 1: Update the wiring test first**

In `router_test.go` rename/extend the test to `TestBuildRouter_RegistersStudentAndPlanRoutes` -> keep the name, add the three student routes to the `want` list, and give `config.Config` real values (`Location` from `time.LoadLocation("Asia/Tehran")`, `ReportBackfillDays: 7`) since `reporting.New` panics on a zero config. Add: anonymous `GET /api/v1/s/me/plan`, `GET /api/v1/s/me/reports` and `PUT /api/v1/s/me/reports/2026-10-08` answer 401.
Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./cmd/server/ -run TestBuildRouter -count=1`
Expected: FAIL (routes not wired).

- [ ] **Step 2: Wire it in `main.go`**

Add the import and the `Reporting` field in `buildRouter`; update its doc comment ("A nil Students, Plans or Reporting service silently drops its routes").

- [ ] **Step 3: README**

Add a `## Student daily reporting (student API)` section after the counselor API section: the three routes (cookie `st_session`, `no-store`, `Origin` required for PUT, 401 without a session or for an archived student); the rules (Tehran date computed by the server, backfill `REPORT_BACKFILL_DAYS`, active plan only, inside the plan range, PUT is a full replacement and idempotent, entries per task type); the response shape of `GET /s/me/plan` (raw cumulative sums only, `today`, reportable window); the field codes and the 409 codes `plan_not_active` and `student_archived`; a short "Concurrency" note giving the lock order (student `FOR SHARE` -> plan -> task `FOR NO KEY UPDATE` -> subject `FOR SHARE`, with reports taking the plan `FOR SHARE` before the range check); and that counselor-side report reads arrive in Phase 6. Add `plan_not_active` to the 409 list of the counselor section's error summary only if it is shared there; otherwise keep it in the new section.

- [ ] **Step 4: Full verification**

Run each separately (never concurrently):
  1. `docker compose -f docker-compose.dev.yml run --rm --no-deps backend go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.27.0 generate` then `git status --short backend/internal/store` shows no changes beyond the files committed in Tasks 4-5 (the drift check).
  2. `docker compose -f docker-compose.dev.yml run --rm backend sh -c "gofmt -l . && go vet ./..."` -> no output.
  3. `docker compose -f docker-compose.dev.yml run --rm backend go test ./... -race -count=1` -> every package `ok`.
  4. Manual self-check against the Review Focus list: each of the six lines has a named passing test (Tasks 3, 4, 5, 6).

- [ ] **Step 5: Commit**

```bash
git add backend/cmd/server README.md
git commit -m "feat(server): wire the reporting service and document the student API"
```

---

## Self-review against the spec and the roadmap

- Spec §3-1 (server-side Tehran date, no client "today"): Tasks 3, 4 (`TestTehranToday`, `TestUpsert_TehranMidnightBoundary`). §3-2 (backfill, plan range, completed plan -> 409, upsert): Tasks 4 and 6. §3-3 envelope/status codes: Tasks 4 (codes), 6 (HTTP). §3-4 (ownership in the WHERE, `task_id` matched to the session's student and the active plan): Task 4 SQL and tests. §10 student endpoints `GET /s/me/plan`, `GET /s/me/reports?from=&to=`, `PUT /s/me/reports/:date`: Tasks 5-6 (the `GET /s/me` profile already exists from Phase 3).
- Roadmap Phase 5 carry-overs: upsert enforces range, window and active-only (Task 4 SQL + tests incl. the direct-SQL guard test); progress upserts use `ON CONFLICT (task_id, daily_report_id)` (Task 4); NaN rejected (Task 3 `invalid_number`); numeric strategy reuses `internal/numeric` (decided in Phase 4); `pgtype.Date` <-> Tehran day strings via `domain.DateString`/`ParseDate` and `tehranToday` (Tasks 3-5); READ COMMITTED assumption pinned by a test (Task 4).
- User inputs: (1) approve blocked for archived students with 409 `student_archived`, existing pinned test rewritten, README updated (Task 2); (2) plan `FOR SHARE` before the range check and the lock order documented (Global Constraints, Task 3 package doc, Task 4 SQL comments and lock tests, README in Task 7); (3) `st_session` auth, 404-style isolation, OriginCheck/limits, 413/400/409 conventions, committed sqlc output with the exact regeneration command, Docker-only testing (Global Constraints and Tasks 4-7); deferred Phase 4 minor (trailing JSON) taken as Task 1; (4) counselor report reads, analytics and UI explicitly excluded.
- Type consistency: `UpsertInput`/`EntryInput` (Task 3) are what `Upsert` (Task 4) and the PUT handler (Task 6) use; `Report`/`Entry` (Task 4) are reused by `List` (Task 5); `ErrPlanNotActive` (Task 3) is returned by `Upsert` and `ActivePlan`; `ListProgressForReports` (Task 4) is reused in Task 5.
