# Student workspace and cohort overview

Spec: ../specs/2026-12-14-student-workspace-navigation-design.md (approved).

1. Write and observe failing tests for five-section navigation, draft/one-time-PIN preservation, combined reports/deadline access and cohort filters/sorts/unknown metrics.
2. Extract profile and persistent student shell; implement URL sections and retain visited panel state. Keep archive confirmation and the one-time secret dialog above panel gates. Preserve legacy progress/reporting entry links.
3. Build overview from existing cached student/dashboard/stats/policy/plan reads; show accurate current-day report states and active/latest-issued plan. Combine charts, policy controls and selected-plan daily entries in reports.
4. Add shared directory controls and pure cohort selection/sorting/summary helpers. Integrate both student table and dashboard, retaining existing error/empty/archive behavior and server numeric/color truth.
5. Run only affected tests and changed-source lint/type/build in an isolated workspace on the main server. No laptop Docker or real student mutations. Inspect responsive UI with fake data where practical.
6. Dispatch one fresh-context non-Astra review as required by executing-plans; triage findings, reproduce consequential issues before fixes, and rerun affected checks.
7. Back up frontend/source/image and database, release checked frontend runtime only, verify routes/served assets/public health and unchanged backend/postgres container IDs; clean only this task's temporary tools and document evidence.
