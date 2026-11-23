# Counselor Visual Refinement Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [x]`) syntax for tracking.

**Goal:** Complete the approved visual direction in the counselor experience with a deliberate dashboard, readable student cards, a welcoming login and consistent student-list heading.

**Architecture:** Extend the approved visual-refresh design, reusing the existing photo, marker illustration and decorative icons. Preserve all routes, API data, status formulas, query handling and auth behavior. This is visual refinement; do not add summary calculations, filters or new product flows.

**Tech Stack:** Existing React/TypeScript/CSS, Vitest/Testing Library, Docker Compose.

**Spec:** `docs/superpowers/specs/2026-11-23-frontend-visual-refresh-design.md`; user follow-up explicitly requests work on the counselor page after the student redesign and production deployment.

## Global Constraints

- Maintain Persian RTL and Vazirmatn; counselor deep blue with restrained coral details and hand-drawn artwork.
- Reuse locally hosted original WebP assets; no new dependencies or backend changes.
- Preserve one h1, visible form labels, status text, date helpers, exact API metrics and all available navigation.
- Run only affected tests; pure styling is verified visually, without tests that mirror CSS.

## Review Focus

- All four plan states remain distinguishable; no-plan cards do not invent percentages (existing DashboardPage/cardView tests).
- Long Persian names and missing profile fields wrap within cards and header (visual 360px and desktop).
- Login remains usable on mobile and with validation/pending errors (existing LoginPage tests, visual review).
- Larger decorative dashboard/login sections cannot hide actions behind imagery or introduce horizontal overflow (visual review).
- Counselor-only styling does not change student layout, status meaning or pressed-button contrast (scoped CSS review).

### Task 1: Complete counselor presentation

**Files:** Modify `frontend/src/features/dashboard/DashboardPage.tsx`, `DashboardCard.tsx`, `frontend/src/auth/LoginPage.tsx`, `frontend/src/features/students/StudentsPage.tsx`, `frontend/src/app/Layout.tsx`; create `frontend/src/counselor.css`; import it in `frontend/src/main.tsx`.

**Interfaces:** Consume existing `AppIcon` and `StudyArtwork`, existing dashboard data and auth. All existing component props/routes remain unchanged; card grouping is semantic only.

- [x] Build compact illustrated dashboard banner with existing new-student route and section/date heading; group existing status explanation into a readable guide.
- [x] Give student cards a name/initial identity block, distinct API status accent, readable metric area and clear existing plan action; preserve no-plan/future/finished/running states and all copy.
- [x] Create responsive counselor login layout with editorial photo aside and unchanged form; reuse small marker illustration and apply stronger hierarchy to counselor/student-list headers.
- [x] Add narrowly scoped CSS, with mobile stacking, long-name wrapping, contrast-safe buttons and no change to student appearance.

### Task 2: Verify, review and deploy

- [x] Run affected DashboardPage, cardView, LoginPage, StudentsPage and AppRoutes tests; TypeScript/build and changed-file Biome lint.
- [x] Verify real build using existing local-only fixture preview at 360px and desktop; inspect counselor dashboard/login/list headings, save viewport captures, and check overflow.
- [x] Request one fresh non-Astra code review; fix material findings and rerun owning checks only.
- [x] Commit source, keep a rollback image, rebuild only production nginx and deploy with `--no-deps --wait` under the user's standing authorization to update the main server.
- [x] Verify production health, frontend asset hash and visible login page; provide preview links and screenshot without exposing student data.
