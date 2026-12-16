# Counselor report access implementation plan

Completed 2026-12-14 Tehran. Missing screens/links/default-name localization reproduced RED; 80 targeted API/route/UI tests and 57 related regressions passed in two scoped runs. Changed-source lint and production TypeScript/Vite build passed. Nginx-only release verified; backend/postgres container IDs stayed unchanged. See the deployment record for backup and image provenance.

Design: ../specs/2026-12-14-counselor-report-access-design.md

1. Reproduce missing counselor charts/setting entrances/header fallback with targeted UI and API tests. Preserve unrelated existing dirty work.
2. Add stats client/query key, owned-student charts page and dedicated reporting settings page. Reuse existing data/rendering and invalidation helpers. Wire routes and obvious entry buttons; show student name in plan title. Translate only default counselor placeholder.
3. Run only affected UI/API tests, changed-source lint and production build in `/opt/konkoor-work/counselor-reports-20261214`. Check responsive layout with fake data if practical. No backend changes/migrations.
4. Back up current frontend/source/image. Copy reviewed sources and checked dist, create nginx candidate from current runtime, recreate nginx only, verify public health and served chunks. Keep previous image and update deployment record.
