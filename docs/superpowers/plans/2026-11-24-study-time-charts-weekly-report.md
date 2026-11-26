# Study Time, Report Cutoff, Previous Plans, Charts and Weekly Counselor Report Implementation Plan
> Spec: docs/superpowers/specs/2026-11-23-study-time-charts-weekly-report-design.md

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Students record per-task study time (hours + minutes) until 10:00 Tehran of the next day, browse their earlier plans read-only and see day/week/month charts of their own study; counselors see the same charts plus a weekly report with a rule-based "heavier / same / lighter" suggestion.

**Architecture:** A nullable `task_progress.minutes` column (legacy rows stay `NULL` = "not recorded") flows through the existing `reporting` package; `REPORT_CUTOFF_HOUR` replaces `REPORT_BACKFILL_DAYS` in the reporting window. A new backend package `internal/studystats` loads a student's reports across their `active`/`completed` plans and builds one shared `Stats` payload (and the `WeeklyReport`) with pure functions that reuse `analytics` helpers (`Round2`, `ScorePct`, `AdherencePct`, `ProgressPct`, `WeightedCompletion`, `Trend`, `TrendConfig`). The frontend only draws: shared inline-SVG charts in `frontend/src/components/charts/`, used by the student «گزارش‌های من» page, the counselor «پیشرفت دانش‌آموز» page and the weekly report page.

**Tech Stack:** Go 1.x / Gin / pgx v5 / sqlc 1.27 / goose, PostgreSQL 16; React + TypeScript + Vite, TanStack Query, react-router, Vitest + Testing Library; Docker Compose v2.

**Spec:** `docs/superpowers/specs/2026-11-23-study-time-charts-weekly-report-design.md` (Persian; binding; §6-1 defines a "recorded day", §7 lists calls already made, §8 is what this plan decides).

## Global Constraints

- Docker-only toolchain (the host has no Go/Node). Run every command from the repo root `<repo root>`.
- **Execution note (this host only, never commit it):** backend commands that touch the dev database need the untracked scratch override `-f "<scratch>\override.yml"` (the dev DB volume was created by Debian postgres:16). In this plan **`BE_TEST <pkg> [-run <re>]`** means:
  `docker compose -f docker-compose.dev.yml -f "<scratch>\override.yml" run --rm backend go test <pkg> [-run <re>] -count=1`
- **`FE_TEST <files>`** means `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend sh -c "npm test -- --maxWorkers=3 <files>"`; **`FE <script>`** means `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm run <script>` (`typecheck`, `lint`, `build`).
- **`SQLC`** means `docker compose -f docker-compose.dev.yml run --rm --no-deps backend go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.27.0 generate`. The generated `backend/internal/store/` is committed and never hand-edited. sqlc 1.27 rejects two-argument `unnest(a, b)`: use single-argument `unnest ... WITH ORDINALITY` if you ever need it.
- Never edit `.env`; never `docker compose down -v`; never run two compose commands at the same time. Write Persian text only through the Write/Edit tools (never through shell `echo`/heredoc).
- Run only affected tests (AGENTS.md); the full suites run once, in Task 10.
- Locking rule for writers stays: student `FOR SHARE` → plan → daily_report → task → subject, under `txn.Run` (READ COMMITTED). Every new read is a plain snapshot read.
- Cross-resource access is `404` (`domain.ErrNotFound`); never 403. A student never names a student id; the id comes from the session.
- The UI never recomputes analytics numbers (spec §4, upstream §8-1). Gregorian ISO dates on the wire and in state; Jalali only for display through `frontend/src/lib/jalali.ts`. Week = Saturday..Friday. Month = Jalali month. "Today" and the cutoff come only from the server clock in `Asia/Tehran`.
- Legacy `NULL` minutes are never shown or summed as `0`: a gap in charts, excluded from totals, averages and efficiency (spec §6-1). New rows always carry minutes (`0` allowed).
- Nothing here depends on AI; everything works with `AI_API_KEY` empty. Nothing from these features is logged (no student data in logs).
- Charts: hand-written inline SVG (no library), RTL, each with an equivalent text table, Persian digits via `lib/format.ts`, logical CSS properties in `frontend/src/styles.css`.
- Go: `gofmt`. TS: two-space indent, single quotes, semicolons, PascalCase components; Biome lint.
- Work directly on `master` (user's choice). Commit messages are Conventional Commits and end with the trailer line .

## Decisions This Plan Makes (spec §8)

- **Cutoff rule.** A date `D` is writable iff `D <= today` and (`D == today` or (`D == today-1` and the Tehran wall clock hour `< REPORT_CUTOFF_HOUR`)), intersected with the active plan's `start_date..end_date`. 09:59:59 Tehran on `D+1` is writable; 10:00:00 is not. `REPORT_CUTOFF_HOUR` is `0..23`, default `10`; `0` means "only today". The field error code stays `too_old` (its UI text becomes «مهلت ثبت این روز تمام شده است»), so the error envelope does not change.
- **Last day of a plan.** If the plan is still `active`, its last day is writable until 10:00 of the next day like any day. Completing the plan (or replacing it on approve) closes it immediately, as today (`plan_not_active`): the completion snapshot must not change afterwards. README says so.
- **Cancelled plans** are excluded from stats and weekly reports (they may overlap real plans; counting them would double-count dates). They *are* listed in "previous plans" when they had been active (`activated_at IS NOT NULL`), with status `cancelled`. Drafts never appear.
- **Archived student:** the student session is already refused; the counselor still reads stats and weekly reports (read-only history, like subject history).
- **Day statuses** (`Stats.days[].status`): `future` (after today), `no_plan` (no active/completed plan covers it), `recorded` (a report exists in such a plan), `missing` (inside a plan, not after today, no report). `plan_days` = count of `recorded` + `missing`; that is the denominator of "recorded days out of N" and of adherence. Days between plans and before the first plan are `no_plan` and never penalised.
- **Known time.** A recorded day's time is known iff every progress row of that day has `minutes`; a recorded day with no rows (note only) has known time `0`. Unknown-time days count as recorded but are excluded from `total_minutes`, `avg_minutes`, subject minutes and efficiency.
- **Week share of the plan target** (weekly completion). For each `active`/`completed` plan `P` overlapping week `W` and each task `t` of `P`: `pace_days = DaysInclusive(P.start, P.planned_end_date ?? P.end_date)`, `n = |W ∩ [P.start, P.end_date]|`, `week_target_t = target_t × n / pace_days`. Tasks with `n == 0` are skipped. Week completion = `analytics.WeightedCompletion` over `TaskFacts{Target: week_target_t, Weight, TaskType, AmountTotal/Correct/Wrong/Blank: that week's sums for t}`; `nil` when no task qualifies. Partial first/last plan weeks therefore get a proportional target; a plan closed early keeps its original pace.
- **Efficiency.** Over known-time days only: `pages_per_hour = Σ amount of study entries with unit "page" / (Σ their minutes / 60)`; `questions_per_hour = Σ attempted of test entries / (Σ their minutes / 60)`; each `nil` when its minutes sum is `0` or there is no known-time day. Rounded with `analytics.Round2`.
- **Verdict thresholds** (Go named constants in `backend/internal/studystats/verdict.go`, compared on `Round2`-ed values, first matching block wins):
  1. `insufficient_data` if `PlanDays < MinPlanDaysForVerdict (4)`, or `CompletionPct == nil`, or `RecordedDays < MinRecordedDaysForVerdict (2)`; reasons `too_few_plan_days` / `no_tasks` / `too_few_recorded_days` (each that applies).
  2. `lighter` (change `-LoadStepPct` = `-10`) if any of: `CompletionPct < LighterBelowCompletionPct (60)` → `completion_low`; `AdherencePct < LighterBelowAdherencePct (50)` → `adherence_low`; week-over-week `analytics.Trend(...) == TrendDeclining` → `score_declining`. Reasons list every rule that fired.
  3. `heavier` (change `+10`) if `CompletionPct >= HeavierMinCompletionPct (90)` and `AdherencePct >= HeavierMinAdherencePct (85)` and (`ScorePct == nil` or `ScorePct >= HeavierMinScorePct (50)`); reasons `completion_high`, `adherence_high`, and `score_ok` or `score_none`.
  4. otherwise `same` (change `0`); reasons: each heavier rule not met as `completion_below_heavier`, `adherence_below_heavier`, `score_below_heavier`.
  The trend call is `analytics.Trend(analytics.SubjectNumbers{ScorePct: cur.ScorePct, AttemptedTotal: cur.Attempted}, prevScore, cfg)` with `prevScore = nil` when there is no previous week metrics, else `&analytics.PrevScore{ScorePct: prev.ScorePct, AttemptedTotal: prev.Attempted}`, and `cfg` = the server's `TrendConfig` (`TREND_MIN_ATTEMPTED`, `TREND_DELTA_THRESHOLD`). The suggestion is display-only; it is never applied to a next plan.
- **Weekly report week:** `week_start` must be a Saturday (`not_saturday`) and the week must have ended (`week_start + 6 < today`, else `week_not_over`); default = the Saturday of the last complete week.
- **Stats query params:** `scale` ∈ `day|week|month` (default `week`, else `invalid_scale`); `date` = anchor (default today; `invalid_date`; after today `in_the_future`).
- **Student form:** every task shows hours and minutes, defaulting to `0` for a day without a report (and for a task missing from an existing report). A task whose every value (amount or counts, and time) is zero is left out of `entries` ("not done"); any non-zero task sends an entry with `minutes`. A legacy entry (`minutes: null`) opens with empty time fields, and saving requires them (spec §6-1: re-saving a legacy day completes its time).

## Review Focus

1. A report `PUT` at exactly 09:59:59 and 10:00:00 Tehran on `D+1`, including `D` = the active plan's last day → Task 2 `TestUpsert_CutoffBoundary`, `TestUpsert_CutoffOnThePlansLastDay`, `TestPutReport_CutoffOverHTTP`.
2. Legacy `NULL` minutes shown or summed as `0` → Task 1 `TestList_LegacyNullMinutesStayNull`; Task 5 `TestBuildStats_UnknownTimeDayIsAGap`; Task 8 `TestWeekMetrics_EfficiencyIgnoresUnknownTimeDays`; Task 6 `DailyMinutesChart` gap test; Task 3 read-only view test.
3. A student or counselor reaching another student's plan/stats/weekly report → Task 4 `TestStudentPlanDetail_ForeignAndDraftAre404`; Task 5 `TestStats_HTTP_ForeignStudentIs404`; Task 8 `TestWeeklyReport_HTTP_ForeignStudentIs404`.
4. A recorded day with a note and no entries → counted recorded with time `0` → Task 5 `TestBuildStats_NoteOnlyDayIsRecordedWithZeroMinutes`.
5. A week with too little data producing a confident verdict → Task 8 `TestDecideVerdict_InsufficientData` (boundaries 3/4 plan days, 1/2 recorded days, nil completion).
6. Persian/RTL chart accessibility text and server-only numbers → Task 6 chart tests assert Persian `aria-label` summaries, table rows with Persian digits and that the rendered numbers are exactly the API's (no client sums).

---

### Task 1: Study minutes in the data model and the report API

**Files:**
- Create: `backend/db/migrations/00011_task_progress_minutes.sql`
- Modify: `backend/db/queries/reports.sql` (`UpsertTaskProgress`, `ListProgressForReports`)
- Regenerate: `backend/internal/store/*` (via `SQLC`)
- Modify: `backend/internal/reporting/validate.go`, `backend/internal/reporting/upsert.go`
- Modify: `backend/internal/httpapi/wire_drift_test.go`
- Test: `backend/internal/store/work_schema_test.go`, `backend/internal/database/migrations_test.go`, `backend/internal/reporting/validate_test.go`, `backend/internal/reporting/upsert_test.go`, `backend/internal/reporting/read_test.go`, `backend/internal/httpapi/student_work_api_test.go`
- Modify: `README.md` (student daily reporting section)

**Interfaces:**
- Produces: column `task_progress.minutes int NULL` with constraint `task_progress_minutes_check CHECK (minutes BETWEEN 0 AND 1440)`; `reporting.EntryInput.Minutes *int \`json:"minutes"\``; `reporting.Entry.Minutes *int32 \`json:"minutes"\`` (`null` for legacy rows); field error codes `entries[i].minutes: required|invalid_minutes`, `entries: too_many_minutes`; constants `maxMinutes = 1440` (per entry) and `maxDayMinutes = 1440` (sum) in `validate.go`; `store.ListProgressForReportsRow.Minutes pgtype.Int4`; `store.UpsertTaskProgressParams.Minutes pgtype.Int4`.

- [ ] **Step 1: Write the failing schema and migration tests**

In `work_schema_test.go` add `TestTaskProgress_MinutesRange` (same fixture helpers as `TestTaskProgress_ShapeRules`):

```go
insert := `INSERT INTO task_progress (plan_id, task_id, daily_report_id, amount, minutes) VALUES ($1, $2, $3, 1, $4)`
requireViolation(t, f.exec(insert, w.plan, study, r, -1), checkViolation, "task_progress_minutes_check")
requireViolation(t, f.exec(insert, w.plan, study, r2, 1441), checkViolation, "task_progress_minutes_check")
// controls: 0, 1440 and NULL are accepted (each on its own report, the task/report pair is unique)
f.must(insert, w.plan, study, r3, 0); f.must(insert, w.plan, study, r4, 1440); f.must(insert, w.plan, study, r5, nil)
```

In `migrations_test.go` add `TestMigration00011_MinutesColumn`: after `provider.Up`, `information_schema.columns` has `task_progress.minutes` with `is_nullable = 'YES'`; after `provider.DownTo(ctx, 10)` the column is gone and `publicTables` is unchanged; a second `Up` restores it.

- [ ] **Step 2: Run them to verify they fail**

Run: `BE_TEST ./internal/store -run TestTaskProgress_MinutesRange` and `BE_TEST ./internal/database -run TestMigration00011`
Expected: FAIL (column `minutes` does not exist).

- [ ] **Step 3: Write migration `00011_task_progress_minutes.sql`**

```sql
-- +goose Up
-- Minutes studied for the task on that day (spec 2026-11-23 §6-1). NULL only on rows written before this
-- migration ("not recorded", never 0); the report API requires a value on every new row.
ALTER TABLE task_progress ADD COLUMN minutes int;
ALTER TABLE task_progress ADD CONSTRAINT task_progress_minutes_check CHECK (minutes BETWEEN 0 AND 1440);

-- +goose Down
ALTER TABLE task_progress DROP CONSTRAINT task_progress_minutes_check;
ALTER TABLE task_progress DROP COLUMN minutes;
```

- [ ] **Step 4: Update the two queries in `reports.sql`, then run `SQLC`**

`UpsertTaskProgress`: add `minutes` to the column list, `sqlc.narg(minutes)::int` to the SELECT and `minutes = EXCLUDED.minutes` to the `DO UPDATE SET`. `ListProgressForReports`: add `tp.minutes` after `tp.blank_count`.

- [ ] **Step 5: Run the Step 1 tests to verify they pass**

Run: same two commands. Expected: PASS.

- [ ] **Step 6: Write the failing reporting tests**

`validate_test.go` — extend `TestCleanInput` with cases (study entry `{TaskID:1, Amount:ptr(1.0)}` plus `Minutes`):

| input | want field error |
|---|---|
| `Minutes` absent | `"entries[0].minutes": "required"` |
| `Minutes: ptr(-1)` | `"entries[0].minutes": "invalid_minutes"` |
| `Minutes: ptr(1441)` | `"entries[0].minutes": "invalid_minutes"` |
| two entries, minutes 800 and 700 | `"entries": "too_many_minutes"` |

and to `TestCleanInput_ValidValues`: minutes `0`, `1440`, and two entries `720 + 720` are accepted. Update `TestEntryInputWireNames` to include `"minutes"`.

`upsert_test.go` — `TestUpsert_StoresMinutes`: PUT `2026-10-08` with the study task `{amount 10, minutes 90}` and the test task `{0,0,0, minutes 0}`; the returned `Entries[0].Minutes` is `90`, `Entries[1].Minutes` is `0` (non-nil); `SELECT minutes FROM task_progress` gives `90` and `0`; a resubmission with minutes `45` updates in place (`progressCount` unchanged, value `45`). Every existing `Upsert` call in `upsert_test.go`, `upsert_lock_test.go`, `read_test.go` and `plans/complete_test.go` gains `Minutes: ptr(0)` (or a value) so it stays valid.

`read_test.go` — `TestList_LegacyNullMinutesStayNull`: insert a report and a progress row with SQL (`minutes` omitted → `NULL`); `List` returns the entry with `Minutes == nil`, and the JSON of that `Entry` contains `"minutes":null`.

`student_work_api_test.go` — `TestPutReport_RequiresMinutes`: a body whose entry has no `minutes` answers `400 validation_failed` with `fields["entries[0].minutes"] == "required"`; update `bothEntries` to send `"minutes"`.

`wire_drift_test.go` — `EntryInput` wants `amount, blank, correct, minutes, task_id, wrong`; `Entry` wants the same set.

- [ ] **Step 7: Run them to verify they fail**

Run: `BE_TEST ./internal/reporting` and `BE_TEST ./internal/httpapi -run "TestPutReport|Wire"`
Expected: FAIL (unknown field `Minutes`).

- [ ] **Step 8: Implement minutes in `validate.go` and `upsert.go`**

`EntryInput` gets `Minutes *int \`json:"minutes"\``; `cleanedEntry` gets `minutes int32`. `cleanEntry` checks minutes for every entry, independent of shape (nil → `required`, outside `0..maxMinutes` → `invalid_minutes`), before the shape switch so both errors can be reported. `cleanInput` sums the valid minutes and adds `fe.Add("entries", "too_many_minutes")` when the sum exceeds `maxDayMinutes`. `progressParams` sets `Minutes: pgtype.Int4{Int32: e.minutes, Valid: true}`. `Entry` gets `Minutes *int32 \`json:"minutes"\`` filled by `entryView` with `int4Ptr(row.Minutes)`.

- [ ] **Step 9: Run the tests to verify they pass**

Run: `BE_TEST ./internal/reporting`, `BE_TEST ./internal/httpapi`, `BE_TEST ./internal/plans -run Complete`
Expected: PASS.

- [ ] **Step 10: README**

In "Student daily reporting": each entry also requires `minutes` (integer `0..1440`; the day's entries together at most 1440), errors `entries[<i>].minutes` (`required`, `invalid_minutes`) and `entries` (`too_many_minutes`); responses carry `minutes`, which is `null` only on entries recorded before this change ("not recorded", never 0).

- [ ] **Step 11: Commit**

```bash
git add backend/db/migrations/00011_task_progress_minutes.sql backend/db/queries/reports.sql backend/internal/store backend/internal/reporting backend/internal/httpapi/wire_drift_test.go backend/internal/httpapi/student_work_api_test.go backend/internal/database/migrations_test.go backend/internal/plans/complete_test.go README.md
git commit -m "feat(reporting): record study minutes per task"
```

---

### Task 2: Report cutoff `REPORT_CUTOFF_HOUR` replaces `REPORT_BACKFILL_DAYS`

**Files:**
- Modify: `backend/internal/config/config.go`, `backend/internal/config/config_test.go`
- Modify: `backend/internal/reporting/service.go`, `window.go`, `upsert.go`, `read.go`
- Modify: `backend/cmd/server/main.go`, `backend/cmd/server/router_test.go`, `backend/cmd/server/e2e_ai_test.go`
- Modify: `backend/internal/httpapi/authenv_test.go`, `backend/internal/plans/complete_test.go`, `backend/internal/plans/complete.go` (comment only), `backend/internal/reporting/helpers_test.go`
- Modify: `docker-compose.yml`, `.env.example`, `README.md`
- Test: `backend/internal/reporting/window_test.go`, `upsert_test.go`, `read_test.go`, `backend/internal/httpapi/student_work_api_test.go`

**Interfaces:**
- Consumes: Task 1's `EntryInput.Minutes`.
- Produces: `config.Config.ReportCutoffHour int` (env `REPORT_CUTOFF_HOUR`, `0..23`, default `10`; `ReportBackfillDays` removed); `reporting.Options{Location, CutoffHour int, Now}` (`New` panics on nil `Location` or `CutoffHour` outside `0..23`); in `window.go`: `earliestWritable(now time.Time, loc *time.Location, cutoffHour int) time.Time`, `dateProblem(date, today, earliest time.Time) string`, `reportableRange(planStart, planEnd, today, earliest time.Time) (earliest, latest time.Time, ok bool)`; `read.go` constant `defaultListDays = 7` (default `from` of `GET /s/me/reports` = `to - 7`, unchanged behaviour). `StudentPlan.earliest_report_date/latest_report_date` now reflect the cutoff.

- [ ] **Step 1: Write the failing pure window tests** (`window_test.go`, replace the backfill-based tables)

```go
func TestEarliestWritable(t *testing.T) {
	loc := tehran(t)
	cases := []struct{ name string; now time.Time; cutoff int; want time.Time }{
		{"09:59:59 Tehran keeps yesterday", time.Date(2026, 10, 9, 6, 29, 59, 0, time.UTC), 10, day(2026, 10, 8)},
		{"10:00:00 Tehran closes yesterday", time.Date(2026, 10, 9, 6, 30, 0, 0, time.UTC), 10, day(2026, 10, 9)},
		{"Tehran midnight keeps yesterday", time.Date(2026, 10, 8, 20, 30, 0, 0, time.UTC), 10, day(2026, 10, 8)},
		{"cutoff 0: only today", time.Date(2026, 10, 8, 20, 30, 0, 0, time.UTC), 0, day(2026, 10, 9)},
		{"cutoff 23 at 22:59 Tehran", time.Date(2026, 10, 9, 19, 29, 0, 0, time.UTC), 23, day(2026, 10, 8)},
	}
	// got := earliestWritable(c.now, loc, c.cutoff); must equal want and be a UTC midnight
}
```

`TestDateProblem` (today `10-09`, earliest `10-08`): `10-09` → `""`, `10-08` → `""`, `10-07` → `"too_old"`, `10-10` → `"in_the_future"`.
`TestReportableRange` (today `10-09`): earliest `10-08`, plan `10-01..10-31` → `10-08..10-09`; plan ended `10-08` → `10-08..10-08`; earliest `10-09`, plan ended `10-08` → `ok=false`; plan starts `10-10` → `ok=false`.

- [ ] **Step 2: Run to verify they fail**

Run: `BE_TEST ./internal/reporting -run "TestEarliestWritable|TestDateProblem|TestReportableRange"`
Expected: FAIL (undefined `earliestWritable`).

- [ ] **Step 3: Implement the window and wire it through the service**

`window.go`: `earliestWritable` returns `today-1` when `now.In(loc).Hour() < cutoffHour`, else `today` (today from `tehranToday`). `dateProblem`/`reportableRange` take `earliest` instead of `backfillDays`. `service.go`: `Options.CutoffHour` replaces `BackfillDays`; `Service.cutoff int`; add `func (s *Service) earliest() time.Time { return earliestWritable(s.now(), s.loc, s.cutoff) }`. `Upsert` reads the clock **once** (`now := s.now()`) and derives both `today` and `earliest` from it, then passes `Earliest: domain.PgDate(earliest)` to `UpsertDailyReport` (the SQL guard is unchanged). `ActivePlan` uses the same single clock read. `listRange` uses `defaultListDays`.

- [ ] **Step 4: Run the Step 1 tests to verify they pass**

Run: same as Step 2. Expected: PASS.

- [ ] **Step 5: Write the failing integration tests**

`helpers_test.go`: `newEnv` passes `CutoffHour: 10`; the clock stays `2026-10-08T09:00:00Z` (12:30 Tehran, so only `10-08` is writable by default).

`upsert_test.go`:
- `TestUpsert_CutoffBoundary` (plan active `10-01..10-31`): `setNow("2026-10-09T06:29:59Z")` → PUT `2026-10-08` succeeds and PUT `2026-10-07` is `ValidationError{"date": "too_old"}`; `setNow("2026-10-09T06:30:00Z")` → PUT `2026-10-08` is `too_old`, PUT `2026-10-09` succeeds.
- `TestUpsert_CutoffOnThePlansLastDay` (plan active `10-01..10-08`): at `2026-10-09T06:29:59Z` PUT `2026-10-08` succeeds and `ActivePlan` has `earliest == latest == "2026-10-08"`; at `06:30:00Z` PUT is `too_old` and `ActivePlan` has both `nil`; then at `06:00:00Z` after `UPDATE study_plans SET status='completed', completed_at=now()` the PUT is `reporting.ErrPlanNotActive`.
- Rewrite `TestUpsert_DateWindowAndPlanRange` for the new window. Any existing test that wrote a day older than yesterday through `Upsert` now seeds that report with SQL (`e.exec`) or moves the clock; never widen the rule.

`read_test.go`: `TestActivePlan_WindowFollowsTheTehranClock` asserts `earliest_report_date` is yesterday before 10:00 Tehran and today from 10:00 on; `TestList_DefaultsAndRanges` keeps `from = to - 7`.

`student_work_api_test.go`: `TestPutReport_CutoffOverHTTP` — fake clock `2026-10-08T09:00Z`; `clock.Advance(21*time.Hour + 29*time.Minute + 59*time.Second)` (= `2026-10-09T06:29:59Z`) → `PUT /s/me/reports/2026-10-08` is `200`; `clock.Advance(time.Second)` → `400` with `fields.date == "too_old"`.

`config_test.go`: default `ReportCutoffHour == 10`; `"0"` and `"23"` accepted; `"24"`, `"-1"`, `"x"` rejected with an error naming `REPORT_CUTOFF_HOUR`; replace every `REPORT_BACKFILL_DAYS` case (including `TestLoad_NegativeBackfillDaysRejected`).

- [ ] **Step 6: Run to verify they fail**

Run: `BE_TEST ./internal/reporting`, `BE_TEST ./internal/config`
Expected: FAIL.

- [ ] **Step 7: Implement config and wiring**

`config.go`: `ReportCutoffHour int` loaded by a new local `hourOfDay(key string, def int) int` (accepts integers `0..23`, error `"%s: %q is not an hour between 0 and 23"`); drop `ReportBackfillDays`. `main.go`: `reporting.Options{Location: cfg.Location, CutoffHour: cfg.ReportCutoffHour}` and fix the `buildRouter` doc comment. Replace `ReportBackfillDays: 7` with `ReportCutoffHour: 10` in `router_test.go` and `e2e_ai_test.go`; `BackfillDays: 7` with `CutoffHour: 10` in `authenv_test.go` and `plans/complete_test.go`. `complete.go` comment: "including today's and the day before's until the cutoff". `docker-compose.yml`: replace the `REPORT_BACKFILL_DAYS` line with `REPORT_CUTOFF_HOUR: ${REPORT_CUTOFF_HOUR:-}`. `.env.example`: `REPORT_CUTOFF_HOUR=10` instead of `REPORT_BACKFILL_DAYS=7`, and the production comment's tunables list. (`.env` itself is not edited; a leftover `REPORT_BACKFILL_DAYS` there is ignored because compose no longer forwards it.)

- [ ] **Step 8: Run to verify they pass**

Run: `BE_TEST ./internal/reporting`, `BE_TEST ./internal/config`, `BE_TEST ./internal/httpapi`, `BE_TEST ./internal/plans`, `BE_TEST ./cmd/server`
Expected: PASS.

- [ ] **Step 9: README**

Replace every `REPORT_BACKFILL_DAYS` mention: the rule ("a report for day D can be written or replaced until `REPORT_CUTOFF_HOUR`:00 (default 10) Tehran time on D+1; `0` allows only today"), the `GET /s/me/reports` default (`from` = `to` minus 7 days), the `earliest_report_date` description, the configuration table, the completion paragraph (completion closes the window at once, even before the cutoff), and the student web app paragraph (around line 236). Note that `REPORT_BACKFILL_DAYS` is removed and ignored if still set.

- [ ] **Step 10: Commit**

```bash
git add backend/internal/config backend/internal/reporting backend/cmd/server backend/internal/httpapi backend/internal/plans docker-compose.yml .env.example README.md
git commit -m "feat(reporting): close a day's report at REPORT_CUTOFF_HOUR the next morning"
```

---

### Task 3: Student report form with hours and minutes, and locked days

**Files:**
- Modify: `frontend/src/api/types.ts`, `frontend/src/api/errors.ts`, `frontend/src/api/errors.test.ts`
- Modify: `frontend/src/lib/format.ts`, `frontend/src/lib/format.test.ts`
- Modify: `frontend/src/student/reportForm.ts`, `reportForm.test.ts`, `ReportTaskFields.tsx`, `ReportPage.tsx`, `ReportPage.test.tsx`
- Create: `frontend/src/student/ReportReadOnly.tsx`
- Modify: `frontend/src/features/review/ReportsPage.tsx`, `ReportsPage.test.tsx`
- Modify: `frontend/src/test/fixtures.ts`

**Interfaces:**
- Consumes: Task 1 wire field `minutes`; Task 2 window semantics and `too_old`.
- Produces: `ReportEntry.minutes: number | null`; `ReportEntryInput` variants both carry `minutes: number`; `formatMinutes(m: number | null): string` in `lib/format.ts`; `fieldKey(taskId, 'hours' | 'minutes' | …)`; `<ReportReadOnly report={Report} tasks={Array<{id:number; title:string; subject_name:string; task_type:TaskType; unit:Unit}>} />` (reused by Task 4); fixture `aReport()` entries carry `minutes: 30`, `aStudentPlan()` has `earliest_report_date: '2026-10-07'`.

- [ ] **Step 1: Write the failing pure tests**

`format.test.ts`:
```ts
expect(formatMinutes(null)).toBe('ثبت نشده');
expect(formatMinutes(0)).toBe('۰ دقیقه');
expect(formatMinutes(45)).toBe('۴۵ دقیقه');
expect(formatMinutes(60)).toBe('۱ ساعت');
expect(formatMinutes(90)).toBe('۱ ساعت و ۳۰ دقیقه');
expect(formatMinutes(1440)).toBe('۲۴ ساعت');
```
`errors.test.ts`: `fieldMessage('date', 'too_old')` is `'مهلت ثبت این روز تمام شده است'`; `fieldMessage('entries', 'too_many_minutes')` is `'جمع زمان یک روز نمی‌تواند از ۲۴ ساعت بیشتر باشد'`; `fieldMessage('minutes', 'invalid_minutes')` is `'زمان باید بین ۰ و ۲۴ ساعت باشد'`.
`reportForm.test.ts`:
- `initialValues` with no report gives `'0'` for every amount/count/hours/minutes key; an entry `minutes: 95` gives hours `'1'`, minutes `'35'`; an entry `minutes: null` gives `''` for both.
- `buildReportInput`: study `amount '10'`, hours `'1'`, minutes `'30'` → entry `{task_id, amount: 10, minutes: 90}`; a task with every value `'0'` is omitted; a test task with counts `0,0,0` and minutes `'20'` → `{correct:0, wrong:0, blank:0, minutes:20}`; hours `''` and minutes `''` on a non-zero task → error on `"<id>.minutes"` `'زمان را وارد کنید (صفر هم مجاز است)'`; minutes `'60'` → `'دقیقه باید بین ۰ و ۵۹ باشد'`; hours `'25'` → `'ساعت باید بین ۰ و ۲۴ باشد'`; hours `'24'` + minutes `'1'` → `'زمان باید بین ۰ و ۲۴ ساعت باشد'`; two tasks of 13h each → form-level error `errors.minutes_total` `'جمع زمان یک روز نمی‌تواند از ۲۴ ساعت بیشتر باشد'`; Persian digits `'۱'`/`'۳۰'` parse.
- `mapServerErrors` maps `entries[0].minutes` to `"<taskId>.minutes"`.

- [ ] **Step 2: Run to verify they fail**

Run: `FE_TEST src/lib/format.test.ts src/api/errors.test.ts src/student/reportForm.test.ts`
Expected: FAIL.

- [ ] **Step 3: Implement types, `formatMinutes`, error texts and `reportForm.ts`**

Add `minutes` to `ReportEntry` and both `ReportEntryInput` variants. `FIELD_REASONS` gets `too_many_minutes`, `invalid_minutes`; `too_old` text changes. `reportForm.ts`: new keys `"<id>.hours"`, `"<id>.minutes"`; `parseTime(hoursRaw, minutesRaw): {value:number} | {error:string; field:'hours'|'minutes'}`; constants `HOURS_MAX = 24`, `MINUTES_MAX = 59`, `DAY_MINUTES_MAX = 1440`; `ENTRY_FIELDS` includes `'minutes'`; `buildReportInput` omits all-zero tasks as decided above and adds `minutes` to every sent entry.

- [ ] **Step 4: Run to verify they pass**

Run: same as Step 2. Expected: PASS.

- [ ] **Step 5: Write the failing page tests** (`ReportPage.test.tsx`, `ReportsPage.test.tsx`)

- The form shows «ساعت» and «دقیقه» inputs per task, prefilled `۰`/`0`; submitting sends `minutes` in the PUT body (assert the mocked request body).
- With plan `earliest_report_date: '2026-10-08'` and a report for `2026-10-07`, opening `/me/report/2026-10-07` shows «مهلت ثبت این روز تمام شده است», the entry's values and «۳۰ دقیقه», and **no** textbox and no «ثبت گزارش» button.
- An entry with `minutes: null` in the read-only view shows «زمان: ثبت نشده», never «۰».
- A PUT answered `400 {fields: {date: 'too_old'}}` shows «مهلت ثبت این روز تمام شده است» (existing test updated).
- Counselor `ReportsPage` shows each entry's time with `formatMinutes` («۱ ساعت و ۳۰ دقیقه», «ثبت نشده» for `null`).

- [ ] **Step 6: Run to verify they fail**

Run: `FE_TEST src/student/ReportPage.test.tsx src/features/review/ReportsPage.test.tsx`
Expected: FAIL.

- [ ] **Step 7: Implement `ReportTaskFields`, `ReportReadOnly`, `ReportPage` and `ReportsPage`**

`ReportTaskFields` adds a «زمان مطالعه» row with two `inputMode="numeric"` inputs (`report-<id>-hours`, `report-<id>-minutes`) and their `FieldMessage`s. `ReportReadOnly` renders the note and one line per task (`subject — title: amount/counts · زمان: formatMinutes(entry.minutes)`), with no form controls. `ReportPage`: when `!isReportable(p, date)` and `reportFor(list, p.plan.id, date)` exists, render `<p className="alert">مهلت ثبت این روز تمام شده است.</p>` plus `ReportReadOnly`; otherwise keep the current «برای این روز نمی‌توان گزارش ثبت کرد.» The "empty day" confirm dialog still opens when `entries` is empty and the note is blank. `ReportsPage.entryText` appends ` · ${formatMinutes(entry.minutes)}`. Fixtures updated as listed in Interfaces.

- [ ] **Step 8: Run tests, typecheck and lint**

Run: `FE_TEST src/student src/features/review/ReportsPage.test.tsx src/lib src/api`, then `FE typecheck`, `FE lint`
Expected: PASS, no type or lint errors.

- [ ] **Step 9: Commit**

```bash
git add frontend/src
git commit -m "feat(web): report study time in hours and minutes and lock days after the cutoff"
```

---

### Task 4: Read-only previous plans for the student (API and pages)

**Files:**
- Modify: `backend/db/queries/reports.sql` (three new queries); regenerate `backend/internal/store`
- Create: `backend/internal/reporting/plans.go`, `backend/internal/reporting/plans_test.go`
- Modify: `backend/internal/httpapi/student_work_api.go`, `student_work_routes.go`, `route_guard_test.go`, `wire_drift_test.go`, `student_work_api_test.go`, `backend/cmd/server/router_test.go`
- Modify: `README.md`
- Modify: `frontend/src/api/types.ts`, `frontend/src/api/student.ts`, `frontend/src/api/endpoints.test.ts`, `frontend/src/test/fixtures.ts`
- Create: `frontend/src/student/PlansPage.tsx`, `PlansPage.test.tsx`, `PlanArchivePage.tsx`, `PlanArchivePage.test.tsx`
- Modify: `frontend/src/student/StudentApp.tsx`, `StudentLayout.tsx`, `paths.ts`, `paths.test.ts`, `TodayPage.tsx`, `StudentApp.test.tsx`

**Interfaces:**
- Consumes: `reporting.PlanTask`/`planTask()`, `reporting.Report`/`reportsWithEntries`, Task 3 `ReportReadOnly`.
- Produces (backend): `reporting.StudentPlanItem{ID int64 "id"; StartDate "start_date"; EndDate "end_date"; PlannedEndDate *string "planned_end_date"; Status string "status"; ActivatedAt *time.Time "activated_at"; CompletedAt *time.Time "completed_at"; Current bool "current"}`; `reporting.StudentPlanDetail{Plan StudentPlanItem "plan"; Tasks []PlanTask "tasks"; Reports []Report "reports"}`; `(s *Service) ListPlans(ctx, studentID int64) ([]StudentPlanItem, error)` (newest first, never nil); `(s *Service) PlanDetail(ctx, studentID, planID int64) (StudentPlanDetail, error)` (`domain.ErrNotFound` for a foreign, missing or never-activated plan). Routes `GET /api/v1/s/me/plans` → `{"plans": [...]}` and `GET /api/v1/s/me/plans/:id`.
- Produces (frontend): `listMyPlans(): Promise<StudentPlanItem[]>`, `getMyPlanDetail(id: number): Promise<StudentPlanDetail>`, `sqk.plans`, `sqk.planDetail(id)`; paths `STUDENT_PLANS = '/me/plans'`, `planArchivePath(id)`, `STUDENT_STATS = '/me/stats'` (used in Task 6).

- [ ] **Step 1: Write the failing service tests** (`plans_test.go`, package `reporting_test`, reuse `newEnv`)

- `TestListPlans_OnlyPlansThatWereActive`: one student with a completed, an active, a draft and a cancelled-from-draft (`activated_at NULL`) plan and a cancelled-after-active plan (`activated_at` set) → list has 3 items ordered by `start_date DESC, id DESC`; statuses `active`, `completed`, `cancelled`; exactly the active one has `current: true`; another student's plans never appear; empty list is `[]` not `nil`.
- `TestPlanDetail_TasksAndReports`: a completed plan with one study task, two reports (minutes `30` and a legacy SQL row with `NULL`) → `Tasks[0].DoneSoFar` is the raw sum, `Reports` ascending by date with entries, legacy entry `Minutes == nil`.
- `TestStudentPlanDetail_ForeignAndDraftAre404`: another student's plan id, a draft id, a never-activated cancelled id and `999999` all return `domain.ErrNotFound`.

- [ ] **Step 2: Run to verify they fail**

Run: `BE_TEST ./internal/reporting -run "TestListPlans|TestPlanDetail|TestStudentPlanDetail"`
Expected: FAIL (undefined `ListPlans`).

- [ ] **Step 3: Add queries, run `SQLC`, implement `plans.go`**

```sql
-- The student's plans that were ever active (drafts and plans cancelled as drafts never appear), newest first.
-- name: ListActivatedPlansForStudentSelf :many
SELECT * FROM study_plans
WHERE student_id = sqlc.arg(student_id) AND activated_at IS NOT NULL
ORDER BY start_date DESC, id DESC;

-- name: GetActivatedPlanForStudentSelf :one
SELECT * FROM study_plans
WHERE id = sqlc.arg(id) AND student_id = sqlc.arg(student_id) AND activated_at IS NOT NULL;

-- name: ListReportsForPlanForStudentSelf :many
SELECT r.* FROM daily_reports r
WHERE r.plan_id = sqlc.arg(plan_id) AND r.student_id = sqlc.arg(student_id)
ORDER BY r.report_date, r.id;
```

`PlanDetail` reads the plan, then `ListTasksWithTotalsForPlan` (mapped with `planTask`) and the reports through `reportsWithEntries`. Plain reads, no locks.

- [ ] **Step 4: Run to verify they pass**

Run: same as Step 2. Expected: PASS.

- [ ] **Step 5: Write the failing HTTP tests**

`student_work_api_test.go`: `TestStudentPlans_HTTP` (200, `plans` never `null`, a foreign plan id → `404 not_found`, a non-numeric id → `404`); `route_guard_test.go`: add `"GET /api/v1/s/me/plans"` and `"GET /api/v1/s/me/plans/:id"` to `requiredRoutes` and `studentRoutes`; `wire_drift_test.go`: `StudentPlanItem` wants `activated_at, completed_at, current, end_date, id, planned_end_date, start_date, status`, `StudentPlanDetail` wants `plan, reports, tasks`; `cmd/server/router_test.go`: add both routes to the wiring list and `GET /api/v1/s/me/plans` to the anonymous-401 list.

- [ ] **Step 6: Run to verify they fail, then implement handlers and routes**

Run: `BE_TEST ./internal/httpapi -run "TestStudentPlans|TestEvery|Wire"` → FAIL. Then add `studentWorkAPI.plans` and `studentWorkAPI.planDetail` (id via `resourceID(c)`), register `me.GET("/plans", ...)` and `me.GET("/plans/:id", ...)` in `registerStudentWorkRoutes`, and update its doc comment.

- [ ] **Step 7: Run to verify they pass**

Run: `BE_TEST ./internal/httpapi`, `BE_TEST ./cmd/server`
Expected: PASS.

- [ ] **Step 8: Write the failing frontend tests**

`endpoints.test.ts`: `listMyPlans` calls `GET /api/v1/s/me/plans` and unwraps `plans`; `getMyPlanDetail(7)` calls `GET /api/v1/s/me/plans/7`. `PlansPage.test.tsx`: lists each plan's Jalali range and a status label (`current` → «برنامهٔ فعلی», `completed` → «قفل‌شده»/«پایان‌یافته», `cancelled` → «قفل‌شده»/«لغوشده»), each linking to `/me/plans/<id>`; empty list text «هنوز برنامه‌ای نداشته‌ای.». `PlanArchivePage.test.tsx`: shows tasks with progress and every report through `ReportReadOnly`; there is no `textbox` and no button whose name contains «ثبت» or «ویرایش»; a 404 shows the student not-found message. `paths.test.ts`: `planArchivePath(7) === '/me/plans/7'`.

- [ ] **Step 9: Run to verify they fail, then implement**

Run: `FE_TEST src/api/endpoints.test.ts src/student/PlansPage.test.tsx src/student/PlanArchivePage.test.tsx src/student/paths.test.ts` → FAIL. Implement types (`StudentPlanItem`, `StudentPlanDetail`), API functions and query keys, the two pages (with `useDocumentTitle('برنامه‌های قبلی', STUDENT_APP_NAME)`), routes `plans` and `plans/:planId` under `/me` in `StudentApp.tsx`, a nav in `StudentLayout` (`<nav aria-label="بخش‌ها">` with «برنامهٔ من», «برنامه‌های قبلی»; the «گزارش‌های من» link is added in Task 6 together with its page), and on `TodayPage` a link «همهٔ گزارش‌های این برنامه» to `planArchivePath(p.plan.id)`.

- [ ] **Step 10: Run tests, typecheck, lint**

Run: `FE_TEST src/api src/student`, `FE typecheck`, `FE lint`
Expected: PASS.

- [ ] **Step 11: README** — document the two routes (shape, `current`, drafts and never-activated plans excluded, foreign plan `404`).

- [ ] **Step 12: Commit**

```bash
git add backend/db/queries/reports.sql backend/internal/store backend/internal/reporting backend/internal/httpapi backend/cmd/server/router_test.go README.md frontend/src
git commit -m "feat(reporting): let students browse their previous plans read-only"
```

---

### Task 5: Stats service and the student and counselor stats endpoints

**Files:**
- Modify: `backend/internal/jalali/jalali.go`, `jalali_test.go`
- Create: `backend/db/queries/stats.sql`; regenerate `backend/internal/store`
- Create: `backend/internal/studystats/range.go`, `range_test.go`, `build.go`, `build_test.go`, `service.go`, `service_test.go`, `helpers_test.go`, `errors.go`
- Create: `backend/internal/httpapi/stats_api.go`, `backend/internal/httpapi/stats_api_test.go`
- Modify: `backend/internal/httpapi/router.go`, `student_work_routes.go`, `workspace_routes.go`, `route_guard_test.go`, `wire_drift_test.go`, `authenv_test.go`
- Modify: `backend/cmd/server/main.go`, `backend/cmd/server/router_test.go`, `README.md`

**Interfaces:**
- Consumes: `analytics.Round2`, `analytics.ScorePct`, `analytics.AdherencePct`, `analytics.TrendConfig`; `domain.TodayIn`, `domain.DaysInclusive`, `domain.ParseDate`; `store.GetOwnedStudentState`.
- Produces:
  - `jalali.ToGregorian(jy, jm, jd int) time.Time` (UTC midnight) and `jalali.MonthBounds(t time.Time) (first, last time.Time)`.
  - `studystats` constants `ScaleDay = "day"`, `ScaleWeek = "week"`, `ScaleMonth = "month"`; day statuses `DayRecorded = "recorded"`, `DayMissing = "missing"`, `DayNoPlan = "no_plan"`, `DayFuture = "future"`.
  - `func WeekStart(d time.Time) time.Time` (the Saturday on or before d); `func RangeFor(scale string, anchor time.Time) (from, to time.Time, ok bool)`.
  - Input types: `PlanSpan{ID int64; Start, End, PaceEnd time.Time; Tasks []TaskTarget}`, `TaskTarget{TaskID, SubjectID int64; TaskType, Unit string; Target float64; Weight int32}`, `ReportFacts{Date time.Time; PlanID int64; Entries []EntryFacts}`, `EntryFacts{TaskID, SubjectID int64; SubjectName, Title, TaskType, Unit string; Amount *float64; Correct, Wrong, Blank, Minutes *int32}`.
  - `func BuildStats(scale string, from, to, today time.Time, plans []PlanSpan, reports []ReportFacts) Stats`.
  - Output (JSON names in quotes): `Stats{Scale "scale"; From "from"; To "to"; Today "today"; PlanDays int "plan_days"; RecordedDays int "recorded_days"; TimedDays int "timed_days"; TotalMinutes *int "total_minutes"; AvgMinutes *float64 "avg_minutes"; Questions int64 "questions"; ScorePct *float64 "score_pct"; Amounts []UnitAmount "amounts"; Days []Day "days"; Subjects []SubjectTime "subjects"; Entries []DayEntry "entries"}`; `Day{Date "date"; Status "status"; Minutes *int "minutes"; Questions int64 "questions"; ScorePct *float64 "score_pct"}`; `SubjectTime{SubjectID "subject_id"; SubjectName "subject_name"; Minutes int "minutes"; SharePct *float64 "share_pct"; Questions int64 "questions"; ScorePct *float64 "score_pct"; Amounts []UnitAmount "amounts"}`; `UnitAmount{Unit "unit"; Amount float64 "amount"}`; `DayEntry{TaskID "task_id"; SubjectID "subject_id"; SubjectName "subject_name"; Title "title"; TaskType "task_type"; Unit "unit"; Amount *float64 "amount"; Correct "correct"; Wrong "wrong"; Blank "blank"; Minutes *int32 "minutes"}`. Every slice is non-nil.
  - `studystats.Options{Location *time.Location; Now func() time.Time; Trend analytics.TrendConfig}`; `New(pool *pgxpool.Pool, o Options) *Service` (panics on nil Location; zero Trend → `analytics.DefaultTrendConfig`); `(s *Service) ForStudent(ctx, studentID int64, scale, date string) (Stats, error)`; `(s *Service) ForCounselor(ctx, counselorID, studentID int64, scale, date string) (Stats, error)`; internal `(s *Service) load(ctx, studentID int64, from, to time.Time) ([]PlanSpan, []ReportFacts, error)` (reused by Task 8).
  - `httpapi.Deps.Stats *studystats.Service`; routes `GET /api/v1/s/me/stats?scale=&date=` and `GET /api/v1/students/:id/stats?scale=&date=`.

- [ ] **Step 1: Write the failing Jalali and range tests**

`jalali_test.go`: `ToGregorian(1405, 9, 2)` is `2026-11-23`; `ToGregorian(1404, 1, 1)` is `2025-03-21`; `MonthBounds(2026-11-23)` is `2026-11-22..2026-12-21` (Azar 1405, 30 days); `MonthBounds(2025-03-01)` is `2025-02-19..2025-03-20` (Esfand 1403, leap, 30 days); `MonthBounds(2026-04-10)` gives a 31-day Farvardin; round-trip `FromGregorian(ToGregorian(y,m,d)) == (y,m,d)` for every day of 1403..1406.
`range_test.go`: `WeekStart(2026-11-23 Mon)` is `2026-11-21 Sat`; `WeekStart(2026-11-21)` is itself; `WeekStart(2026-11-27 Fri)` is `2026-11-21`; `RangeFor("day", d)` is `d..d`; `RangeFor("week", 2026-11-23)` is `2026-11-21..2026-11-27`; `RangeFor("month", 2026-11-23)` is `2026-11-22..2026-12-21`; `RangeFor("year", d)` is `ok=false`.

- [ ] **Step 2: Run to verify they fail, then implement**

Run: `BE_TEST ./internal/jalali` and `BE_TEST ./internal/studystats -run "TestWeekStart|TestRangeFor"` → FAIL.
Implement `ToGregorian` with the jalaali `j2d` (inverse of the existing `d2j`), then `d2g`:

```go
// j2d is the Julian day number of a Jalali date (jalaali-js).
func j2d(jy, jm, jd int) int {
	_, gy, march := jalCal(jy)
	return g2d(gy, 3, march) + (jm-1)*31 - jm/7*(jm-7) + jd - 1
}
```

`MonthBounds`: first = `ToGregorian(y, m, 1)`; last = the first day of the next Jalali month (`m == 12` → `y+1, 1`) minus one day. `WeekStart`: `d.AddDate(0, 0, -((int(d.Weekday())+1)%7))`.

- [ ] **Step 3: Run to verify they pass**

Run: same. Expected: PASS.

- [ ] **Step 4: Write the failing `BuildStats` tests** (`build_test.go`, pure, no DB)

Fixture: one plan `2026-11-21..2026-12-20`, today `2026-11-25` (Wed), scale `week` (`2026-11-21..2026-11-27`), a study task (unit `page`, subject «ریاضی») and a test task (subject «فیزیک»).
- `TestBuildStats_DayStatusesAndDenominator`: reports on Sat and Mon; days Sat `recorded`, Sun `missing`, Mon `recorded`, Tue `missing`, Wed (today) `missing`, Thu/Fri `future`; `PlanDays == 5`, `RecordedDays == 2`. Variant with the plan starting Sun `2026-11-22` (report only on Mon): Sat is `no_plan`, `PlanDays == 4`.
- `TestBuildStats_NoteOnlyDayIsRecordedWithZeroMinutes`: a report with no entries → `recorded`, `Minutes == ptr(0)`, `TimedDays` counts it, `TotalMinutes == ptr(0)`.
- `TestBuildStats_UnknownTimeDayIsAGap`: Sat entries minutes `60` and `30`; Mon entries minutes `40` and `nil` → Mon `recorded` with `Minutes == nil`; `TotalMinutes == ptr(90)`, `TimedDays == 1`, `AvgMinutes == ptr(90.0)`; subject minutes come from Sat only; Mon's questions and amounts still count in `Questions`/`Amounts`.
- `TestBuildStats_NoTimedDayMeansNilTotals`: only a legacy day → `TotalMinutes == nil`, `AvgMinutes == nil`, every `SharePct == nil`.
- `TestBuildStats_ScoreIsNullWithoutTests`: a day with only study entries has `ScorePct == nil` and `Questions == 0`; a day with `correct 12, wrong 6, blank 2` has `ScorePct == analytics.ScorePct(12, 6, 20)` (`50`).
- `TestBuildStats_SubjectsShareAndOrder`: minutes 90 («ریاضی») and 30 («فیزیک») → subjects ordered by minutes desc then id, share `75` and `25` (`Round2`), amounts `[{page, …}]` only for study units present, in the order `page, session, chapter, item`.
- `TestBuildStats_EntriesOnlyForDayScale`: scale `day` lists that day's entries ordered by task id with minutes; scale `week` has `Entries` empty (`[]`, not nil).

- [ ] **Step 5: Run to verify they fail, then implement `build.go`**

Run: `BE_TEST ./internal/studystats -run TestBuildStats` → FAIL. Implement exactly the "Day statuses" and "Known time" rules from *Decisions*. All percentages via `analytics.ScorePct` / `analytics.Round2`; no averaging of percentages (sum raw counts first).

- [ ] **Step 6: Run to verify they pass**

Run: same. Expected: PASS.

- [ ] **Step 7: Write `stats.sql`, run `SQLC`**

```sql
-- Study statistics (spec 2026-11-23 §6-4). Only active and completed plans count: cancelled plans may overlap
-- real ones and would double-count dates. Every statement is scoped by the student id.

-- name: ListRealPlansForStudentInRange :many
SELECT p.id, p.start_date, p.end_date, p.planned_end_date FROM study_plans p
WHERE p.student_id = sqlc.arg(student_id) AND p.status IN ('active', 'completed')
  AND p.start_date <= sqlc.arg(to_date)::date AND p.end_date >= sqlc.arg(from_date)::date
ORDER BY p.start_date, p.id;

-- name: ListTaskTargetsForPlans :many
SELECT t.plan_id, t.id, t.subject_id, t.task_type, t.unit, t.target_value, t.weight FROM tasks t
WHERE t.plan_id = ANY(sqlc.arg(plan_ids)::bigint[]) AND t.student_id = sqlc.arg(student_id)
ORDER BY t.plan_id, t.id;

-- name: ListRealReportsForStudentInRange :many
SELECT r.id, r.plan_id, r.report_date FROM daily_reports r
JOIN study_plans p ON p.id = r.plan_id AND p.student_id = r.student_id
WHERE r.student_id = sqlc.arg(student_id) AND p.status IN ('active', 'completed')
  AND r.report_date BETWEEN sqlc.arg(from_date)::date AND sqlc.arg(to_date)::date
ORDER BY r.report_date, r.id;

-- name: ListStatsProgressForReports :many
SELECT tp.daily_report_id, tp.task_id, t.subject_id, sub.name AS subject_name, t.title, t.task_type, t.unit,
       tp.amount, tp.correct_count, tp.wrong_count, tp.blank_count, tp.minutes
FROM task_progress tp
JOIN daily_reports r ON r.id = tp.daily_report_id
JOIN tasks t ON t.id = tp.task_id
JOIN subjects sub ON sub.id = t.subject_id
WHERE tp.daily_report_id = ANY(sqlc.arg(report_ids)::bigint[]) AND r.student_id = sqlc.arg(student_id)
ORDER BY tp.daily_report_id, tp.task_id;
```

- [ ] **Step 8: Write the failing service tests** (`service_test.go`; `helpers_test.go` copies the seed helpers of `reporting/helpers_test.go` plus `progress(reportID, taskID, minutes any)` that inserts with SQL so legacy `NULL` rows are possible)

- `TestForStudent_AcrossPlansAndIgnoresCancelled`: a completed plan ending Mon and an active plan starting Tue in the same week, plus a cancelled plan with a report on Wed → week stats include both real plans' reports, not the cancelled one; `PlanDays` counts days of both real plans only.
- `TestForStudent_Validation`: `scale=year` → `ValidationError{"scale": "invalid_scale"}`; `date=2026-13-01` → `{"date": "invalid_date"}`; a date after today → `{"date": "in_the_future"}`; empty scale and date → week of today.
- `TestForCounselor_OwnershipAndArchived`: another counselor's student → `domain.ErrNotFound`; an archived student of the counselor → stats returned.
- `TestForStudent_MonthIsJalali`: anchor `2026-11-23` → `From == "2026-11-22"`, `To == "2026-12-21"`, `len(Days) == 30`.

- [ ] **Step 9: Run to verify they fail, then implement `service.go`**

Run: `BE_TEST ./internal/studystats` → FAIL. `load` runs the four queries (plan spans with `PaceEnd = planned_end_date ?? end_date`, tasks attached to their span) as plain reads. `ForCounselor` first calls `GetOwnedStudentState` (`pgx.ErrNoRows` → `domain.ErrNotFound`). Validation collects all field errors with `domain.FieldErrors`.

- [ ] **Step 10: Run to verify they pass**

Run: `BE_TEST ./internal/studystats`. Expected: PASS.

- [ ] **Step 11: Write the failing HTTP tests**

`stats_api_test.go`: `TestStats_HTTP_Student` (200, `days` has 7 items for the default week, `Cache-Control: no-store`, `scale=year` → `400` with `fields.scale`); `TestStats_HTTP_Counselor` (200 for own student); `TestStats_HTTP_ForeignStudentIs404` (another counselor's student id and `999999` → `404 not_found`; a non-numeric id → `404`). `route_guard_test.go`: `"GET /api/v1/s/me/stats"` in `requiredRoutes` and `studentRoutes`, `"GET /api/v1/students/:id/stats"` in `requiredRoutes`; add `TestNewRouter_PanicsWhenStatsComesWithoutAuth`. `wire_drift_test.go`: name lists for `Stats`, `Day`, `SubjectTime`, `UnitAmount`, `DayEntry` exactly as in Interfaces. `authenv_test.go` sets `Stats: studystats.New(pool, studystats.Options{Location: tehran, Now: clock.Now})`. `cmd/server/router_test.go`: both routes in the wiring list, `GET /api/v1/s/me/stats` in the anonymous-401 list.

- [ ] **Step 12: Run to verify they fail, then implement wiring**

Run: `BE_TEST ./internal/httpapi -run "TestStats|TestEvery|TestNewRouter|Wire"` → FAIL. `stats_api.go`: `statsAPI{logger, svc}` with `mine` (`StudentFrom(c).ID`, `c.Query("scale")`, `c.Query("date")`) and `student` (`resourceID(c)`, `CounselorFrom(c).ID`). `router.go`: `Deps.Stats` (`nil disables the stats and weekly report routes`) and add it to the `Auth == nil` panic condition. `student_work_routes.go`: return early only when both `Reporting` and `Stats` are nil; register `/plan`, `/reports…`, `/plans…` only when `Reporting != nil` and `me.GET("/stats", ...)` only when `Stats != nil`. `workspace_routes.go`: when `d.Stats != nil`, `studentsGroup.GET("/:id/stats", ...)`, and update the doc comment list. `main.go`: `Stats: studystats.New(pool, studystats.Options{Location: cfg.Location, Trend: trend})`.

- [ ] **Step 13: Run to verify they pass**

Run: `BE_TEST ./internal/httpapi`, `BE_TEST ./cmd/server`. Expected: PASS.

- [ ] **Step 14: README** — "Study statistics" section: both routes, parameters and errors, the four day statuses, `plan_days` denominator, legacy minutes `null` handling, cancelled plans excluded, archived students readable by their counselor, all numbers computed by the server.

- [ ] **Step 15: Commit**

```bash
git add backend/internal/jalali backend/db/queries/stats.sql backend/internal/store backend/internal/studystats backend/internal/httpapi backend/cmd/server README.md
git commit -m "feat(stats): serve day, week and month study statistics to students and counselors"
```

---

### Task 6: Shared SVG charts and the student «گزارش‌های من» page

**Files:**
- Create: `frontend/src/components/charts/geometry.ts`, `geometry.test.ts`, `DailyMinutesChart.tsx`, `SubjectTimeChart.tsx`, `DailyScoreChart.tsx`, `StudyStatsView.tsx`, `ScalePicker.tsx`, `charts.test.tsx`
- Modify: `frontend/src/features/review/HistoryChart.tsx` (import `segments`/`polylinePoints` from `geometry.ts`)
- Modify: `frontend/src/api/types.ts`, `frontend/src/api/student.ts`, `frontend/src/api/endpoints.test.ts`, `frontend/src/test/fixtures.ts`, `frontend/src/styles.css`
- Create: `frontend/src/student/MyStatsPage.tsx`, `MyStatsPage.test.tsx`
- Modify: `frontend/src/student/StudentApp.tsx`, `StudentLayout.tsx`, `ReportPage.tsx` (invalidate stats after a save)

**Interfaces:**
- Consumes: Task 5 `Stats` JSON; Task 3 `formatMinutes`; Task 4 `STUDENT_STATS`.
- Produces: TS types `StatsScale = 'day' | 'week' | 'month'`, `DayStatus`, `Stats`, `StatsDay`, `SubjectTime`, `UnitAmount`, `DayEntry` (mirroring Task 5 names); `getMyStats(scale: StatsScale, date?: ISODate): Promise<Stats>`; `sqk.stats(scale, date)` = `['student', 'stats', scale, date ?? 'today']`; fixture `aStats(over?)`; components `<DailyMinutesChart days={StatsDay[]} />`, `<SubjectTimeChart subjects={SubjectTime[]} />`, `<DailyScoreChart days={StatsDay[]} />`, `<StudyStatsView stats={Stats} />`, `<ScalePicker scale={StatsScale} stats={Stats} onChange={(scale: StatsScale, date: ISODate) => void} />`; `geometry.ts` exports `segments`, `polylinePoints`, `type Plotted`.

- [ ] **Step 1: Write the failing chart tests** (`charts.test.tsx`, `geometry.test.ts`)

- `geometry.test.ts`: `segments([a, null, b, c])` is `[[a], [b, c]]`.
- `DailyMinutesChart`: for days `[{recorded, 90}, {recorded, null}, {missing}, {future}]` the svg has `role="img"` and an `aria-label` equal to `'ساعت مطالعهٔ روزانه: جمع ۱ ساعت و ۳۰ دقیقه در ۱ روز با زمان ثبت‌شده'` (built only from the given numbers via `formatMinutes`/`formatCount`); exactly one `rect.chart-bar` (`data-date` of the 90-minute day); the null-minute day has no bar and its table row reads «ثبت نشده»; the `missing` day row reads «گزارش نداده», the future day «—»; the table `caption` is «ساعت مطالعهٔ هر روز»; the first day is drawn at the right (largest x).
- `SubjectTimeChart`: one horizontal bar per subject in the given order; table rows «ریاضی · ۱ ساعت و ۳۰ دقیقه · ۷۵٪»; `share_pct: null` shows «—»; empty list renders «زمانی ثبت نشده است.» and no svg.
- `DailyScoreChart`: a `null` score breaks the polyline (two `polyline.chart-line-score` for `[50, null, 60]`); no dot for `null`; table shows «تستی زده نشده» for `null`; `aria-label` is `'درصد تست روزانه'` + the last non-null value, e.g. `'درصد تست روزانه؛ آخرین روز: ۶۰٪'`.
- `StudyStatsView`: shows `recorded_days`/`plan_days` as «۲ روز ثبت‌شده از ۵ روز», `total_minutes` via `formatMinutes` (`null` → «ثبت نشده»), `avg_minutes` («میانگین روزانه»), and for `scale: 'day'` the entries list with each task's minutes; it never shows a number absent from the payload (assert by passing a payload whose `total_minutes` differs from the sum of `days[].minutes` and expecting the payload value).
- `ScalePicker`: three toggle buttons «روز», «هفته», «ماه» with `aria-pressed`; «قبلی» calls `onChange(scale, addDays(stats.from, -1))`; «بعدی» calls `onChange(scale, addDays(stats.to, 1))` and is disabled when `stats.to >= stats.today`; the heading shows the Jalali range (`formatJalali(from)` تا `formatJalali(to)`, or the Jalali month name for `month`).

- [ ] **Step 2: Run to verify they fail**

Run: `FE_TEST src/components/charts`
Expected: FAIL (modules not found).

- [ ] **Step 3: Implement the components**

Mirror `HistoryChart`: viewBox geometry constants, y-axis label gutter on the inline-start (right) side, first day on the right, `figure.chart` > `svg.chart-svg` + `figcaption.chart-caption`, then a `div.table-wrap > table.table` with the same data. The minutes chart's y axis is hours (`max(1, ceil(max minutes / 60))` ticks at 0, half, max), bars only for non-null minutes. New CSS classes (`.chart-bar`, `.chart-bar-subject`, `.stats-summary`, `.scale-picker`) use logical properties only. Move `segments`/`polylinePoints` to `geometry.ts` and import them in `HistoryChart.tsx` (its tests must still pass unchanged).

- [ ] **Step 4: Run to verify they pass**

Run: `FE_TEST src/components/charts src/features/review/SubjectHistoryPage.test.tsx`
Expected: PASS.

- [ ] **Step 5: Write the failing page tests**

`endpoints.test.ts`: `getMyStats('week')` → `GET /api/v1/s/me/stats?scale=week`; `getMyStats('month', '2026-11-23')` → `?scale=month&date=2026-11-23`. `MyStatsPage.test.tsx`: `/me/stats` loads the week by default and shows the charts; clicking «ماه» requests `scale=month` and updates the URL to `?scale=month&date=…`; opening `/me/stats?scale=day&date=2026-10-07` requests exactly those values; a `400` shows the student error message; the page title is «گزارش‌های من»; the page contains no counselor-only text (no «پیشنهاد», no «سنگین‌تر»).

- [ ] **Step 6: Run to verify they fail, then implement**

Run: `FE_TEST src/api/endpoints.test.ts src/student/MyStatsPage.test.tsx` → FAIL. Implement types, `getMyStats`, `sqk.stats`, `MyStatsPage` (state in `useSearchParams`, `ScalePicker` + `StudyStatsView` inside `QueryState`), route `stats` under `/me`, the «گزارش‌های من» nav link, and in `ReportPage.send` also `invalidateQueries({ queryKey: ['student', 'stats'] })`.

- [ ] **Step 7: Run tests, typecheck, lint**

Run: `FE_TEST src/components src/student src/api src/features/review`, `FE typecheck`, `FE lint`
Expected: PASS.

- [ ] **Step 8: Commit**

```bash
git add frontend/src
git commit -m "feat(web): add study charts and the student's own reports page"
```

---

### Task 7: Counselor «پیشرفت دانش‌آموز» page

**Files:**
- Create: `frontend/src/features/progress/StudentProgressPage.tsx`, `StudentProgressPage.test.tsx`
- Modify: `frontend/src/api/analytics.ts`, `frontend/src/api/queryKeys.ts`, `frontend/src/api/endpoints.test.ts`
- Modify: `frontend/src/app/AppRoutes.tsx`, `AppRoutes.test.tsx`
- Modify: `frontend/src/features/students/StudentPage.tsx`, `StudentPage.test.tsx`, `frontend/src/features/review/ReportsPage.tsx`, `ReportsPage.test.tsx`

**Interfaces:**
- Consumes: Task 6 `StudyStatsView`, `ScalePicker`, `Stats`, `StatsScale`; Task 5 route `GET /students/:id/stats`.
- Produces: `getStudentStats(studentId: number, scale: StatsScale, date?: ISODate): Promise<Stats>`; `qk.studentStats(studentId, scale, date)`; route `/students/:studentId/progress`; helper `progressPath(studentId: number): string` (exported from `StudentProgressPage.tsx`, reused by Task 9).

- [ ] **Step 1: Write the failing tests**

`endpoints.test.ts`: `getStudentStats(3, 'week')` → `GET /api/v1/students/3/stats?scale=week`. `StudentProgressPage.test.tsx`: renders the student's name in the title «پیشرفت <name>», the same charts as the student page for the payload, the scale picker, a link «گزارش هفتگی» to `/students/3/weekly-report` (route added in Task 9), and a `404` shows the counselor not-found page. `StudentPage.test.tsx`: the profile section links «پیشرفت و نمودارها» to `/students/<id>/progress`. `ReportsPage.test.tsx`: the breadcrumb has a link «پیشرفت دانش‌آموز» to `/students/<plan.student_id>/progress`. `AppRoutes.test.tsx`: `/students/3/progress` renders the progress page.

- [ ] **Step 2: Run to verify they fail**

Run: `FE_TEST src/api/endpoints.test.ts src/features/progress src/features/students/StudentPage.test.tsx src/features/review/ReportsPage.test.tsx src/app/AppRoutes.test.tsx`
Expected: FAIL.

- [ ] **Step 3: Implement**

`StudentProgressPage` uses `useIdParam('studentId')`, `getStudent` for the name (existing `qk.student`), `useSearchParams` for `scale`/`date`, and `QueryState` around `StudyStatsView`. Add the route in `AppRoutes`, the links in `StudentPage` and `ReportsPage`.

- [ ] **Step 4: Run tests, typecheck, lint**

Run: same `FE_TEST` set, `FE typecheck`, `FE lint`. Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add frontend/src
git commit -m "feat(web): show counselors a student's study progress charts"
```

---

### Task 8: Weekly report service (metrics, verdict) and endpoint

**Files:**
- Create: `backend/internal/studystats/weekly.go`, `weekly_test.go`, `verdict.go`, `verdict_test.go`, `weekly_service_test.go`
- Modify: `backend/internal/httpapi/stats_api.go`, `stats_api_test.go`, `workspace_routes.go`, `route_guard_test.go`, `wire_drift_test.go`, `backend/cmd/server/router_test.go`
- Modify: `README.md`

**Interfaces:**
- Consumes: Task 5 `PlanSpan`, `TaskTarget`, `ReportFacts`, `EntryFacts`, `BuildStats`, `WeekStart`, `(s *Service) load`; `analytics.TaskFacts`, `WeightedCompletion`, `AdherencePct`, `ScorePct`, `Round2`, `Trend`, `SubjectNumbers`, `PrevScore`, `TrendDeclining`.
- Produces:
  - `WeekMetrics{PlanDays int "plan_days"; RecordedDays int "recorded_days"; CompletionPct *float64 "completion_pct"; ScorePct *float64 "score_pct"; Attempted int64 "attempted"; AdherencePct *float64 "adherence_pct"; TotalMinutes *int "total_minutes"; PagesPerHour *float64 "pages_per_hour"; QuestionsPerHour *float64 "questions_per_hour"}`.
  - `MetricDeltas{CompletionPct, ScorePct, AdherencePct, PagesPerHour, QuestionsPerHour *float64; TotalMinutes *int}` with the same JSON names (each `nil` unless both weeks have the value; float deltas `Round2(cur - prev)`).
  - `Reason{Code string "code"; Value *float64 "value"; Threshold *float64 "threshold"}`; `Verdict{Kind string "kind"; ChangePct int "change_pct"; Reasons []Reason "reasons"}`; kinds `VerdictHeavier = "heavier"`, `VerdictSame = "same"`, `VerdictLighter = "lighter"`, `VerdictInsufficient = "insufficient_data"`.
  - `WeeklyReport{WeekStart "week_start"; WeekEnd "week_end"; Stats Stats "stats"; Current WeekMetrics "current"; Previous *WeekMetrics "previous"; Deltas MetricDeltas "deltas"; Verdict Verdict "verdict"}`.
  - `func WeekMetricsOf(weekStart, today time.Time, plans []PlanSpan, reports []ReportFacts) WeekMetrics` (ignores reports outside the week); `func DecideVerdict(cur WeekMetrics, prev *WeekMetrics, cfg analytics.TrendConfig) Verdict`; constants in `verdict.go` with the values listed under *Decisions*, each with a doc comment.
  - `(s *Service) WeeklyReport(ctx, counselorID, studentID int64, weekStart string) (WeeklyReport, error)`; route `GET /api/v1/students/:id/weekly-report?week_start=`.

- [ ] **Step 1: Write the failing metric tests** (`weekly_test.go`, pure)

Week `2026-11-21..2026-11-27`, today `2026-12-01`.
- `TestWeekMetrics_FullWeekShare`: plan `2026-11-21..2026-12-04` (14 days), study task target 140 pages weight 1; reports total 63 pages → week target `70`, `CompletionPct == ptr(90.0)`.
- `TestWeekMetrics_PartialFirstWeek`: plan starts Thu `2026-11-26`, 10 days, target 100 → `n = 2`, week target `20`, 10 pages → `50`; `PlanDays == 2`.
- `TestWeekMetrics_ClosedEarlyKeepsPace`: plan `11-14..11-24` completed with `planned_end_date 12-13` (30 pace days), target 300 → `n = 4` (Sat..Tue), week target `40`.
- `TestWeekMetrics_NoTaskMeansNilCompletion`: no plan in the week → `CompletionPct == nil`, `AdherencePct == nil`, `PlanDays == 0`.
- `TestWeekMetrics_AdherenceAndScore`: 5 of 7 plan days recorded → `AdherencePct == ptr(71.43)`; tests `12/6/2` → `ScorePct == ptr(50.0)`, `Attempted == 20`.
- `TestWeekMetrics_EfficiencyIgnoresUnknownTimeDays`: Sat 20 pages in 120 min (unit `page`), Sun 30 pages with `minutes nil` → `PagesPerHour == ptr(10.0)`; tests 40 questions in 60 min → `QuestionsPerHour == ptr(40.0)`; a week with only legacy days → both `nil` and `TotalMinutes == nil`.

- [ ] **Step 2: Run to verify they fail, then implement `weekly.go`**

Run: `BE_TEST ./internal/studystats -run TestWeekMetrics` → FAIL. Implement per *Decisions* ("Week share", "Efficiency"), reusing `BuildStats` for `PlanDays`/`RecordedDays`/`TotalMinutes` of the week and `analytics` helpers for every percentage.

- [ ] **Step 3: Run to verify they pass**

Run: same. Expected: PASS.

- [ ] **Step 4: Write the failing verdict tests** (`verdict_test.go`, table-driven on `WeekMetrics` literals, `cfg := analytics.DefaultTrendConfig`)

Base "good" week: `PlanDays 7, RecordedDays 7, CompletionPct 95, AdherencePct 100, ScorePct 60, Attempted 40`.
- `TestDecideVerdict_InsufficientData`: `PlanDays 3` → `insufficient_data` with reason `too_few_plan_days` (value 3, threshold 4) and `ChangePct 0`; `PlanDays 4` → not insufficient; `RecordedDays 1` → `too_few_recorded_days`; `RecordedDays 2` → not insufficient; `CompletionPct nil` → `no_tasks`. An insufficient verdict never carries a heavier/lighter reason.
- `TestDecideVerdict_Lighter`: `CompletionPct 59.99` → `lighter`, `-10`, `completion_low`; `60` → not lighter; `AdherencePct 49.99` → `adherence_low`; `50` → not; previous week score 80 with 40 attempted and current 60 (delta −20 < −10) → `score_declining`; previous with 10 attempted (below `MinAttempted`) → no decline; several rules firing → every reason listed.
- `TestDecideVerdict_Heavier`: base → `heavier`, `+10`, reasons `completion_high`, `adherence_high`, `score_ok`; `CompletionPct 89.99` → `same` with `completion_below_heavier`; `AdherencePct 84.99` → `same` with `adherence_below_heavier`; `85` → heavier; `ScorePct 49.99` → `same` with `score_below_heavier`; `ScorePct nil` → heavier with `score_none`.
- `TestDecideVerdict_DeclineBlocksHeavier`: base + declining previous week → `lighter`, not `heavier`.

- [ ] **Step 5: Run to verify they fail, then implement `verdict.go`**

Run: `BE_TEST ./internal/studystats -run TestDecideVerdict` → FAIL. Implement the four ordered blocks from *Decisions*; `Value`/`Threshold` carry the compared numbers (`nil` for `score_declining`, `score_none`, `no_tasks`).

- [ ] **Step 6: Run to verify they pass**

Run: same. Expected: PASS.

- [ ] **Step 7: Write the failing service and HTTP tests**

`weekly_service_test.go`: `TestWeeklyReport_DefaultIsLastCompleteWeek` (today Wed `2026-11-25` → `week_start 2026-11-14`, `week_end 2026-11-20`); `TestWeeklyReport_Validation` (`2026-11-23` → `{"week_start": "not_saturday"}`; the current week's Saturday → `week_not_over`; `bad` → `invalid_date`); `TestWeeklyReport_InsufficientDataWeek` (a plan with one recorded day in the week → `Verdict.Kind == "insufficient_data"`, `Stats.Days` has 7 items); `TestWeeklyReport_PreviousWeekAndDeltas` (two full weeks of data → `Previous != nil`, `Deltas.CompletionPct == Round2(cur - prev)`); `TestWeeklyReport_Ownership` (another counselor's student → `domain.ErrNotFound`; archived own student → OK).
`stats_api_test.go`: `TestWeeklyReport_HTTP` (200 with `verdict.kind`, `no-store`); `TestWeeklyReport_HTTP_ForeignStudentIs404`; `TestWeeklyReport_HTTP_StudentSessionIs401` is covered by adding `"GET /api/v1/students/:id/weekly-report"` to `requiredRoutes` (the student-session guard walks every non-student route). `wire_drift_test.go`: name lists for `WeeklyReport`, `WeekMetrics`, `MetricDeltas`, `Verdict`, `Reason`. `cmd/server/router_test.go`: route in the wiring list.

- [ ] **Step 8: Run to verify they fail, then implement**

Run: `BE_TEST ./internal/studystats -run TestWeeklyReport`, `BE_TEST ./internal/httpapi -run "TestWeeklyReport|TestEvery|Wire"` → FAIL. `WeeklyReport`: ownership check, parse/validate `week_start`, `load` the range `[weekStart-7, weekStart+6]` once, `BuildStats(ScaleWeek, …)` for the week, `WeekMetricsOf` for both weeks (`Previous = nil` when the previous week's `PlanDays == 0`), deltas, `DecideVerdict(cur, prev, s.trend)`. Handler `statsAPI.weekly`; register `studentsGroup.GET("/:id/weekly-report", ...)` under `d.Stats != nil`.

- [ ] **Step 9: Run to verify they pass**

Run: `BE_TEST ./internal/studystats`, `BE_TEST ./internal/httpapi`, `BE_TEST ./cmd/server`. Expected: PASS.

- [ ] **Step 10: README** — "Weekly report" section: route, `week_start` rules and default, metric definitions (week share of the plan target incl. partial weeks and early-closed plans, adherence denominator, efficiency over known-time days only), the threshold table with constant names and values, reason codes, "display-only, never applied to the next plan, no AI".

- [ ] **Step 11: Commit**

```bash
git add backend/internal/studystats backend/internal/httpapi backend/cmd/server/router_test.go README.md
git commit -m "feat(stats): add the counselor's weekly report with a rule-based load suggestion"
```

---

### Task 9: Counselor weekly report page

**Files:**
- Create: `frontend/src/features/progress/WeeklyReportPage.tsx`, `WeeklyReportPage.test.tsx`, `verdictText.ts`, `verdictText.test.ts`
- Modify: `frontend/src/api/types.ts`, `frontend/src/api/analytics.ts`, `frontend/src/api/queryKeys.ts`, `frontend/src/api/endpoints.test.ts`, `frontend/src/test/fixtures.ts`, `frontend/src/app/AppRoutes.tsx`, `AppRoutes.test.tsx`, `frontend/src/styles.css`

**Interfaces:**
- Consumes: Task 8 JSON; Task 6 charts and `StudyStatsView`; Task 7 `progressPath`.
- Produces: TS types `WeeklyReport`, `WeekMetrics`, `MetricDeltas`, `Verdict`, `VerdictKind`, `VerdictReason`; `getWeeklyReport(studentId: number, weekStart?: ISODate): Promise<WeeklyReport>`; `qk.weeklyReport(studentId, weekStart ?? 'last')`; `verdictTitle(v: Verdict): string`; `reasonText(r: VerdictReason): string`; fixture `aWeeklyReport(over?)`; route `/students/:studentId/weekly-report?week_start=`.

- [ ] **Step 1: Write the failing tests**

`verdictText.test.ts`: `verdictTitle` gives «می‌تواند سنگین‌تر شود (+۱۰٪)», «همان بار بماند», «سبک‌تر شود (−۱۰٪)», «دادهٔ کافی نیست»; `reasonText` covers every code from Task 8 with the server's `value`/`threshold` formatted by `formatPct`/`formatCount` (e.g. `{code:'completion_low', value:55, threshold:60}` → «تکمیل هفته ۵۵٪ است؛ کمتر از ۶۰٪.», `too_few_plan_days` → «این هفته فقط ۳ روز از برنامه را داشت (حداقل ۴ روز لازم است).», `score_declining` → «درصد تست نسبت به هفتهٔ قبل افت کرده است.»); an unknown code falls back to «دلیل نامشخص».
`endpoints.test.ts`: `getWeeklyReport(3)` → `GET /api/v1/students/3/weekly-report`; with `'2026-11-14'` → `?week_start=2026-11-14`.
`WeeklyReportPage.test.tsx`: the summary shows the verdict title and every reason; each metric shows current value, previous value and delta with sign («+۵٪», «−۳٪», `null` → «—»); `pages_per_hour: null` shows «زمان ثبت نشده؛ بازده محاسبه نمی‌شود»; an `insufficient_data` payload shows «دادهٔ کافی نیست» and no «سنگین‌تر»/«سبک‌تر» text; the week picker «هفتهٔ قبل» requests `week_start` = `addDays(week_start, -7)` and «هفتهٔ بعد» is disabled for the default (latest complete) week; the charts and the subject table come from `stats`; a back link to `progressPath(id)`; no apply/submit button exists.

- [ ] **Step 2: Run to verify they fail**

Run: `FE_TEST src/features/progress src/api/endpoints.test.ts src/app/AppRoutes.test.tsx`
Expected: FAIL.

- [ ] **Step 3: Implement**

Types, API, query key, `verdictText.ts`, the page (top: verdict card with reasons and a metrics table; bottom: `StudyStatsView stats={report.stats}`), the route. "Next week" is enabled only when the page was opened with an explicit `week_start` older than the default; the default week is the one the server returned for no parameter (store it from the first response; do not compute weeks in the browser beyond `addDays(±7)`).

- [ ] **Step 4: Run tests, typecheck, lint, build**

Run: `FE_TEST src/features/progress src/api src/app`, `FE typecheck`, `FE lint`, `FE build`
Expected: PASS; build writes `frontend/dist/`.

- [ ] **Step 5: Commit**

```bash
git add frontend/src
git commit -m "feat(web): add the counselor's weekly report page"
```

---

### Task 10: End-to-end smoke, CI and final verification

**Files:**
- Modify: `scripts/e2e-smoke.sh`
- Verify (change only if needed): `scripts/smoke.sh`, `.github/workflows/ci.yml`, `README.md`

**Interfaces:**
- Consumes: every route above.

- [ ] **Step 1: Update `scripts/e2e-smoke.sh`**

Step 4's report body sends `minutes` on both entries (`{task_id: $t, correct: 12, wrong: 6, blank: 2, minutes: 45}` and `{task_id: $s, amount: 7.5, minutes: 60}`) and the check asserts `([.entries[].minutes] | sort) == [45, 60]`. Add, after the student reports check: `GET /api/v1/s/me/stats?scale=day` → 200 with `.total_minutes == 105 and .recorded_days == 1`; `GET /api/v1/s/me/plans` → 200 with `any(.plans[]; .id == ($pid|tonumber) and .current)`; `GET /api/v1/s/me/plans/$pid` → 200 with `(.reports | length) == 1`. After the counselor's plan reports check: `GET /api/v1/students/$sid/stats?scale=week` → 200; `GET /api/v1/students/$sid/weekly-report` → 200 with `.verdict.kind == "insufficient_data"` (the plan starts today, so the last complete week has no plan day). Writing today's report already respects the cutoff; do not add a past-day PUT.

- [ ] **Step 2: Check `scripts/smoke.sh` and CI**

Run: `git grep -n "reports\|REPORT_" scripts/smoke.sh .github/workflows/ci.yml`
Expected: no report PUT and no `REPORT_BACKFILL_DAYS` (smoke.sh only probes static/health routes; CI already runs `go test ./...`, the sqlc drift check and the e2e smoke). Change them only if the grep shows a hit. Also `git grep -n "REPORT_BACKFILL_DAYS\|BackfillDays"` over the repo, excluding `docs/` and `.env`, must return nothing.

- [ ] **Step 3: Run the full suites once**

Run: `BE_TEST ./...`, then `FE_TEST` with no file list (`npm test`), `FE typecheck`, `FE lint`, `FE build`, then `SQLC` followed by `git status --porcelain backend/internal/store` (must be empty: generated code is committed and current).
Expected: all PASS, no store drift.

- [ ] **Step 4: Run the end-to-end smoke against the production-like stack**

Run: `docker compose up -d --build --wait`, then `bash scripts/e2e-run.sh --secret-file <a temp file outside the repo>`, then `docker compose stop` (never `down -v`).
Expected: every step prints OK.

- [ ] **Step 5: Commit**

```bash
git add scripts/e2e-smoke.sh
git commit -m "test(ops): cover study minutes, stats, previous plans and the weekly report in the e2e smoke"
```
