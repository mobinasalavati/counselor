# Counselor dashboard focus implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox syntax for tracking.

**Goal:** Keep detailed dashboard cards and a global actionable summary; move all search/filter/manual-sort controls to Students.

**Architecture:** Shared pure cohort predicates define summary/filter membership and fixed dashboard urgency groups. A dashboard summary component renders links; Students owns URL filtering and partial-data recovery. Existing DashboardCard remains unchanged.

**Tech Stack:** Existing React/TypeScript, React Query, React Router, Vitest/Biome/Vite; no new dependencies or backend changes.

**Spec:** ../specs/2026-12-14-counselor-dashboard-focus-design.md

**Completion:** all three tasks completed and frontend published on 2026-12-14 Tehran. Evidence: 81 relevant tests across 7 files, changed-source lint, production build, fabricated-data mobile/desktop checks, public health and checked-asset equality. See deployment notes and the execution ledger for the single review fix pass and backup path.

## Global constraints

- Preserve detailed cards, calculations, reporting labels and ownership. No migrations or real student writes.
- Tests/build/deploy on main server only; laptop Docker off. Only relevant tests.
- Existing dirty codex checkout is the authorized working baseline; preserve unrelated work. No merge/push/PR requested.
- User's direct execution authorization covers implementation and main-server publication; no extra plan approval gate.

## Review focus

- One person with three overdue reports counts once and appears in the linked filter.
- Last plan day, ended ready-to-close plans, not-started plans and unknown metrics retain distinct meanings.
- Loading/failed/partial/cached analytics never masquerade as an empty filtered group.
- Old dashboard URLs cannot filter the visible cards; auxiliary PIN read cannot break the main data.
- Card actions and keyboard/mobile access survive removal of duplicate controls.

## Task 1: Shared membership and global dashboard

**Files:** students/cohort.ts and tests; dashboard/DashboardSummary.tsx; dashboard/DashboardPage.tsx and tests.
**Interfaces:** `matchesCohortStatus(entry,status,today): boolean | undefined`; `endedPlan(entry,today): boolean | undefined`; `dashboardEntries(entries,today): CohortEntry[]`; `dashboardSummary(entries,today)` with count/known pairs. All use server today.

- [ ] Add tests for overdue-person count vs days, status/filter parity, end-date boundary and fixed urgency order; replace dashboard control test with no-controls/global-summary/old-URL behavior.
- [ ] Observe targeted server tests fail before implementation.
- [ ] Add shared functions and summary links; replace DashboardCohort controls with summary and fixed full card list; clean only legacy query keys via replace; preserve PIN query and empty/error handling.
- [ ] Run affected tests and verify unchanged card assertions pass.

## Task 2: Students filter destinations and actions

**Files:** students/CohortControls.tsx, StudentsPage.tsx, StudentsPage.test.tsx; styles.css for summary links.
**Consumes:** shared membership predicates and `ended_plan` status from Task 1.

- [ ] Write regressions for ended-plan filter, track/progress search retained in Students, delayed/failed/partial analytics, cached-refetch recovery and direct program/report actions.
- [ ] Observe failure on the current UI, then add the status option and precise loading/partial/error notices. Render verified matches even when some records are unknown; never label an incomplete empty subset as no matches.
- [ ] Add direct plan/report/settlement actions without changing existing student-profile links or archive behavior.
- [ ] Run only cohort/dashboard/Students affected tests, lint changed application sources and production build. Expect all pass.

## Task 3: Review and production release

- [ ] One fresh-context non-Astra final code review, as required by inline execution. Reproduce consequential findings and make one fix pass; no repeated review loop.
- [ ] Inspect checked production UI using fabricated data on mobile and desktop where practical.
- [ ] Back up database/frontend source/previous nginx image; build runtime from checked dist. Recreate nginx only; verify backend/postgres container IDs unchanged, public health, SPA entry and all JS/CSS hashes.
- [ ] Record release evidence and review resolutions; remove only task-owned temporary test tools. Keep current/candidate/rollback images and backup. Preserve inherited uncommitted baseline.
