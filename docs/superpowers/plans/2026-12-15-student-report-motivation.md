# Student report motivation implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Deliver all seven approved motivational outcomes without weakening nightly-report correctness or increasing required counselor review work.

**Architecture:** Add durable owned drafts, revision-bound review receipts and content-bound program explanations. Derive daily motivation from the full obligation ledger under a student serialization lock, persisting idempotent enrollment/awards/goals/closed-week snapshots. Reuse existing report forms and recovery, with separate autosave state and evidence-based submission summaries.

**Tech Stack:** Existing Go/pgx/sqlc/Goose backend and React/TypeScript/React Query frontend. No new runtime dependency or AI/SMS integration.

**Spec:** ../specs/2026-12-14-student-report-motivation-design.md and ../reviews/2026-12-14-student-report-motivation-design-review.md.

## Global constraints

- User approved implementation and main-server deployment. No additional plan approval gate. Native execution with one final fresh-context non-Astra reviewer, no implementation agents.
- Preserve inherited dirty codex checkout and prior deployed features; no blanket staging, reset, merge, push or PR.
- Tests/build/deploy on main server only; never start laptop Docker. Disposable test database only, no real student mutations during verification.
- Additive migration, regenerate sqlc; retain server Tehran time, ownership and lock ordering, report validation, deadline/late-finalization guards and credential secrecy.
- Each student/date earns at most one point; truthful no-study qualifies. Required, optional, unknown, waived, cancelled and future days retain distinct semantics. All seven outcomes remain in scope.

## Review focus

- Two programs share a report date; optional report predates a new obligation or enrollment. Never double-award, re-enter accepted content, or drop prior-plan history.
- Two tabs/devices save or submit concurrently. Separate draft/base/task revisions and common writer locks prevent loss and resurrection.
- Saturday closure races report/waiver commits; late waiver cannot rewrite closed rewards or repair a past streak.
- Feedback is sent while a report changes; explanation is sent after a task/date change. Expected revision/content hash must be checked atomically.
- Motivation/autosave service unavailable: existing final submission/recovery remains usable and successful receipts remain successful.

## Task 1 — schema, primitives and ledger integration

**Files:** migration 00013_report_motivation.sql; queries/motivation.sql; generated store files; accountability/ledger.go; reporting/upsert.go, accountability.go; new reporting revision tests.
**Interfaces:** generated owned plan/date report locking, draft read/CAS/consume, enrollment and full-ledger reads. Preserve existing public report API payloads; legacy report revisions advance only on actual edits.

- [ ] Write pure and integration regressions for day deduplication, same-content retry/revision, previously accepted optional report adoption and schema constraints.
- [ ] Observe targeted RED on server, add additive tables/constraints and SQL, regenerate sqlc, implement minimal revision/locking/adoption changes.
- [ ] Run reporting/accountability and affected plan integration tests. Expect pass, including old deadline/settlement semantics.

## Task 2 — motivation backend and owned APIs

**Files:** new internal/motivation/{service,drafts,feedback,progress}.go and tests; httpapi/motivation_api.go, route wiring, router deps; cmd/server/main.go.
**Interfaces:** student GET/PUT /report-drafts/:id/:date, GET /report-drafts; GET /motivation and PUT /motivation/goal; counselor/student GET program explanation and daily report review, counselor PUT with expected content/revision. Recovery-safe draft/motivation routes precede the student report gate; explanation/review routes retain normal gate.

- [ ] Add integration tests for ownership/invalid inputs, draft CAS/reload/finalization/conflict/retention, version-bound feedback/explanation, full-history dedup, enrollment, eligible goals, closing snapshots and late waivers.
- [ ] Observe RED, implement typed services with existing student→plan→obligation/report/draft order and expected revisions. Serialize motivation reconciliation with student FOR UPDATE; persist unique source-based points/badges and immutable weekly snapshots. New state failures never roll back an accepted report.
- [ ] Run only new service/HTTP tests and affected reporting/plans/accountability regressions. Expect pass.

## Task 3 — durable drafts and factual receipt UI

**Files:** api/motivation.ts; student/usePersistentReportDraft.tsx, draft status/archive UI, ReportSummary.tsx; ObligationReport.tsx, ReportPage.tsx, ReportReadOnly.tsx, ReportDrafts.tsx.
**Consumes:** Task 2 draft envelopes including draft revision and editability; existing ReportDraft data and finalized report receipts.

- [ ] Add targeted UI tests for restored edits, autosave acknowledgment/failed save, stale save response, two-device choices, final submission consumption and truthful no-study/unknown-time receipt.
- [ ] Observe RED, integrate shared autosave after 3 seconds/on blur without remounting forms or making submission depend on autosave; preserve both conflict versions and read-only detached drafts.
- [ ] Run affected form/recovery tests. Expect pass.

## Task 4 — feedback, program context, weekly goals and rewards UI

**Files:** counselor review/explanation components and report/plan integrations; student feedback/plan explanation/motivation panel; student home/stats/archive integrations; styles.css.
**Consumes:** revision-bound review and content-bound explanation endpoints plus motivation snapshots/goals/points/badges.

- [ ] Add UI regressions for real review action, stale review badge, successful plan explanation, personal goal current/next week, instant progress vs due fraction, persistent success after a miss, and optional-policy/unknown states.
- [ ] Observe RED, implement all seven outcomes using existing RTL UI and charts. No automated counselor impersonation or mandatory review stage.
- [ ] Run only affected frontend tests, changed-source lint and production TypeScript/Vite build. Expect pass.

## Task 5 — review, deployment and evidence

- [ ] One fresh-context non-Astra final code review. Reproduce consequential findings, one fix pass, then rerun affected checks; no repeated review loop.
- [ ] Inspect compiled mobile/desktop flows with fabricated data and candidate runtime with disposable DB; no real account mutations.
- [ ] Private database/source/image backup, fresh dump before publish; compatible additive migration and checked backend/nginx runtime images with explicit executable mode. Keep PostgreSQL container unchanged and verify migration, health, auth/route guards, exact served assets and candidate rollback.
- [ ] Record release evidence, resolve review notes and remove only task-owned temporary tools/database/network/caches. Keep production/candidate/rollback images, backups and inherited baseline. No full project suite.
