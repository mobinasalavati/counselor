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
Milestone: A student can open their private link, enter their PIN, see their current plan with progress, and file daily reports from a simple mobile-friendly interface.

### Phase 9 — LLM Integration
Milestone: Qualitative analysis notes, next-plan drafts, and Copy Message are generated through the AI provider with bounded outputs, usage tracking, and graceful fallback when the service is unavailable. This phase is ordered late because it depends on the open VPS location and AI provider decision (spec §8-8).

### Phase 10 — Production Deployment and Launch Readiness
Milestone: The system is deployed on the chosen VPS with TLS, structured logging, and tested off-site nightly backups, and a full end-to-end smoke test passes so the counselor can begin real weekly use.
