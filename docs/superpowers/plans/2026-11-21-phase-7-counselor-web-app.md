# Phase 7 — Counselor Web App Implementation Plan
> phased-delivery: stage=phase-plan phase=7 roadmap=docs/superpowers/plans/2026-10-07-exam-counselor-assistant-roadmap.md planning_baseline=c7c2d685c14667ecc8bbbc0fb36e6e5c74a00d8e status=complete

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The counselor runs the whole manage-and-review workflow in a Persian, right-to-left SPA with Jalali dates and Persian digits: log in, see the dashboard, manage students, subjects, PINs and access links, build and edit draft plans with their tasks, approve (including `replace_active`), cancel, delete, complete, generate the next draft, and read a completed plan's analysis, the plan's daily reports and a subject's history, against the real Phase 4-6 API.

**Architecture:** The existing Vite + React 19 + TypeScript skeleton in `frontend/` becomes a routed SPA (`react-router`), with server state in TanStack Query and one typed `fetch` wrapper (`src/api/client.ts`) that turns the spec §3-3 envelope into an `ApiError` and routes every `401 unauthenticated` to the login page. Calendar dates stay Gregorian ISO strings (`YYYY-MM-DD`) end to end and are converted to Jalali only for display and in the date field (`jalaali-js`, spec §3-1); numbers are formatted to Persian digits by one pure module. One small backend change closes the only contract gap found (Task 1: `last_report_date` on the dashboard's active plan). No LLM, no student UI.

**Tech Stack:** React 19, Vite 8, TypeScript 7, Vitest 5 + jsdom + Testing Library (all present), plus `react-router` (v7), `@tanstack/react-query` (v5), `jalaali-js` (+ `@types/jalaali-js`), `@testing-library/user-event`, `@biomejs/biome` (lint). Backend: Go 1.25, Gin, sqlc v1.27.0 (Task 1 only). Every command runs through Docker.

**Spec:** `docs/superpowers/specs/2026-10-07-exam-counselor-assistant-design-v2.md` — §1 (second principle: "0 % progress" and "not reported" are never shown the same), §3-1 (Tehran, Gregorian storage, Jalali display via `jalaali-js`, week starts Saturday, Persian digits for display, Latin digits for input and API, `dir="rtl"`, self-hosted Vazirmatn), §3-3 (error envelope and status codes), §6-2 (NULL score shows `—`, 0 shows a zero, negative scores are not clamped and are shown in a distinct color), §6-7 (status colors), §7-1 (httpOnly `cs_session`, `SameSite=Lax` + Origin check), §7-3 (PIN lock state visible to the counselor), §7-4 (re-copyable access link), §9 steps 1-9 and 12 and the plan state diagram, §10 (counselor routes), §12 (out of scope). Roadmap: `docs/superpowers/plans/2026-10-07-exam-counselor-assistant-roadmap.md` (Phase 7). Style reference: `docs/superpowers/plans/2026-11-21-phase-6-deterministic-analytics-and-dashboard.md`. API reality: `README.md` ("Students, subjects and plans", "Analytics and dashboard"), `backend/internal/httpapi/{router.go,auth_routes.go,workspace_routes.go,analytics_api.go,plans_api.go,student_credentials.go,errors.go,bind.go}`, `backend/internal/httpapi/wire_drift_test.go`.

## Global Constraints

Every task's requirements include these.

- **Language and direction (spec §3-1):** every visible string is Persian; `<html lang="fa" dir="rtl">` stays (pinned by `src/index-html.test.ts`); font Vazirmatn from `@fontsource/vazirmatn` only, never a CDN. CSS uses logical properties (`margin-inline-start`, `padding-inline`, `inset-inline-end`, `text-align: start`), never `left`/`right`.
- **Digits (spec §3-1):** Persian digits in display, always through `src/lib/format.ts` / `src/lib/digits.ts`; inputs accept Latin **and** Persian/Arabic-Indic digits and send Latin digits to the API (`toLatinDigits` before parsing). No `toLocaleString()` scattered in components.
- **Dates (spec §3-1):** the API and all component state carry Gregorian `YYYY-MM-DD` strings; Jalali appears only in `src/lib/jalali.ts`, `<JalaliDate>` and `<JalaliDateField>`. Never build a `Date` from a calendar date with local-time parsing (`new Date('2026-10-08')` is UTC midnight, `new Date(2026, 9, 8)` is local): calendar arithmetic goes through `src/lib/dates.ts`, which works on strings/UTC only. "Today" is the server's `today` from `GET /dashboard` where the screen has it, otherwise `tehranToday()` (Asia/Tehran via `Intl`), never the browser's local date. Week starts Saturday.
- **Spec numbers are shown as the API returns them.** The UI never recomputes progress, score, completion, adherence, trend, priority or color (spec §8-1: every number is computed in Go). It may only format them and add context text.
- **NULL versus 0 (spec §1, §6-2):** `score_pct: null` renders `—` with the accessible name «تستی زده نشده»; `0` renders `۰٪`; a negative score renders with a minus sign and the `num-negative` class (distinct color). `adherence_pct: null` / `status_color: null` (plan not started) render «شروع نشده», never `۰٪` or a color.
- **Auth (spec §7-1):** the session is the httpOnly `cs_session` cookie only. Nothing auth-related (no token, no counselor, no PIN, no access token) is written to `localStorage`, `sessionStorage`, IndexedDB or a URL query string. A one-time PIN lives only in component state of the dialog that shows it. `fetch` uses `credentials: 'same-origin'` and relative `/api/v1/...` URLs (same origin through the Vite proxy in dev and nginx in prod), so the browser's `Origin` header satisfies `OriginCheck`; no custom CSRF header exists or is needed.
- **Errors (spec §3-3):** every API failure becomes an `ApiError` with `status`, `code`, `message` (server Persian text), `details`. Messages shown to the user come from `src/api/errors.ts` (code → Persian), falling back to the server's message, then to «خطای ناشناخته». `401 unauthenticated` → login page with `?next=`; `404` → «موردی پیدا نشد» with a way back; `409` → the mapped conflict message inline next to the action that caused it; `400 validation_failed` → per-field messages from `details.fields` (batch keys `tasks[<i>].<field>` and `subjects[<i>].<field>`); `413` and `429` (with `details.retry_after_seconds`) have their own messages; network failure is `status 0`, `code 'network_error'`.
- **States:** every data view has a loading state (`role="status"`), an error state (`role="alert"` with a retry button) and an explicit empty state; every mutating button is disabled while its request is pending (double-click safety).
- **Accessibility basics:** every input has a `<label>`; field errors are linked with `aria-describedby` and set `aria-invalid`; dialogs are `role="dialog"` + `aria-modal="true"` + `aria-labelledby`, trap the initial focus, close on Escape and return focus to the opener; a skip link to `#main`; color is never the only signal (the status chip always carries text); visible `:focus-visible` outlines; one `<h1>` per page and `document.title` per page.
- **SPA paths never start with `/s/` or `/api/`** (nginx proxies those to the backend; `nginx/nginx.conf`).
- **Libraries:** only the ones listed in Tech Stack. No UI kit, chart, date-picker, i18n, state-management or HTTP-client library; no MSW (tests stub `fetch` through `src/test/mockApi.ts`).
- **Tooling runs only in Docker** (the host has no Node or Go), from the repo root `<repo root>`:
  - frontend: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend <cmd>` (for example `npm test`, `npm test -- src/lib`, `npm run typecheck`, `npm run lint`, `npm run build`, `npm install ...`). `package.json` and `package-lock.json` change through these commands only; commit both.
  - backend (Task 1 only): `docker compose -f docker-compose.dev.yml run --rm backend go test <pkg> -count=1`; sqlc: `docker compose -f docker-compose.dev.yml run --rm --no-deps backend go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.27.0 generate` (never hand-edit `backend/internal/store/*.sql.go`); `gofmt -w` every Go file you edit.
  - Never `down -v`; never run compose commands concurrently. Persian text only through the Write/Edit tools (never through shell heredocs).
- **Out of scope:** the student web app and the `/s/` routing decisions (Phase 8); `ai_summary`/`ai_notes` content, `POST /plans/:id/analysis/regenerate-notes`, `GET /plans/:id/copy-message`, the 90-second "generating" message of spec §8-5 (Phase 9); TLS, cache headers, CSP (Phase 10). No backend change beyond Task 1.

## Review Focus

Inputs and conditions the spec implies but does not spell out, most likely to bite first; each has a test in the named task.

1. **The current day before the student has reported** (spec formulas: day 1 without a report is adherence `0` and red; day 2 on track but not yet reported today is red): the card must say "today's report is still pending" next to the unchanged number and color, and a not-started plan must show «شروع نشده», not `۰٪`: Task 6.
2. **The session expiring mid-work** (a `401` on a mutation or on a background dashboard refetch): the app goes to `/login?next=<current path>`, drops cached data, and after logging in returns to that path; a hostile `next` (`//evil.example`, `https://...`) lands on `/`: Tasks 3 and 4.
3. **Score rendering at its edges:** `null` (`—`), exactly `0` (`۰٪`), negative (`−۳۳٫۳۳٪`, distinct style), and `100`: Tasks 2, 5 and 10.
4. **Double clicks on lifecycle actions** (complete, approve, generate-next) and the `generate-next` `200 already_existed: true` answer: one request per click while pending, the existing draft is opened with an explanatory notice, never an error: Task 9.
5. **Persian or Arabic-Indic digits typed into numeric fields** (`۱۲۰`, `٣٫٥`) and **Jalali dates at month/year edges** (Esfand 30 of the leap year 1403, day 31 in the first six months, switching the month to one with fewer days): the value sent is the right Latin number / Gregorian date, and an impossible day is clamped, never sent: Tasks 2 and 5.

## Ground truth at the start of Phase 7 (from `git log 68cc74adcd8c60fb9d7ad63b22f73a447831285d..HEAD --stat`, HEAD `c7c2d68`)

Phase 6 is complete: the range holds the Phase 6 plan (`061561c`), its implementation and fix commits, the README documentation (`387d07c`, `3b33c77`) and the completion marker (`c7c2d68`). Nothing under `frontend/`, `nginx/` or `.github/` changed in the range.

- **Backend API (what the UI consumes):** routes registered in `httpapi/auth_routes.go` + `workspace_routes.go`: `POST /auth/login`, `POST /auth/logout` (204), `GET /auth/me` (`{id,email,name}`); `GET/POST /students` (`?archived=true|false`; POST 201 `{student,pin,access_token,access_path}`), `GET/PATCH /students/:id`, `POST /students/:id/archive`, `POST /students/:id/pin` (body `{}` generates → `{generated:true,pin}`; `{"pin":"1234"}` → `{generated:false}`; bad pin → 400 `pin: must_be_4_digits`), `POST /students/:id/regenerate-token` (`{access_token}`), `GET/POST /students/:id/subjects` (POST takes an array, 201 `{subjects}`), `PATCH /subjects/:id`, `POST /subjects/:id/archive`, `GET/POST /students/:id/plans` (`{plans}` newest `end_date` first / 201 Plan), `GET/PATCH/DELETE /plans/:id` (GET = Plan + `tasks[]` with live `done_so_far`, `progress_pct`, `attempted`, `score_pct`; DELETE 204), `POST /plans/:id/approve` (optional body `{"replace_active":true}`), `/cancel`, `/complete` (`{plan,analysis}`), `/generate-next` (201, or 200 with `already_existed:true`), `POST /plans/:id/tasks` (array, 201 `{tasks}`), `PATCH/DELETE /tasks/:id`, `GET /plans/:id/analysis`, `GET /plans/:id/reports` (`{reports}`), `GET /dashboard` (`{today,students}`), `GET /students/:id/subjects/:sid/history`. JSON names pinned by `TestAnalyticsWireNames` and `TestPatchWireStructsMirrorTheServiceInputs`.
- **Errors (verified in code):** `401 unauthenticated` (session), `401 invalid_credentials` (login only), `403 origin_not_allowed`, `404 not_found` (also another counselor's resource and any non-canonical id), `400 validation_failed` + `details.fields` (`body: invalid_json`, `body: empty|too_many` for empty/oversized batches), `413 payload_too_large`, `429 rate_limited` + `details.retry_after_seconds` (login 5/min per client and 10/h per email, 120/min per session), `500 internal_error`. 409 codes: `plan_not_draft`, `plan_not_cancellable`, `plan_not_editable`, `plan_empty`, `active_plan_exists`, `draft_plan_exists`, `plan_overlap`, `plan_referenced`, `reports_outside_range`, `subject_name_taken`, `student_archived`, `plan_not_active` (complete; `details.status`), `plan_not_started`, `plan_not_completed` (generate-next and analysis; `details.status`), `plan_not_latest`. Field reasons in use: `required`, `too_long`, `invalid`, `invalid_date`, `before_start`, `out_of_range`, `invalid_choice`, `invalid_for_task_type`, `must_be_positive`, `duplicate`, `unknown_subject`, `subject_archived`, `empty`, `too_many`, `invalid_json`, `must_be_4_digits`, `must_be_true_or_false`. Limits: student name 100 runes, track/grade 50, target_rank 1..10,000,000 (`out_of_range`), subject name 100, resource 200, note 1000, task title 200, weight 1..100, 1..100 tasks and 1..50 subjects per batch, plan length 1..366 days (`end_date: too_long`).
- **Dashboard facts:** one card per non-archived student, `active_plan: null` without one; a running plan's adherence divides by `elapsed_days` (Phase 6 ruling); not started → `adherence_pct`, `status_color` null and `expected_pct` 0; `ready_to_close` when `today > end_date`. The card has **no** last-report information and **no** PIN lock state (`GET /students` items carry `pin_locked_until`).
- **Frontend skeleton:** `frontend/` has React 19, Vite 8 (`/api/v1` proxied to `VITE_PROXY_TARGET`), Vitest 5 (jsdom, globals, `src/setupTests.ts` with jest-dom), Testing Library React 16, TypeScript 7 strict, `@fontsource/vazirmatn`; `src/App.tsx` renders only a health check (`src/components/HealthStatus.tsx`, `src/api/health.ts`, `src/App.test.tsx`); `src/index-html.test.ts` pins `lang="fa" dir="rtl"` and no CDN. Scripts: `dev`, `build` (`tsc --noEmit && vite build`), `typecheck`, `test`, `test:watch`; **no lint**, no router, no data library.
- **CI (`.github/workflows/ci.yml`):** job `frontend` runs `npm ci`, `npm run typecheck`, `npm test`, `npm run build` (no lint). `compose-smoke` runs `scripts/smoke.sh` against nginx (SPA shell has `dir="rtl"`; nginx falls back to `index.html` for every path outside `/api/v1/` and `/s/`).

## Design decisions (recorded so reviewers can challenge them)

1. **Ruling — the one contract gap: `last_report_date` on `active_plan`.** The spec's §6-7 color uses `elapsed_days`, which includes today, so a student who is exactly on track shows red on day 2 until today's report arrives, and on day 1 adherence is `0`. The UI must tell "has not reported today yet" apart from "is behind", and the dashboard card carries nothing that allows it (`reported_days < elapsed_days` does not say which day is missing). Fetching `GET /plans/:id/reports` per card would cost one request per student on every dashboard refresh against the 120/min session limit. Task 1 therefore adds a nullable `last_report_date` (latest `report_date` up to today, from the query that already counts reported days; no extra statement, formulas unchanged). **Flagged for the user.**
2. **Ruling — presenting the current day (formulas untouched).** For a running plan whose `last_report_date` is not `today`, the card keeps the API's numbers and color and adds a neutral badge «گزارش امروز هنوز ثبت نشده» plus, when the color is yellow or red, the line «رنگ پس از ثبت گزارش امروز دوباره محاسبه می‌شود». On day 1 without a report the adherence line reads «روز اول — هنوز گزارشی ثبت نشده» next to `۰٪`. A plan that has not started shows «شروع نشده — آغاز: <Jalali start>» and no numbers except the dates; `ready_to_close` shows «آمادهٔ بستن» with a link to the plan. A legend on the dashboard explains the colors (spec §6-7 thresholds and the adherence override) in one short paragraph.
3. **Ruling — libraries.** `react-router` (declarative `<Routes>` mode; the standard router, no data-router loaders needed); `@tanstack/react-query` (caching, invalidation after mutations, `isPending` for double-click safety, refetch on focus; replaces hand-written loading/error bookkeeping on ~12 screens); `jalaali-js` (named by spec §3-1; `Intl` can format Jalali but cannot convert Jalali back to Gregorian for the date field); `@testing-library/user-event` (realistic typing/clicking in component tests); `@biomejs/biome` for lint (one dev dependency with React and a11y rules; typescript-eslint would add a parser tied to the TypeScript API, and the repo is on TypeScript 7). Charts, dialogs, the date field and number formatting are small local components. Exact versions are whatever `npm install` resolves at implementation time (caret ranges; Biome pinned exactly with `-E`, as Biome recommends); the lock file is committed.
4. **Ruling — percent sign and number style.** Numbers: Persian digits, `٫` (U+066B) decimal separator, `٬` (U+066C) thousands separator, at most 2 decimals with trailing zeros dropped, minus as `−` (U+2212). Percent is the number followed by `٪` (U+066A), as in spec §6-8 (`۸۶٫۶۷٪`). Numbers are rendered inside `<bdi>` so a leading minus stays attached in RTL text.
5. **Ruling — date field.** `<JalaliDateField>` is three labelled `<select>`s (day, month name, year) in Persian digits, not a free-text field: nothing to mistype, accessible by keyboard, and the spec's "Latin digits in input" rule is moot because nothing is typed. The day list follows `jalaaliMonthLength`, and changing month or year clamps the day. The Gregorian value is never shown to the counselor.
6. **Auth flow.** `AuthProvider` asks `GET /auth/me` once at start (`loading` → `authenticated`/`anonymous`). `src/api/client.ts` calls a registered handler on any `401` whose code is `unauthenticated`; the provider clears the query cache and becomes `anonymous`, and `<RequireAuth>` redirects to `/login?next=<path>`. `next` is accepted only if it starts with a single `/` (`safeNext`), to avoid an open redirect. Logout calls `POST /auth/logout`, clears the cache and goes to `/login` even if the request failed.
7. **Notices after navigation** (for example "draft opened" after `generate-next`) travel in react-router location state (`{ notice: string }`) and are shown once by `<RouteNotice>`; nothing is persisted.
8. **Dashboard refresh:** `refetchInterval: 60_000` and refetch on window focus, dashboard only. Other screens fetch on mount and after their own mutations (query invalidation per the table in Task 3).
9. **PIN lock state (spec §7-3)** is shown on the dashboard by joining `GET /students` (`pin_locked_until` in the future) with the dashboard cards by student id; no backend change.
10. **Access link (spec §7-4):** the full link is `window.location.origin + access_path` (or `/s/` + the token returned by `regenerate-token`). The student page that the link opens is Phase 8; Phase 7 only shows and copies it.
11. **`generate-next` is deterministic in Phase 7** (copied targets), so its pending label is the ordinary «در حال ساخت…». Phase 9 changes the label to spec §8-5's 90-second text when AI is wired in.
12. **AI fields:** the analysis page shows `ai_summary`/`ai_notes` when non-null; while they are null it shows one muted line «تحلیل کیفی هنوز در دسترس نیست». No retry button (the regenerate route does not exist yet).

## API consumed by this phase

Everything in "Ground truth" above, plus Task 1's addition:

```
GET /api/v1/dashboard -> students[].active_plan gains "last_report_date": "YYYY-MM-DD" | null
```

## File structure

Create (frontend, all under `frontend/`):
- `biome.json`
- `src/lib/{digits.ts,format.ts,jalali.ts,dates.ts,labels.ts}` + `{digits,format,jalali,dates}.test.ts`
- `src/api/{client.ts,types.ts,errors.ts,auth.ts,students.ts,plans.ts,analytics.ts,queryKeys.ts}` + `{client,errors,endpoints}.test.ts`
- `src/test/{mockApi.ts,render.tsx,fixtures.ts}`
- `src/app/{AppProviders.tsx,AppRoutes.tsx,Layout.tsx,NotFoundPage.tsx,queryClient.ts,useIdParam.ts,useDocumentTitle.ts}` + `AppRoutes.test.tsx`
- `src/auth/{AuthProvider.tsx,RequireAuth.tsx,LoginPage.tsx,safeNext.ts}` + `{LoginPage,safeNext}.test.ts(x)`
- `src/components/{QueryState.tsx,StatusChip.tsx,Num.tsx,JalaliDate.tsx,JalaliDateField.tsx,ConfirmDialog.tsx,FieldMessage.tsx,CopyButton.tsx,OneTimeSecretDialog.tsx,RouteNotice.tsx}` + `components.test.tsx`, `JalaliDateField.test.tsx`
- `src/features/dashboard/{DashboardPage.tsx,DashboardCard.tsx,cardView.ts}` + `{DashboardPage.test.tsx,cardView.test.ts}`
- `src/features/students/{StudentsPage.tsx,NewStudentPage.tsx,StudentPage.tsx,StudentForm.tsx,CredentialsSection.tsx,SubjectsSection.tsx}` + `{StudentsPage,StudentPage,SubjectsSection}.test.tsx`
- `src/features/plans/{StudentPlansSection.tsx,PlanPage.tsx,PlanHeader.tsx,TaskTable.tsx,TaskEditor.tsx,PlanActions.tsx}` + `{StudentPlansSection,PlanPage,PlanActions}.test.tsx`
- `src/features/review/{AnalysisPage.tsx,ReportsPage.tsx,SubjectHistoryPage.tsx,HistoryChart.tsx}` + `{AnalysisPage,ReportsPage,SubjectHistoryPage}.test.tsx`

Modify: `frontend/package.json`, `frontend/package-lock.json`, `frontend/src/App.tsx`, `frontend/src/main.tsx` (only if needed), `frontend/src/styles.css`, `.github/workflows/ci.yml`, `scripts/smoke.sh`, `README.md`.
Delete: `frontend/src/components/HealthStatus.tsx`, `frontend/src/api/health.ts`, `frontend/src/App.test.tsx` (Task 4; replaced by `src/app/AppRoutes.test.tsx`).
Backend (Task 1 only): `backend/db/queries/analytics.sql`, regenerated `backend/internal/store/analytics.sql.go`, `backend/internal/analytics/{dashboard.go,dashboard_test.go}`, `backend/internal/httpapi/{wire_drift_test.go,analytics_api_test.go}`.

---

### Task 1: backend contract gap — `last_report_date` on the dashboard's active plan

Justification: design decision 1. Additive field; no formula, route, error or lock changes.

**Files:**
- Modify: `backend/db/queries/analytics.sql` (`CountReportedDaysForPlans`), `backend/internal/analytics/dashboard.go`, `README.md` (Dashboard paragraph)
- Regenerate: `backend/internal/store/analytics.sql.go`
- Test: `backend/internal/analytics/dashboard_test.go`, `backend/internal/httpapi/analytics_api_test.go`, `backend/internal/httpapi/wire_drift_test.go`

**Interfaces:**
- Consumes: `CountReportedDaysForPlans` (already filters `report_date <= up_to` = today and scopes by counselor).
- Produces: `ActivePlanStatus.LastReportDate *string \`json:"last_report_date"\`` — the latest `report_date` of the plan up to and including today, `null` when the plan has no report yet. The frontend type `ActivePlanStatus.last_report_date: ISODate | null` (Task 3) mirrors it.

- [ ] **Step 1: Write the failing tests**

  - `dashboard_test.go` `TestDashboard_LastReportDate`: plan `2026-10-01..2026-10-14`, today `2026-10-08`: no report → `LastReportDate == nil`; reports on `10-03` and `10-07` → `"2026-10-07"`; a report on `10-08` added → `"2026-10-08"`; a row dated `10-09` inserted directly (future relative to the fake clock) → still `"2026-10-08"`. Use the existing helpers (`newEnv`, `e.counselor`, `e.student`, `e.subject`, `e.plan`, `e.studyTask`, `e.report`, `e.service("2026-10-08")`, `dashboardCard`).
  - `analytics_api_test.go` `TestDashboard_HTTP`: after `w.reportBoth("2026-10-07")`, also assert `ap["last_report_date"] == "2026-10-07"`.
  - `wire_drift_test.go` `TestAnalyticsWireNames`: add `"last_report_date"` to the `ActivePlanStatus` list.

- [ ] **Step 2: Run them to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/analytics/ ./internal/httpapi/ -run 'TestDashboard|TestAnalyticsWireNames' -count=1`
Expected: FAIL (`LastReportDate` undefined).

- [ ] **Step 3: Implement**

In `CountReportedDaysForPlans` select `MAX(r.report_date)::date AS last_report_date` next to the count (same `WHERE ... report_date <= up_to`), regenerate sqlc (Global Constraints command; only `analytics.sql.go` changes), keep a `map[int64]string` of last dates beside `reported` in `Dashboard`, and pass it into `activePlanStatus` (new parameter `lastReport *string`). Extend the `ActivePlanStatus` doc comment: "LastReportDate lets a client tell 'has not reported today yet' apart from 'behind' without reading the reports." README Dashboard paragraph: add `last_report_date` (latest report date up to today, `null` without reports) to the `active_plan` field list.

- [ ] **Step 4: Run the packages, gofmt and vet**

Run: `docker compose -f docker-compose.dev.yml run --rm backend sh -c "gofmt -l ./internal && go vet ./... && go test ./internal/analytics/ ./internal/httpapi/ ./internal/store/ -race -count=1"`
Expected: no gofmt output, all `ok`.

- [ ] **Step 5: Commit**

```bash
git add backend/db/queries/analytics.sql backend/internal/store backend/internal/analytics backend/internal/httpapi README.md
git commit -m "feat(analytics): expose the last report date on the dashboard's active plan"
```

---

### Task 2: frontend toolchain + Persian digits, number formatting, Jalali and Tehran date utilities

**Files:**
- Modify: `frontend/package.json`, `frontend/package-lock.json` (via `npm install` in Docker), `.github/workflows/ci.yml` (frontend job: `- run: npm run lint` after `npm run typecheck`), `README.md` (Tests section: frontend commands)
- Create: `frontend/biome.json`, `frontend/src/lib/{digits.ts,format.ts,jalali.ts,dates.ts,labels.ts}`
- Test: `frontend/src/lib/{digits,format,jalali,dates}.test.ts`

**Interfaces:**
- Consumes: nothing.
- Produces (used by every later task):
  - `digits.ts`: `toFaDigits(s: string): string`; `toLatinDigits(s: string): string` (Persian `۰-۹` and Arabic-Indic `٠-٩` → `0-9`, `٫` → `.`, removes `٬` and `,`); `parseLatinNumber(s: string): number | null` (after `toLatinDigits` and trim; matches `^\d+(\.\d+)?$`, else `null`).
  - `format.ts`: `formatNumber(n: number, maxFraction = 2): string`; `formatPct(n: number | null): string` (`null` → `'—'`); `formatCount(n: number): string` (integer, grouped).
  - `jalali.ts`: `type JDate = { jy: number; jm: number; jd: number }`; `JALALI_MONTHS: readonly string[]` (فروردین … اسفند); `WEEKDAYS_FROM_SATURDAY: readonly string[]` (شنبه … جمعه); `isoToJalali(iso: string): JDate`; `jalaliToIso(j: JDate): string`; `jalaliMonthLength(jy: number, jm: number): number`; `weekdayName(iso: string): string`; `formatJalali(iso: string, opts?: { weekday?: boolean }): string` (`'۱۶ مهر ۱۴۰۵'`, with weekday `'پنجشنبه ۱۶ مهر ۱۴۰۵'`); `formatJalaliNumeric(iso: string): string` (`'۱۴۰۵/۰۷/۱۶'`).
  - `dates.ts`: `tehranToday(now?: Date): string`; `addDays(iso: string, n: number): string`; `daysInclusive(start: string, end: string): number`; `datesInRange(start: string, end: string): string[]`; `isIsoDate(s: string): boolean`.
  - `labels.ts` (exact copy): `PLAN_STATUS_LABEL` {draft: «پیش‌نویس», active: «فعال», completed: «بسته‌شده», cancelled: «لغوشده»}; `TASK_TYPE_LABEL` {study: «مطالعه», test: «تست»}; `UNIT_LABEL` {question: «سؤال», page: «صفحه», session: «جلسه», chapter: «فصل», item: «مورد»}; `UNITS_FOR_TYPE` {test: ['question'], study: ['page','session','chapter','item']}; `BASELINE_LABEL` {weak: «ضعیف», medium: «متوسط», good: «خوب»}; `TREND_LABEL` {improving: «رو به بهبود», declining: «رو به افت», stable: «ثابت», baseline: «اولین اندازه‌گیری», insufficient_data: «دادهٔ ناکافی»}; `PRIORITY_LABEL` {high: «بالا», medium: «متوسط», low: «پایین»}; `COLOR_LABEL` {green: «مطابق برنامه», yellow: «کمی عقب», red: «نیاز به توجه»}.

- [ ] **Step 1: Install the dependencies and add lint**

Run, one at a time:
`docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm install react-router @tanstack/react-query jalaali-js`
`docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm install -D @types/jalaali-js @testing-library/user-event`
`docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm install -D -E @biomejs/biome`
Then add `"lint": "biome lint ./src"` to `scripts`, and create `biome.json` with the formatter disabled and the recommended linter rules (React and a11y groups included), without a `$schema` key (version-independent): `{ "formatter": { "enabled": false }, "linter": { "enabled": true, "rules": { "recommended": true } } }`. Expected: `react-router` major 7, `@tanstack/react-query` major 5; `package-lock.json` changed.

- [ ] **Step 2: Write the failing tests**

  - `digits.test.ts`: `toFaDigits('2026-10-08') === '۲۰۲۶-۱۰-۰۸'`; `toLatinDigits('۱۲۰') === '120'`; `toLatinDigits('٣٫٥') === '3.5'`; `toLatinDigits('۱٬۲۰۰') === '1200'`; `parseLatinNumber(' ۱۲۰ ') === 120`; `parseLatinNumber('2.5') === 2.5`; `parseLatinNumber('')`, `('-1')`, `('1e3')`, `('abc')`, `('1.2.3')` are `null`.
  - `format.test.ts`: `formatNumber(86.666) === '۸۶٫۶۷'`; `formatNumber(50) === '۵۰'`; `formatNumber(0) === '۰'`; `formatNumber(-33.333) === '−۳۳٫۳۳'`; `formatNumber(1234.5) === '۱٬۲۳۴٫۵'`; `formatNumber(12.10) === '۱۲٫۱'`; `formatNumber(0.005) === '۰٫۰۱'` (half away from zero); `formatPct(null) === '—'`; `formatPct(0) === '۰٪'`; `formatPct(100) === '۱۰۰٪'`; `formatPct(-20) === '−۲۰٪'`; `formatCount(1200) === '۱٬۲۰۰'`.
  - `jalali.test.ts`: `isoToJalali('2026-10-07')` → `{jy:1405, jm:7, jd:15}` (the spec's own date line); `jalaliToIso({jy:1405, jm:7, jd:16}) === '2026-10-08'`; `isoToJalali('2025-03-21')` → `1404/1/1`; `isoToJalali('2025-03-20')` → `1403/12/30` (leap Esfand); `jalaliMonthLength(1403, 12) === 30`, `(1404, 12) === 29`, `(1405, 1) === 31`, `(1405, 7) === 30`; `formatJalali('2026-10-08') === '۱۶ مهر ۱۴۰۵'`; `formatJalali('2026-10-07', {weekday: true}) === 'چهارشنبه ۱۵ مهر ۱۴۰۵'`; `formatJalaliNumeric('2026-10-08') === '۱۴۰۵/۰۷/۱۶'`; `weekdayName('2026-10-10') === 'شنبه'`; round trip `jalaliToIso(isoToJalali(d)) === d` for every day of 2025 and 2026 (loop with `addDays`).
  - `dates.test.ts`: `tehranToday(new Date('2026-10-08T20:30:00Z')) === '2026-10-09'`; `tehranToday(new Date('2026-10-08T20:29:59Z')) === '2026-10-08'` (UTC+03:30, same pair as the backend's `TestTodayIn`); `addDays('2026-12-31', 1) === '2027-01-01'`; `addDays('2026-03-01', -1) === '2026-02-28'`; `daysInclusive('2026-10-01', '2026-10-14') === 14`; `daysInclusive('2026-10-08', '2026-10-08') === 1`; `datesInRange('2026-10-30', '2026-11-02')` → 4 dates in order; `isIsoDate('2026-02-30') === false`, `isIsoDate('2026-10-08') === true`.

- [ ] **Step 3: Run them to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm test -- src/lib`
Expected: FAIL (modules missing).

- [ ] **Step 4: Implement the modules listed under Produces**

`formatNumber` rounds with `Math.sign(n) * Math.round(Math.abs(n) * 10 ** f) / 10 ** f`, builds the Latin string itself (grouping by 3 from the right, `٬`, `٫`), then maps digits; it does not depend on the ICU `fa` locale data so the output is identical in Node and browsers. `dates.ts` does all arithmetic on `Date.UTC(y, m - 1, d)` and formats with `getUTC*`; `tehranToday` uses `new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Tehran', year: 'numeric', month: '2-digit', day: '2-digit' })`. `jalali.ts` wraps `toJalaali`, `toGregorian` and `jalaaliMonthLength` from `jalaali-js`, splitting the ISO string instead of creating a `Date`.

- [ ] **Step 5: Run tests, typecheck and lint**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend sh -c "npm test && npm run typecheck && npm run lint"`
Expected: all tests pass (the existing `App.test.tsx` and `index-html.test.ts` included), no type errors, no lint errors (fix any lint findings in existing files only if Biome reports them).

- [ ] **Step 6: Document and commit**

README "Tests": replace the frontend line with the four commands `npm test`, `npm run typecheck`, `npm run lint`, `npm run build`, each as `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend <cmd>`, plus "a single file: `... frontend npm test -- src/lib/jalali.test.ts`".

```bash
git add frontend/package.json frontend/package-lock.json frontend/biome.json frontend/src/lib .github/workflows/ci.yml README.md
git commit -m "feat(web): add the frontend libraries, lint, and Persian digit, number and Jalali date utilities"
```

---

### Task 3: API layer — typed client, wire types, error mapping, endpoints, query keys and the test harness

**Files:**
- Create: `frontend/src/api/{client.ts,types.ts,errors.ts,auth.ts,students.ts,plans.ts,analytics.ts,queryKeys.ts}`, `frontend/src/test/{mockApi.ts,fixtures.ts}`
- Test: `frontend/src/api/{client.test.ts,errors.test.ts,endpoints.test.ts}`

**Interfaces:**
- Consumes: nothing (Task 1's field is in the types).
- Produces:
  - `types.ts` — the wire contract, copied from the Go JSON tags (`wire_drift_test.go`):

```ts
export type ISODate = string; // 'YYYY-MM-DD', Gregorian
export type Timestamp = string; // RFC 3339
export type PlanStatus = 'draft' | 'active' | 'completed' | 'cancelled';
export type TaskType = 'study' | 'test';
export type Unit = 'question' | 'page' | 'session' | 'chapter' | 'item';
export type BaselineLevel = 'weak' | 'medium' | 'good';
export type StatusColor = 'green' | 'yellow' | 'red';
export type Trend = 'improving' | 'declining' | 'stable' | 'baseline' | 'insufficient_data';
export type Priority = 'high' | 'medium' | 'low';
export type AiStatus = 'pending' | 'ok' | 'failed' | 'skipped';

export interface Counselor { id: number; email: string; name: string }
export interface Student {
  id: number; name: string; track: string; grade: string; target_rank: number | null;
  exam_date: ISODate | null; is_archived: boolean; pin_locked_until: Timestamp | null; created_at: Timestamp;
}
export interface PlanBrief { id: number; start_date: ISODate; end_date: ISODate; activated_at: Timestamp | null }
export interface StudentListItem extends Student { active_plan: PlanBrief | null }
export interface Subject {
  id: number; student_id: number; name: string; baseline_level: BaselineLevel;
  resource: string | null; note: string | null; is_archived: boolean; created_at: Timestamp;
}
export interface StudentDetail extends Student {
  access_token: string; access_path: string; subjects: Subject[]; active_plan: PlanBrief | null;
}
export interface StudentCreated { student: Student; pin: string; access_token: string; access_path: string }
export interface StudentInput { name: string; track: string; grade: string; target_rank: number | null; exam_date: ISODate | null }
export interface SubjectInput { name: string; baseline_level: BaselineLevel; resource: string | null; note: string | null }
export type PinResult = { generated: true; pin: string } | { generated: false };
export interface Plan {
  id: number; student_id: number; start_date: ISODate; end_date: ISODate; planned_end_date: ISODate | null;
  status: PlanStatus; previous_plan_id: number | null; activated_at: Timestamp | null;
  completed_at: Timestamp | null; created_at: Timestamp;
}
export interface Task {
  id: number; plan_id: number; subject_id: number; subject_name: string; title: string; task_type: TaskType;
  target_value: number; unit: Unit; weight: number; source: 'counselor' | 'ai';
}
export interface TaskProgress extends Task {
  done_so_far: number; progress_pct: number; attempted: number | null; score_pct: number | null;
}
export interface PlanDetail extends Plan { tasks: TaskProgress[] }
export interface NextPlan extends PlanDetail { already_existed: boolean }
export interface TaskInput { subject_id: number; title: string; task_type: TaskType; target_value: number; unit: Unit; weight: number }
export interface SubjectAnalysis {
  subject_id: number; subject_name: string; baseline_level: BaselineLevel; completion_pct: number;
  score_pct: number | null; attempted_total: number; trend: Trend; priority: Priority; ai_notes: string | null;
}
export interface PlanAnalysis {
  plan_id: number; overall_completion_pct: number; adherence_pct: number; reported_days: number; plan_days: number;
  planned_end_date: ISODate | null; status_color: StatusColor; ai_status: AiStatus | null; ai_summary: string | null;
  generated_at: Timestamp | null; regenerated_count: number; stored: boolean; subjects: SubjectAnalysis[];
}
export interface Completion { plan: Plan; analysis: PlanAnalysis }
export interface ActivePlanStatus {
  plan_id: number; start_date: ISODate; end_date: ISODate; plan_days: number; elapsed_days: number;
  days_to_end: number; ready_to_close: boolean; reported_days: number; overall_completion_pct: number;
  expected_pct: number; adherence_pct: number | null; status_color: StatusColor | null;
  last_report_date: ISODate | null; // Task 1
}
export interface DashboardCard {
  student_id: number; name: string; track: string; grade: string; target_rank: number | null;
  exam_date: ISODate | null; days_to_exam: number | null; active_plan: ActivePlanStatus | null;
}
export interface Dashboard { today: ISODate; students: DashboardCard[] }
export interface HistoryPoint {
  plan_id: number; start_date: ISODate; end_date: ISODate; completion_pct: number;
  score_pct: number | null; attempted_total: number;
}
export interface SubjectHistory { subject_id: number; subject_name: string; points: HistoryPoint[] }
export interface ReportEntry { task_id: number; amount: number | null; correct: number | null; wrong: number | null; blank: number | null }
export interface Report {
  plan_id: number; report_date: ISODate; note: string | null; entries: ReportEntry[];
  created_at: Timestamp; updated_at: Timestamp;
}
```

  - `client.ts`: `class ApiError extends Error { status: number; code: string; details: Record<string, unknown> }` (`message` = server message); `function apiRequest<T>(method: 'GET' | 'POST' | 'PATCH' | 'DELETE', path: string, body?: unknown): Promise<T>` (`path` is relative to `/api/v1`); `function setUnauthenticatedHandler(fn: (() => void) | null): void`.
  - `errors.ts`: `errorMessage(err: unknown): string`; `fieldErrors(err: unknown, prefix?: string): Record<string, string>` (field → Persian message; with `prefix = 'tasks[2].'` returns only that row's fields with the prefix stripped); `fieldMessage(field: string, reason: string): string`; `isApiError(err: unknown, code?: string): err is ApiError`.
  - Endpoints (each returns the unwrapped value): `auth.ts` `login(email, password): Promise<Counselor>`, `logout(): Promise<void>`, `me(): Promise<Counselor>`; `students.ts` `listStudents(archived = false): Promise<StudentListItem[]>`, `createStudent(in: StudentInput): Promise<StudentCreated>`, `getStudent(id): Promise<StudentDetail>`, `patchStudent(id, in: Partial<StudentInput>): Promise<Student>`, `archiveStudent(id): Promise<Student>`, `setPin(id, pin?: string): Promise<PinResult>` (body `{}` without a pin, `{pin}` with one), `regenerateToken(id): Promise<{ access_token: string }>`, `listSubjects(studentId, archived = false): Promise<Subject[]>`, `createSubjects(studentId, items: SubjectInput[]): Promise<Subject[]>`, `patchSubject(id, in: Partial<SubjectInput>): Promise<Subject>`, `archiveSubject(id): Promise<Subject>`; `plans.ts` `listStudentPlans(studentId): Promise<Plan[]>`, `createPlan(studentId, range: { start_date: ISODate; end_date: ISODate }): Promise<Plan>`, `getPlan(id): Promise<PlanDetail>`, `patchPlan(id, range): Promise<Plan>`, `deletePlan(id): Promise<void>`, `approvePlan(id, replaceActive = false): Promise<Plan>` (no body unless `replaceActive`, then `{replace_active: true}`), `cancelPlan(id): Promise<Plan>`, `completePlan(id): Promise<Completion>`, `generateNext(id): Promise<NextPlan>`, `createTasks(planId, items: TaskInput[]): Promise<Task[]>`, `patchTask(id, in: Partial<TaskInput>): Promise<Task>`, `deleteTask(id): Promise<void>`; `analytics.ts` `getDashboard(): Promise<Dashboard>`, `getAnalysis(planId): Promise<PlanAnalysis>`, `getPlanReports(planId): Promise<Report[]>`, `getSubjectHistory(studentId, subjectId): Promise<SubjectHistory>`.
  - `queryKeys.ts`: `qk = { me: ['me'], dashboard: ['dashboard'], students: (archived: boolean) => ['students', {archived}], student: (id) => ['student', id], subjects: (studentId, archived: boolean) => ['subjects', studentId, {archived}], studentPlans: (studentId) => ['studentPlans', studentId], plan: (id) => ['plan', id], analysis: (planId) => ['analysis', planId], reports: (planId) => ['reports', planId], history: (studentId, subjectId) => ['history', studentId, subjectId] }` (all `as const`). Invalidation rule used by Tasks 7-10: a student or subject mutation invalidates `['students']`, `qk.student(id)`, `['subjects', id]`, `qk.dashboard`; a plan or task mutation invalidates `qk.plan(id)`, `qk.studentPlans(studentId)`, `qk.student(studentId)`, `['students']`, `qk.dashboard`, and on completion also `qk.analysis(id)`.
  - `test/mockApi.ts`: `type MockReply = { status?: number; json?: unknown }`; `function mockApi(routes: Record<string, MockReply | ((req: { body: unknown; url: URL }) => MockReply)>): { calls: Array<{ method: string; path: string; body: unknown }> }` — keys are `'GET /dashboard'` style (path after `/api/v1`, query string ignored for matching), stubs `fetch` with `vi.stubGlobal`, default `status` 200, an unmatched request rejects with `Error('unmocked: <METHOD> <path>')`; `function apiError(status: number, code: string, details: object = {}): MockReply` (the envelope with a Persian `message`).
  - `test/fixtures.ts`: factory functions `aStudent(over?)`, `aStudentDetail(over?)`, `aSubject(over?)`, `aPlan(over?)`, `aTaskProgress(over?)`, `anActivePlanStatus(over?)`, `aDashboardCard(over?)`, `anAnalysis(over?)`, `aReport(over?)` with spread overrides; default today `'2026-10-08'`.

- [ ] **Step 1: Write the failing tests**

  - `client.test.ts`: GET sends `fetch('/api/v1/dashboard', { method: 'GET', credentials: 'same-origin', headers: { Accept: 'application/json' } })` and no body; POST with a body sends `Content-Type: application/json` and `JSON.stringify(body)`; `204` resolves `undefined`; a `409 {error:{code:'plan_empty',message:'…',details:{}}}` rejects with `ApiError` `status 409`, `code 'plan_empty'`; `fetch` rejecting → `ApiError` `status 0`, `code 'network_error'`; a `502` with an HTML body → `ApiError` `status 502`, `code 'unexpected_response'`; a `401 unauthenticated` calls the registered handler exactly once and still rejects; a `401 invalid_credentials` does **not** call it; after `setUnauthenticatedHandler(null)` nothing is called; the module never touches `localStorage`/`sessionStorage` (spy on `Storage.prototype.setItem`, expect no calls across all cases).
  - `errors.test.ts`: `errorMessage` for each 409 code of the table below returns exactly that text; `rate_limited` with `retry_after_seconds: 30` → «تعداد درخواست‌ها زیاد است؛ ۳۰ ثانیه دیگر دوباره تلاش کنید.»; an unknown code with server message `'پیام'` → `'پیام'`; a non-`ApiError` → «خطای ناشناخته»; `fieldErrors` of `details.fields = {"tasks[1].title": "too_long", "tasks[1].weight": "out_of_range", "name": "required"}` with prefix `'tasks[1].'` → `{ title: «طولانی‌تر از حد مجاز است», weight: «خارج از محدودهٔ مجاز است» }`; `fieldMessage('end_date', 'too_long')` → «طول برنامه حداکثر ۳۶۶ روز است»; `fieldMessage('pin', 'must_be_4_digits')` → «PIN باید ۴ رقم باشد».
  - `endpoints.test.ts`: one table-driven test calling every endpoint function with `mockApi` and asserting method, path and body: e.g. `approvePlan(5)` → `POST /plans/5/approve` body `undefined`; `approvePlan(5, true)` → body `{replace_active: true}`; `setPin(3)` → `POST /students/3/pin` body `{}`; `setPin(3, '0042')` → body `{pin: '0042'}`; `listStudents(true)` → `GET /students?archived=true`; `listSubjects(2)` → `GET /students/2/subjects?archived=false`; `getSubjectHistory(2, 9)` → `GET /students/2/subjects/9/history`; list endpoints unwrap (`{students:[…]}` → array; `{subjects}`, `{plans}`, `{tasks}`, `{reports}` likewise).

Exact error copy (`errors.ts`):

| code | message |
|---|---|
| `plan_not_draft` | این کار فقط روی برنامهٔ پیش‌نویس ممکن است. |
| `plan_not_cancellable` | فقط برنامهٔ پیش‌نویس یا فعال را می‌توان لغو کرد. |
| `plan_not_editable` | تاریخ برنامهٔ بسته‌شده یا لغوشده قابل ویرایش نیست. |
| `plan_empty` | برنامهٔ بدون تسک را نمی‌توان تأیید کرد؛ ابتدا تسک اضافه کنید. |
| `active_plan_exists` | این دانش‌آموز هم‌اکنون یک برنامهٔ فعال دارد. |
| `draft_plan_exists` | این دانش‌آموز از قبل یک برنامهٔ پیش‌نویس دارد؛ همان را ویرایش کنید. |
| `plan_overlap` | بازهٔ این برنامه با برنامهٔ فعال یا بسته‌شدهٔ دیگری همپوشانی دارد. |
| `plan_referenced` | برنامهٔ بعدی بر پایهٔ این برنامه ساخته شده و حذف نمی‌شود؛ آن را لغو کنید. |
| `reports_outside_range` | با این تغییر، گزارش‌های ثبت‌شده بیرون از بازهٔ برنامه می‌افتند. |
| `subject_name_taken` | درسی با این نام برای این دانش‌آموز وجود دارد (درس‌های بایگانی‌شده هم حساب می‌شوند). |
| `student_archived` | این دانش‌آموز بایگانی شده است. |
| `plan_not_active` | فقط برنامهٔ فعال را می‌توان بست. |
| `plan_not_started` | این برنامه هنوز شروع نشده؛ به‌جای بستن، آن را لغو کنید. |
| `plan_not_completed` | این برنامه هنوز بسته نشده است. |
| `plan_not_latest` | فقط از آخرین برنامهٔ بسته‌شده می‌توان برنامهٔ بعدی ساخت. |
| `not_found` | موردی پیدا نشد؛ ممکن است حذف شده باشد یا به شما تعلق نداشته باشد. |
| `unauthenticated` | نشست شما پایان یافته است؛ دوباره وارد شوید. |
| `invalid_credentials` | ایمیل یا رمز عبور نادرست است. |
| `validation_failed` | لطفاً خطاهای فرم را برطرف کنید. |
| `payload_too_large` | حجم داده‌های ارسالی بیش از حد مجاز است. |
| `rate_limited` | تعداد درخواست‌ها زیاد است؛ {n} ثانیه دیگر دوباره تلاش کنید. (`{n}` = `formatCount(details.retry_after_seconds)`) |
| `origin_not_allowed` | درخواست از مبدأ نامعتبر رد شد؛ صفحه را دوباره بارگذاری کنید. |
| `internal_error` | خطای داخلی سرور؛ کمی بعد دوباره تلاش کنید. |
| `network_error` | ارتباط با سرور برقرار نشد. |
| `unexpected_response` | پاسخ نامعتبر از سرور دریافت شد. |

Field reasons: `required` «این فیلد الزامی است»; `too_long` «طولانی‌تر از حد مجاز است» (but `end_date` → «طول برنامه حداکثر ۳۶۶ روز است»); `invalid` «مقدار نامعتبر است»; `invalid_date` «تاریخ نامعتبر است»; `before_start` «تاریخ پایان نباید پیش از تاریخ شروع باشد»; `out_of_range` «خارج از محدودهٔ مجاز است»; `invalid_choice` «گزینهٔ نامعتبر»; `invalid_for_task_type` «واحد با نوع تسک سازگار نیست (تست فقط «سؤال»)»; `must_be_positive` «باید بزرگ‌تر از صفر باشد»; `duplicate` «تکراری است»; `unknown_subject` «درس نامعتبر است»; `subject_archived` «این درس بایگانی شده است»; `empty` «حداقل یک مورد لازم است»; `too_many` «تعداد موارد بیش از حد مجاز است»; `invalid_json` «داده‌های ارسالی نامعتبر است»; `must_be_4_digits` «PIN باید ۴ رقم باشد»; anything else «مقدار نامعتبر است».

- [ ] **Step 2: Run them to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm test -- src/api`
Expected: FAIL (modules missing).

- [ ] **Step 3: Implement the modules listed under Produces**

`apiRequest` reads the body as text, parses JSON only when the `Content-Type` is JSON, and treats an error response without the envelope as `unexpected_response`. Query strings are built in the endpoint functions (`?archived=${archived}`).

- [ ] **Step 4: Run tests, typecheck and lint**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend sh -c "npm test && npm run typecheck && npm run lint"`
Expected: all pass.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/api frontend/src/test
git commit -m "feat(web): add the typed API client, wire types, Persian error mapping and endpoint functions"
```

---

### Task 4: app shell — providers, routing, login, session guard, layout and logout

**Files:**
- Create: `frontend/src/app/{AppProviders.tsx,AppRoutes.tsx,Layout.tsx,NotFoundPage.tsx,queryClient.ts,useIdParam.ts,useDocumentTitle.ts}`, `frontend/src/auth/{AuthProvider.tsx,RequireAuth.tsx,LoginPage.tsx,safeNext.ts}`, `frontend/src/test/render.tsx`, placeholder pages (one `<h1>` each, replaced by later tasks): `src/features/dashboard/DashboardPage.tsx`, `src/features/students/{StudentsPage,NewStudentPage,StudentPage}.tsx`, `src/features/plans/PlanPage.tsx`, `src/features/review/{AnalysisPage,ReportsPage,SubjectHistoryPage}.tsx`
- Modify: `frontend/src/App.tsx`, `frontend/src/styles.css`
- Delete: `frontend/src/components/HealthStatus.tsx`, `frontend/src/api/health.ts`, `frontend/src/App.test.tsx`
- Test: `frontend/src/app/AppRoutes.test.tsx`, `frontend/src/auth/{LoginPage.test.tsx,safeNext.test.ts}`

**Interfaces:**
- Consumes: Task 3 (`apiRequest`, `setUnauthenticatedHandler`, `login`, `logout`, `me`, `qk`, `mockApi`), Task 2.
- Produces:
  - `createQueryClient(): QueryClient` — queries: `retry: (n, err) => !(err instanceof ApiError && err.status >= 400 && err.status < 500) && n < 2`, `refetchOnWindowFocus: true`, `staleTime: 30_000`; mutations: `retry: false`.
  - `<AppProviders queryClient?>` = `QueryClientProvider` + `AuthProvider`; `<App>` = `<BrowserRouter><AppProviders><AppRoutes/></AppProviders></BrowserRouter>`.
  - `useAuth(): { status: 'loading' | 'authenticated' | 'anonymous'; counselor: Counselor | null; signIn(email: string, password: string): Promise<void>; signOut(): Promise<void> }`.
  - `safeNext(next: string | null): string` — returns `next` only when it starts with `/` and its second character is neither `/` nor `\`, else `'/'`.
  - `useIdParam(name: string): number | null` (canonical positive decimal only, same rule as the backend's `resourceID`; otherwise `null` and the page renders `<NotFoundPage/>`).
  - `useDocumentTitle(title: string): void` → `document.title = \`${title} | دستیار مشاور کنکور\``.
  - Routes (all but `/login` inside `<RequireAuth><Layout/></RequireAuth>`): `/login`, `/` (DashboardPage), `/students`, `/students/new`, `/students/:studentId`, `/students/:studentId/subjects/:subjectId/history`, `/plans/:planId`, `/plans/:planId/analysis`, `/plans/:planId/reports`, `*` (NotFoundPage).
  - `test/render.tsx`: `renderApp(path: string): { user: UserEvent; queryClient: QueryClient }` (full `AppRoutes` in a `MemoryRouter` with fresh `AppProviders`, query retries off); `renderWithProviders(ui: ReactElement, opts?: { path?: string; route?: string })` (a single component under one `<Route path={route}>`).
  - `Layout`: skip link «پرش به محتوای اصلی» → `#main`; header with «دستیار مشاور کنکور», nav links «داشبورد» (`/`) and «دانش‌آموزان» (`/students`) using `NavLink` (`aria-current="page"`), the counselor's name, and a «خروج» button; `<main id="main" tabIndex={-1}>` with `<Outlet/>`.
  - `styles.css`: design tokens (colors with WCAG AA contrast on white for text, `--green`, `--yellow`, `--red` chip backgrounds with dark text), `.sr-only`, `:focus-visible` outline, `.num-negative`, logical properties only, responsive single column under 40rem.

- [ ] **Step 1: Write the failing tests**

  - `safeNext.test.ts`: `'/plans/3'` → itself; `'/students?archived=true'` → itself; `null`, `''`, `'//evil.example'`, `'/\\evil'`, `'https://evil.example'`, `'plans/3'` → `'/'`.
  - `LoginPage.test.tsx` (via `renderApp('/login?next=%2Fplans%2F7')` with `GET /auth/me` → 401 `unauthenticated` first): fields labelled «ایمیل» and «رمز عبور» (password `type="password"`, `autocomplete="current-password"`); submitting posts `POST /auth/login` with `{email, password}`; on 200 the app navigates to `/plans/7` (placeholder heading visible); `401 invalid_credentials` shows «ایمیل یا رمز عبور نادرست است.» in a `role="alert"` and keeps the typed email; `429 rate_limited` shows the retry message; the submit button is disabled while pending (a second click sends no second request).
  - `AppRoutes.test.tsx`: an anonymous visit to `/plans/7` (me → 401) lands on `/login` with `next=/plans/7`; an authenticated visit to `/` renders the layout with the counselor name and the dashboard placeholder; `/students/abc` and `/plans/0` render «صفحه پیدا نشد»; an unknown path renders the not-found page with a link «بازگشت به داشبورد»; clicking «خروج» calls `POST /auth/logout` and shows the login page, and still does so when logout answers 500; a `401 unauthenticated` from any later request (simulate by making the next `GET /dashboard` answer 401) moves to `/login?next=/` and the query cache is empty afterwards (`queryClient.getQueryCache().getAll().length === 0`); no `localStorage`/`sessionStorage` writes during login and logout.

- [ ] **Step 2: Run them to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm test -- src/app src/auth`
Expected: FAIL.

- [ ] **Step 3: Implement the shell listed under Produces, delete the health files**

`AuthProvider` registers `setUnauthenticatedHandler` in an effect and unregisters it on unmount; the handler calls `queryClient.clear()` and sets `anonymous`. `RequireAuth` renders a full-page `role="status"` «در حال بارگذاری…» while `loading`. `LoginPage` redirects an already authenticated user to `safeNext(next)`.

- [ ] **Step 4: Run tests, typecheck, lint and build**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend sh -c "npm test && npm run typecheck && npm run lint && npm run build"`
Expected: all pass (`index-html.test.ts` still green).

- [ ] **Step 5: Commit**

```bash
git add -A frontend/src
git commit -m "feat(web): add routing, the counselor login, the session guard and the app layout"
```

---

### Task 5: shared UI components — query states, status chip, numbers, Jalali display and field, dialogs, field messages, copy

**Files:**
- Create: `frontend/src/components/{QueryState.tsx,StatusChip.tsx,Num.tsx,JalaliDate.tsx,JalaliDateField.tsx,ConfirmDialog.tsx,FieldMessage.tsx,CopyButton.tsx,OneTimeSecretDialog.tsx,RouteNotice.tsx}`
- Test: `frontend/src/components/{components.test.tsx,JalaliDateField.test.tsx}`

**Interfaces:**
- Consumes: Tasks 2-4.
- Produces:
  - `<QueryState<T> query={UseQueryResult<T>} isEmpty?={(d: T) => boolean} emptyText?={string}>{(data: T) => ReactNode}</QueryState>` — pending: `role="status"` «در حال بارگذاری…»; error 404: «موردی پیدا نشد؛ ممکن است حذف شده باشد یا به شما تعلق نداشته باشد.» + link «بازگشت به داشبورد»; other errors: `role="alert"` with `errorMessage(err)` and a «تلاش دوباره» button calling `query.refetch()`; empty: `emptyText`.
  - `<StatusChip color={StatusColor | null} notStartedText?={string} />` — text from `COLOR_LABEL`, `data-color` attribute for styling; `null` → «شروع نشده» (or `notStartedText`) with a neutral style.
  - `<Pct value={number | null} />` and `<Score value={number | null} />` in `Num.tsx`: render `<bdi>` with `formatPct`; `Score` with `null` renders `—` with `aria-label="تستی زده نشده"`, a negative value adds `className="num-negative"`; `<Count value={number} />` with `formatCount`.
  - `<JalaliDate iso={string} weekday?={boolean} />` → `<time dateTime={iso}>{formatJalali(...)}</time>`.
  - `<JalaliDateField id label value={ISODate | ''} onChange={(iso: ISODate | '') => void} error?={string} optional?={boolean} yearRange?={[number, number]} />` — a `<fieldset>` with `<legend>{label}</legend>` and three labelled selects «روز», «ماه», «سال» (Persian digits, month names); default year range: current Jalali year − 1 … + 2 (from `tehranToday()`), widened to include the current value; when `optional`, a «بدون تاریخ» button clears to `''`; emits an ISO date only when all three parts are chosen; changing month/year clamps the day to `jalaliMonthLength`; `error` is rendered by `FieldMessage` and wired by `aria-describedby`.
  - `<ConfirmDialog open title confirmLabel tone?={'default' | 'danger'} busy?={boolean} error?={string} onConfirm onCancel>{children}</ConfirmDialog>` — `role="dialog"`, `aria-modal`, `aria-labelledby`, focus moves to the cancel button («انصراف») on open, Escape and the cancel button call `onCancel`, focus returns to the previously focused element on close, the confirm button is disabled while `busy`, `error` shows in a `role="alert"` inside the dialog.
  - `<FieldMessage id={string} message?={string} />` (renders nothing without a message); helper `fieldProps(id: string, message?: string)` → `{ id, 'aria-invalid': !!message, 'aria-describedby': message ? id + '-error' : undefined }`.
  - `<CopyButton text label />` — `navigator.clipboard.writeText`; announces «کپی شد» in a `role="status"`; on failure shows «کپی نشد؛ متن را دستی انتخاب کنید» and selects nothing else.
  - `<OneTimeSecretDialog open title secretLabel secret link? onClose />` — shows the PIN (Latin digits inside `<bdi dir="ltr">` so it can be read out exactly) and optionally the link with `CopyButton`s, and the warning «این PIN فقط همین یک بار نمایش داده می‌شود؛ آن را همین حالا به دانش‌آموز بدهید.»; the secret exists only in props.
  - `<RouteNotice />` — shows `location.state?.notice` once in a `role="status"` and clears it with `navigate(location.pathname, { replace: true, state: null })`.

- [ ] **Step 1: Write the failing tests**

  - `components.test.tsx`: `StatusChip` red → text «نیاز به توجه»; null → «شروع نشده»; `Score` null → text `—` and accessible name «تستی زده نشده»; `Score` `0` → `۰٪` without `num-negative`; `Score` `-33.33` → `−۳۳٫۳۳٪` with `num-negative`; `Pct` `86.67` → `۸۶٫۶۷٪`; `JalaliDate iso="2026-10-08"` → `<time datetime="2026-10-08">` with `۱۶ مهر ۱۴۰۵`; `QueryState` pending/404/500 (retry button calls `refetch`)/empty/data branches; `ConfirmDialog` focus lands on «انصراف», Escape calls `onCancel`, confirm disabled while `busy`, focus returns to the opener after closing; `CopyButton` calls `clipboard.writeText` with the text and announces «کپی شد»; `RouteNotice` shows the state notice once (re-render without state → gone).
  - `JalaliDateField.test.tsx`: with value `'2026-10-08'` the selects show ۱۶ / مهر / ۱۴۰۵; choosing day ۳۱ in فروردین ۱۴۰۵ then switching the month to مهر emits `jalaliToIso({1405,7,30})` (`'2026-10-22'`); choosing ۳۰ اسفند ۱۴۰۳ emits `'2025-03-20'`, then switching the year to ۱۴۰۴ clamps the day to ۲۹ and emits `'2026-03-20'` (1404/12/29); `optional` + «بدون تاریخ» emits `''`; an `error` prop sets `aria-invalid` on the selects and is announced via `aria-describedby`; each select is reachable by its label.

- [ ] **Step 2: Run them to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm test -- src/components`
Expected: FAIL.

- [ ] **Step 3: Implement the components listed under Produces**

- [ ] **Step 4: Run tests, typecheck and lint**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend sh -c "npm test && npm run typecheck && npm run lint"`
Expected: all pass.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/components frontend/src/styles.css
git commit -m "feat(web): add shared query-state, status, number, Jalali date and dialog components"
```

---

### Task 6: dashboard — student cards, status color with the current-day presentation, PIN lock badge

**Files:**
- Create: `frontend/src/features/dashboard/{cardView.ts,DashboardCard.tsx}`
- Modify: `frontend/src/features/dashboard/DashboardPage.tsx` (replace the placeholder)
- Test: `frontend/src/features/dashboard/{cardView.test.ts,DashboardPage.test.tsx}`

**Interfaces:**
- Consumes: `getDashboard`, `listStudents`, `qk.dashboard`, `qk.students(false)` (Task 3); `StatusChip`, `Pct`, `Count`, `JalaliDate`, `QueryState` (Task 5); labels and formatters (Task 2).
- Produces:

```ts
export type CardView =
  | { kind: 'no_plan' }
  | { kind: 'not_started'; startsOn: ISODate }
  | { kind: 'running'; day: number; planDays: number; todayPending: boolean; firstDayWithoutReport: boolean }
  | { kind: 'ready_to_close'; endedOn: ISODate };
export function describeActivePlan(p: ActivePlanStatus | null, today: ISODate): CardView;
```

  Rules: `null` → `no_plan`; `elapsed_days === 0` → `not_started`; `ready_to_close` → `ready_to_close`; otherwise `running` with `day = elapsed_days`, `todayPending = p.last_report_date !== today`, `firstDayWithoutReport = elapsed_days === 1 && reported_days === 0`.

- [ ] **Step 1: Write the failing tests**

  - `cardView.test.ts`: one case per rule; `todayPending` false when `last_report_date === today`; true when it is yesterday or `null`; `ready_to_close` wins over `todayPending`.
  - `DashboardPage.test.tsx` (`renderApp('/')`, `GET /dashboard` and `GET /students?archived=false` mocked, `today: '2026-10-08'`):
    - The day-2 case from Review Focus 1: `elapsed_days 2`, `plan_days 14`, `overall 7.14`, `expected 14.29`, `adherence 50`, `status_color 'red'`, `last_report_date '2026-10-07'` → the card shows `۷٫۱۴٪`, `۱۴٫۲۹٪`, `۵۰٪`, the chip «نیاز به توجه», the badge «گزارش امروز هنوز ثبت نشده» and «رنگ پس از ثبت گزارش امروز دوباره محاسبه می‌شود».
    - Same plan with `last_report_date '2026-10-08'` and `status_color 'green'`: no pending badge.
    - Day 1 without a report (`elapsed 1`, `reported 0`, `adherence 0`, `red`, `last_report_date null`): shows `۰٪` and «روز اول — هنوز گزارشی ثبت نشده».
    - Not started (`elapsed 0`, `adherence null`, `status_color null`, start `2026-10-10`): shows «شروع نشده» and «آغاز: ۱۸ مهر ۱۴۰۵», and no `٪` value for adherence.
    - `ready_to_close`: badge «آمادهٔ بستن» linking to `/plans/<id>`.
    - No active plan: «برنامهٔ فعالی ندارد» and a link to `/students/<id>`.
    - Exam countdown: `days_to_exam 123` → «۱۲۳ روز تا کنکور»; negative → «کنکور برگزار شده است»; `null` → nothing.
    - PIN lock: a `GET /students` item with `pin_locked_until` one hour after a fixed `Date.now()` (`vi.setSystemTime`) → badge «PIN قفل است»; a past timestamp → no badge; the dashboard still renders when `GET /students` fails (badge omitted, no error banner for it).
    - Empty: `students: []` → «هنوز دانش‌آموزی ثبت نکرده‌اید» with a link to `/students/new`.
    - Error: `GET /dashboard` 500 → `role="alert"` with «خطای داخلی سرور؛ کمی بعد دوباره تلاش کنید.» and a working «تلاش دوباره».
    - The legend text names the thresholds: «۹۰٪» and «۶۰٪» of expected progress and «پایبندی کمتر از ۵۰٪».
    - Each card's student name is a link to `/students/<id>` and the status is readable without color (chip text present).

- [ ] **Step 2: Run them to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm test -- src/features/dashboard`
Expected: FAIL.

- [ ] **Step 3: Implement `cardView.ts`, `DashboardCard.tsx`, `DashboardPage.tsx`**

`DashboardPage`: `useQuery({ queryKey: qk.dashboard, queryFn: getDashboard, refetchInterval: 60_000 })` and `useQuery({ queryKey: qk.students(false), queryFn: () => listStudents(false) })`; heading «داشبورد», today's Jalali date with weekday from `dashboard.today`, the legend, then a `<ul>` of cards (server order). A running card shows: overall vs expected (a `<progress>`-like bar with an expected-progress marker, both values as text), adherence with `reported_days`/`elapsed_days` («۱ از ۲ روز گزارش داده»), the chip, «<n> روز تا پایان برنامه» (`days_to_end`), and a link «مشاهدهٔ برنامه» to `/plans/<plan_id>`.

- [ ] **Step 4: Run tests, typecheck and lint**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend sh -c "npm test && npm run typecheck && npm run lint"`
Expected: all pass.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/features/dashboard
git commit -m "feat(web): add the counselor dashboard with status colors, the pending-report note and PIN lock badges"
```

---

### Task 7: students — list, create with the one-time PIN, profile edit, archive, PIN and access-link management

**Files:**
- Create: `frontend/src/features/students/{StudentForm.tsx,CredentialsSection.tsx}`
- Modify: `frontend/src/features/students/{StudentsPage.tsx,NewStudentPage.tsx,StudentPage.tsx}` (replace placeholders)
- Test: `frontend/src/features/students/{StudentsPage.test.tsx,StudentPage.test.tsx}`

**Interfaces:**
- Consumes: Task 3 student endpoints and invalidation rule; Task 5 components.
- Produces:
  - `<StudentForm initial?={StudentInput} submitLabel onSubmit={(in: StudentInput) => Promise<unknown>} error?={unknown} pending />` — fields «نام» (`name`), «رشته» (`track`), «پایه» (`grade`), «رتبهٔ هدف» (`target_rank`, optional, `inputMode="numeric"`, parsed with `parseLatinNumber`, a non-integer shows «عدد صحیح وارد کنید» without sending), «تاریخ کنکور» (`exam_date`, `JalaliDateField optional`); trims text; server field errors through `fieldErrors(error)`.
  - `StudentPage` layout (sections in order, each with its own `<h2>`): profile (view + «ویرایش» toggling `StudentForm`), «برنامه‌ها» (`<StudentPlansSection>` slot, filled by Task 9 — render nothing until then), «درس‌ها» (`<SubjectsSection>` slot, Task 8 — render nothing until then), «دسترسی دانش‌آموز» (`CredentialsSection`), archive.

- [ ] **Step 1: Write the failing tests**

  - `StudentsPage.test.tsx`: `/students` lists names linked to `/students/<id>`, track/grade, the active plan's Jalali range or «بدون برنامهٔ فعال», and «PIN قفل است» for a future `pin_locked_until`; a tab/toggle «بایگانی‌شده‌ها» fetches `GET /students?archived=true`; empty list text «دانش‌آموزی یافت نشد»; a link «دانش‌آموز جدید» to `/students/new`.
  - `NewStudentPage` (in `StudentsPage.test.tsx`): submitting sends `POST /students` with `{name, track, grade, target_rank: null, exam_date: null}`; typing `۱۲۰۰` into «رتبهٔ هدف» sends `1200`; choosing an exam date sends the ISO string; a 400 with `fields.name = 'too_long'` shows «طولانی‌تر از حد مجاز است» under «نام» with `aria-invalid`; on 201 the `OneTimeSecretDialog` shows the PIN `'0427'` and the full link `http://localhost:3000/s/<token>` (`window.location.origin` in jsdom) with copy buttons; closing the dialog navigates to `/students/<id>`; after closing, the PIN text is not in the document and `sessionStorage`/`localStorage` are empty.
  - `StudentPage.test.tsx` (`GET /students/4` mocked): the profile shows name, track, grade, target rank in Persian digits and the exam date in Jalali; «ویرایش» + save sends `PATCH /students/4` with the changed fields (clearing the exam date sends `exam_date: null`); access link shown as `origin + access_path` with a copy button; «PIN تصادفی جدید» → confirm dialog (text says the student's sessions are revoked and the lock is cleared) → `POST /students/4/pin` body `{}` → one-time dialog with the returned PIN; «تعیین PIN» with `12a4` shows «PIN باید ۴ رقم باشد» without sending, with `۱۲۳۴` sends `{pin: '1234'}` and shows «PIN تغییر کرد»; «ساخت لینک جدید» → confirm (the old link stops working, sessions revoked) → `POST /students/4/regenerate-token` → the new link `origin + '/s/' + token` replaces the old one; «بایگانی دانش‌آموز» → confirm → `POST /students/4/archive` → the page shows «بایگانی‌شده» and hides edit, PIN and link actions; `GET /students/4` 404 → the not-found state.

- [ ] **Step 2: Run them to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm test -- src/features/students`
Expected: FAIL.

- [ ] **Step 3: Implement the pages, `StudentForm` and `CredentialsSection`**

Mutations use `useMutation` and the Task 3 invalidation rule; every mutating button uses the mutation's `isPending`.

- [ ] **Step 4: Run tests, typecheck and lint**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend sh -c "npm test && npm run typecheck && npm run lint"`
Expected: all pass.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/features/students
git commit -m "feat(web): add student list, creation with the one-time PIN, profile editing, archiving and access management"
```

---

### Task 8: subjects — batch create, inline edit, archive and the archived list

**Files:**
- Create/Modify: `frontend/src/features/students/SubjectsSection.tsx` (and mount it in `StudentPage.tsx`)
- Test: `frontend/src/features/students/SubjectsSection.test.tsx`

**Interfaces:**
- Consumes: `listSubjects`, `createSubjects`, `patchSubject`, `archiveSubject`, `qk.subjects` (Task 3); Task 5 components.
- Produces: `<SubjectsSection studentId={number} archivedStudent={boolean} />` — a table of active subjects (name, «سطح اولیه» from `BASELINE_LABEL`, resource, note, a link «روند» to `/students/<sid>/subjects/<id>/history`, «ویرایش», «بایگانی»); an add form with 1..n rows («افزودن ردیف», «حذف ردیف») sent as one `POST` array; a toggle «نمایش درس‌های بایگانی‌شده» listing archived subjects read-only (history link kept). All write controls are hidden when `archivedStudent`.

- [ ] **Step 1: Write the failing tests**

  - Two filled rows send one `POST /students/4/subjects` with `[{name, baseline_level, resource: null, note: null}, {...}]` (blank resource/note → `null`); 201 refreshes the list (`GET .../subjects?archived=false` called again).
  - A 400 with `fields = {"subjects[1].name": "duplicate"}` marks only row 2's name with «تکراری است»; `409 subject_name_taken` shows its message with the archived-names hint; `400` with `fields.body = 'too_many'` shows «تعداد موارد بیش از حد مجاز است».
  - Inline edit sends `PATCH /subjects/9` with the changed fields only (clearing the note sends `note: null`).
  - Archive asks for confirmation (text: the name stays reserved and the history is kept) and then sends `POST /subjects/9/archive`; the subject moves to the archived list.
  - The history link has `href="/students/4/subjects/9/history"`.
  - With `archivedStudent` there is no add form, edit or archive button.
  - Empty state «هنوز درسی تعریف نشده است».

- [ ] **Step 2: Run them to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm test -- src/features/students/SubjectsSection`
Expected: FAIL.

- [ ] **Step 3: Implement `SubjectsSection` and mount it in `StudentPage`**

- [ ] **Step 4: Run tests, typecheck and lint**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend sh -c "npm test && npm run typecheck && npm run lint"`
Expected: all pass.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/features/students
git commit -m "feat(web): add subject management with batch creation, editing and archiving"
```

---

### Task 9: plans — student plan history, draft creation, plan page, date edit, task editor and every lifecycle action

The plan page and its actions change together (the status decides which editors and which actions exist), so they are one unit.

**Files:**
- Create: `frontend/src/features/plans/{StudentPlansSection.tsx,PlanHeader.tsx,TaskTable.tsx,TaskEditor.tsx,PlanActions.tsx}`
- Modify: `frontend/src/features/plans/PlanPage.tsx` (replace the placeholder), `frontend/src/features/students/StudentPage.tsx` (mount `StudentPlansSection`)
- Test: `frontend/src/features/plans/{StudentPlansSection.test.tsx,PlanPage.test.tsx,PlanActions.test.tsx}`

**Interfaces:**
- Consumes: Task 3 plan/task endpoints, `getStudent`, `listSubjects` and the invalidation rule; Task 5 components; `tehranToday`, `addDays`, `daysInclusive` (Task 2).
- Produces:
  - `<StudentPlansSection studentId archivedStudent />` — `GET /students/:id/plans` (server order: newest `end_date` first): status label, Jalali range, «<n> روز», and for a plan closed early «پایان برنامه‌ریزی‌شده: <Jalali planned_end_date>»; each row links to `/plans/<id>`; «برنامهٔ جدید» (hidden when archived or when a draft exists; then «ادامهٔ ویرایش پیش‌نویس» links to the draft) opens a form with two `JalaliDateField`s (defaults: start `tehranToday()`, end start + 13) and the computed length «<n> روز» → `POST /students/:id/plans` → navigate to `/plans/<new id>`.
  - `PlanPage` = `PlanHeader` + `PlanActions` + `TaskTable` (+ `TaskEditor` for drafts) + links «گزارش‌های روزانه» (`/plans/:id/reports`) and, for completed plans, «تحلیل برنامه» (`/plans/:id/analysis`); loads `GET /plans/:id`, then `GET /students/:student_id` for the name (breadcrumb link «<name>» → student page) and `GET /students/:sid/subjects?archived=false` for the editor.
  - `PlanHeader`: status, Jalali start/end and length; when `planned_end_date` is set «پایان واقعی: X — پایان برنامه‌ریزی‌شده: Y»; `previous_plan_id` → link «برنامهٔ قبلی»; for draft/active a «ویرایش تاریخ‌ها» form sending `PATCH /plans/:id` with both dates.
  - `TaskTable`: columns «درس», «عنوان», «نوع», «هدف» (`target_value` + unit label), «وزن», «انجام‌شده» (`done_so_far` + unit), «پیشرفت» (`Pct`), «سؤال کارشده» and «درصد تست» (`Score`; `—` for study tasks), «منبع» only when a task has `source: 'ai'`; rows grouped visually by `subject_name`; empty → «هنوز تسکی اضافه نشده است».
  - `TaskEditor` (drafts only): add rows (subject select from active subjects, title, type select, unit select limited by `UNITS_FOR_TYPE` and reset when the type changes, target with `inputMode="decimal"` parsed by `parseLatinNumber`, weight default `1`) sent as one `POST /plans/:id/tasks`; per-row field errors from `tasks[<i>].<field>`; inline edit of an existing task (`PATCH /tasks/:id`, changed fields only); delete with confirmation (`DELETE /tasks/:id`).
  - `PlanActions` by status (every button disabled while any action of the plan is pending):
    - draft: «تأیید و فعال‌سازی» → `POST approve`; on `409 active_plan_exists` a `ConfirmDialog` titled «جایگزینی برنامهٔ فعال» with the text «برنامهٔ فعال فعلی بسته می‌شود: اگر شروع شده باشد تا روز پیش از شروع این برنامه بسته و تحلیلش ذخیره می‌شود، و اگر هنوز شروع نشده باشد لغو می‌شود.» → confirm sends `approve` with `{replace_active: true}`; other 409s (`plan_empty`, `plan_overlap`, `reports_outside_range`, `student_archived`) show their messages inline. «لغو برنامه» (confirm) → `POST cancel`. «حذف پیش‌نویس» (danger confirm) → `DELETE` → navigate to the student page with notice «پیش‌نویس حذف شد»; `plan_referenced` shows its message.
    - active: «بستن برنامه و ساخت تحلیل» → confirm («اگر پایان برنامه نرسیده، تاریخ پایان امروز ثبت می‌شود و پس از بستن، دانش‌آموز دیگر نمی‌تواند برای این برنامه گزارش ثبت کند.») → `POST complete` → navigate to `/plans/:id/analysis` with notice «برنامه بسته شد و تحلیل ذخیره شد»; `plan_not_started` shows its message (cancel suggested). «لغو برنامه» (confirm).
    - completed: «ساخت پیش‌نویس برنامهٔ بعدی» → `POST generate-next` → navigate to `/plans/<draft id>` with notice «پیش‌نویس برنامهٔ بعدی ساخته شد؛ آن را بازبینی و تأیید کنید.» (201) or «این دانش‌آموز از قبل یک پیش‌نویس داشت؛ همان باز شد.» (`already_existed: true`); a draft with no tasks adds «هیچ تسکی کپی نشد (درس‌ها بایگانی شده‌اند)؛ پیش از تأیید تسک اضافه کنید.»; `plan_not_latest` and `student_archived` show their messages.
    - cancelled: no actions.
    - When the student is archived: only cancel, delete and complete remain (the API allows them), approve and generate-next are hidden with «دانش‌آموز بایگانی شده است».

- [ ] **Step 1: Write the failing tests**

  - `StudentPlansSection.test.tsx`: rows in server order with status labels and Jalali ranges; a completed plan with `planned_end_date` shows both dates; with an existing draft the «برنامهٔ جدید» button is replaced by the draft link; creating sends `POST /students/4/plans` with the chosen ISO dates (default end = start + 13 days, «۱۴ روز» shown) and navigates to `/plans/<id>`; `409 draft_plan_exists` and `400 end_date: too_long` show their messages.
  - `PlanPage.test.tsx`: a draft shows the editor; adding two task rows sends one `POST /plans/5/tasks` with `[{subject_id, title, task_type: 'test', target_value: 60, unit: 'question', weight: 2}, {..., task_type: 'study', unit: 'chapter', target_value: 5, weight: 1}]` (target typed as `۶۰`); switching a row's type from test to study resets the unit and offers only study units; a 400 with `tasks[1].target_value: must_be_positive` marks row 2 only; editing a title sends `PATCH /tasks/11` `{title}`; deleting asks first and sends `DELETE /tasks/11`; an active plan shows no editor and the live columns (`progress_pct 60` → `۶۰٪`, a study task's score `—`, a test task's `score_pct 0` → `۰٪`, `-20` → `−۲۰٪` with `num-negative`); a completed plan closed early shows «پایان واقعی» and «پایان برنامه‌ریزی‌شده»; date edit on an active plan with `409 reports_outside_range` shows its message; `GET /plans/5` 404 → not-found state; a non-numeric id (`/plans/x`) → not-found page without a request.
  - `PlanActions.test.tsx`: approve with 200 refreshes the plan (status «فعال»); approve → `409 active_plan_exists` → dialog → confirm sends a second request with `{replace_active: true}`; cancelling the dialog sends nothing; `409 plan_empty` shows its message; double-clicking «بستن برنامه…» confirm sends exactly one `POST /plans/5/complete` (button disabled while pending) and lands on `/plans/5/analysis` with the notice; `409 plan_not_started` shows «این برنامه هنوز شروع نشده؛ به‌جای بستن، آن را لغو کنید.»; generate-next 201 → navigate to `/plans/9` with the created notice; 200 `already_existed: true` → navigate to the existing draft with the existed notice (no error shown); a 201 draft with `tasks: []` adds the no-tasks hint; `409 plan_not_latest` shows its message; delete → `409 plan_referenced` shows its message and stays on the page; cancel → confirm → `POST /plans/5/cancel` → status «لغوشده» and no actions.

- [ ] **Step 2: Run them to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm test -- src/features/plans`
Expected: FAIL.

- [ ] **Step 3: Implement the components listed under Produces and mount `StudentPlansSection` in `StudentPage`**

`PlanPage` renders `<RouteNotice/>` under its heading. After any successful plan or task mutation apply the Task 3 invalidation rule (with the plan's `student_id`).

- [ ] **Step 4: Run tests, typecheck and lint**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend sh -c "npm test && npm run typecheck && npm run lint"`
Expected: all pass.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/features/plans frontend/src/features/students/StudentPage.tsx
git commit -m "feat(web): add plan history, the draft editor with batch tasks, and approve, replace, cancel, delete, complete and generate-next"
```

---

### Task 10: review views — plan analysis, daily reports with unreported days, subject history chart

**Files:**
- Create: `frontend/src/features/review/HistoryChart.tsx`
- Modify: `frontend/src/features/review/{AnalysisPage.tsx,ReportsPage.tsx,SubjectHistoryPage.tsx}` (replace placeholders)
- Test: `frontend/src/features/review/{AnalysisPage.test.tsx,ReportsPage.test.tsx,SubjectHistoryPage.test.tsx}`

**Interfaces:**
- Consumes: `getAnalysis`, `getPlanReports`, `getPlan`, `getSubjectHistory`, `getStudent` (Task 3); Task 5 components; `datesInRange`, `tehranToday` (Task 2).
- Produces:
  - `AnalysisPage` (`/plans/:planId/analysis`): `<RouteNotice/>`; summary: «پیشرفت کل» (`Pct`), «پایبندی به گزارش‌دهی» (`Pct` + «<reported_days> از <plan_days> روز»), `StatusChip` (completed absolute color), the plan range from `GET /plans/:id` with the planned-end line when `planned_end_date` is set; `stored: false` → note «این تحلیل هنگام بستن ذخیره نشده و اکنون از داده‌های خام محاسبه شده است؛ روزهای پس از پایان واقعی برنامه هم در شمار روزها آمده‌اند.»; AI: `ai_summary` when present, else «تحلیل کیفی هنوز در دسترس نیست»; subjects table in server order: «درس» (link to history), «سطح اولیه», «تکمیل» (`Pct`), «درصد تست» (`Score`), «سؤال کارشده» (`Count`), «روند» (`TREND_LABEL`), «اولویت» (`PRIORITY_LABEL`, `high` rows marked with text, not color alone), `ai_notes` when present; `409 plan_not_completed` → «این برنامه هنوز بسته نشده است.» with a link back to the plan; links to reports and to the plan.
  - `ReportsPage` (`/plans/:planId/reports`): loads the plan (task titles, range) and its reports; one row per day from `start_date` to `min(end_date, tehranToday())`, newest first; a reported day shows its note (plain text with preserved line breaks, never HTML) and entries by task title: study «<amount> <unit>», test «درست <c> · غلط <w> · نزده <b>»; an unreported past day shows «گزارش نداده»; today without a report shows «امروز — هنوز گزارش نداده»; a plan that has not started shows «برنامه هنوز شروع نشده است»; header counts «<n> روز گزارش از <m> روز».
  - `SubjectHistoryPage` (`/students/:studentId/subjects/:subjectId/history`): heading «روند درس <subject_name>», link back to the student; `HistoryChart` + a table (Jalali range, `Pct` completion, `Score`, `Count` attempted, link to the plan's analysis); empty → «هنوز برنامهٔ بسته‌شده‌ای با این درس وجود ندارد».
  - `<HistoryChart points={HistoryPoint[]} />`: inline SVG `role="img"` with an `aria-label` summarising the last point («آخرین برنامه: تکمیل ۸۶٫۶۷٪، درصد تست ۵۰٪»); x = plan order, y from `min(0, lowest score)` to 100 with a zero line; one polyline for completion and one for score, the score line broken at `null` points; a circle per non-null value; a text legend; no axis labels rendered in Latin digits.

- [ ] **Step 1: Write the failing tests**

  - `AnalysisPage.test.tsx`: the §6-8 example (`overall 86.67`, `adherence 100`, `reported 3`, `plan_days 3`, subject `completion 86.67`, `score 50`, `attempted 60`, `trend 'improving'`, `priority 'low'`) renders `۸۶٫۶۷٪`, `۱۰۰٪`, «۳ از ۳ روز», `۵۰٪`, `۶۰`, «رو به بهبود», «پایین»; a subject with `score_pct null` shows `—` with «تستی زده نشده», one with `-33.33` shows `−۳۳٫۳۳٪` with `num-negative`, one with `0` shows `۰٪`; `stored: false` shows the note; `ai_summary: null` shows «تحلیل کیفی هنوز در دسترس نیست»; `planned_end_date` set shows both end dates; `409 plan_not_completed` shows the message and the back link; the notice from completion (location state) is shown once.
  - `ReportsPage.test.tsx` (fake system time `2026-10-08T08:00:00Z`, plan `2026-10-05..2026-10-14`, reports on 10-05 and 10-07): rows for 10-08 … 10-05 only (no future days); 10-08 «امروز — هنوز گزارش نداده»; 10-06 «گزارش نداده»; 10-07 shows the entries with task titles and the note; a note containing `<b>x</b>` is shown as literal text; a test entry renders «درست ۱۲ · غلط ۶ · نزده ۳»; a study entry «۲٫۵ فصل»; the header says «۲ روز گزارش از ۴ روز»; empty reports for a future plan → «برنامه هنوز شروع نشده است».
  - `SubjectHistoryPage.test.tsx`: three points (scores `38`, `null`, `50`) → the table has three rows with `۳۸٪`, `—`, `۵۰٪`; the chart has 5 circles (3 completion + 2 score) and the score line is split into two segments; the chart's accessible name mentions the last point; zero points → the empty text and no chart; `404` → not-found state.

- [ ] **Step 2: Run them to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm test -- src/features/review`
Expected: FAIL.

- [ ] **Step 3: Implement the pages and `HistoryChart`**

- [ ] **Step 4: Run tests, typecheck and lint**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend sh -c "npm test && npm run typecheck && npm run lint"`
Expected: all pass.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/features/review
git commit -m "feat(web): add the plan analysis, daily reports and subject history views"
```

---

### Task 11: documentation, smoke check for SPA deep links, and full verification

**Files:**
- Modify: `README.md`, `scripts/smoke.sh`

**Interfaces:**
- Consumes: everything above.
- Produces: README section «Counselor web app» (English, like the rest of the README): how to open it (dev `http://localhost:5173`, prod-like `http://localhost`), log in with the account from `create-counselor`, the screen list and routes, the conventions (Persian, RTL, Jalali display of Gregorian API dates, Persian digits, Tehran "today"), the dashboard color legend and the pending-today note (design decision 2), the security notes (httpOnly cookie only, nothing in web storage, PIN shown once), and the frontend test/lint/build commands; `scripts/smoke.sh` step 6.

- [ ] **Step 1: Add the smoke step**

`scripts/smoke.sh`, before `SMOKE OK`: `echo "6) a counselor deep link (/plans/1) serves the SPA shell"`, `page=$(curl -fsS "${retry[@]}" "$base/plans/1")`, `grep -q 'dir="rtl"' <<<"$page"`.

- [ ] **Step 2: Write the README section**

- [ ] **Step 3: Full frontend verification**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend sh -c "npm ci && npm run typecheck && npm run lint && npm test && npm run build"`
Expected: every step succeeds (this is exactly the CI `frontend` job).

- [ ] **Step 4: Full backend verification (Task 1 touched it)**

Run: `docker compose -f docker-compose.dev.yml run --rm backend sh -c "gofmt -l ./ && go vet ./... && go test ./... -race -count=1"`
Expected: no gofmt output, all `ok`.

- [ ] **Step 5: Production image build and smoke**

Run: `docker compose build nginx` then, only if a production-like `.env` is already in place (never create or edit `.env`), `docker compose up -d --build --wait` and `bash scripts/smoke.sh`.
Expected: the nginx image builds (it runs `npm ci && npm run build`); smoke prints `SMOKE OK` including step 6. If no prod-like `.env` exists, record that the smoke run was skipped.

- [ ] **Step 6: Manual walkthrough in the dev stack**

With `docker compose -f docker-compose.dev.yml up` running and a counselor created (README command), in a browser at `http://localhost:5173`: log in → create a student (PIN shown once) → add two subjects → create a draft for today with two tasks → approve → dashboard shows the card with «گزارش امروز هنوز ثبت نشده» → complete the plan → analysis page → generate-next → draft opens with the copied tasks → reports page lists today as not reported → subject history shows one point → log out → reloading `/` lands on `/login`. Check keyboard-only navigation (Tab through the dashboard, open and close a confirm dialog with Escape) and that the page reads right-to-left with Persian digits. Expected: every step behaves as described; note anything that does not as a finding.

- [ ] **Step 7: Commit**

```bash
git add README.md scripts/smoke.sh
git commit -m "docs: document the counselor web app and smoke-test SPA deep links"
```
