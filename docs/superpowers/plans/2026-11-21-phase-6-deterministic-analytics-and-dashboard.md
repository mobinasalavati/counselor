# Phase 6 — Deterministic Analytics and Dashboard Implementation Plan
> phased-delivery: stage=phase-plan phase=6 roadmap=docs/superpowers/plans/2026-10-07-exam-counselor-assistant-roadmap.md planning_baseline=68cc74adcd8c60fb9d7ad63b22f73a447831285d status=complete

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Every number of spec §6 (progress, score, completion, adherence, trend, priority, status color) is computed in Go from raw data and pinned by tests; `POST /plans/:id/complete` closes an active plan and stores its numeric analysis; a deterministic `POST /plans/:id/generate-next` creates the follow-up draft; `replace_active` no longer fails on overlapping ranges; and the counselor gets the dashboard, the stored analysis, the per-subject history, live task progress on `GET /plans/:id` and the plan's daily reports.

**Architecture:** A new package `internal/analytics` holds (a) pure formula functions with no database, (b) loaders and the analysis writer that run on a caller's `*store.Queries` (so `plans` can call them inside its own transaction), and (c) a counselor-facing read `Service` (dashboard, stored analysis, subject history). `internal/plans` gains a clock (`Options`) and uses one internal completion routine for both `Complete` and the `replace_active` path of `Approve`: it truncates `end_date` to the last day the plan was really running, then writes the analysis. `internal/reporting` gains the counselor read of a plan's reports and a `progress_pct` on the student's view. One migration (`00009`) adds range/sign CHECKs and a same-student trigger to the analysis tables. No LLM code.

**Tech Stack:** Go 1.25, Gin v1.12, pgx v5, sqlc v1.27.0, goose (embedded), PostgreSQL 16. No new Go modules. Tests run only through Docker.

**Spec:** `docs/superpowers/specs/2026-10-07-exam-counselor-assistant-design-v2.md` — §6 (all formulas, §6-8 worked example), §5-1 `plan_analyses`/`plan_subject_analyses`, §8-1/§8-2 (what is deterministic and what Phase 9 will feed the LLM), §8-6 (`generate-next` idempotency), §9 steps 5-8 and the plan state diagram, §10 (`/dashboard`, `/plans/:id/analysis`, `/plans/:id/complete`, `/plans/:id/generate-next`, `/plans/:id/reports`, `/students/:id/subjects/:sid/history`, `GET /plans/:id` live progress), §11-1 (`TREND_MIN_ATTEMPTED`, `TREND_DELTA_THRESHOLD`), §11-5 (mandatory edge cases). Roadmap: `docs/superpowers/plans/2026-10-07-exam-counselor-assistant-roadmap.md` (Phase 6). Style reference: `docs/superpowers/plans/2026-11-21-phase-5-student-daily-reporting.md`.

## Global Constraints

Every task's requirements include these (values copied from the spec, the roadmap and the user's decisions).

- **Golden aggregation rule (spec §6):** always sum raw data; never average percentages. Weighted averages use `tasks.weight`.
- **Formulas (spec §6-1..§6-4), verbatim:** test `attempted = correct + wrong + blank`; `done_so_far` = Σ amount (study) or Σ attempted (test); `progress_pct = min(done_so_far / target_value, 1) × 100`; `score_pct = (Σcorrect − Σwrong/3) / Σattempted × 100`, **NULL when Σattempted = 0 (never 0), never clamped (may be negative)**; subject `completion_pct = Σ(weight·progress_pct)/Σweight` over the subject's tasks in the plan; subject `score_pct` from the raw sums of its test tasks; `attempted_total = Σattempted`; plan `overall_completion_pct` = weighted over all tasks; `plan_days = end_date − start_date + 1`; `reported_days = COUNT(DISTINCT report_date)`; `adherence_pct = reported_days / plan_days × 100`.
- **Trend (spec §6-5), only from `score_pct`:** prev = the student's latest `completed` plan (ordered by `end_date DESC, id DESC`, never by `previous_plan_id`) that ended before the current plan starts and has at least one task of that subject. No prev → `baseline`; either score NULL → `insufficient_data`; either `attempted_total < TREND_MIN_ATTEMPTED` (default **20**) → `insufficient_data`; `delta > +TREND_DELTA_THRESHOLD` (default **10**) → `improving`, `delta < −threshold` → `declining`, else `stable`.
- **Priority (spec §6-6), first match wins:** (1) score not NULL and `< 25` → high; (2) completion `< 70` and declining → high; (3) declining → medium; (4) completion `< 70` → medium; (5) completion `< 85` or `baseline_level = 'weak'` → medium; (6) low.
- **Status color (spec §6-7):** running plan: `elapsed = min(today − start + 1, plan_days)`, `expected = elapsed/plan_days × 100`, `ratio = overall/expected`; `ratio ≥ 0.90` green, `0.60 ≤ ratio < 0.90` yellow, `< 0.60` red; `adherence < 50` is always red. Completed plan: absolute `≥ 85` green, `60..<85` yellow, `< 60` red. Colors on the wire are `"green" | "yellow" | "red"`.
- **Rounding:** compute in float64 from raw values, round once to 2 decimals (half away from zero) for output and storage; **all threshold decisions (trend, priority, color) use the rounded values**, so a shown number never contradicts its label. The §6-8 example must reproduce exactly: completion `86.67`, score `50`, adherence `100`, trend `improving` against a prev score `38`, priority `low`.
- Domain time zone **`Asia/Tehran`**; "today" is the Tehran calendar date computed in Go (`domain.TodayIn(now, loc)`) and passed to SQL as a date argument, never `now()` in SQL for a date decision.
- **Lock order for every writer (must be preserved):** student `FOR SHARE` -> plan (`FOR SHARE` for task edits and report upserts; `FOR UPDATE` for approve/cancel/update/delete/**complete**; `Approve` with `replace_active` locks the draft and then the active plan, both `FOR UPDATE`) -> daily_report row -> task row -> subject `FOR SHARE`. `READ COMMITTED` only (`txn.Run`).
- Authorization (spec §3-4): ownership is in the SQL `WHERE` (counselor via `students.counselor_id`), never a separate `SELECT`; another counselor's resource is `404 not_found`, never `403`.
- HTTP conventions: error envelope `{"error":{"code","message","details"}}` with Persian messages; invalid JSON is `400 validation_failed` with `details.fields.body = invalid_json`; oversize is `413 payload_too_large`; conflicts are `409` with a code; new counselor routes sit behind `requireCounselor` with `NoStore()`; `NewRouter` panics when a service is set without `Auth`.
- Numeric columns: `numeric(5,2)` / `numeric(6,2)` in the analysis tables; build them with the new `numeric.FromRounded` (accepts negatives, rejects NaN/Inf). `numeric.FromFloat` stays the input validator for client numbers.
- Generated sqlc code is committed and CI diffs it: never hand-edit `backend/internal/store/*.sql.go`; regenerate with `docker compose -f docker-compose.dev.yml run --rm --no-deps backend go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.27.0 generate`.
- Host has no Go toolchain: run tests only as `docker compose -f docker-compose.dev.yml run --rm backend go test <pkg> -count=1` from the repo root `<repo root>`. Never `down -v`; never run compose commands concurrently. `gofmt -w` every Go file you edit. Persian text only through the Write/Edit tools, or `string(rune(0x....))` in Go tests.
- **Out of scope:** any LLM call, `ai_summary`/`ai_notes` content, `POST /plans/:id/analysis/regenerate-notes`, `GET /plans/:id/copy-message`, AI-suggested targets (spec §8-4 clamps) — all Phase 9. UI — Phases 7-8. Deferred minors in untouched code stay deferred (notably: Approve does not re-check that a draft's subjects are still non-archived; `Detail`/`ActivePlan` read plan and tasks in separate statements).

## Review Focus

Inputs and conditions the spec implies but does not spell out, most likely to bite first; each has a test in the named task.

1. Completing a plan **before its `end_date`** (end truncated to today, so adherence is not punished for days that never happened), **after** it (no truncation), and **before it started** (refused): Task 4.
2. A report being submitted while the counselor completes the plan (and a double-clicked complete): the report is either counted in the stored analysis or refused with `plan_not_active`, never lost silently; exactly one analysis row: Task 4.
3. Trend's "previous plan" when the chain is broken: a completed plan created by `replace_active` (no `previous_plan_id`), a completed plan without a `plan_analyses` row, a cancelled plan in between, and a previous plan that lacks the subject: Tasks 3 and 6.
4. Dashboard on day 1 of a plan, on a plan that has not started, on a plan past its `end_date`, for an archived student who still has an active plan (must not appear), and for a student with no reports at all (0 %, not null; adherence 0, red): Tasks 1 and 6.
5. Two clicks on `generate-next` (two requests racing): one draft, the second answer is `200` with `already_existed: true`: Task 5.

## Ground truth at the start of Phase 6 (from `git log 3e416bd86cacd86c8c3bb8c6cd36b2e67692029e..HEAD --stat`, HEAD `68cc74a`)

Phase 5 is complete: the range holds the Phase 5 plan (`18b53e6`), 9 implementation/fix/docs commits and the completion marker.

- **Schema:** migrations `00001`-`00008`. `plan_analyses` and `plan_subject_analyses` exist (`00005`) with only the spec's CHECKs (`ai_status`, `trend`, `priority`), `plan_subject_analyses.subject_id` FK'd to `subjects` only, `plan_subject_analyses_subject_id_idx`; no writer or reader exists. `study_plans_previous_plan_same_student_fkey` is composite, so a `previous_plan_id` can never cross students. `00008` adds `study_plans(student_id, start_date)` and the partial `previous_plan_id` index. `backend/internal/store/analysis_schema_test.go` inserts subject rows with `attempted_total = 0` and non-NULL scores (must change with Task 2's CHECK).
- **Plans (`internal/plans`):** `Service{pool, q}` built by `plans.New(pool)` (callers: `cmd/server/main.go`, `httpapi/authenv_test.go`, `httpapi/tasks_api_test.go`, `plans/helpers_test.go`, `reporting/upsert_lock_test.go`). `Approve` (`lifecycle.go`) locks the draft `FOR UPDATE` (`lockPlan`), checks `CanTransition`, the archived student (unlocked read), `plan_empty`, then with `replace_active` runs `CompleteActivePlanForStudent` (`plan_lifecycle.sql`: plain `UPDATE ... status='completed'`, original `end_date`, no row lock taken first, no analysis) and `ActivatePlanForCounselor`; an overlapping replacement fails with `plan_overlap` (README documents this caveat). `transitions` already allows `active -> completed`. `Detail` returns tasks without progress. Conflict sentinels in `errors.go`; `wrap`/`mapPgError` map `uq_one_active_plan`, `uq_one_draft_plan`, `no_plan_overlap`.
- **Reporting (`internal/reporting`):** `Upsert` (student `FOR SHARE` -> active plan `FOR SHARE` -> report row -> task via trigger), `ActivePlan` (`ListTasksWithTotalsForPlan`: per-task `amount_total`, `correct_total`, `wrong_total`, `blank_total`), `List`; `reportView(store.DailyReport, []store.ListProgressForReportsRow) Report` and `ListProgressForReports(ReportIds, StudentID)` are reusable; `ErrPlanNotActive` is `plan_not_active`; `tehranToday` is unexported.
- **Config:** `config.Config` already parses `Location`, `ReportBackfillDays`, `TrendMinAttempted` (default 20) and `TrendDeltaThreshold` (default 10); nothing consumes the trend values yet.
- **HTTP:** `Deps{..., Auth, Students, Plans, Reporting, Limits, CookieSecure}`; `NewRouter` panics when `Students`/`Plans`/`Reporting` come without `Auth`; counselor plan routes are in `workspace_routes.go` (`plansGroup := v1.Group("/plans", NoStore(), requireCounselor)`, `studentsGroup` for `/students/...`); student routes in `student_work_routes.go`. Test scaffolding: `newAuthEnv`/`newAuthEnvWith` (fake clock 2026-10-08 09:00 UTC, i.e. Tehran today 2026-10-08), `counselorClient`, `newStudent`, `e.insertPlan`, `e.insertTask`, `e.activePlanFor`, `route_guard_test.go` (`requiredRoutes`, `studentRoutes`, walkers with a `strings.NewReplacer` for path params), `wire_drift_test.go`; `cmd/server/router_test.go` (`TestBuildRouter_RegistersStudentAndPlanRoutes`).

## Design decisions (recorded so reviewers can challenge them)

1. **User decision — `replace_active` is solved by the completion routine.** Both `POST /plans/:id/complete` and `Approve(replace_active=true)` call one internal routine `completeLocked(q, counselorID, plan, cutoff)` that sets `status='completed'`, `completed_at=now()`, **`end_date = LEAST(end_date, cutoff)`** and writes the numeric analysis in the same transaction. For `complete` the cutoff is **today (Tehran)**; for `replace_active` it is **`min(today, draft.start_date − 1)`**. Consequences: a plan closed early stores the range it actually ran (so `plan_days`/adherence are honest), and its range no longer reaches into the next plan, so `no_plan_overlap` is satisfied whenever the new draft starts after the old plan's last reportable day. Remaining refusals: cutoff `< start_date` → `complete` answers `409 plan_not_started` (cancel it instead), `replace_active` answers `409 plan_overlap` (the draft starts on or before the old plan's first day: cancel the old plan); an old-plan report dated after the cutoff (draft starting today or in the past) → `409 reports_outside_range`. The recommended flow, documented in the README, is **complete → generate-next → approve** (no active plan left, so no replacement needed). **User decision — the original planned end is kept:** the table is `study_plans` (the spec has no `plans` table), which gets a nullable `planned_end_date date` column in migration `00009`. The same `CompletePlanForCounselor` statement sets `planned_end_date = end_date` (the pre-close value) **only when the cutoff shortens `end_date`**; a plan closed on or after its planned last day keeps `planned_end_date` NULL. Nothing else ever writes the column: `UpdatePlanDates` only touches draft/active plans, and completed is terminal. The database enforces this with CHECK `study_plans_planned_end_date_check`: `planned_end_date IS NULL OR (status = 'completed' AND planned_end_date > end_date)`. Because it is written in the same UPDATE that takes the row lock, the lock order does not change. It is exposed as nullable `planned_end_date` in `plans.Plan` (every plan response) and in `analytics.PlanAnalysis`. In the analysis it is read from `study_plans`, not stored in `plan_analyses`, so the spec's analysis table keeps its shape. `plan_days` and adherence use the actual `end_date`. `completed_at` still records when the plan was closed.
2. **Completion precedence:** not found → `409 plan_not_active` with `details.status` when the plan is not `active` (same code as the student side; message "only an active plan can be completed") → `409 plan_not_started` when today `< start_date`. Completing an archived student's plan is allowed (the counselor must be able to close it). A report racing a completion: `Complete` takes the plan `FOR UPDATE`, report upserts hold it `FOR SHARE`, so the report either commits first and is counted, or waits and then gets `plan_not_active`. Today's and the backfill window's reports are no longer possible after completion (documented).
3. **Analysis row:** written once, at completion, with `ai_status = 'skipped'` (no AI exists yet; Phase 9's `regenerate-notes` may fill notes later and move the status), `ai_summary`/`ai_notes`/`ai_error` NULL, `regenerated_count = 0`. No `updated_at` (spec). One `plan_subject_analyses` row per subject that has at least one task in the plan (archived subjects included), ordered by subject id.
4. **Previous-plan numbers for trend are recomputed from raw data**, not read from `plan_subject_analyses`. A completed plan's tasks and reports are immutable (tasks are draft-only, reports active-only), so raw and stored agree by construction, and a completed plan without an analysis row (completed by the Phase 4/5 `replace_active` path) needs no special case. The same holds for the subject history endpoint. `GET /plans/:id/analysis` returns the stored row; for a completed plan without one it computes the analysis on the fly and returns it with `"stored": false` and `ai_status: null`, instead of a 404 or 500. Non-completed plans answer `409 plan_not_completed` with `details.status` (live numbers live on `GET /plans/:id` and the dashboard).
5. **Running-plan adherence (dashboard):** `reported_days / elapsed_days × 100` (reports cannot be in the future, so `reported_days ≤ elapsed_days`). Dividing by the full `plan_days` would make every plan red on day 2 via the "adherence < 50" rule. Completed plans use spec §6-4 verbatim (`plan_days`). A plan that has not started (`elapsed_days = 0`) has `adherence_pct: null`, `expected_pct: 0` and `status_color: null`. **Flagged for the user.** The completed-plan color uses the absolute rule only (the adherence override is part of the running-plan rule in §6-7).
6. **Dashboard scope:** one card per **non-archived** student of the counselor (archived students are filtered in SQL even if they still have an active plan), ordered by name then id, with `active_plan: null` when the student has none — so a student whose plan was just completed stays visible. Card fields: `days_to_exam` = `exam_date − today` (null without `exam_date`, may be negative after the exam), `days_to_end` = `max(end_date − today, 0)`, `ready_to_close` = `today > end_date` (spec §9 step 7).
7. **Deterministic `generate-next` (Phase 6) — Phase 9 adds AI on top.** On the student's latest completed plan: if the student already has a draft → `200` with that draft and `already_existed: true` (spec §8-6, also when two requests race: the loser of `uq_one_draft_plan` re-reads); otherwise create a draft with `previous_plan_id` = the completed plan, `start_date = max(prev.end_date + 1, today)`, the same length as the (possibly truncated) previous plan, and copies of the previous plan's tasks whose subject is not archived (`title`, `task_type`, `target_value`, `unit`, `weight`; `source = 'counselor'`), answering `201` with `already_existed: false`. Precedence: not found → `409 plan_not_completed` (`details.status`) → `409 student_archived` → existing draft (`200`) → `409 plan_not_latest` (an active or completed plan of the student ends after this one). Phase 9 will replace the copied targets with clamped AI targets and `source='ai'` behind the same endpoint, dates and idempotency. Approved by the user as written. The length and start date use the plan's actual run (`end_date`), not `planned_end_date`.
8. **Live progress on reads:** `GET /plans/:id` tasks gain `done_so_far`, `progress_pct`, `attempted` and `score_pct` (the last two only for test tasks, `score_pct` null with no attempts); `GET /s/me/plan` tasks gain `progress_pct`. Counselor report reads: `GET /plans/:id/reports` → `{"reports": [...]}` (all dates of that plan ascending, any status, same `Report` shape as the student's list), unowned plan `404`.
9. **Migration `00009`** (roadmap carry-over, plus the `study_plans.planned_end_date` column and its CHECK from decision 1): `plan_analyses`: `overall_completion_pct` and `adherence_pct` in `[0,100]`, `plan_days >= 1`, `0 <= reported_days <= plan_days`, `regenerated_count >= 0`; `plan_subject_analyses`: `completion_pct` in `[0,100]`, `attempted_total >= 0`, `score_pct` NULL or in `[-33.34, 100]` (the true minimum is −33.33 when every answer is wrong; one hundredth of slack), `(score_pct IS NULL) = (attempted_total = 0)` (spec's NULL-versus-0 rule); a `BEFORE INSERT OR UPDATE` trigger `plan_subject_analyses_same_student` that raises `check_violation` when the subject's `student_id` differs from the plan's. The analysis writer also enforces it in its `INSERT ... SELECT` (zero rows → internal error).
10. **Phase 9 stability:** `analytics.PlanAnalysis`/`analytics.SubjectAnalysis` are the deterministic input Phase 9 will send to the LLM (spec §8-2); they never contain the student's name. Field names below are the contract.

## API added by this phase

```
POST /api/v1/plans/:id/complete                   -> 200 {"plan": Plan, "analysis": PlanAnalysis}
POST /api/v1/plans/:id/generate-next              -> 201 | 200 PlanDetail + {"already_existed": bool}
GET  /api/v1/plans/:id/analysis                   -> 200 PlanAnalysis (stored, or computed with stored=false)
GET  /api/v1/plans/:id/reports                    -> 200 {"reports": [...]}
GET  /api/v1/dashboard                            -> 200 {"today": "...", "students": [...]}
GET  /api/v1/students/:id/subjects/:sid/history   -> 200 {"subject_id", "subject_name", "points": [...]}
GET  /api/v1/plans/:id                            -> tasks gain done_so_far/progress_pct/attempted/score_pct
GET  /api/v1/s/me/plan                            -> tasks gain progress_pct
POST /api/v1/plans/:id/approve                    -> replace_active now closes the old plan at min(today, draft start − 1) with its analysis
(all plan responses)                              -> gain nullable planned_end_date (original end of a plan closed early)
```

## File structure

Create:
- `backend/internal/analytics/{calc.go,color.go,errors.go,load.go,write.go,service.go,dashboard.go,history.go}` and `{calc_test.go,color_test.go,helpers_test.go,load_test.go,dashboard_test.go,history_test.go}`
- `backend/db/migrations/00009_analysis_integrity_and_planned_end_date.sql`
- `backend/db/queries/analytics.sql` (+ generated `backend/internal/store/analytics.sql.go`)
- `backend/internal/plans/{complete.go,next.go}` and `{complete_test.go,complete_lock_test.go,next_test.go}`
- `backend/internal/httpapi/{analytics_api.go,analytics_api_test.go}`

Modify:
- `backend/internal/numeric/numeric.go` (+ test), `backend/internal/domain/dates.go` (+ test) (Task 1)
- `backend/internal/store/{analysis_schema_test.go,plans_schema_test.go,models.go (regenerated)}`, `backend/internal/database/migrations_test.go` if it pins the latest version (Task 2)
- `backend/internal/plans/{service.go,plans.go,lifecycle.go,errors.go,tasks.go,helpers_test.go,lifecycle_test.go,tasks_test.go}`, `backend/db/queries/{plan_lifecycle.sql,plans.sql,tasks.sql}` (Tasks 4, 5, 7)
- `backend/internal/reporting/{read.go,read_test.go,upsert_lock_test.go}`, `backend/db/queries/reports.sql` (Tasks 4, 7)
- `backend/internal/httpapi/{router.go,workspace_routes.go,plans_api.go,authenv_test.go,tasks_api_test.go,route_guard_test.go,wire_drift_test.go,plans_api_test.go,student_work_api_test.go}` (Tasks 4, 8)
- `backend/cmd/server/{main.go,router_test.go}`, `README.md` (Task 9)

---

### Task 1: analytics core — pure formulas, rounding, trend, priority and status color (no database)

**Files:**
- Create: `backend/internal/analytics/calc.go`, `color.go`
- Modify: `backend/internal/numeric/numeric.go`, `backend/internal/domain/dates.go`
- Test: `backend/internal/analytics/calc_test.go`, `color_test.go`, `backend/internal/numeric/numeric_test.go`, `backend/internal/domain/dates_test.go`

**Interfaces:**
- Consumes: nothing new.
- Produces (used by every later task):
  - `func Round2(v float64) float64` (half away from zero, `math.Round(v*100)/100`)
  - `type TrendConfig struct { MinAttempted int; DeltaThreshold float64 }`; `var DefaultTrendConfig = TrendConfig{MinAttempted: 20, DeltaThreshold: 10}`
  - `type TaskFacts struct { TaskID, SubjectID int64; TaskType string; Target float64; Weight int32; AmountTotal float64; Correct, Wrong, Blank int64 }` with `func (t TaskFacts) Attempted() int64` and `func (t TaskFacts) DoneSoFar() float64`
  - `func ProgressPct(t TaskFacts) float64` (unrounded) and `func ScorePct(correct, wrong, attempted int64) *float64` (rounded; nil when attempted is 0)
  - `func WeightedCompletion(tasks []TaskFacts) float64` (rounded; weighted from unrounded progress; 0 for an empty slice)
  - `type SubjectNumbers struct { SubjectID int64; CompletionPct float64; ScorePct *float64; AttemptedTotal int64 }`; `func SubjectRollup(tasks []TaskFacts) []SubjectNumbers` (one per subject, ascending subject id)
  - `func AdherencePct(reportedDays, days int) float64` (rounded; 0 when days is 0)
  - Trend constants `TrendImproving = "improving"`, `TrendDeclining`, `TrendStable`, `TrendBaseline`, `TrendInsufficient = "insufficient_data"`; `type PrevScore struct { ScorePct *float64; AttemptedTotal int64 }`; `func Trend(cur SubjectNumbers, prev *PrevScore, cfg TrendConfig) string` (nil prev = baseline)
  - Priority constants `PriorityHigh = "high"`, `PriorityMedium`, `PriorityLow`; `func Priority(completionPct float64, scorePct *float64, trend, baselineLevel string) string`
  - `type Color string` with `ColorGreen = "green"`, `ColorYellow = "yellow"`, `ColorRed = "red"`; `func ElapsedDays(start, end, today time.Time) int` (0 before start, capped at plan days); `func ExpectedPct(elapsed, planDays int) float64` (rounded); `func RunningColor(overallPct float64, elapsed, planDays int, adherencePct float64) *Color` (nil when elapsed is 0); `func CompletedColor(overallPct float64) Color`
  - `numeric.FromRounded(v float64) (pgtype.Numeric, error)` (rounds to 2 decimals, accepts negatives, error on NaN/±Inf)
  - `domain.TodayIn(now time.Time, loc *time.Location) time.Time` (Tehran calendar date as a UTC midnight; same semantics as `reporting.tehranToday`)

- [ ] **Step 1: Write the failing tests**

`calc_test.go` (package `analytics`):
  - `TestSpecExample_6_8`: T1 test (target 60, weight 2, correct 35, wrong 15, blank 10), T2 study (target 5, weight 1, amount 3), both subject 1 → `ProgressPct(T1) == 100`, `Round2(ProgressPct(T2)) == 60`, T1 `ScorePct == 50`; `SubjectRollup` → completion `86.67`, score `50`, attempted `60`; `WeightedCompletion == 86.67`; `AdherencePct(3,3) == 100`; `Trend` against `PrevScore{ScorePct: ptr(38), AttemptedTotal: 40}` → `improving`; `Priority(86.67, ptr(50), "improving", "medium") == "low"`.
  - `TestProgressPct_EdgeCases`: no reports → 0; over-target (amount 8 of 5) → 100; fractional study amount 2.5 of 5 → 50.
  - `TestScorePct_NullVersusZeroAndNegative`: attempted 0 → nil; correct 3 wrong 9 → `0` (non-nil); correct 0 wrong 10 blank 0 → `-33.33`; correct 1 wrong 9 → `(1-3)/10*100 = -20`.
  - `TestSubjectRollup_RawSumsNotAveragedPercents`: subject with test tasks 10 questions (all correct) and 300 questions (correct 60, wrong 90) → score from raw sums `(70-30)/310*100 = 12.9` (rounded `12.90`), not the mean of the task scores 100 and 10; a subject with only study tasks → `ScorePct nil`, attempted 0; subjects returned ascending by id.
  - `TestWeightedCompletion_UsesWeights`: weights 3 and 1 with progress 100 and 0 → 75; empty slice → 0.
  - `TestAdherence_OneDayPlanAndZero`: `(1,1) == 100`, `(0,1) == 0`, `(2,3) == 66.67`.
  - `TestTrend_Table`: no prev → baseline; cur score nil → insufficient; prev score nil → insufficient; cur attempted 19 → insufficient; prev attempted 19 → insufficient; 20/20 with delta +10 → stable (strict), +10.01 → improving, −10 → stable, −10.01 → declining; custom `TrendConfig{MinAttempted: 5, DeltaThreshold: 3}` changes both thresholds.
  - `TestPriority_FirstMatchWins`: one row per rule: `(90, ptr(24.99), stable, good)` → high (rule 1); `(69.99, nil, declining, good)` → high (2); `(90, nil, declining, good)` → medium (3); `(69.99, nil, baseline, good)` → medium (4); `(84.99, nil, stable, good)` → medium (5); `(95, nil, stable, weak)` → medium (5); `(85, ptr(25), stable, good)` → low; `(69.99, ptr(10), declining, weak)` → high via rule 1; `trend ∈ {baseline, insufficient_data}` never triggers rules 2-3.
  - `TestRoundingDecidesThresholds`: `SubjectRollup` of tasks whose weighted completion is `84.996` reports `85` and `Priority(85, nil, stable, good) == low` (the unrounded value would have been medium); `Compute` (Task 3) must pass the rounded value.
`color_test.go`: `TestElapsedDays` (plan 10-01..10-14: today 09-30 → 0, 10-01 → 1, 10-14 → 14, 10-20 → 14); `TestRunningColor` (day 2 of 14, overall 10, adherence 100 → ratio 0.7 → yellow; day 2, overall 13 → green (≥ 0.90 of 14.29); overall 8 → red; ratio exactly 0.90 and 0.60 boundaries using rounded expected; adherence 49.99 with ratio 2 → red; elapsed 0 → nil); `TestCompletedColor` (85 → green, 84.99 → yellow, 60 → yellow, 59.99 → red).
`numeric_test.go`: `TestFromRounded` (`86.666 → 86.67`, `-33.333 → -33.33`, `0 → 0`, `100 → 100`, `0.005 → 0.01`, `NaN` and `+Inf` → error). `dates_test.go`: `TestTodayIn` (`2026-10-08T20:30:00Z` → `2026-10-09`, `20:29:59Z` → `2026-10-08`).

- [ ] **Step 2: Run them to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/analytics/ ./internal/numeric/ ./internal/domain/ -count=1`
Expected: FAIL to compile (package and functions missing).

- [ ] **Step 3: Implement the functions listed under Produces**

Package doc of `calc.go`: spec §6 formulas, the golden aggregation rule, and the rounding rule from Global Constraints (decisions on rounded values). `SubjectRollup` groups by `SubjectID` and sums raw correct/wrong/blank before calling `ScorePct`. `ScorePct` computes `(3·correct − wrong) / (3·attempted) × 100` to avoid an early `/3`. `RunningColor` compares `Round2(overall / expected)` with 0.90 and 0.60 after checking adherence.

- [ ] **Step 4: Run the packages, gofmt and vet**

Run: `docker compose -f docker-compose.dev.yml run --rm backend sh -c "gofmt -l ./internal && go vet ./internal/analytics/ ./internal/numeric/ ./internal/domain/ && go test ./internal/analytics/ ./internal/numeric/ ./internal/domain/ -count=1"`
Expected: no gofmt output, all `ok`.

- [ ] **Step 5: Commit**

```bash
git add backend/internal/analytics backend/internal/numeric backend/internal/domain
git commit -m "feat(analytics): add the spec section 6 formulas, trend, priority and status color as pure functions"
```

---

### Task 2: migration 00009 — analysis range/sign CHECKs, the same-student trigger and `study_plans.planned_end_date`

Covers the roadmap's Phase 2 carry-over and the user's planned-end-date decision (design decision 1). Database-only; proven by violation tests.

**Files:**
- Create: `backend/db/migrations/00009_analysis_integrity_and_planned_end_date.sql`
- Regenerate: `backend/internal/store/models.go` (`StudyPlan` gains `PlannedEndDate pgtype.Date`; every `SELECT p.*` / `RETURNING *` row picks it up)
- Test: `backend/internal/store/analysis_schema_test.go`, `backend/internal/store/plans_schema_test.go`; `backend/internal/database/migrations_test.go` only if it pins the latest version or table list

**Interfaces:**
- Produces: column `study_plans.planned_end_date date NULL` with CHECK `study_plans_planned_end_date_check` (`planned_end_date IS NULL OR (status = 'completed' AND planned_end_date > end_date)`); constraint names (contract, asserted by tests): `plan_analyses_overall_completion_pct_range`, `plan_analyses_adherence_pct_range`, `plan_analyses_days_check` (`plan_days >= 1 AND reported_days >= 0 AND reported_days <= plan_days`), `plan_analyses_regenerated_count_check`, `plan_subject_analyses_completion_pct_range`, `plan_subject_analyses_score_pct_range`, `plan_subject_analyses_attempted_total_check`, `plan_subject_analyses_score_null_iff_no_attempts`, trigger + raised constraint name `plan_subject_analyses_same_student`.

- [ ] **Step 1: Write the failing tests (`analysis_schema_test.go`)**

  - Fix the existing fixtures first: in `TestPlanSubjectAnalyses_RulesAndNullVersusZero` give the non-NULL score rows `attempted_total` 3 (make the insert take `attempted_total` as a parameter) so they satisfy the new NULL-iff-zero rule; keep every existing assertion.
  - `TestPlanAnalyses_RangeChecks`: overall `100.01` and `-0.01` → `plan_analyses_overall_completion_pct_range`; adherence `100.01` → `..._adherence_pct_range`; `plan_days 0`, `reported_days -1`, `reported_days 4, plan_days 3` → `plan_analyses_days_check`; `regenerated_count -1` → `..._regenerated_count_check`; controls `0`/`100`/`reported_days = plan_days` succeed.
  - `TestPlanSubjectAnalyses_RangeChecks`: completion `100.01` → `..._completion_pct_range`; score `-33.35` and `100.01` → `..._score_pct_range`; score `-33.33` with attempted 3 succeeds; attempted `-1` → `..._attempted_total_check`; score `10` with attempted `0` and score NULL with attempted `5` → `..._score_null_iff_no_attempts`.
  - `TestPlanSubjectAnalyses_SubjectMustBelongToThePlansStudent`: a subject of another student (same counselor) → `check_violation` with constraint `plan_subject_analyses_same_student` on INSERT, and on an UPDATE that moves an existing row's `subject_id` to it.
  - `plans_schema_test.go` `TestStudyPlans_PlannedEndDateRules`: a new plan has `planned_end_date` NULL. These raise `study_plans_planned_end_date_check`: setting it on a draft or active plan; setting it on a completed plan with a value equal to or earlier than `end_date`. A completed plan with a value later than `end_date` succeeds. Cancelling a plan whose column is NULL succeeds.

- [ ] **Step 2: Run them to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/store/ -run 'Analys|PlannedEndDate' -count=1`
Expected: the new tests FAIL (no constraints yet); the edited fixture test passes.

- [ ] **Step 3: Write `00009_analysis_integrity_and_planned_end_date.sql`**

`-- +goose Up`: `ALTER TABLE study_plans ADD COLUMN planned_end_date date` and its CHECK, commented: set only by the completion routine when it shortens `end_date`, never changed afterwards. Then `ALTER TABLE ... ADD CONSTRAINT ... CHECK (...)` for each analysis name above (`score_pct IS NULL OR score_pct BETWEEN -33.34 AND 100`, with a comment that −33.33 is the true minimum); the trigger function in `-- +goose StatementBegin/End` like `00006`: `SELECT (SELECT student_id FROM subjects WHERE id = NEW.subject_id) IS DISTINCT FROM (SELECT student_id FROM study_plans WHERE id = NEW.plan_id)` → `RAISE EXCEPTION ... USING ERRCODE = 'check_violation', CONSTRAINT = 'plan_subject_analyses_same_student'` (a missing subject is left to the FK); `CREATE TRIGGER plan_subject_analyses_same_student BEFORE INSERT OR UPDATE OF plan_id, subject_id ON plan_subject_analyses`. No lock in the trigger: neither `subjects.student_id` nor `study_plans.student_id` is ever updated. `-- +goose Down` drops everything in reverse.

- [ ] **Step 4: Run the store and database packages**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/store/ ./internal/database/ -count=1`
Expected: PASS (the migration round-trip test re-applies `00009` cleanly). Then regenerate sqlc (Global Constraints command). Only `models.go` should change (the new `StudyPlan.PlannedEndDate` field, plus the matching field in generated row structs that select `p.*`). Then run `docker compose -f docker-compose.dev.yml run --rm backend go test ./... -count=1`: PASS, because the field is additive.

- [ ] **Step 5: Commit**

```bash
git add backend/db/migrations/00009_analysis_integrity_and_planned_end_date.sql backend/internal/store backend/internal/database
git commit -m "feat(db): add analysis range checks, a same-student trigger and study_plans.planned_end_date"
```

---

### Task 3: analytics queries, plan analysis computation and the analysis writer

**Files:**
- Create: `backend/db/queries/analytics.sql` (+ generated `backend/internal/store/analytics.sql.go`)
- Create: `backend/internal/analytics/errors.go`, `load.go`, `write.go`
- Test: `backend/internal/analytics/helpers_test.go`, `load_test.go`

**Interfaces:**
- Consumes: Task 1 (all of it), Task 2 (constraints), `store.Queries`, `domain.PgDate`/`DateString`, `numeric.ToFloat`/`FromRounded`.
- Produces:
  - Queries (every one carries `counselor_id` ownership): `ListTaskFactsForPlans(ctx, {PlanIds []int64, CounselorID}) ([]row, error)` (per task: `plan_id, id, subject_id, subject_name, baseline_level, task_type, target_value, weight` and `COALESCE(SUM(...),0)` totals like `ListTasksWithTotalsForPlan`, ordered by plan, task id); `CountReportedDaysForPlans(ctx, {PlanIds, CounselorID, UpTo date}) ([]{PlanID int64; ReportedDays int64}, error)` (`COUNT(DISTINCT report_date)` with `report_date <= up_to`); `ListPreviousSubjectSums(ctx, {StudentID, CounselorID, Before date, SubjectIds []int64}) ([]{SubjectID, PlanID int64; Correct, Wrong, Blank int64}, error)` (CTE: `DISTINCT ON (t.subject_id)` over the student's `completed` plans with `p.end_date < before` that have a task of the subject, `ORDER BY t.subject_id, p.end_date DESC, p.id DESC`; then the raw sums of that plan's **test** tasks of the subject, zeros via `LEFT JOIN`); `InsertPlanAnalysis :execrows` (`INSERT ... SELECT` from `study_plans p JOIN students s` with the ownership predicate and `p.status = 'completed'`, `ai_status = 'skipped'`); `InsertPlanSubjectAnalysis :execrows` (`INSERT ... SELECT` joining `subjects sub ON sub.id = $subject AND sub.student_id = p.student_id`); `GetPlanAnalysisForCounselor :one` (joined to `study_plans` and also returns `p.planned_end_date`); `ListPlanSubjectAnalysesForCounselor :many` (joined to the subject's name and baseline level, ordered by subject id).
  - `var ErrPlanNotCompleted = domain.Conflict("plan_not_completed", "این برنامه هنوز بسته نشده است")` (used with `.With({"status": ...})`)
  - `type PlanRef struct { ID, StudentID int64; Start, End time.Time; PlannedEnd *time.Time; Status string }` (`PlannedEnd` comes from `study_plans.planned_end_date`, nil when NULL)
  - `type SubjectAnalysis struct { SubjectID int64 \`json:"subject_id"\`; SubjectName string \`json:"subject_name"\`; BaselineLevel string \`json:"baseline_level"\`; CompletionPct float64 \`json:"completion_pct"\`; ScorePct *float64 \`json:"score_pct"\`; AttemptedTotal int64 \`json:"attempted_total"\`; Trend string \`json:"trend"\`; Priority string \`json:"priority"\`; AINotes *string \`json:"ai_notes"\` }`
  - `type PlanAnalysis struct { PlanID int64 \`json:"plan_id"\`; OverallCompletionPct float64 \`json:"overall_completion_pct"\`; AdherencePct float64 \`json:"adherence_pct"\`; ReportedDays int \`json:"reported_days"\`; PlanDays int \`json:"plan_days"\`; PlannedEndDate *string \`json:"planned_end_date"\`; StatusColor Color \`json:"status_color"\`; AIStatus *string \`json:"ai_status"\`; AISummary *string \`json:"ai_summary"\`; GeneratedAt *time.Time \`json:"generated_at"\`; RegeneratedCount int \`json:"regenerated_count"\`; Stored bool \`json:"stored"\`; Subjects []SubjectAnalysis \`json:"subjects"\` }` (`Subjects` never nil; `ai_error` is not exposed; `PlannedEndDate` is read from `study_plans` and never written to `plan_analyses`. It is null unless the plan was closed early; `PlanDays` always counts the actual run)
  - `func LoadTaskFacts(ctx context.Context, q *store.Queries, counselorID int64, planIDs []int64) (map[int64][]TaskFacts, map[int64]SubjectInfo, error)` with `type SubjectInfo struct { Name, BaselineLevel string }`
  - `func Compute(ctx context.Context, q *store.Queries, counselorID int64, p PlanRef, cfg TrendConfig) (PlanAnalysis, error)` — for a plan whose range is final: `plan_days` from `p.Start..p.End`, `reported_days` counted up to `p.End`, `CompletedColor`, trend against `ListPreviousSubjectSums(Before: p.Start)`; `Stored false`, `AIStatus nil`
  - `func Write(ctx context.Context, q *store.Queries, counselorID int64, a PlanAnalysis) error` (one plan row + one row per subject, via `numeric.FromRounded`; any 0-row insert is an internal error naming the plan/subject)
  - `func LoadStored(ctx context.Context, q *store.Queries, counselorID, planID int64) (PlanAnalysis, bool, error)` (`false` when no row; `Stored true`, `StatusColor` recomputed from the stored overall)

- [ ] **Step 1: Write the SQL and regenerate sqlc**

Header comment: read-only queries except the two inserts; ownership predicate everywhere; previous plans are ordered by `end_date`, not by `previous_plan_id` (`replace_active` never sets it). Regenerate and `go build ./...`; add explicit casts where sqlc infers `interface{}`.

- [ ] **Step 2: Test helpers (`helpers_test.go`, package `analytics_test`)**

Mirror `backend/internal/reporting/helpers_test.go` (`newEnv`, `counselor`, `student`, `subject(studentID, name, baseline)`, `plan(studentID, start, end, status)`, `studyTask`, `testTask(planID, studentID, subjectID, target, weight)`, `report(planID, studentID, date) int64`, `progressStudy(reportID, planID, taskID, amount)`, `progressTest(reportID, planID, taskID, c, w, b)`), inserting rows with SQL so plan status and dates can be anything. Add `e.specExamplePlan(studentID, subjectID, start)` that builds the §6-8 plan (3 days, T1/T2 and the three reports from the spec table) and returns its id.

- [ ] **Step 3: Write the failing tests (`load_test.go`)**

  - `TestCompute_SpecExample`: a completed §6-8 plan whose previous completed plan has one test task of the same subject with correct 20, wrong 3, blank 27 (attempted 50, score `(20 − 1)/50·100 = 38`) → overall `86.67`, adherence `100`, reported 3, plan_days 3, color `green`, subject completion `86.67`, score `50`, attempted `60`, trend `improving`, priority `low`, `Stored false`.
  - `TestCompute_NoReportsAtAll`: completion 0, adherence 0, score nil, attempted 0, trend `baseline`, priority `medium` (rule 4), color `red`.
  - `TestCompute_PreviousPlanSelection`: for one student build, in date order, completed plan A (subject X tests, score 60, attempted 30), cancelled plan B (X, score 10), completed plan C without subject X, then the current plan D (X score 40, attempted 30). D's trend for X is `declining` (compares with A: cancelled B and subject-less C are skipped). A has **no `plan_analyses` row** and none of the plans has `previous_plan_id` set. A completed plan of **another student** with subject-like data never influences the result.
  - `TestCompute_InsufficientAndNullTrends`: previous attempted 19 → `insufficient_data`; previous plan with only study tasks for the subject (score nil) → `insufficient_data`.
  - `TestCompute_ArchivedSubjectIsIncluded`: archive the subject after the plan; it still appears.
  - `TestCompute_IsOwnershipScoped`: another counselor's id → empty facts, and `Compute` returns an error rather than a fabricated analysis (assert `errors.Is(err, domain.ErrNotFound)`: `Compute` returns it when the plan has no task rows for that counselor).
  - `TestWriteAndLoadStored_RoundTrip`: `Write` then `LoadStored` returns identical numbers (negative score `-20` round-trips), `Stored true`, `AIStatus "skipped"`, `GeneratedAt` set, subjects ordered by id; `PlannedEndDate` is nil for a plan whose `planned_end_date` is NULL and `"2026-10-14"` after the test sets the column on a completed plan with `end_date 10-08`; `Compute` reports the same value from `PlanRef.PlannedEnd`; `LoadStored` on a plan without a row → `false, nil`.
  - `TestWrite_RejectsAForeignSubject`: a `PlanAnalysis` naming another student's subject → error, and no partial rows remain when run inside `txn.Run` (the transaction rolls back).
  - `TestWrite_OnlyForCompletedOwnedPlans`: an active plan or another counselor's plan → error, no row.

- [ ] **Step 4: Run them to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/analytics/ -run 'TestCompute|TestWrite' -count=1`
Expected: FAIL to compile.

- [ ] **Step 5: Implement `errors.go`, `load.go`, `write.go`**

`Compute` builds `TaskFacts` per plan, `SubjectRollup`, then for each subject `Trend(cur, prev, cfg)` (prev nil when the subject is not in `ListPreviousSubjectSums`; else `PrevScore{ScorePct: ScorePct(c, w, c+w+b), AttemptedTotal: c+w+b}`) and `Priority(...)` with the subject's `baseline_level`.

- [ ] **Step 6: Run the package, gofmt and vet**

Run: `docker compose -f docker-compose.dev.yml run --rm backend sh -c "gofmt -l ./internal && go vet ./... && go test ./internal/analytics/ ./internal/store/ -count=1"`
Expected: no gofmt output, all `ok`.

- [ ] **Step 7: Commit**

```bash
git add backend/db/queries/analytics.sql backend/internal/store backend/internal/analytics
git commit -m "feat(analytics): compute a plan's numeric analysis from raw data and store it"
```

---

### Task 4: plans — clock options, `Complete` with stored analysis and kept planned end date, and `replace_active` through the same routine

The user's `replace_active` and planned-end-date decisions (design decisions 1-3). Lock-heavy: give this task to the strongest implementer model.

**Files:**
- Create: `backend/internal/plans/complete.go`
- Modify: `backend/internal/plans/service.go`, `plans.go` (`Plan` view gains `planned_end_date`), `lifecycle.go`, `errors.go`, `backend/db/queries/plan_lifecycle.sql` (+ regenerated `plan_lifecycle.sql.go`)
- Modify: `backend/internal/httpapi/plans_api_test.go` (HTTP tests that pinned `plan_overlap` for an overlapping replacement)
- Modify (constructor callers): `backend/internal/plans/helpers_test.go`, `backend/internal/httpapi/authenv_test.go`, `backend/internal/httpapi/tasks_api_test.go`, `backend/internal/reporting/upsert_lock_test.go`, `backend/cmd/server/main.go` (pass `plans.Options{Location: cfg.Location, Trend: analytics.TrendConfig{MinAttempted: cfg.TrendMinAttempted, DeltaThreshold: float64(cfg.TrendDeltaThreshold)}}`)
- Test: `backend/internal/plans/complete_test.go`, `complete_lock_test.go`, `lifecycle_test.go`

**Interfaces:**
- Consumes: Task 1 (`domain.TodayIn`, `TrendConfig`), Task 3 (`analytics.Compute`, `analytics.Write`, `PlanRef`, `PlanAnalysis`), `lockPlan`, `wrap`, `ErrPlanOverlap`, `ErrReportsOutsideRange`.
- Produces:
  - `type Options struct { Location *time.Location; Now func() time.Time; Trend analytics.TrendConfig }`; `func New(pool *pgxpool.Pool, o Options) *Service` (panics on nil `Location`; nil `Now` → `time.Now`; zero `Trend` → `analytics.DefaultTrendConfig`); `func (s *Service) today() time.Time`
  - `var ErrPlanNotCompletable = domain.Conflict("plan_not_active", "فقط برنامهٔ فعال قابل بستن است")`, `var ErrPlanNotStarted = domain.Conflict("plan_not_started", "این برنامه هنوز شروع نشده است؛ به‌جای بستن، آن را لغو کنید")`
  - Queries: `LockActivePlanForStudentUpdate(ctx, {StudentID, CounselorID}) (store.StudyPlan, error)` (`FOR UPDATE OF p`, ownership predicate); `CompletePlanForCounselor(ctx, {ID, CounselorID, Cutoff date}) (store.StudyPlan, error)` (`SET status='completed', completed_at=now(), planned_end_date = CASE WHEN cutoff < end_date THEN end_date END, end_date=LEAST(end_date, cutoff)` `WHERE id AND status='active' AND owner AND NOT EXISTS (report_date > cutoff)` `RETURNING *`). In PostgreSQL every right-hand side of `SET` sees the old row, so `planned_end_date` gets the pre-close `end_date`. Remove `CompleteActivePlanForStudent`. This is the only statement that writes `planned_end_date`.
  - `plans.Plan` gains `PlannedEndDate *string \`json:"planned_end_date"\`` (after `EndDate`; `planView` maps it with `domain.DatePtr`). It is null except on a plan closed before its planned last day.
  - `completeLocked` fills `analytics.PlanRef.PlannedEnd` from the updated row, so the analysis response carries the same `planned_end_date`.
  - `type Completion struct { Plan Plan \`json:"plan"\`; Analysis analytics.PlanAnalysis \`json:"analysis"\` }`; `func (s *Service) Complete(ctx context.Context, counselorID, id int64) (Completion, error)`
  - internal `func (s *Service) completeLocked(ctx context.Context, q *store.Queries, counselorID int64, p store.StudyPlan, cutoff time.Time) (store.StudyPlan, analytics.PlanAnalysis, error)` (cutoff `< start` is the caller's check; zero rows from the UPDATE → `ErrReportsOutsideRange`; then `analytics.Compute` on the updated row, `analytics.Write`, and the returned analysis is `Stored true` with `AIStatus "skipped"`)

- [ ] **Step 1: Switch the constructor (mechanical, no behavior change)**

Change `New` and every caller listed under Files; test helpers pass `plans.Options{Location: tehran, Now: <fixed clock where the test has one>}`. Run `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/plans/ ./internal/httpapi/ ./internal/reporting/ ./cmd/server/ -count=1` → PASS before going on.

- [ ] **Step 2: Write the failing service tests (`complete_test.go`)**

Clock in `plans_test` helpers: add `e.setToday("2026-10-08")` (the env's `Now` reads an atomic pointer).
  - `TestComplete_EarlyClosingTruncatesEndDateAndStoresTheAnalysis`: active `10-01..10-14`, reports 10-01..10-03, today 10-08 → plan `completed`, `end_date "2026-10-08"`, `PlannedEndDate "2026-10-14"` (also in the DB row and in `Analysis.PlannedEndDate`), `completed_at` set, analysis `PlanDays 8`, `ReportedDays 3`, `AdherencePct 37.5`, `Stored true`; one `plan_analyses` row and one `plan_subject_analyses` row per subject in the DB; `assertLifecycleColumns`.
  - `TestComplete_AfterEndDateKeepsTheRange`: `10-01..10-03`, today 10-08 → `end_date` unchanged, `PlanDays 3`, `PlannedEndDate nil` (column NULL).
  - `TestComplete_LastDayKeepsTheRange`: today == end_date → unchanged, `PlannedEndDate nil` (column NULL).
  - `TestPlannedEndDate_NeverChangesAfterCompletion`: after an early close, `Update` (dates) on the completed plan → `ErrPlanNotEditable`, `Cancel` → `ErrPlanNotCancellable`; the column still holds `10-14`. Draft and active plans returned by `Get`/`List` have `PlannedEndDate nil`.
  - `TestComplete_SpecExampleThroughTheService`: §6-8 plan (via helpers) → stored numbers equal `TestCompute_SpecExample`'s.
  - `TestComplete_Refusals`: draft, completed, cancelled → `ErrPlanNotCompletable` with `Details["status"]`; today before `start_date` → `ErrPlanNotStarted`, plan still `active`; another counselor → `domain.ErrNotFound`; archived student's active plan → succeeds.
  - `TestComplete_ThenReportsAreRefused`: after completion `reporting.Upsert` for a day inside the old range → `reporting.ErrPlanNotActive`.
- In `lifecycle_test.go`, rewrite `TestApprove_ReplaceIsAtomicWhenTheNewRangeOverlaps` into `TestApprove_ReplaceClosesTheOldPlanAtTheDayBeforeTheDraft`: active `10-01..10-31`, today 10-08, draft `10-09..10-20` with `replace_active` → old plan `completed` with `end_date 10-08`, `planned_end_date 10-31` and an analysis row, draft `active`. Add:
  - `TestApprove_ReplaceWithAFutureDraftClosesAtToday`: draft `10-15..10-20` → old `end_date 10-08` (min of today and 10-14), `planned_end_date 10-31`.
  - `TestApprove_ReplaceAfterTheOldPlanEndedLeavesPlannedEndNull`: old plan `09-20..10-05` still active, draft `10-09..10-20` → old `end_date 10-05` unchanged, `planned_end_date` NULL.
  - `TestApprove_ReplaceRefusedWhenOldReportsFallAfterTheCutoff`: draft `10-05..10-20`, old plan has a report on 10-06 → `ErrReportsOutsideRange`; both plans unchanged, no analysis row.
  - `TestApprove_ReplaceRefusedWhenTheDraftStartsBeforeTheOldPlan`: draft starting on/before the old `start_date` → `ErrPlanOverlap`; nothing changed.
  - `TestApprove_ReplaceWithoutActivePlanJustActivates` and keep every existing Approve test green (`active_plan_exists` without `replace_active`, `student_archived`, `plan_empty`, precedence tests).

- [ ] **Step 3: Write the failing lock tests (`complete_lock_test.go`)**

Deterministic style (`waitForLockWaiter`, no sleeps):
  - `TestComplete_WaitsForAnInFlightReportAndCountsIt`: a raw transaction runs the reporting lock sequence (`LockStudentShare`, `LockActivePlanShareForStudent`, `UpsertDailyReport` for 10-08) and stays open; `Complete` in a goroutine; `waitForLockWaiter`; commit; the stored analysis has `ReportedDays` including 10-08.
  - `TestComplete_AReportWaitingBehindCompleteGetsPlanNotActive`: a raw transaction holds the plan `FOR UPDATE` and sets `status='completed'`; `reporting.Upsert` waits; commit; it returns `ErrPlanNotActive` and no report row exists.
  - `TestComplete_ConcurrentCompletesWriteOneAnalysis`: two goroutines `Complete` the same plan → one success, one `ErrPlanNotCompletable` with status `completed`; exactly one `plan_analyses` row. Run with `-race`.
  - `TestApprove_ReplaceWaitsForAnInFlightReportOnTheOldPlan`: same as the first test but through `Approve(replace_active)`; the report is counted and lies inside the truncated range.

- [ ] **Step 4: Run them to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/plans/ -run 'Complete|Replace' -count=1`
Expected: FAIL (`Complete` undefined; replace behaves as before).

- [ ] **Step 5: Implement**

`plan_lifecycle.sql`: add the two queries, remove `CompleteActivePlanForStudent`, and comment the cutoff rule and the `planned_end_date` rule; regenerate sqlc. `plans.go`: add `PlannedEndDate` to `Plan`/`planView`. `complete.go`: `Complete` = `txn.Run` → `lockPlan` → status check → `cutoff := s.today()`; `cutoff.Before(start)` → `ErrPlanNotStarted` → `completeLocked`. `lifecycle.go` `Approve` with `replaceActive`: after the existing draft checks, `LockActivePlanForStudentUpdate` (`ErrNoRows` → no replacement needed); `cutoff := min(today, draft.start − 1 day)`; `cutoff.Before(active.start)` → `ErrPlanOverlap`; `completeLocked`; then `ActivatePlanForCounselor`. Rewrite the `Approve` doc comment: the old "only works for disjoint ranges" paragraph becomes the cutoff rule and the lock order (draft `FOR UPDATE` → active `FOR UPDATE`; reports hold the active plan `FOR SHARE`, so they are waited for and counted). Add the completion lock order to the `service.go` package doc.

- [ ] **Step 6: Run the packages with the race detector, gofmt and vet**

Run: `docker compose -f docker-compose.dev.yml run --rm backend sh -c "gofmt -l ./ && go vet ./... && go test ./internal/plans/ ./internal/reporting/ ./internal/analytics/ ./internal/httpapi/ ./cmd/server/ -race -count=1"`
Expected: no gofmt output, all `ok` (the HTTP approve tests that pinned `plan_overlap` for an overlapping replacement must be updated in `plans_api_test.go` to the new behavior in this task).

- [ ] **Step 7: Commit**

```bash
git add backend/db/queries/plan_lifecycle.sql backend/internal/store backend/internal/plans backend/internal/httpapi backend/internal/reporting backend/cmd/server
git commit -m "feat(plans): complete an active plan with its stored analysis and close replaced plans at the day before the draft

Complete and Approve(replace_active) share one routine: it truncates end_date to the last day the plan
really ran (today, or the day before the replacing draft), so an overlapping replacement no longer fails
on no_plan_overlap, keeps the original end in planned_end_date when it shortens the range, and writes
the numeric analysis in the same transaction."
```

---

### Task 5: plans — deterministic, idempotent `GenerateNext`

**Files:**
- Create: `backend/internal/plans/next.go`
- Modify: `backend/internal/plans/errors.go`, `backend/db/queries/plans.sql`, `backend/db/queries/tasks.sql` (+ regenerated store files)
- Test: `backend/internal/plans/next_test.go`

**Interfaces:**
- Consumes: Task 4 (`Options`, `today()`), `analytics.ErrPlanNotCompleted`, `Detail`, `MaxPlanDays`, `domain.ErrStudentArchived`, `ListSubjectsByIDsForStudent` (subjects `FOR SHARE`), `mapPgError` (`uq_one_draft_plan` → `ErrDraftPlanExists`).
- Produces:
  - `var ErrPlanNotCompleted = analytics.ErrPlanNotCompleted`; `var ErrPlanNotLatest = domain.Conflict("plan_not_latest", "فقط از آخرین برنامهٔ بسته‌شده می‌توان برنامهٔ بعدی ساخت")`
  - Queries: `GetDraftPlanForStudent(ctx, {StudentID, CounselorID}) (store.StudyPlan, error)`; `HasLaterRealPlan(ctx, {StudentID, CounselorID, ID, EndDate}) (bool, error)` (an `active` or `completed` plan with `end_date > $end_date` and `id <> $id`); `CreateNextDraftForCounselor(ctx, {StudentID, CounselorID, StartDate, EndDate, PreviousPlanID}) (store.StudyPlan, error)` (like `CreateDraftPlanForCounselor`, `FOR SHARE OF s`, non-archived only); `CopyTasksToPlan(ctx, {FromPlanID, ToPlanID, StudentID, CounselorID}) (int64, error)` (`:execrows`; `INSERT INTO tasks ... SELECT ... FROM tasks t JOIN subjects sub ON sub.id = t.subject_id AND sub.is_archived = false WHERE t.plan_id = from AND owner`, `ORDER BY t.id`, `source` left to its default)
  - `type NextPlan struct { PlanDetail; AlreadyExisted bool \`json:"already_existed"\` }`; `func (s *Service) GenerateNext(ctx context.Context, counselorID, id int64) (NextPlan, error)`

- [ ] **Step 1: Write the failing tests (`next_test.go`)**

  - `TestGenerateNext_CreatesAFollowUpDraft`: completed `10-01..10-07` (two tasks, subjects X and Y), today 10-08 → draft `10-08..10-14`, `PreviousPlanID` = completed id, two tasks with identical title/type/target/unit/weight and `source "counselor"`, `AlreadyExisted false`.
  - `TestGenerateNext_StartsTheDayAfterAnEarlyClose`: complete an active plan early through `Complete` (end becomes 10-08) → draft starts 10-09 and has the truncated length (8 days); approving it right away succeeds (no active plan, no overlap) — the user's complete → generate-next → approve flow.
  - `TestGenerateNext_SkipsArchivedSubjects`: archive Y → only X's task is copied; all subjects archived → draft with no tasks (approving it later gives `ErrPlanEmpty`).
  - `TestGenerateNext_IsIdempotent`: second call → the same draft, `AlreadyExisted true`, no second draft, tasks not copied twice; an unrelated existing draft is also returned with `AlreadyExisted true` (spec §8-6).
  - `TestGenerateNext_ConcurrentCallsCreateOneDraft`: 6 goroutines → exactly one draft row; exactly one result has `AlreadyExisted false`, the others `true`, none errors. Run with `-race`.
  - `TestGenerateNext_Refusals`: active/draft/cancelled source plan → `ErrPlanNotCompleted` with `Details["status"]`; archived student → `ErrStudentArchived`; an older completed plan when a later completed (or active) one exists → `ErrPlanNotLatest`; another counselor → `domain.ErrNotFound`; precedence: an archived student's non-completed plan → `ErrPlanNotCompleted`.

- [ ] **Step 2: Run them to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/plans/ -run 'GenerateNext' -count=1`
Expected: FAIL to compile.

- [ ] **Step 3: Add the queries, regenerate sqlc, implement `next.go`**

Order inside `txn.Run`: `GetPlanForCounselor` (no lock: completed is terminal) → status → `GetOwnedStudentState` (archived) → `GetDraftPlanForStudent` (found → `AlreadyExisted true`) → `HasLaterRealPlan` → dates (`start = max(prev.end+1, today)`, same length, the length never exceeds `MaxPlanDays` because the previous plan obeyed it) → `CreateNextDraftForCounselor` (`ErrNoRows` → `domain.ClassifyMissingStudent`) → `ListSubjectsByIDsForStudent` for the source plan's subject ids (subjects `FOR SHARE`, lock order) → `CopyTasksToPlan`. After the transaction, `Detail` builds the response. When the transaction fails with `ErrDraftPlanExists` (a racing call won), read the draft with `GetDraftPlanForStudent` and return it with `AlreadyExisted true`. Doc comment: deterministic Phase 6 behavior, Phase 9 replaces task targets with clamped AI suggestions (`source='ai'`) behind the same contract.

- [ ] **Step 4: Run the package with the race detector, gofmt and vet**

Run: `docker compose -f docker-compose.dev.yml run --rm backend sh -c "gofmt -l ./internal && go vet ./... && go test ./internal/plans/ -race -count=1"`
Expected: no gofmt output, `ok`.

- [ ] **Step 5: Commit**

```bash
git add backend/db/queries/plans.sql backend/db/queries/tasks.sql backend/internal/store backend/internal/plans
git commit -m "feat(plans): add an idempotent, deterministic generate-next that drafts the follow-up plan"
```

---

### Task 6: analytics read service — dashboard, stored analysis and subject history

**Files:**
- Create: `backend/internal/analytics/service.go`, `dashboard.go`, `history.go`
- Modify: `backend/db/queries/analytics.sql` (+ regenerated store file)
- Test: `backend/internal/analytics/dashboard_test.go`, `history_test.go`

**Interfaces:**
- Consumes: Tasks 1 and 3.
- Produces:
  - `type Options struct { Location *time.Location; Now func() time.Time; Trend TrendConfig }`; `type Service struct {...}`; `func New(pool *pgxpool.Pool, o Options) *Service` (same defaults/panic as `plans.New`)
  - Queries: `ListDashboardStudents(ctx, counselorID) ([]row, error)` (non-archived students of the counselor `LEFT JOIN` their active plan, `ORDER BY s.name, s.id`); `ListCompletedPlansWithSubject(ctx, {StudentID, SubjectID, CounselorID}) ([]store.StudyPlan, error)` (completed plans of the owned student having a task of the subject, `ORDER BY end_date, id`); `GetOwnedSubjectOfStudent(ctx, {SubjectID, StudentID, CounselorID}) ({Name string}, error)`
  - `type ActivePlanStatus struct { PlanID int64 \`json:"plan_id"\`; StartDate string \`json:"start_date"\`; EndDate string \`json:"end_date"\`; PlanDays int \`json:"plan_days"\`; ElapsedDays int \`json:"elapsed_days"\`; DaysToEnd int \`json:"days_to_end"\`; ReadyToClose bool \`json:"ready_to_close"\`; ReportedDays int \`json:"reported_days"\`; OverallCompletionPct float64 \`json:"overall_completion_pct"\`; ExpectedPct float64 \`json:"expected_pct"\`; AdherencePct *float64 \`json:"adherence_pct"\`; StatusColor *Color \`json:"status_color"\` }`
  - `type DashboardCard struct { StudentID int64 \`json:"student_id"\`; Name string \`json:"name"\`; Track string \`json:"track"\`; Grade string \`json:"grade"\`; TargetRank *int32 \`json:"target_rank"\`; ExamDate *string \`json:"exam_date"\`; DaysToExam *int \`json:"days_to_exam"\`; ActivePlan *ActivePlanStatus \`json:"active_plan"\` }`; `type Dashboard struct { Today string \`json:"today"\`; Students []DashboardCard \`json:"students"\` }` (never nil)
  - `type HistoryPoint struct { PlanID int64 \`json:"plan_id"\`; StartDate string \`json:"start_date"\`; EndDate string \`json:"end_date"\`; CompletionPct float64 \`json:"completion_pct"\`; ScorePct *float64 \`json:"score_pct"\`; AttemptedTotal int64 \`json:"attempted_total"\` }`; `type SubjectHistory struct { SubjectID int64 \`json:"subject_id"\`; SubjectName string \`json:"subject_name"\`; Points []HistoryPoint \`json:"points"\` }`
  - `func (s *Service) Dashboard(ctx context.Context, counselorID int64) (Dashboard, error)`; `func (s *Service) Analysis(ctx context.Context, counselorID, planID int64) (PlanAnalysis, error)`; `func (s *Service) SubjectHistory(ctx context.Context, counselorID, studentID, subjectID int64) (SubjectHistory, error)`

- [ ] **Step 1: Write the failing tests**

`dashboard_test.go` (today 2026-10-08):
  - `TestDashboard_RunningPlanNumbers`: plan `10-01..10-14`, one study task target 14, reports on 6 of the 8 elapsed days with amount 1 each → `PlanDays 14`, `ElapsedDays 8`, `ExpectedPct 57.14`, `OverallCompletionPct 42.86`, ratio 0.75 → `yellow`, `ReportedDays 6`, `AdherencePct 75`, `DaysToEnd 6`, `ReadyToClose false`.
  - `TestDashboard_NoReportsIsZeroAndRed`: overall 0 (not nil), adherence 0, red.
  - `TestDashboard_NotStartedAndOverdue`: plan starting 10-10 → elapsed 0, `AdherencePct nil`, `StatusColor nil`, `ExpectedPct 0`; plan `09-20..10-05` still active → `ElapsedDays = PlanDays`, `DaysToEnd 0`, `ReadyToClose true`.
  - `TestDashboard_Scope`: an archived student with an active plan is absent; a non-archived student without an active plan is present with `ActivePlan nil`; another counselor's students are absent; cards ordered by name then id; `Students` is `[]` (not nil) for a counselor without students.
  - `TestDashboard_ExamCountdown`: `exam_date 2026-10-18` → `DaysToExam 10`; no exam date → nil; exam in the past → negative.
  - `TestDashboard_AdherenceOverrideBeatsProgress`: ahead of schedule but reported 3 of 8 days → red.
`history_test.go`:
  - `TestAnalysis_StoredAndComputedAndRefused`: a plan completed through `plans.Service.Complete` → `Stored true`, same numbers as written; a completed plan without a row (inserted by SQL) → `Stored false`, numbers computed, `AIStatus nil`; active/draft/cancelled → `ErrPlanNotCompleted` with status; another counselor → `domain.ErrNotFound`.
  - `TestSubjectHistory_PointsAcrossCompletedPlans`: three completed plans (one without analysis row, one where the subject has only study tasks → score nil), one cancelled and one active plan with the subject → three points ascending by `end_date`; each point equals the corresponding stored `plan_subject_analyses` numbers where a row exists.
  - `TestSubjectHistory_Ownership`: a subject of another student of the same counselor, and another counselor's student → `domain.ErrNotFound`; an archived subject → works; no completed plans → `Points` is `[]`.

- [ ] **Step 2: Run them to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/analytics/ -run 'TestDashboard|TestAnalysis|TestSubjectHistory' -count=1`
Expected: FAIL to compile.

- [ ] **Step 3: Add the queries, regenerate sqlc, implement**

`Dashboard`: one `ListDashboardStudents`, then `LoadTaskFacts` and `CountReportedDaysForPlans(UpTo: today)` for all active plan ids at once (no N+1). `Analysis`: `GetPlanForCounselor` → status → `LoadStored` or `Compute` (with `Stored false`). `SubjectHistory`: `GetOwnedSubjectOfStudent` (`ErrNoRows` → `ErrNotFound`) → `ListCompletedPlansWithSubject` → `LoadTaskFacts` for those plans, filtered to the subject, `SubjectRollup`.

- [ ] **Step 4: Run the package, gofmt and vet**

Run: `docker compose -f docker-compose.dev.yml run --rm backend sh -c "gofmt -l ./internal && go vet ./... && go test ./internal/analytics/ -race -count=1"`
Expected: no gofmt output, `ok`.

- [ ] **Step 5: Commit**

```bash
git add backend/db/queries/analytics.sql backend/internal/store backend/internal/analytics
git commit -m "feat(analytics): add the counselor dashboard, the plan analysis read and the subject history"
```

---

### Task 7: live task progress on plan reads + counselor report reads

**Files:**
- Modify: `backend/db/queries/tasks.sql`, `backend/db/queries/reports.sql` (+ regenerated store files)
- Modify: `backend/internal/plans/tasks.go`, `backend/internal/reporting/read.go`
- Test: `backend/internal/plans/tasks_test.go`, `backend/internal/reporting/read_test.go`

**Interfaces:**
- Consumes: Task 1 (`TaskFacts`, `ProgressPct`, `ScorePct`, `Round2`), `reportView`, `ListProgressForReports`, `store.GetPlanForCounselor`.
- Produces:
  - Query `ListTasksWithTotalsForCounselor(ctx, {PlanID, CounselorID})` (as `ListTasksForPlan` plus the four `COALESCE(SUM(...))` totals); `Detail` switches to it.
  - `plans.Task` (also the task create/update response) stays unchanged; add `type TaskProgress struct { Task; DoneSoFar float64 \`json:"done_so_far"\`; ProgressPct float64 \`json:"progress_pct"\`; Attempted *int64 \`json:"attempted"\`; ScorePct *float64 \`json:"score_pct"\` }`; `PlanDetail.Tasks` becomes `[]TaskProgress` (`Attempted`/`ScorePct` nil for study tasks; `ScorePct` nil when attempted is 0).
  - `reporting.PlanTask` gains `ProgressPct float64 \`json:"progress_pct"\``.
  - Query `ListReportsForPlanForCounselor(ctx, {PlanID, CounselorID}) ([]store.DailyReport, error)` (`JOIN study_plans p JOIN students s ON s.counselor_id`, `ORDER BY report_date, id`); `func (s *reporting.Service) ListForPlan(ctx context.Context, counselorID, planID int64) ([]Report, error)` (unowned or missing plan → `domain.ErrNotFound` via `GetPlanForCounselor`; never nil).

- [ ] **Step 1: Write the failing tests**

  - `plans/tasks_test.go` `TestDetail_ShowsLiveProgress`: active plan with study task (target 5, amounts 1 + 2) and test task (target 60, 12/6/3 and 8/3/3) → study `DoneSoFar 3`, `ProgressPct 60`, `Attempted nil`, `ScorePct nil`; test `DoneSoFar 35`, `ProgressPct 58.33`, `Attempted 35`, `ScorePct` = `(20 − 3)/35·100 = 48.57`; a draft's tasks show 0 progress and `ScorePct nil`; JSON of a study task has `"score_pct":null`.
  - `reporting/read_test.go` `TestActivePlan_IncludesProgressPct`: progress capped at 100 when over-reported; 0 with no reports.
  - `TestListForPlan_CounselorSeesThePlansReports`: reports of an active plan and of a cancelled plan of the same student → each call returns only that plan's reports, ascending, with entries; another counselor → `domain.ErrNotFound`; a plan without reports → `[]`.

- [ ] **Step 2: Run them to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/plans/ ./internal/reporting/ -run 'LiveProgress|ProgressPct|ListForPlan' -count=1`
Expected: FAIL.

- [ ] **Step 3: Add the queries, regenerate sqlc, implement**

Round `ProgressPct` with `Round2` at the view. Update existing `Detail` tests/HTTP assertions that decode `Tasks` into `[]plans.Task` (embedding keeps field names; adjust types only).

- [ ] **Step 4: Run the packages, gofmt and vet**

Run: `docker compose -f docker-compose.dev.yml run --rm backend sh -c "gofmt -l ./internal && go vet ./... && go test ./internal/plans/ ./internal/reporting/ ./internal/httpapi/ -count=1"`
Expected: no gofmt output, all `ok`.

- [ ] **Step 5: Commit**

```bash
git add backend/db/queries/tasks.sql backend/db/queries/reports.sql backend/internal/store backend/internal/plans backend/internal/reporting backend/internal/httpapi
git commit -m "feat(plans,reporting): show live task progress on plan reads and let the counselor read a plan's reports"
```

---

### Task 8: HTTP layer for the Phase 6 counselor routes — handlers, registration, route guard and wire contract

**Files:**
- Create: `backend/internal/httpapi/analytics_api.go`, `analytics_api_test.go`
- Modify: `backend/internal/httpapi/router.go`, `workspace_routes.go`, `plans_api.go`, `authenv_test.go`, `route_guard_test.go`, `wire_drift_test.go`

**Interfaces:**
- Consumes: Tasks 4-7 (`plans.Service.Complete`, `GenerateNext`, `reporting.Service.ListForPlan`, `analytics.Service.{Dashboard,Analysis,SubjectHistory}`), `resourceID`, `writeServiceError`, `CounselorFrom`, `NoStore()`.
- Produces:
  - `Deps.Analytics *analytics.Service` (`// nil disables the dashboard, analysis and history routes`); `NewRouter` panics when `Analytics != nil && Auth == nil` (extend the guard and message).
  - Registration in `registerWorkspaceRoutes`: on `plansGroup` (when `d.Plans != nil`) `POST /:id/complete` (`200 Completion`), `POST /:id/generate-next` (`201` or `200` per `AlreadyExisted`); when `d.Reporting != nil` `GET /:id/reports` (`200 {"reports": [...]}`, needs `plansGroup` to exist even without `Plans` — create the group once); when `d.Analytics != nil`: `GET /plans/:id/analysis`, `GET /dashboard` (`v1.Group("/dashboard", NoStore(), requireCounselor)`), `GET /students/:id/subjects/:sid/history` on `studentsGroup` (parse `:sid` like `resourceID`: non-positive or non-numeric → `404 not_found`, matching the existing id handling).
  - `type analyticsAPI struct { logger *slog.Logger; svc *analytics.Service }` with `dashboard`, `analysis`, `subjectHistory`; `plansAPI` gains `complete`, `generateNext`; a small `planReportsAPI` (or a field on `plansAPI`) for `listReports`.
  - `complete` and `generate-next` accept no body; use `bindOptionalJSON` into `struct{}` so a malformed or trailing-data body is `400 invalid_json` and an oversize one `413`.

- [ ] **Step 1: Test environment**

`authenv_test.go`: add `Analytics: analytics.New(pool, analytics.Options{Location: tehran, Now: clock.Now})` and give `Plans` the same clock through `plans.Options` (Task 4 already switched the constructor).

- [ ] **Step 2: Write the failing HTTP tests (`analytics_api_test.go`)**

  - `TestComplete_HTTP`: active plan with reports → 200 with `plan.status "completed"`, `analysis.stored true`, `analysis.ai_status "skipped"`, `analysis.subjects[0]` keys `subject_id, subject_name, baseline_level, completion_pct, score_pct, attempted_total, trend, priority, ai_notes`; repeat → 409 `plan_not_active` with `details.status "completed"`; not started → 409 `plan_not_started`; another counselor → 404; body `{} x` → 400 `invalid_json`; then the student's `PUT /s/me/reports/2026-10-08` → 409 `plan_not_active`.
  - `TestCompleteThenGenerateNextThenApprove_HTTP`: the user's flow end to end, then `GET /s/me/plan` shows the new plan.
  - `TestApproveReplaceActive_OverlapIsNowResolved_HTTP`: active `10-01..10-31`, draft `10-09..10-20`, `{"replace_active": true}` → 200; `GET /plans/:old` shows `completed`, `end_date "2026-10-08"`, `planned_end_date "2026-10-31"`; `GET /plans/:old/analysis` → 200 `stored true`, `planned_end_date "2026-10-31"`; `GET /plans/:new` has `"planned_end_date": null` (the key is present).
  - `TestGenerateNext_HTTP`: first call 201 `already_existed false` with `previous_plan_id`; second 200 `already_existed true`, same id; active plan → 409 `plan_not_completed`.
  - `TestAnalysis_HTTP`: completed → 200; active → 409 `plan_not_completed`; unknown id and another counselor → 404.
  - `TestPlanReports_HTTP`: 200 `{"reports": [...]}` with entries; `[]` not `null` when empty; another counselor → 404; a student session → 401.
  - `TestDashboard_HTTP`: archived student with active plan absent; `status_color` and `adherence_pct` present; `Cache-Control: no-store`; `students` is `[]` for a fresh counselor.
  - `TestSubjectHistory_HTTP`: 200 points; `:sid` of another student → 404; `:sid` = `abc` or `0` → 404.
  - `TestPlanDetail_HTTP_ShowsProgress`: `GET /plans/:id` task JSON has `done_so_far`, `progress_pct`, `attempted`, `score_pct`.

- [ ] **Step 3: Route guard and wire drift**

  - Add to `requiredRoutes`: `POST /api/v1/plans/:id/complete`, `POST /api/v1/plans/:id/generate-next`, `GET /api/v1/plans/:id/analysis`, `GET /api/v1/plans/:id/reports`, `GET /api/v1/dashboard`, `GET /api/v1/students/:id/subjects/:sid/history`; add `":sid"` → `"1"` to both walkers' `strings.NewReplacer`; the anonymous-401 and student-session-401 walkers must cover them.
  - `TestNewRouter_PanicsWhenAnalyticsComesWithoutAuth`.
  - `wire_drift_test.go`: `TestAnalyticsWireNames` pins via `jsonTags` the exact JSON names of `analytics.PlanAnalysis`, `analytics.SubjectAnalysis`, `analytics.DashboardCard`, `analytics.ActivePlanStatus`, `analytics.HistoryPoint`, `plans.TaskProgress`, `plans.NextPlan` and `plans.Plan` (now including `planned_end_date`) (Phase 7 and Phase 9 depend on them).

- [ ] **Step 4: Run them to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/httpapi/ -run 'Complete|GenerateNext|Analysis|PlanReports|Dashboard|SubjectHistory|ShowsProgress|PanicsWhenAnalytics|AnalyticsWire|Every' -count=1`
Expected: FAIL (routes not registered).

- [ ] **Step 5: Implement handlers and registration**

Errors go through `writeServiceError` (all new conflicts are `*domain.ConflictError`). Update the `registerWorkspaceRoutes` doc comment to list the Phase 6 routes.

- [ ] **Step 6: Run the package with the race detector, gofmt and vet**

Run: `docker compose -f docker-compose.dev.yml run --rm backend sh -c "gofmt -l ./internal && go vet ./... && go test ./internal/httpapi/ -race -count=1"`
Expected: no gofmt output, `ok`.

- [ ] **Step 7: Commit**

```bash
git add backend/internal/httpapi
git commit -m "feat(http): add complete, generate-next, analysis, plan reports, dashboard and subject history routes"
```

---

### Task 9: server wiring, README and full verification

**Files:**
- Modify: `backend/cmd/server/main.go`, `backend/cmd/server/router_test.go`, `README.md`

**Interfaces:**
- Consumes: `analytics.New`, `analytics.Options`, `config.Config{Location, TrendMinAttempted, TrendDeltaThreshold}`.
- Produces: `buildRouter` passes `Analytics: analytics.New(pool, analytics.Options{Location: cfg.Location, Trend: <from cfg>})` (Plans already receives the same `Trend` since Task 4).

- [ ] **Step 1: Update the wiring test first**

In `TestBuildRouter_RegistersStudentAndPlanRoutes` add the six new routes to `want` and set `TrendMinAttempted: 20, TrendDeltaThreshold: 10` in the test config; anonymous `GET /api/v1/dashboard` and `POST /api/v1/plans/1/complete` answer 401. Add `TestBuildRouter_PassesTrendConfig`: with `TrendMinAttempted: 5`, a seeded pair of completed plans with 6 attempts each yields a non-`insufficient_data` trend through `GET /plans/:id/analysis` (proves the config reaches the services).
Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./cmd/server/ -run TestBuildRouter -count=1`
Expected: FAIL.

- [ ] **Step 2: Wire it in `main.go`**

Add the import and the `Analytics` field; extend the `buildRouter` doc comment ("A nil Students, Plans, Reporting or Analytics service silently drops its routes").

- [ ] **Step 3: README**

In `## Students, subjects and plans (counselor API)`: replace "the complete endpoint arrives with the analysis in Phase 6" and the `replace_active` **Caveat** with the new rules (design decisions 1-2: cutoff, truncation, `plan_not_started`, `plan_overlap` only when the draft starts on/before the old plan, `reports_outside_range`, recommended complete → generate-next → approve flow, reports impossible after completion). Also document `planned_end_date` in the plan response: null unless the plan was closed before its planned last day, in which case it holds the original end while `end_date` holds the last day the plan really ran; it never changes afterwards; it also appears in the analysis response; `plan_days` and adherence count the actual run. Add `plan_not_active` (complete), `plan_not_started`, `plan_not_completed`, `plan_not_latest` to the 409 list. Add a `## Analytics and dashboard (counselor API)` section: the six routes and their shapes; the formulas in one line each with a pointer to spec §6; rounding rule; running-plan adherence uses elapsed days (design decision 5); dashboard scope (non-archived students, `active_plan: null`); `stored: false` analyses; `ai_status "skipped"` until Phase 9; `TREND_MIN_ATTEMPTED`/`TREND_DELTA_THRESHOLD`; the completion lock order. In the student section replace "counselor-side report reads arrive in Phase 6" with a pointer to `GET /plans/:id/reports`, and mention `progress_pct`. In "Schema and integrity tests" change `00002`..`00008` to `00002`..`00009`.

- [ ] **Step 4: Full verification**

Run each separately (never concurrently):
  1. `docker compose -f docker-compose.dev.yml run --rm --no-deps backend go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.27.0 generate` then `git status --short backend/internal/store` shows no changes (drift check).
  2. `docker compose -f docker-compose.dev.yml run --rm backend sh -c "gofmt -l . && go vet ./..."` → no output.
  3. `docker compose -f docker-compose.dev.yml run --rm backend go test ./... -race -count=1` → every package `ok`.
  4. Manual self-check against the Review Focus list: each of the five lines has a named passing test.

- [ ] **Step 5: Commit**

```bash
git add backend/cmd/server README.md
git commit -m "feat(server): wire the analytics service and document the Phase 6 counselor API"
```

---

## Self-review against the spec and the roadmap

- Spec §6-1..§6-4 formulas, NULL-versus-0 and negative scores: Task 1 (pure) and Task 3 (from real rows); §6-8 worked example reproduced in Tasks 1, 3 and 4. §6-5 trend incl. the 20-question floor and configurable thresholds (§11-1): Tasks 1, 3, 9. §6-6 priority table: Task 1. §6-7 colors: Tasks 1 and 6 (with design decision 5 flagged). §11-5 mandatory edge cases: `attempted=0`, negative score, study task without reports, one-day plan (Task 1); `prev=0` in the AI clamp is Phase 9.
- §9 step 6 dashboard, step 7 complete + analysis + "ready to close", step 8 generate-next (deterministic; AI in Phase 9), step 12 history; §10 routes `/dashboard`, `/plans/:id/analysis`, `/plans/:id/complete`, `/plans/:id/generate-next`, `/plans/:id/reports`, `/students/:id/subjects/:sid/history`, live progress on `GET /plans/:id`: Tasks 4-8. §8-6 idempotency: Task 5. §8-7 `ai_status`: stored as `skipped` (decision 3).
- Roadmap Phase 6 carry-overs: subject-belongs-to-student check in the writer and a DB trigger, range/sign CHECKs, no `updated_at` (Tasks 2-3). User carry-overs: (1) above; (2) completed plans without `plan_analyses` tolerated for trend, history and `GET analysis` (Tasks 3, 6); (3) previous plans ordered by `end_date` (Task 3 SQL + test with no `previous_plan_id`); (4) archived students filtered from the dashboard (Task 6); (5) `replace_active` overlap solved through the shared completion routine and the complete → generate-next → approve flow (Tasks 4, 5, 8; open questions in decisions 1 and 7); (6) counselor report reads reuse `ListProgressForReports`/`reportView` (Task 7); (7) no LLM code, stable deterministic analysis types pinned by wire tests (Tasks 3, 8).
- User decision on the planned end date: column, CHECK and schema test (Task 2); written only by `CompletePlanForCounselor`, in the same UPDATE that holds the row lock, so the lock order is unchanged; tests for early close, replace and last-day close (Task 4); exposed in `plans.Plan` and `PlanAnalysis` (Tasks 3, 4, 8); README (Task 9).
- Lock order: completion = plan `FOR UPDATE` (→ subject check via trigger, no lock needed); replace = draft `FOR UPDATE` → active `FOR UPDATE`; generate-next = student `FOR SHARE` (insert) → subjects `FOR SHARE`; reports keep student → plan `FOR SHARE`. Deterministic lock tests in Task 4, race tests in Tasks 4-5.
- Type consistency: `TaskFacts`/`SubjectNumbers`/`TrendConfig`/`Color` (Task 1) feed `Compute`/`Write`/`LoadStored` (Task 3), which `completeLocked` (Task 4) and `Service.Analysis` (Task 6) use; `ErrPlanNotCompleted` is defined once in `analytics` (Task 3) and aliased in `plans` (Task 5); `plans.Options` (Task 4) and `analytics.Options` (Task 6) both carry `Trend`, wired in Tasks 4 and 9.
