# Session handoff, 2026-12-17

Branch `codex/frontend-visual-refresh`. HEAD is `85e45e6`. Almost the whole nightly-reporting and motivation feature is **uncommitted** (migrations `00012`/`00013`, `motivation/drafts.go`, `CounselorSpotlight*`, `StudentSetupGuide.tsx`, and more are untracked or modified).

## Done this session (all in the working tree, nothing committed)
1. `backend/internal/database/migrations_test.go`: tables and functions for 00012/00013, `wantTablesThrough11` for the down-to-9/10 checks, and a new down-to-11 round-trip test.
2. `frontend/src/features/plans/PlanActions.tsx` (and its test): deleting a draft redirects to `/students/:id/plans`.
3. `backend/internal/store/reporting_schema_test.go` (new): constraint-violation and draft-expiry-trigger tests for 00012/00013.
4. `README.md`: task-edit rule (active plans allowed), lock-order note, new "Nightly reporting and motivation" section with routes and 409 codes.
5. `backend/internal/motivation/drafts.go`: `maxDraftDataBytes = 60 << 10` (a validation error instead of a 413); new test in `motivation/service_test.go`. The DB check stays at 128 KiB on purpose.
6. Counselor guide: `SpotlightStep.done` with a status line in `CounselorSpotlight.tsx`, `.spotlight-status` in `styles.css`, workflow-oriented steps in `StudentSetupGuide.tsx`, a hint in the `DashboardPage.tsx` "add" step, and a done-status test.
7. A local project guidance file was created (not tracked).

## Verification state
- `go build`, `go vet` and the full `go test ./... -count=1` pass against a throwaway `postgres:16.16-alpine`. `tsc`, `biome` and the affected Vitest suites pass.
- Env quirk: the dev compose Postgres fails every DB test with a `template1` collation-version error. Do not wipe its volume without asking. Workaround:
  `docker run -d --rm --name konkoor-testpg -e POSTGRES_USER=app -e POSTGRES_PASSWORD=ci_password -e POSTGRES_DB=konkoor -p 55432:5432 postgres:16.16-alpine`, then
  `docker compose -f docker-compose.dev.yml run --rm -e 'TEST_DATABASE_URL=postgres://app:ci_password@host.docker.internal:55432/konkoor?sslmode=disable' backend go test ./... -count=1`.
- `gofmt -l` also flags `internal/studystats/build_test.go` (pre-existing, not touched).

## Pending: how to commit (the user's call)
The requested six-commit plan cannot each be green on its own, because the feature files are untracked and `DashboardPage.tsx`/`styles.css` carry many earlier uncommitted hunks. Options offered:
1. Recommended: one baseline commit of all pending feature work (excluding `.env` and the server doc), then the six commits on top.
2. Six commits from only my changes via `git add -p`, with no green guarantee.
3. One combined commit.

The six messages the user wants, in order: `fix(plans): redirect to /students/:id/plans after deleting a draft`; `feat(drafts): cap draft payload at 60 KiB with validation error`; `test(migrations): round-trip coverage for migrations 12-13`; `test(schema): constraint + draft-expiry tests for migrations 12-13`; `docs(readme): task-edit rule, lock order, nightly reporting routes`; `feat(guide): counselor guide step-completion states + done-status test`.
Also: never stage the server doc; leave the CRLF normalization (`LoginPage.tsx`, `JalaliDateField*`) for a later separate commit.

## Open review findings, not fixed
- `report_obligations_due_day_check` hard-codes `Asia/Tehran`, but `APP_TIMEZONE` is configurable. The README now says to keep it at Tehran.
- Expired drafts are purged only on read. `GetDraft`/`SaveDraft` skip the never-activated-plan check (the README says 404).
- `GET /s/me/motivation` writes rows and takes the student lock.
- Production runs on plain HTTP with `SESSION_COOKIE_SECURE=false`: enable TLS.
- Phase 10 (VPS and AI provider) is still undecided.
