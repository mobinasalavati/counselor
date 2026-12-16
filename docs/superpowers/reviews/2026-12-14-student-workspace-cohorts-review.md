# Student workspace and cohort code review

Static review of the frontend working tree before the review fixes. Findings include scenarios for targeted regression tests. The release pass covers runtime behavior and mobile layout. [Approved design](../specs/2026-12-14-student-workspace-navigation-design.md) · [Implementation plan](../plans/2026-12-14-student-workspace-and-cohorts.md)

## P1 findings

### Report status stays stale at the deadline

Open Reports with settings expanded shortly before an open obligation is due. Leave the tab focused as the deadline passes. The waiver list and count stay on the earlier snapshot because neither Reports query schedules another read. The deadline bar can also keep yesterday’s policy after a pending change takes effect at Tehran midnight. Overview polls every minute, so it can show the previous state during the interval. Refresh at the transition supplied by the server and keep the form mounted. Use fake time and sequential status responses to cover pending through overdue and midnight policy activation. [Reports query](../../../frontend/src/features/students/StudentReportsSection.tsx#L24) · [Waiver list](../../../frontend/src/features/students/ReportingPolicySection.tsx#L10) · [Overview query](../../../frontend/src/features/students/StudentOverview.tsx#L13) · [Server transition](../../../backend/internal/accountability/service.go#L128) · [Existing client timer](../../../frontend/src/student/ReportingGate.tsx#L29)

### Overview omits the deadline and oldest unresolved date

Load Overview with today’s duty waived, submitted or overdue and two unresolved past dates. The current state and overdue count appear. The personal deadline only appears in the pending and reminder branches, and the oldest date never appears. Use the current duty’s deadline or the current policy fallback and display the earliest unresolved date due through today. Cover each current-day state and multiple past obligations in the overview fixture. [Overview report status](../../../frontend/src/features/students/StudentOverview.tsx#L18) · [Required overview facts](../specs/2026-12-14-student-workspace-navigation-design.md#L16)

### Overview reports a missing optional submission while evidence is loading

Load an active student with enforcement disabled and delay the weekly statistics and dashboard requests. The reporting status can arrive first. Overview says the student has yet to report, then says the report was recorded after the delayed response arrives. The same stale inference can recur across midnight when the policy query ticks and the cached week still uses yesterday’s anchor. Keep the state unresolved until a report read covers the server’s current date, and refresh the weekly summary when that date changes. Test with a deferred weekly response that contains a recorded report for today. [Report inference](../../../frontend/src/features/students/StudentOverview.tsx#L13) · [Optional report label](../../../frontend/src/features/students/StudentOverview.tsx#L32)

## P2 findings

### Dashboard actions lead to the overview

Open a dashboard card without a plan and click Create plan. Repeat with Settle reports or Follow up reports on a card with obligations. All three links open the new default Overview and require a second section change. Point those links to Plans or Reports with settings expanded. Assert the destination path and the expected visible form or section. [Create plan](../../../frontend/src/features/dashboard/DashboardCard.tsx#L100) · [Settle reports](../../../frontend/src/features/dashboard/DashboardCard.tsx#L123) · [Follow up reports](../../../frontend/src/features/dashboard/DashboardCard.tsx#L163)

### Overview asks for settlement after reports are settled

Load an ended plan with zero unsettled reports and `ready_to_close: true`. The overview still tells the counselor to settle required reports. Use the existing obligation data or matching dashboard card to show a settlement action only while obligations remain, and link it to Reports. A ready plan can link directly to the existing close workflow. Cover both an ended plan with an unsettled duty and an ended plan ready to close. [Ended-plan notice](../../../frontend/src/features/students/StudentOverview.tsx#L50) · [Server readiness](../../../backend/internal/analytics/dashboard.go#L115)

### A slow status read can replace a successful policy or waiver response

Serve the initial status, hold a subsequent GET response with that old status, then complete a policy write or waiver with the updated status. Releasing the old GET can replace the mutation result in the same cache entry. Adding scheduled reads increases overlap with writes. Cancel the pending query before publishing the mutation response or refetch through a strategy that supersedes the old read. Assert that the deadline or waiver count remains updated when the held GET is released. [Report status query](../../../frontend/src/features/students/StudentReportsSection.tsx#L24) · [Policy and waiver updates](../../../frontend/src/features/students/ReportingPolicySection.tsx#L23)

### Overview can pick an earlier issuance as the latest plan

Activate and cancel a future plan, then activate and finish a later-issued plan with an earlier end date. With no active plan, the first activated item in the response is the earlier issuance because the list is ordered by scheduled end date. Choose by `activated_at` for the fallback summary and keep the Plans history ordering. Test with two issued plans whose activation and range order disagree, plus an unissued draft. [Overview selection](../../../frontend/src/features/students/StudentOverview.tsx#L21) · [Plan history ordering](../../../backend/db/queries/plans.sql#L65)

### Empty and archived cohorts lose known counts

Filter a loaded dashboard or directory to zero matches. The summary shows zero students and calls the follow-up and overdue totals unknown. An archived directory with matches also omits the headcount. Keep zero for the known empty active cohort and count visible archived rows, while marking unavailable metrics from a failed dashboard read. Cover the empty result, an archived track filter and a dashboard request failure. [Aggregate](../../../frontend/src/features/students/cohort.ts#L42) · [Directory display](../../../frontend/src/features/students/StudentsPage.tsx#L70) · [Dashboard display](../../../frontend/src/features/dashboard/DashboardPage.tsx#L95)

### Switching away from historical reports can request another plan’s records

Open a historical plan with `?plan=` while a different plan is active. Switch to Subjects or Access before the active plan detail and reports have been cached. The hidden Reports panel still interprets the new section’s search parameters, falls back to the active plan and starts its detail and reports reads. Restrict those reads to the active Reports section. Assert that a tab change never starts report requests for the fallback plan. [Plan selection](../../../frontend/src/features/students/StudentReportsSection.tsx#L16) · [Daily record reads](../../../frontend/src/features/students/StudentReportsSection.tsx#L41) · [Persistent sections](../../../frontend/src/features/students/StudentPage.tsx#L55)

## Scope checked

- The workspace keys local state by student ID and keeps the one-time PIN dialog outside the section and query gates. The five canonical routes share the workspace for the same student and render the credential controls in Access. Report plan selection uses the owned student’s returned plan list, and the server scopes plan detail and reporting status to the counselor. [Workspace](../../../frontend/src/features/students/StudentPage.tsx#L29) · [Report selection](../../../frontend/src/features/students/StudentReportsSection.tsx#L25) · [Plan ownership](../../../backend/db/queries/plans.sql#L45) · [Reporting ownership](../../../backend/internal/accountability/service.go#L190)
- Cohort controls reuse the dashboard payload. Progress aggregation accepts finite completion for started active plans, and both progress sorts keep unknown values last. Track matching normalizes Arabic and Persian letter forms and spaces. [Cohort selection and aggregate](../../../frontend/src/features/students/cohort.ts#L5)

## Resolution and release

All three P1 and six P2 findings were accepted and addressed in one fix pass. The shared reporting-policy hook refreshes at the server transition and Tehran midnight; edited fields survive refreshes, and mutation responses supersede old reads. Overview now keeps the deadline and oldest overdue date visible, waits for evidence about optional reports, chooses the latest activation and offers settlement only when needed. Dashboard actions lead to their relevant sections. Empty observed cohorts show known zeros, archived lists show their filtered count, and hidden report panels cannot start fallback-plan reads.

The fix pass passed 153 tests across 15 affected files, changed-source lint and the production TypeScript/Vite build on the server. These include fake-time deadline crossing, stale-query cancellation, dirty policy rollover, delayed optional evidence and hidden-panel reads. The checked build was inspected with fabricated data at 390px mobile and 1440px desktop widths, then published as a frontend-only update. Public health returned HTTP 200; backend and PostgreSQL container IDs stayed unchanged. No second review pass or full project suite was run.
