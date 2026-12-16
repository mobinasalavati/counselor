# Counselor spotlight Implementation Plan
> **For agentic workers:** REQUIRED SUB-SKILL: use executing-plans, native execution with one fresh final reviewer.
**Goal:** Replace counselor inline cards with the approved anchored manual tour.
**Architecture:** CounselorSpotlight portal, exact data-tour targets, four surrounding pointer-blocking panes, original target interaction, session query-cache flags, scoped route lifecycle and modal priority. Student StepGuide unchanged.
**Spec:** docs/superpowers/specs/2026-12-16-counselor-spotlight-tour-design.md and linked review.
**Tech:** existing React/TypeScript/Query/Vitest; no dependencies/backend changes.
## Constraints / review focus
Manual next never navigates/writes; no automatic student choice; hidden mounted panels close tours; PIN/modal priority; inert/focus cleanup; mobile positioning and target disappearance; laptop Docker off, nginx-only main-server deploy with backup. Preserve dirty baseline, no commit/push.
### Task 1
- [x] RED tests for manual next/target click/dismissal/modal/missing target/route/inert cleanup.
- [x] Implement components/CounselorSpotlight.tsx and positioning helper, scoped styles.
### Task 2
- [x] Replace dashboard/StudentSetupGuide usage; add exact landmarks in Layout, DashboardSummary, StudentPage and reports settings; preserve student guide.
- [x] Update affected expectations and run relevant guide/dashboard/workspace/report settings tests.
### Task 3
- [x] Fresh independent non-Astra final review, resolve important findings, targeted tests/lint/build and real responsive synthetic browser checks.
- [x] Isolated server snapshot and explicit overlay; backup, nginx-only deploy, verify assets/health/unchanged backend and database.
