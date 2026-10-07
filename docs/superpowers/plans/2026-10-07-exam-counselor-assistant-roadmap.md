# Exam Counselor Assistant Implementation Roadmap

> phased-delivery: stage=roadmap source_spec=docs/superpowers/specs/2026-10-07-exam-counselor-assistant-design-v2.md

This is a coarse, high-level roadmap. A detailed task-level plan for each phase is generated separately, just before that phase begins.

### Phase 1 — Project Foundation
Milestone: A containerized development environment runs the backend, database, and frontend shell end to end, with a health check and automated test tooling in place.

### Phase 2 — Data Model and Integrity
Milestone: The full database schema is created through versioned migrations, with every integrity rule enforced by the database itself and proven by tests that deliberately violate each one.

### Phase 3 — Authentication and Access Security
Milestone: Counselors and students can sign in securely with session-based access, and the student PIN protections, rate limits, and ownership-scoped authorization are all enforced and tested. Carry-over from Phase 1 review: before any `c.ClientIP()`-based rate limiting or lockout, configure Gin trusted proxies (`SetTrustedProxies`, e.g. a `TRUSTED_PROXIES` setting) so a client-supplied `X-Forwarded-For` cannot spoof the IP.

### Phase 4 — Students, Subjects, and Plan Lifecycle
Milestone: A counselor can create students and their subjects, build plans with tasks in batches, and move plans through approve, cancel, and delete under the spec's state rules.

### Phase 5 — Student Daily Reporting
Milestone: A student can view their active plan and submit or correct daily reports, including limited backfill, with correct Tehran-time handling and no double counting.

### Phase 6 — Deterministic Analytics and Dashboard
Milestone: All progress, score, adherence, trend, priority, and status-color calculations are implemented and verified against the spec's edge cases, and plan completion produces a stored numeric analysis plus the counselor dashboard data.

### Phase 7 — Counselor Web App
Milestone: The counselor can run the entire manage-and-review workflow in a Persian, right-to-left interface with Jalali dates, using the dashboard, plan editor, and analysis views.

### Phase 8 — Student Web App
Milestone: A student can open their private link, enter their PIN, see their current plan with progress, and file daily reports from a simple mobile-friendly interface. Carry-over from Phase 1 review: nginx currently proxies every `/s/` request to the backend, which has no such routes, so `GET /s/<token>` returns a JSON 404 today. Decide the routing here (preferred: nginx serves the SPA for `GET /s/<token>` and proxies only the PIN-verify/logout POSTs to the backend, with `Referrer-Policy: no-referrer` on the SPA response too), and keep `/s/` out of nginx access logs.

### Phase 9 — LLM Integration
Milestone: Qualitative analysis notes, next-plan drafts, and Copy Message are generated through the AI provider with bounded outputs, usage tracking, and graceful fallback when the service is unavailable. This phase is ordered late because it depends on the open VPS location and AI provider decision (spec §8-8). Carry-over from Phase 1 review: nginx returns its own HTML 502/504 page for `/api/` when the backend is down or times out (120s on `/api/v1/plans/`); add an `error_page` that returns the JSON error envelope so clients always get `{error:{code,message,details}}`.

### Phase 10 — Production Deployment and Launch Readiness
Milestone: The system is deployed on the chosen VPS with TLS, structured logging, and tested off-site nightly backups, and a full end-to-end smoke test passes so the counselor can begin real weekly use. Carry-over from Phase 1 review: add TLS plus HSTS, CSP, `X-Content-Type-Options` and frame-ancestors headers via one server-level header snippet; Cache-Control (immutable for `/assets/`, no-cache for `index.html`) and a 404 for missing assets instead of the SPA fallback; pin base image tags (golang, nginx, node, postgres, distroless) to minor versions; compose hardening (`no-new-privileges`, `cap_drop`, read-only backend, memory limits); an `environment:` allowlist for the backend instead of `env_file`; make the nginx upstream port follow `HTTP_ADDR`. Also from the final Phase 1 review: dev and prod-like compose files share the default project name `konkoor` (and service names), so running one replaces the other's containers; give them distinct `name:` values (mind that renaming the dev project orphans its existing named volumes).
