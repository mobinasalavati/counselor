# Frontend Visual Refresh Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [x]`) syntax for tracking.

**Goal:** Deliver the approved blue/coral visual refresh with original study photography, hand-drawn illustrations, accessible icons and easier student reporting across both existing frontend roles.

**Architecture:** Keep existing React routes, query lifecycles and domain forms. Introduce small decorative components, scoped role tokens and a dedicated visual stylesheet; retain existing semantic labels and state transitions. No backend changes or new dependencies.

**Tech Stack:** React, TypeScript, CSS, Vazirmatn, Vite, Vitest/Testing Library; Docker Compose for verification.

**Spec:** `docs/superpowers/specs/2026-11-23-frontend-visual-refresh-design.md`

## Global Constraints

- Preserve Persian RTL, Jalali helpers, server dates, original units and API progress.
- Main student background `#F5F8FC`, blue `#2867AC`, coral decoration `#F28C7A`, accessible coral action `#B94735`, counselor blue `#24476B`.
- Keep text contrast >=4.5:1 and essential control/focus contrast >=3:1; mobile actions >=44px.
- No invented metrics, mood tracking, streaks, routes, dark mode or UI dependencies.
- Run only affected tests. Pure decorative changes need visual verification rather than mirrored CSS tests.

## Review Focus

- Reportable dates and existing-report edits: hero link must use current server dates and remain consistent with day list (Task 2 tests).
- Long Persian names/unknown subjects: text wraps and generic book icon remains decorative (Task 1/visual checks).
- Non-minute study units and test counts: retain original labels, values and errors (existing ReportPage tests, Task 2).
- No active plan/refetch failures: no misleading report CTA, preserved errors and form values (existing TodayPage/ReportPage tests, Task 2).
- Mobile width, image failure, keyboard and reduced motion: no decoration blocks forms or focus (Task 4 browser/asset checks).

## Task 1: Shared visual primitives and assets

**Files:** Create `frontend/src/components/AppIcon.tsx`, `frontend/src/components/StudyArtwork.tsx`, `frontend/src/visual-refresh.css`, `frontend/public/images/study-desk.webp`, `frontend/public/images/study-sketch.webp`, `frontend/public/images/README.md`; modify `frontend/src/main.tsx` and base tokens in `frontend/src/styles.css`.

**Interfaces:** `AppIcon({name, className?})` renders an aria-hidden SVG; names: book, home, users, calendar, edit, arrow, check, logout, leaf, chart, lock, spark. `StudyArtwork({variant, className?})` renders decorative photo/sketch with empty alt and explicit dimensions; variant `photo | sketch`. Neither component adds interactive content or accessible labels.

- [x] Create original assets using built-in imagegen, optimize locally, and document prompts/provenance.
- [x] Add the primitives and shared CSS tokens, card/button/form/table polish, focus and reduced-motion rules; import after base stylesheet.
- [x] Verify assets exist and generated SVGs/images remain decorative; no CSS implementation-mirroring tests.

## Task 2: Student reporting experience

**Files:** Modify `frontend/src/student/{StudentLayout,TodayPage,DayList,TaskProgressList,ReportPage,ReportTaskFields,PinPage,SessionEndedPage,StudentNotFound}.tsx`; update `frontend/src/student/TodayPage.test.tsx`; visual rules in `frontend/src/visual-refresh.css`.

**Consumes:** Shared icon/artwork interfaces. **Produces:** Existing student routes with new visual hierarchy and primary current-day action.

- [x] Add failing TodayPage tests: named region `گزارش امروز` links to server-today report path; switches to edit for existing today report; absent when reporting is closed/future/no active plan.
- [x] Run `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm test -- src/student/TodayPage.test.tsx` and confirm new assertions fail.
- [x] Add photo greeting hero, server-date context, report action region, section icons, decorative task icons and compact sketch report introduction with explicit back link. Keep original h1/labels and all save/error behavior.
- [x] Add semantic styling to report fieldsets, note card, submission area, PIN and error/empty screens; preserve state handling. Apply role theme to entry pages outside StudentLayout too.
- [x] Run affected student tests: TodayPage, ReportPage, PinPage, StudentApp, reportForm, planView, studentErrors.

## Task 3: Counselor visual consistency

**Files:** Modify `frontend/src/app/Layout.tsx`, `frontend/src/auth/LoginPage.tsx`, `frontend/src/features/dashboard/DashboardPage.tsx`, `frontend/src/components/QueryState.tsx`, `frontend/src/visual-refresh.css`.

**Consumes:** Task 1 primitives and role tokens. **Produces:** Consistent counselor shell, login, dashboard heading, shared empty/error presentation; existing planning/review/student pages inherit common form/table/card polish.

- [x] Add navigation icons and brand mark with preserved route labels; clear current page and account area, responsive wrap on mobile.
- [x] Add restrained dashboard header and login illustration; common query state artwork only where it improves empty/error presentation without replacing messages or re-mounting children.
- [x] Run targeted auth/AppRoutes, dashboard and shared component tests. No tests for decorative CSS alone.

## Task 4: Verification and review

**Files:** Update this plan checklist; preserve captures and execution ledger in ignored `.superpowers/`.

- [x] Run frontend typecheck, build, changed-file Biome lint and the affected tests not already green since their last code change.
- [x] Show real student home/report and counselor login/dashboard views with synthetic fixture data in a local-only preview; do not alter production auth or add demo routes. Capture 360px and desktop views, inspect long text, empty/error and test-input layouts.
- [x] Check image fallback, asset sizes, color contrast, focus, links, reduced motion and horizontal overflow. Fix discovered regressions and rerun only relevant checks.
- [x] Fresh non-Astra reviewer checks the diff against spec and this plan. Address material issues and verify.
- [x] Commit reviewed frontend changes on `codex/frontend-visual-refresh`, leave unrelated `AGENTS.md` untouched, and report remaining limitations honestly.
