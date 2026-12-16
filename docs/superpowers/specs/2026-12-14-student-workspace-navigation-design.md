# Student workspace navigation — proposed design

Status: user approved the five-section layout and requested track filtering, sorting and a cohort overview, 2026-12-14 Tehran. Implementation authorized on the main server as in previous turns.

## Goal

The counselor's student page should show the student's current situation quickly and provide separate places for routine management. The current page stacks profile, report policy, plans, subjects, credentials and archive controls; the new chart/deadline entrances add useful access but do not solve that page structure.

## Structure

A persistent student header displays the full name, track/grade and active/archived account status. Five navigation items, ordered by everyday use: **نمای کلی، برنامه‌ها، گزارش‌ها، درس‌ها، دسترسی دانش‌آموز**. Opening a student defaults to the overview. Each section retains its own URL so refresh, browser Back and shared internal links keep the selected section. Mobile navigation stays readable and supports horizontal scrolling where necessary.

### Overview

- Compact profile facts and an edit action.
- Today's report state, personal Tehran deadline and the oldest unresolved day/count when applicable. Distinguish submitted, still within deadline, overdue, waived, no obligation and disabled enforcement. Never call an unexpired report late.
- Active plan summary with its Jalali range, progress and an open-plan action. Without an active plan, show the latest previously activated plan accurately labelled, or a clear create-plan state. Drafts are labelled separately from issued plans.
- A small weekly summary: reported days and known study time. Unknown time remains unknown; do not invent progress/trend scores.
- An actionable notice only when needed, such as overdue reports or an ended plan awaiting settlement, linking directly to the relevant section.

### Plans

Current, draft and historical plans, with the existing create/edit/approve/close workflow. Overview contains only a summary of these records.

### Reports

Keep the existing complete day/week/month charts and daily report details. At the very top show **مهلت گزارش: ۲۳:۰۰ — تغییر مهلت** (or disabled/current-plus-pending status), so the deadline is visible without scrolling past charts. Editing opens the existing policy form within this section. Include overdue day selection and reasoned waivers here. Old direct chart/settings links should continue to work or redirect into this section.

### Subjects

Subject list, adding, editing and archiving subjects, preserving existing task/report safeguards.

### Student access

Private access link, copy link and PIN/link-management actions. Preserve the one-time secret dialog above section/query gates so a response cannot disappear during navigation. No credentials in overview cards or URLs.

## Management and constraints

Place archiving in a student-management menu with the existing explanation and confirmation, rather than in the everyday overview flow. Maintain the current archive/settlement and ownership rules. This is information architecture and presentation work; reporting deadlines, late-submission finalization, statistics formulas and server authorization do not change.

Reuse the existing sections and chart components. Avoid losing unsaved form values on section changes; preserve drafts or ask before discarding an edited form. Future implementation/test/build/deployment stays server-only as already authorized, after this proposed layout is settled.

## Cohort overview requested with approval

Both the student directory and dashboard support URL-backed track filtering, name search, follow-up status filtering and sorting. Track choices derive from owned students' stored tracks, with whitespace and Persian/Arabic letter normalization. Sort by name, overdue days, progress (ascending/descending), follow-up urgency, and creation date where the student list provides it. Unknown metrics sort after known metrics in either direction.

Show a compact summary for exactly the visible cohort: headcount, students needing follow-up, overdue obligations and mean completion for active plans that have started. The mean is a descriptive average of current plans, not a ranking or a new academic score. No-plan/not-started/unknown values do not become 0%. Use existing server dashboard numbers and colors; do not reconstruct analytics formulas on the client or create per-student fetch loops. If overview data is unavailable, keep the directory usable and mark metrics unavailable; archive view has no fabricated live metrics.

Keep all existing ownership, reporting deadlines, waiver, late-finalization and archive rules. Initial delivery can use the existing student, dashboard, stats, plan and report endpoints, with no database migration. A fresh-context final review and targeted checks precede the frontend-only production release.
