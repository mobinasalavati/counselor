# Counselor report access and visible deadline settings

Status: implemented and verified on the main server, 2026-12-14 Tehran.

User goal: the counselor should see the same daily/weekly/monthly study charts the student sees, and find the last-report deadline directly from the student's plan. Preserve the header position for the counselor's real name.

- Reuse `StudyStatsView` and `ScalePicker` with the existing owned-student `/students/:id/stats` endpoint. Add `/students/:studentId/progress`; URL scale/date and archived read access follow existing contracts.
- Add `/students/:studentId/reporting` with the existing `ReportingPolicySection`, student name and clear explanation. This is a dedicated entrance to existing settings, with unchanged prospective policy rules.
- Put visible links for charts, deadline settings and daily report entries at the top of the plan, and charts/deadline links above student details. Use the student name in the plan heading.
- Keep the counselor name in the header. Translate only the default literal `Counselor` to `مشاور`; actual stored names continue to display. No invented name or account/profile mutation.
- The previously unfinished progress test refers to a separate weekly-report route that is outside this request; replace that expectation with the dedicated deadline link. No PDF/print/export feature is added.
- Frontend only. Use isolated tests/builds on the main server, back up and recreate nginx only; do not restart the backend, edit real reporting settings or start laptop Docker.
