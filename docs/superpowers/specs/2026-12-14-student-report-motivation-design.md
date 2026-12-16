# Student report motivation — integrated proposal

Status: approved for implementation by the user on 2026-12-15 Tehran, including the independent max-effort review recommendations. All seven selected outcomes are in scope.

## Intent and success

Make truthful nightly reporting easier and useful to the student, while reducing counselor follow-up. Deliver all seven outcomes: incremental daytime drafts, immediate personal summary, a personal weekly goal, genuine quick counselor feedback, private points/badges, comparison with the student's own previous weeks, and an explicit connection between reports and program adjustments.

Success is more required reports submitted on time and fewer students needing counselor follow-up. Do not promise that points guarantee attendance or that the app can prove self-reported study. Evaluate changes using actual on-time/due counts, distinct overdue students and counselor actions; do not fabricate a baseline or causal attribution.

## Existing system and constraints

The app already has counselor-set deadlines, in-panel reminders, server-enforced overdue recovery, settlement guards, honest no-study/unassigned report types, day/week/month statistics and counselor charts. Current ReportDraftProvider only keeps draft fields in memory for the current tab; it is not durable. There are no persistent review receipts, points, badges or program-adjustment explanations yet.

Preserve existing ownership, Tehran server time, ISO API dates/Jalali display, deadline/late-report finalization, task/report revision checks and one-time PIN protections. Counselor performance cards and dashboard design remain unchanged. A draft is never a submitted report and never clears an obligation. Submission volume or high claimed study hours must not earn extra points.

## Approaches

- Seven independent controls/features: easier to release individually, but duplicate report state and weaken the connection between submission, feedback and goals.
- One integrated flow on the existing reporting system: drafts lead to explicit final submission; successful final submission leads to evidence-based summaries and motivation; genuine counselor actions supply feedback and program context. Recommended designer choice, because it reuses one source of truth and matches the user's selection of all seven outcomes. Implementation may be sequenced internally, but none of the seven is silently removed from scope.

## 1. Incremental daytime drafts

Use the existing task/time fields and no-study choices. Students can update them after each study period, return later, then explicitly review and submit at night. Add authenticated server drafts scoped by student + plan + report date; a successfully saved draft survives closing the browser or switching devices. Retain local in-memory edits during pending writes; no secrets or report drafts in permanent local storage.

Autosave after approximately 3 seconds of inactivity and on field blur. Show pending, saved and failed/offline states accurately; only a server acknowledgment means saved. Do not claim offline durability. Initial entry restores the newest server draft. Revisions prevent two tabs/devices silently overwriting each other: show a conflict and preserve unsaved local values while the student chooses which version to continue. Reuse current task-revision review when assignments change. Counselor editing must not silently discard or remap draft task values.

Drafts remain private to the student and system ownership checks; counselor daily reports and adherence see finalized reports only. Drafts never auto-submit at a deadline or on logout. Clear accepted drafts after successful submission without erasing unrelated dates; a saved final report supersedes an older draft on reopen. Existing overdue recovery still accepts late completion under its current confirmation/finalization rules. Logout clears in-memory sensitive state.

## 2. Immediate useful submission summary

After server-confirmed submission, retain the existing receipt and show a compact factual summary of that date: known study time, recorded work, and known subject distribution, plus the current week's recorded/on-time facts when available. Treat missing historical/unassigned time as unknown. Keep current final-submission validation: every new task entry still requires its minutes; incomplete draft fields may be saved but cannot bypass required final fields. For no-study/unassigned reports use an appropriate honest receipt; do not manufacture study totals, achievement claims or counselor reactions. Delayed summary requests cannot turn a successful submission into a failure or encourage duplicate writes.

## 3. Personal weekly goal

Weeks are Saturday–Friday in Tehran. The goal measures required reports submitted before their actual obligation deadline. Each student's day is counted once across plan replacements. Only required, non-cancelled, non-waived days with known ledger obligations are eligible; future eligible days in the issued program can contribute to the planned target, but only due days enter completed-week comparisons.

Proposed default target: min(5, eligible scheduled days in the week). The student may choose 1 through that eligible total; the goal is a personal motivational target and does not remove obligations on other days. With no eligible days, show no target rather than 0% failure. A goal set before the week's first due obligation applies this week; after that, student changes apply next week. A student newly joining midweek gets a default target for the remaining eligible days and can adjust it before their first due deadline.

During an ongoing week, real policy/plan/waiver changes may reduce available eligible days, so cap the target at the new eligible total and explain the adjustment. Do not claim improved behavior because the denominator changed. At Saturday 00:00 Tehran, freeze a completed week's motivational result, eligible denominator, target and award entitlement based on events effective by that boundary. Label it as the result at week close. Reconcile this snapshot idempotently if a job/read is delayed; the background job is not the authority for the boundary.

A later reasoned waiver still resolves the actual obligation and updates ordinary report/ledger views. It adds an explanatory correction note to the completed motivation week rather than rewriting its closing snapshot; it cannot mint an old weekly badge or point or restore a past earned/best streak. Current-week goals/streak eligibility respect waivers made within the current week. A future eligible sequence can start again after a missed day; all previously earned achievements remain. Designer choice: deadline goals/points/badges require the existing reporting policy to be enabled; drafts, summaries and genuine counselor feedback remain useful when enforcement is off. Legacy optional reports do not acquire invented historical deadlines.

## 4. Genuine quick counselor feedback

In the counselor Reports section, add an explicit review action per finalized daily report, with short presets such as “گزارشت را دیدم”، “ادامه بده” and “دربارهٔ این روز صحبت می‌کنیم”, plus an optional brief custom message. Each action records the owning counselor, time and report revision. The student sees the actual feedback in their report; there is no automated impersonation of the counselor.

Opening a page does not mark it reviewed. Reports need no counselor approval for obligation settlement, points or ordinary program progression. If a report changes before the existing editing cutoff, feedback remains attributed to its reviewed revision and is labelled as applying to the previous version until the counselor explicitly reviews again. Increment the revision for actual content edits through both obligation and optional/legacy writers; preserve the revision on identical retries. The counselor can revise their message with an edit timestamp. Repeated clicks/retries must not duplicate the action or notify repeatedly. No new expectation to review every report daily is created; actual review remains visible when performed.

## 5. Private points and badges

Proposed simple rule: one “consistency point” for the first valid on-time required report for a student/date after feature enrollment. A truthful no-study or unassigned report qualifies under the same validity rules. Late reports still settle the obligation and get a factual receipt; they do not receive an on-time point. Editing, retrying, replacement plans and multiple tabs cannot award twice. Server receipt/deadline data is authoritative; the client never awards itself points.

First-release badges: first on-time required report; three consecutive eligible days submitted on time; first fully on-time completed week containing at least three eligible due days. Non-obligation, waived and cancelled days do not break an eligible-day sequence. A missed eligible day ends the current sequence while the best sequence, earned points and past badges remain. There is no global leaderboard, public comparison, financial reward or loss of essential educational access for a low score.

No retroactive point backfill at launch. Store an enrollment/start timestamp per student: existing eligible active students enroll at the release boundary, and future participants when they first become eligible. A reward requires its qualifying submission/due period to be after enrollment; a historical report received before that timestamp does not become newly rewardable. Existing reports/history remain accurate; earlier performance can be described as history without granting new rewards. Each award has an idempotent source and deterministic rule version. Plan shortening, cancellation and policy changes must obey existing settlement protections and cannot be used to farm new points. Product code cannot verify honesty or infer dishonesty from low hours.

## 6. Compare with the student's own history

Show this week's known on-time/due fraction and the corresponding closing snapshot for the previous completed week when both exist, including any later-waiver correction note. Distinguish the ongoing week from a completed week; do not call a smaller partial-week count a regression. Always retain denominators, waived exclusions and unknown labels. Historical absence of policy/ledger data means unavailable, never zero. Compare adherence independently of study amount; no rank against classmates. A missed day keeps earlier success visible and offers an honest path back through existing recovery.

## 7. Show how reporting informs the program

When preparing or editing a program, let the counselor optionally add a short “توضیح مشاور دربارهٔ برنامه” linking a change to observed reports, for example adjusting physics workload. This is a new optional counselor-authored field attached to the plan, visible in the student's program and counselor plan view. No report linkage or analysis is fabricated automatically, and no AI service is needed. Empty means no explanation shown. Preserve author/edit attribution. Do not block activation or require an explanation for every change.

## Product boundaries and proposal ownership

All seven outcomes are selected by the user. Goal defaults, point/badge rules, draft persistence/conflict behavior, eligibility and optional feedback semantics are designer choices proposed for approval. Reuse existing forms/charts rather than create a second report entry. Keep report entry and summaries accessible in existing Student program/report areas; the exact visual composition will be designed using the existing RTL style without changing educational metric meanings.

In-panel feedback only. SMS remains a future feature as previously agreed; no external messages, parent contact, push notifications, financial incentives or public rankings. Do not add daily counselor approval work, a new AI dependency or an endless stream of celebratory popups. Essential reporting/recovery remains usable if motivation summaries temporarily fail.

## Implementation consequences and acceptance boundary

This is a multi-part project, not a text-only frontend change: authenticated server drafts, review/explanation state and award tracking need additive migrations and APIs. Derivations must share the reporting ledger, and writers must respect existing lock/revision conventions. Counts/rewards update from committed report state, through transactional or recoverable idempotent processing; an unavailable award subsystem never loses an otherwise accepted report. Reads can reconcile missing derived awards from committed sources after enrollment without double-awarding. Student and counselor endpoints must enforce ownership and never expose credentials or other students' drafts/feedback.

Acceptance must cover draft reload/conflict/task changes, exact deadline crossing and late recovery, duplicate awards and submission retries, honest no-study, partial/missing time, short/changed/waived weeks, old optional reports, midnight/week rollover, revision-bound feedback and unauthorized reads/writes. Run only affected tests. After approval, write the implementation plan before product changes; tests/build and eventual deployment remain on the main server with private backups and compatible rollback, never laptop Docker. A browser preview should use fabricated data only.

## Builder-check resolutions

A fresh independent builder check raised two material questions. Both are resolved above as explicit designer proposals for user approval: completed motivational weeks keep their closing snapshots with correction notes for later waivers; missing time is a historical/summary concern and does not relax required minutes in new final task reports. The existing legacy report writer's revision behavior must be updated for genuine content edits so feedback cannot silently refer to a changed report. No remaining implementation-blocking user question was identified beyond approving these proposed rules and the integrated design.

## Accepted independent review refinements

Read obligations across all issued plans, not the active-plan status projection. For motivation, group eligible obligations by student/date: one eligible day and at most one point. First qualifying on-time submission wins; actual obligations still control counselor settlement independently. Goal progress includes today's accepted on-time report immediately; comparison fractions first restrict to obligations whose deadlines have passed, then deduplicate dates. Reconstruct closed weeks after serializing against participating student writers, using committed first-submission and waiver times.

Keep separate draft, task and base-report revisions. A new draft editing an already submitted but still editable report must survive reload; only a draft based on an older final-report revision is superseded. Late save responses cannot replace newer local text or recreate consumed drafts. Open overdue recovery drafts do not expire; detached/waived/no-longer-editable drafts are private read-only for seven days. Both conflict versions remain available for explicit choice.

Review writes check expected report revision atomically, and student feedback remains visible alongside the same report in current and historical views. Program explanations capture a content revision/hash under the plan lock; draft explanations publish only with successful approval, while explanations for earlier content are labelled/hide appropriately after changes. Submission summaries use the accepted receipt and never infer zero from missing historical time. No new validation relaxation, real counselor approval requirement, SMS or AI dependency.
