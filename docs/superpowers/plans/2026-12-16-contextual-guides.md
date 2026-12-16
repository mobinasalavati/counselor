# Contextual guides and compact report journey Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Deliver the approved counselor/student start guides and compact, factual report journey on the main server.
**Architecture:** Frontend-only components consume existing queries and authenticated query-cache session state. Inline help never blocks a form. Existing APIs remain authoritative.
**Tech Stack:** React, TypeScript, React Query, Vitest, existing CSS and Jalali helpers.
**Spec:** docs/superpowers/specs/2026-12-16-contextual-guides-design.md

## Global Constraints
- Main-server Docker only; laptop Docker stays off. No test-data recreation/deletion.
- Preserve existing dirty work, Persian RTL, calendar direction, numeric-entry fix and revision-bound feedback.
- No browser auth/identity persistence; dismissal is session-only and replayable.
- No new dependency, migration, endpoint, counselor message or fake engagement.
- Native implementation is authorized by «پیاده سازی کن» / «ادامه بده»; no extra handoff approval, merge or push.

## Review Focus
- Shared-browser logout/login must reset guide dismissal without leaking identity.
- Stats/policy errors or week mismatches must not imply a missing/late report.
- Archived student and pending future policy must have truthful checklist states.
- Goal edits across week rollover must not submit previous week's selection.
- Genuine feedback must retain its older-report-revision notice and never write on read.

### Task 1: Inline guide and real checklist
Files: create components/StepGuide.tsx + tests, features/students/StudentSetupGuide.tsx; modify dashboard/DashboardPage.tsx, students/StudentOverview.tsx.
Interfaces: StepGuide({id,title,steps:[{id,title,body,to?,done?}],autoShow}); dismissal uses QueryClient ['ui-guide',id], never web storage. StudentSetupGuide consumes StudentDetail, loaded plans, loaded reporting policy.
- [ ] Test skip/replay/back/next, completion, query-cache clearing and no browser storage; observe RED on server.
- [ ] Implement accessible inline steps and action links, actual completion flags and error-safe auto-show.
- [ ] Run affected guide/dashboard/workspace tests, fix regressions.

### Task 2: First-report guide
Files: create student/FirstReportGuide.tsx; modify student/ReportPage.tsx, student/ObligationReport.tsx.
Interfaces: FirstReportGuide({first:boolean,nightly?:boolean}) uses shared StepGuide. Normal first derives successful report-list query; recovery derives status/motivation history, not device date.
- [ ] Test first-report navigation, skip/replay and continued form access; observe RED.
- [ ] Integrate guide outside form (no nested forms), retain honest no-study and confirmation behavior.
- [ ] Run affected ReportPage, ReportingGate and numeric field tests.

### Task 3: Compact motivation/week strip and action priority
Files: create student/ReportingWeek.tsx + tests; modify MotivationPanel.tsx, TodayPage.tsx, styles.css, Motivation.test.tsx and TodayPage.test.tsx.
Interfaces: ReportingWeek({start,today}) consumes authoritative ReportingStatusContext + weekly getMyStats, requires matching dates; no new API. Today action uses existing reportableDays/reportFor, actual duty and StudentReportFeedback.
- [ ] Test compact disclosures, first goal/week rollover, seven-day factual states, stats failure, feedback placement and today action before motivation; observe RED.
- [ ] Implement week strip, compact panel, keyed week goal form, deadline/action priority and genuine latest report feedback.
- [ ] Run affected motivation/today/stats/guide/report tests, lint changed files and production build.

### Task 4: Review, visual check and deploy
- [ ] Fresh-context non-Astra whole-change review required by executing-plans; fix important findings with relevant tests.
- [ ] Check compiled synthetic views on 390px mobile and desktop: empty/new counselor, partial checklist, first normal/recovery report, week statuses, error state and actual feedback.
- [ ] Snapshot production, backup, publish explicit source manifest and nginx-only image. Verify health, asset hashes, unchanged backend/database IDs and empty student tables. Remove only task-owned test tools. Record deployment and report result in Persian.
