# Nightly Report Accountability Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [x]`) syntax for tracking.

**Goal:** Enforce counselor-configured nightly reporting with recoverable overdue submissions and settlement before the next plan.

**Architecture:** A dated per-student policy materializes a transactional ledger of report obligations. A shared accountability package supplies policy/status/settlement checks to reporting, lifecycle and authenticated API guards. React uses a single recovery form and an in-memory draft store above route gating.

**Tech Stack:** Go, PostgreSQL/Goose/sqlc, Gin, React/TypeScript/TanStack Query, Docker on the production server with isolated test databases.

**Spec:** `docs/superpowers/specs/2026-12-13-nightly-report-accountability-design.md`, especially overriding section 14; review in `docs/superpowers/reviews/2026-12-13-nightly-report-accountability-review.md`.

## Global Constraints

- Tehran server clock; ISO API dates/Jalali UI; deadline minutes 1..1439; default form 23:00; reminder 30 minutes before; no automatic activation.
- Existing reports/analyses and students without policy retain behavior. No SMS, unarchive UI, permanent draft storage or post-finalization correction grants.
- Only relevant tests; laptop Docker remains stopped. Build/test in an isolated server workspace and containers, without connecting tests to live data.
- Preserve unrelated working-tree changes. Execute natively in this existing `codex/` checkout, because the required current application baseline includes uncommitted authorized changes.
- Do not publish partial implementation. Back up before production source/migration changes, deploy compatible backend/frontend together, verify health and published assets.

## Review Focus

- Removing today's not-yet-overdue date must require explicit settlement; adding today with 29 minutes remaining must not create debt.
- A late retry after completion must return the original receipt without touching analysis or the successor plan.
- Task unit/subject changes while a form is open must cause a conflict, preserving typed values.
- `unassigned` study is not zero study; statistics must distinguish unknown time from no-study zero.
- Deadline transitions and temporary network errors must retain the typed draft without exposing protected cached content.

## Task 1: Policy ledger and deterministic scheduling

**Files:** create migration `backend/db/migrations/00012_nightly_reporting.sql`, queries `backend/db/queries/accountability.sql`, package `backend/internal/accountability/`; regenerate `backend/internal/store/`.

**Interfaces:** `New(pool, Options{Location,Now}) *Service`; policy/status DTOs; `LockOwnedStudent`, `LockStudent`, `SyncPlan`, `CheckRange`, `CheckClosure`, `CheckStudentSettlement`, `CancelFuture` transaction helpers.

- [x] Write deadline-boundary and scheduling tests (`22:29`, `22:30`, `23:00`, exactly 30 vs 29 minutes), dated changes, default-disabled, no retrospective debt.
- [x] Run focused tests and observe failure before implementation.
- [x] Add dated policies and unique obligations with day-matching report FK and exclusive submitted/waived/open states; create all eligible current/future rows transactionally.
- [x] Implement current/next policy, status counts, reminder/overdue computation, explicit reasoned batch waiver, and lock order. No hidden writes in GET.
- [x] Regenerate sqlc on server; run deadline/service and negative schema-constraint tests against disposable PostgreSQL.

## Task 2: Lifecycle integrity

**Files:** `plans/{plans.go,lifecycle.go,complete.go,tasks.go}`, `students/students.go`, affected package tests.

**Consumes:** Task 1 helpers. **Produces:** no activation/closure/range/cancel/archive bypass; new obligations on activation/range change.

- [x] Add failing integration tests for today's pending range removal, early replacement, cancellation/archive with debt and successor approval without `previous_plan_id`.
- [x] Move participating writers to student-before-plan locks; settle required days through today before ending access; reject range truncation until explicit waiver and preserve real-report range guards.
- [x] Synchronize eligible future obligations on activation/range changes; cancel future obligations on closure/cancel/archive.
- [x] Run affected lifecycle/task/archiving tests, including wait-for-lock races; do not run unrelated packages.

## Task 3: Recovery report submission and truthful activity

**Files:** `reporting/accountability.go`, `reporting/{upsert.go,validate.go,read.go}`, report/stat queries and `studystats/{service.go,build.go}` plus focused tests.

**Interfaces:** `ObligationForm(ctx,studentID,id)` -> minimal task/version/receipt DTO; `SubmitObligation(ctx,studentID,id,input)` -> receipt. Activity kinds `tasks`, `no_study`, `unassigned`; semantic task revision and optimistic report revision.

- [x] Add failing tests for no-study reason, empty-body bypass, honest unassigned study, semantic task conflict, two-tab conflict, retry after completion and mixed report/waiver races.
- [x] Reuse pure numeric validation; under student/plan/obligation locks, classify server time and write report/progress/fulfillment atomically. First late submission finalizes; same-content retry is read-only success.
- [x] Make the legacy date-based PUT detect ledger obligations and require the updated form instead of bypassing finalization. Keep legacy students unchanged.
- [x] Mark unassigned report time unknown in statistics; retain legacy note-only zero behavior and stored historical analyses.
- [x] Run focused reporting/statistics and concurrency tests.

## Task 4: Counselor and student API contracts

**Files:** new `httpapi/accountability_api.go`; `router.go`, workspace/student route registration, `cmd/server/main.go`, route/auth tests.

**Produces:** counselor GET/PUT `/students/:id/reporting-policy`, GET `/students/:id/reporting-status`, POST `/students/:id/reporting-waivers`; student GET `/s/me/reporting-status`, GET/PUT `/s/me/report-obligations/:id`.

- [x] Write failing route tests for ownership, guards on plan/history/stats/general reports, recovery without normal plan reads, allowed auth/logout and finalized receipts.
- [x] Wire service with the configured server location. Guard ordinary student reads with `409 report_required`; keep recovery paths independently usable. Counselor paths remain scoped by owner.
- [x] Run affected HTTP route/auth/service-wiring tests and production compilation.

## Task 5: Counselor settings and student gate/form

**Files:** `frontend/src/api/accountability.ts`; `features/students/ReportingPolicySection.tsx`; `student/{ReportingGate.tsx,ObligationForm.tsx,reportDrafts.tsx}`; shared report field types, `StudentLayout.tsx`, `ReportPage.tsx`, errors/types/styles and adjacent tests.

- [x] Write failing component tests for setting a personal deadline effective tomorrow, waiver reason, deadline gate, draft preservation, no-study/unassigned reports and semantic conflicts.
- [x] Add policy/status/waiver controls to student details with clear current/pending settings. Display actionable pending days and settlement counts.
- [x] Add server-timed in-panel reminder and recovery gate above routes; preserve drafts by `(plan_id,date)` in memory. Reuse field rendering without exposing targets/progress in recovery DTOs.
- [x] Add explicit activity selection and late review-before-submit; show read-only receipts and clear uncertainty/retry messages. Refresh status at deadline/focus without toast loops.
- [x] Run affected Vitest files, lint changed files, production typecheck/build. Verify RTL/mobile/keyboard in a test fixture, without real student submissions.

## Task 6: Independent final review and production release

**Files:** implementation ledger, deployment guide/release note; no unrelated changes.

- [x] Fresh-context non-Astra review of the whole feature and its tests; verify and fix consequential findings.
- [x] Confirm all focused checks passed and settings remain disabled for existing/new students by default.
- [x] Create production DB/source/image backup; copy only reviewed feature files, build backend/nginx sequentially on server, migrate/recreate compatible services.
- [x] Verify public health, migration state, expected route guards and frontend assets. Use isolated test data only; leave activation to counselor selection.
- [x] Record verification, rollback compatibility and remaining deliberate scope limits. Deliver a self-contained Persian completion note with settings location.
