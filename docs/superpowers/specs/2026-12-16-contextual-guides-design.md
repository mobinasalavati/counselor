# Contextual start guides and compact report journey

Approved scope: the user requested implementation of the five recommendations in the preceding conversation. Existing server-only deployment authorization applies; do not recreate test students or erase any data again.

## Approach
Use brief, inline, dismissible contextual guides and a real-data checklist, rather than a compulsory full-screen tour. Reuse existing React Query/API data and the existing revision-bound counselor feedback components. Keep the report form fully usable while a guide is visible. No new dependency, API endpoint, migration, authentication storage or messaging.

## Counselor
Dashboard help introduces four steps: create student, add subjects, issue plan, enable deadline. With no students it opens automatically; existing counselors can replay it. The student's overview displays a checklist with actual subject, issued-plan and reporting-policy completion, including pending enabled policies. Each step links to the relevant existing section. Archived students do not get an automatic setup prompt. Loading/errors are not completion or absence evidence.

## Student
A three-step first-report guide covers amount/test counts, hours/minutes and final submission (draft is not submission). The nightly/recovery version also explains truthful no-study/unassigned options and late finalization. Guide can be skipped, navigated backward/forward and replayed. Automatic first-use is proven with the sole issued plan's complete report history via existing archive APIs; a short recent list is insufficient. While recovery blocks those APIs, the guide remains available through its replay button. Completion naturally removes automatic prompting. Dismissal is held only in the current authenticated QueryClient session, reset on logout, with no identity/tokens/PIN in browser storage. Help remains available after dismissal and completion.

## Report journey
Today's report action/deadline and real counselor feedback appear before the compact motivation panel; avoid duplicate today CTAs. Keep future plan/no plan/error/closed states. Compact panel shows one factual goal line/progress and seven Saturday–Friday dates from the server current week. The status context is authoritative for deadline states; weekly stats supply recorded/no-plan days for other plans. Never infer late, missing required report or an exemption merely from absent data. A closed plan's unavailable timing evidence is shown as recorded/unknown, not on-time. Future, pending, overdue, late, waived, on-time and ordinary recorded days have text alternatives as well as color/glyph. If data dates disagree, show unavailable rather than stale week facts.

Points, badges, records, weekly summaries, editable goal and calculation help live under «بیشتر ببین». Preserve their validation and math, distinguish this/next week, reset local goal selection on week rollover. Reuse StudentReportFeedback for today's/latest actually submitted report, and keep the older-revision notice. Never fabricate a counselor view/reaction or send a review on render.

## Delivery
Preserve dirty repository and production fixes. Make isolated server frontend snapshot + explicit overlay. Run only affected tests, lint changed files, production build, synthetic browser checks at mobile/desktop. Fresh-context non-Astra final review; fix meaningful findings, backup and recreate nginx only, verify served assets and health; keep backend/database IDs unchanged and leave all test data empty.
