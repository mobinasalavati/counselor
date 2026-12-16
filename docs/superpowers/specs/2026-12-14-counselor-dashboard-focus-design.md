# Counselor dashboard focus

Status: approved for implementation by the user after independent design review, 2026-12-14 Tehran. User explicitly prefers keeping the existing detailed performance cards shown in the attachment.

## Intent

Keep the dashboard useful for reviewing every student's performance while removing duplicated search and list-management controls. The Students page becomes the single place for search, track filtering, follow-up filtering and manual sorting.

## Approaches

- Compact student rows below the overview: shorter page, but hides performance information the user values. Rejected by the user's preference for the attached card.
- Existing detailed cards below an overall summary: retains immediate visibility of progress, expected progress, reporting adherence and program status. This is the selected direction; the remaining details below are proposals for approval.

## Proposed behavior

- Dashboard keeps all existing detailed student cards and their program/report links. Do not redesign or strip their contents.
- Remove dashboard search, track/status selectors and manual sorting. Keep those features on Students, including their URL-backed state.
- The summary always covers all active owned students. Show total students, students needing follow-up, students with overdue reports, and ended active plans awaiting action. Count people separately from overdue report days and label unavailable data as unknown.
- Make each summary item an entrance to the corresponding filtered Students list. The Students page must actually support each linked filter, including ended active plans, with the same definitions as the summary.
- Fixed card order following the accepted review: overdue reports, then ended active plans, then other red plans, then the rest. Each person belongs to the first applicable group, with Persian name/ID order within a group. This is a work queue, not an academic ranking. All students remain visible.
- Add one clear link to the complete Students management page. Preserve existing empty/error states and mobile card layout.
- Old dashboard filter query parameters must not silently filter its cards or global totals after controls disappear. Search/filter/sort are meaningful on Students only.

## Constraints and scope

Reuse existing counselor-owned dashboard/student payloads, reporting counts, status colors and plan dates. Do not change academic calculations, reporting deadlines, access permissions, card reporting labels or student data. No SMS or new analytics chart is included. Unknown reports and plans that have not started must retain their existing semantics.

After design approval, write an implementation plan, run only relevant checks and deploy to the main server under the existing authorization. Laptop Docker remains off. Implementation may settle component boundaries and responsive spacing while preserving the existing card design.

## Accepted review details

Use the same predicates and server `today` for summary counts and Students filters. `ended_plan` means an active plan with `today > end_date`, including both ready-to-close and unsettled plans; the final plan day is excluded. `overdue` counts people with positive overdue_reports, not the sum of overdue days. Categories can overlap. Summary destinations start clean at `/students`, `/students?status=attention`, `/students?status=overdue`, and `/students?status=ended_plan`.

Missing fields/analytics rows remain unknown, with known coverage shown for partial counts. A dependent filter waits for analytics and distinguishes incomplete/error results from a verified empty result. Cached data remains visible on refetch errors with a retry notice. Ordinary student search and name/newest sorting remain usable when metrics fail. Dashboard filter query keys `q`, `track`, `status`, `sort` are removed with history replacement, retaining unrelated keys. Student table plan/report/ended-state actions link directly to the same workflows as the cards. The auxiliary student-list request on the dashboard remains solely for PIN badges and does not gate its authoritative dashboard totals.
