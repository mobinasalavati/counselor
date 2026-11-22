# Phase 8 — Student Web App Implementation Plan
> phased-delivery: stage=phase-plan phase=8 roadmap=docs/superpowers/plans/2026-10-07-exam-counselor-assistant-roadmap.md planning_baseline=1d718884fcfd739b495f47c9f0a6b570fd4764ab status=complete

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A student opens the private link `/s/<access_token>` on a phone, enters the 4-digit PIN, sees the active plan with each task's progress, and files or corrects the daily report of any reportable day (today and the backfill window), in the same Persian, right-to-left, Jalali-dated style as the counselor app, against the existing Phase 3/5 student API.

**Architecture:** One Vite build and one `index.html`. `src/App.tsx` splits on the pathname: the student paths (`/s/<token>` and `/me/...`) lazy-load `src/student/StudentApp.tsx` (its own query client, session provider and routes), everything else lazy-loads the unchanged counselor app, so neither audience downloads the other's code. nginx serves the SPA shell for exactly `GET /s/<43-char token>` (a regex location; every other `/s/` request stays proxied to the backend), and the Vite dev proxy forwards only the two student POSTs. The API layer gains `PUT`, a root-relative request for the `/s/...` POSTs, the student wire types and endpoints. No backend change.

**Tech Stack:** React 19, Vite 8, TypeScript 7 strict, Vitest 5 + jsdom + Testing Library + user-event, Biome 2.6.8, react-router 7 (declarative, imports from `'react-router'`), @tanstack/react-query 5, jalaali-js, @fontsource/vazirmatn — all already installed; nginx (alpine image, `nginx/nginx.conf`). No new dependency.

**Spec:** `docs/superpowers/specs/2026-10-07-exam-counselor-assistant-design-v2.md` — §1 (0 % and "not reported" are never shown the same), §3-1 (Tehran "today", Gregorian storage, Jalali display, Persian display digits, Latin/any digits in input, `dir="rtl"`, Vazirmatn self-hosted), §3-2 (backfill up to `REPORT_BACKFILL_DAYS` = 7, inside the plan range, never for a completed plan; upsert), §3-3 (error envelope; "401 → redirect to the PIN page"), §4 (`Referrer-Policy: no-referrer`, token kept out of logs), §7-2 (link → PIN page → `st_session`, 30 days), §7-3 (5 failures → 15-minute lock, 10 verify-pin/min per token), §8-1 (every number computed in Go), §9 steps 4 and 10, §10 (student routes: `GET /s/:access_token` is the app's PIN page). Roadmap: Phase 8 milestone and its Phase 1/3 carry-overs. API reality: `README.md` («Authentication and access security», «Student daily reporting (student API)»), `backend/internal/httpapi/{auth_routes.go,student_auth.go,student_work_routes.go,student_work_api.go,errors.go}`, `backend/internal/reporting/{read.go,upsert.go,validate.go}`. Structure and conventions model: `docs/superpowers/plans/2026-11-21-phase-7-counselor-web-app.md`.

## Global Constraints

Every task's requirements include these.

- **Language and direction (spec §3-1):** every visible string is Persian; `<html lang="fa" dir="rtl">` stays (`src/index-html.test.ts`); Vazirmatn from `@fontsource/vazirmatn` only. CSS uses logical properties only (`margin-inline-start`, `padding-inline`, `inset-inline-end`, `text-align: start`), never `left`/`right`. The student UI addresses the student politely with «شما».
- **Mobile first:** student styles are written for a 360-px-wide screen first and widened with `@media (min-width: 40rem)`; every tap target is at least `2.75rem` tall; every input has `font-size: 1rem` or more (no iOS zoom); numeric inputs are `type="text"` with `inputMode="decimal"` (amount) or `inputMode="numeric"` (counts, PIN) so Persian keyboards work.
- **Digits:** display goes through `src/lib/format.ts` / `src/lib/digits.ts` (and `<Pct>`, `<Count>`, `<JalaliDate>`); inputs accept Latin, Persian and Arabic-Indic digits and are normalized with `toLatinDigits` / `parseLatinNumber` before validation; the API receives Latin numbers. No `toLocaleString()` in components.
- **Dates:** API and state carry Gregorian `YYYY-MM-DD`; Jalali only via `src/lib/jalali.ts`, `<JalaliDate>`. Calendar arithmetic only through `src/lib/dates.ts`. In the student app "today" is **always** the server's `today` from `GET /s/me/plan`, and the reportable days are exactly `earliest_report_date..latest_report_date` from the same response; the browser clock is never used for either.
- **Numbers as the API returns them (spec §8-1):** `progress_pct`, `done_so_far`, `correct_total`, `wrong_total`, `blank_total` are shown as sent; the UI never recomputes progress, never caps `done_so_far`, and shows no score (the student view has none).
- **NULL versus 0 (spec §1):** in the report form an empty field means "not reported for this task" (the entry is omitted), `0` means "reported zero" (an entry with `0`); a day with a report is «ثبت شده», a day without one «ثبت نشده», and the two never look alike.
- **Auth (spec §7-2):** the session is the httpOnly `st_session` cookie only. The access token from the link lives only in React state (the student session provider); nothing auth-related (token, PIN, profile) is written to `localStorage`, `sessionStorage`, IndexedDB, a cookie set by script, or a query string. The PIN lives only in the PIN input's component state and is cleared after every attempt. `fetch` uses `credentials: 'same-origin'` and relative URLs, so the browser's `Origin` header satisfies the backend's Origin check.
- **Errors (spec §3-3):** every failure is an `ApiError`; the student-facing text comes from `studentErrorMessage` (Task 2), falling back to `errorMessage`. Field reasons map through `fieldMessage`. A `401 unauthenticated` anywhere goes to the PIN page when the token is known, else to the session-ended page (Task 3).
- **States:** every data view has a loading state (`role="status"`), an error state (`role="alert"` + «تلاش دوباره») and an explicit empty state; every mutating button is disabled while its request is pending.
- **Accessibility:** labels on every input; field errors via `fieldProps`/`<FieldMessage>` (`aria-describedby`, `aria-invalid`); dialogs through the existing `ConfirmDialog`; skip link to `#main`; one `<h1>` and a `document.title` per page; status is never conveyed by color alone.
- **Paths:** the counselor SPA keeps its routes. Student SPA routes are `/s/:token` (the PIN page; the only SPA path under `/s/`, see design decision 1) and `/me`, `/me/report/:date`. No other SPA path may start with `/s/` or `/api/`.
- **Libraries:** none added. No MSW; tests stub `fetch` through `src/test/mockApi.ts`.
- **Tooling runs only in Docker**, from `<repo root>`: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend <cmd>` (`npm test`, `npm test -- src/student`, `npm run typecheck`, `npm run lint`, `npm run build`). The host has no Node or Go. Never `down -v`; never run compose commands concurrently. Persian text only through the Write/Edit tools, never shell heredocs.
- **Out of scope:** any backend change; counselor screens (except the two shared-component props in Task 2); AI features (Phase 9); TLS, CSP, cache headers, nginx `limit_req` (Phase 10).

## Review Focus

Inputs and conditions the spec implies but does not spell out, most likely to bite first; each has a test in the named task.

1. **Empty versus zero in the report form, and editing an existing report** (`PUT` is a full replacement): an empty field omits the entry, `0` sends `0`, a prefilled value that the student clears is omitted (so the server deletes it), a test task with only one or two of the three counts filled is blocked client-side, and a submission with no entries and no note asks for confirmation before recording a "day without study": Task 5.
2. **The day rolling over while the page is open** (Tehran midnight) or a browser clock that disagrees with Tehran: the screen labels "today" from the server's `today`, never `new Date()`; a `PUT` answered `400` with `date: too_old | in_the_future | outside_plan_range` shows the mapped message, keeps the typed values and refetches the plan so the day list moves: Tasks 4 and 5.
3. **PIN lockout and the verify-pin limit:** `429 pin_locked` / `429 rate_limited` with `details.retry_after_seconds` disable the submit button with a visible countdown until it runs out; `401 invalid_credentials` clears the PIN and refocuses it; a PIN typed with Persian digits (`۱۲۳۴`) is sent as `1234`; a 3-digit or non-digit PIN never reaches the server: Task 3.
4. **Shared phone / someone else's link while signed in:** opening `/s/<token-B>` with student A's session shows «شما با نام A وارد شده‌اید» with «ادامه», and the PIN form; verifying B's PIN clears every cached query before B's data loads, so A's plan never appears under B: Task 3.
5. **The session ending mid-use** (`401 unauthenticated` from a refetch or from the `PUT`): the query cache is cleared, the student lands on `/s/<token>` with «نشست شما پایان یافته است؛ دوباره PIN را وارد کنید.» when the token is known (link opened in this tab), otherwise on the session-ended page that tells them to reopen their link; after the PIN they land on `/me`: Task 3.

## Ground truth at the start of Phase 8 (from `git log c7c2d685c14667ecc8bbbc0fb36e6e5c74a00d8e..HEAD --stat`, HEAD `1d71888`)

Phase 6 was already complete at `c7c2d68`; the range is Phase 7: its plan (`f3299a1`), the one backend addition (`54646c2`, `last_report_date` on the dashboard card), the frontend build-up (`8324414` libs/lint, `9684e54` API layer, `d218d36` routing/login/layout, `de1911a` shared components, `8bae2f8` dashboard, `d64ccb5`/`697836e` students and subjects, `6a5a211` plans, `c019ef4` review views), fix commits (`0bec6fb`, `74060d9`, `d10db19`, `325f011`), docs + smoke step 6 (`be90cce`) and the completion marker (`1d71888`). Nothing under `backend/internal/reporting`, `backend/internal/httpapi/student_*`, `nginx/` or `docker-compose*.yml` changed in the range.

- **Frontend reality:** `src/App.tsx` = `<BrowserRouter><AppProviders><AppRoutes/></AppProviders></BrowserRouter>`; `AppProviders` = QueryClientProvider + counselor `AuthProvider` (calls `GET /auth/me` on mount). `src/api/client.ts`: `apiRequest(method: 'GET'|'POST'|'PATCH'|'DELETE', path relative to /api/v1, body?)`, `ApiError`, a single module-level `setUnauthenticatedHandler` (called on `401 unauthenticated` only). `src/api/errors.ts`: `errorMessage`, `fieldErrors(err, prefix)`, `fieldMessage(field, reason)`, `isApiError`; its `CODE_MESSAGES` are counselor-worded (`invalid_credentials` = email/password, `plan_not_active` = "only an active plan can be closed"). `src/test/mockApi.ts` keys routes by `'METHOD /path'` after stripping `/api/v1` (other paths are used raw) and records `calls[{method,path,body}]`. `src/test/render.tsx`: `renderApp`, `renderWithProviders`, internal `LocationProbe`. `src/test/fixtures.ts`: `TODAY = '2026-10-08'`, `aReport`, etc. Components: `QueryState` (its 404 branch links to `/` «بازگشت به داشبورد»), `Pct`, `Score`, `Count`, `JalaliDate`, `StatusChip`, `ConfirmDialog`, `Modal`, `FieldMessage`/`fieldProps`, `RouteNotice` (one-shot `state.notice`). `src/app/useDocumentTitle.ts`: `APP_NAME = 'دستیار مشاور کنکور'`, `useDocumentTitle(title)`. `vite.config.ts` proxies only `/api/v1` (`changeOrigin: true`); `tsconfig.json` includes `src` and `vite.config.ts`.
- **Student API (unchanged since Phase 5):** `POST /s/:access_token/verify-pin` `{pin}` → `204` + `st_session` (30 days); `400 validation_failed` `pin: must_be_4_digits`; `401 invalid_credentials` (unknown token, archived student and wrong PIN alike); `429 pin_locked` + `details.retry_after_seconds` (after 5 failures, 15 minutes); `429 rate_limited` + `retry_after_seconds` (10/min per token, 60/min per client). `POST /s/logout` → `204`, always clears the cookie. `GET /api/v1/s/me` → `{name, track, grade}`. `GET /api/v1/s/me/plan` → `{plan:{id,start_date,end_date,activated_at}, tasks:[{id,subject_id,subject_name,title,task_type,target_value,unit,weight,done_so_far,progress_pct,correct_total,wrong_total,blank_total}], today, earliest_report_date, latest_report_date}` or `409 plan_not_active`. `GET /api/v1/s/me/reports` (default window today−7..today) → `{reports:[Report]}` across all the student's plans. `PUT /api/v1/s/me/reports/:date` `{note, entries:[{task_id, amount} | {task_id, correct, wrong, blank}]}` → `200 Report`; field reasons `date: invalid_date|in_the_future|too_old|outside_plan_range`, `note: too_long|invalid`, `entries: too_many`, `entries[i].task_id: required|duplicate|unknown_task`, `entries[i].amount: invalid_number`, `entries[i].correct|wrong|blank: required|invalid_count`, `entries[i]: mixed_shape|empty_entry|shape_mismatch`; `409 plan_not_active`, `409 student_archived`. Every `/api/v1/s/me*` route answers `401 unauthenticated` without a live session (also for an archived student). Limits: amount ≥ 0, ≤ 2 decimals, ≤ 99,999,999.99; counts integers 0..1,000,000; note ≤ 2000 characters; ≤ 100 entries. The access link is `access_path` = `/s/<token>`; tokens are 43 base64url characters (`auth.NewAccessToken`).
- **nginx:** server-level `Referrer-Policy: no-referrer` (no `add_header` inside locations); `location /s/` proxies to the backend with `access_log off`; `location /` is the SPA fallback. `scripts/smoke.sh` steps 1-6; CI `compose-smoke` runs it against `docker compose up`.

## Design decisions (recorded so reviewers can challenge them)

1. **Ruling — student path scheme.** The link stays `/s/<token>`: spec §10 fixes `GET /s/:access_token` as the app's PIN page, the backend's `AccessPathPrefix` produces it, and counselors have already copied such links. Because nginx proxies `/s/` to the backend, nginx gets one **regex** location `^/s/[A-Za-z0-9_-]{43}/?$` that serves `index.html` with `access_log off` (regex locations win over the `/s/` prefix location). It cannot shadow a backend route: the backend has no `GET /s/<token>`, and `/s/logout` and `/s/<token>/verify-pin` do not match. This is the roadmap's preferred option and the **only** SPA path under `/s/`; every page after the PIN lives under `/me` (`/me`, `/me/report/:date`), which nginx's existing `location /` fallback already serves and which no backend route uses. After a successful PIN the app `navigate('/me', { replace: true })`, so the token leaves the address bar and the history entry. Changing the link format instead was rejected (backend change, invalidates sent links, contradicts §10).
2. **Ruling — one bundle, two lazy apps.** `src/App.tsx` reads the pathname and renders `<StudentApp/>` for student paths (`isStudentPath`), else `<CounselorApp/>`, both `React.lazy` with a shared `<Suspense>` fallback. One `index.html` keeps the nginx/Vite fallback unchanged and the RTL test single; lazy chunks keep the plan editor off students' phones and the student code off the counselor's. A separate Vite entry (multi-page) was rejected: it needs per-entry nginx and dev-server rewrites for no user-visible gain. Because the switch is a plain conditional (not two `<Route>` elements), `StudentApp` stays mounted while moving from `/s/<token>` to `/me`, so the in-memory token and query client survive that navigation.
3. **Ruling — the token in memory only, and "401 → PIN page".** The access token is not stored anywhere persistent (Global Constraints). When the student opened the link in this tab, a `401` sends them to `/s/<token>` (spec §3-3); after a reload of `/me` the token is unknown, so a `401` shows the session-ended page «برای ورود دوباره، لینک اختصاصی‌ای را که مشاورتان فرستاده باز کنید.» With a 30-day session this is rare. **Flagged for the user.**
4. **Ruling — an existing session on the PIN page.** Opening `/s/<token>` while `GET /s/me` succeeds does not auto-forward (the cookie may belong to another student on a shared phone; the API cannot compare it with the token). The page shows «شما با نام <name> وارد شده‌اید.» with a primary «ادامه» link to `/me`, above the PIN form for signing in as the link's owner.
5. **Ruling — the dev proxy.** `vite.config.ts` adds two regex proxy keys, `^/s/[^/]+/verify-pin$` and `^/s/logout$`, with the same target and `changeOrigin: true` as `/api/v1`; `GET /s/<token>` falls through to Vite's SPA fallback. A unit test pins the keys.
6. **Ruling — error log scrubbing (roadmap Phase 3 carry-over).** Both `/s/` locations set `error_log /var/log/nginx/error.log crit;` so upstream errors (logged at `error` with the request line, i.e. the token) are not printed for `/s/`; the regex location never contacts an upstream anyway. CI checks that a smoke token never appears in the nginx logs.
7. **The today page** (`/me`) shows the plan's Jalali range, the server's today, one row per reportable day (newest first; «امروز» / «دیروز» / weekday + date) with «ثبت شده» or «ثبت نشده» and a link to the day's form, then a card per task with the API's `progress_pct` (a `<progress>` plus `<Pct>`), `done_so_far` «از» `target_value` + unit, and for test tasks «درست / غلط / نزده» totals. A plan that has not started shows «برنامهٔ شما از <date> شروع می‌شود؛ از همان روز می‌توانید گزارش ثبت کنید.»; a plan whose reportable window has closed shows «مهلت ثبت گزارش برای این برنامه تمام شده است.»; `409 plan_not_active` is an empty state «هنوز برنامهٔ فعالی برای شما ثبت نشده است.», not an error.
8. **The report form** (`/me/report/:date`) prefills from that day's report (from `GET /s/me/reports`, filtered by `plan_id`), builds the body with a pure function, maps server field errors `entries[i].…` back to the task they were sent for, and on success invalidates the plan and reports queries and returns to `/me` with the notice «گزارش <Jalali date> ثبت شد.»
9. **Lock countdown:** the lock end is `Date.now() + retry_after_seconds * 1000`, kept in component state; a 1-second interval re-renders the remaining time with `formatDuration` (Task 2) in an element without `aria-live`, while the one-time alert carries the message; the button re-enables when the time is up. A reload forgets the countdown; the server still enforces the lock and answers `429` again.

## API consumed by this phase

Everything in "Ground truth", unchanged. No backend task.

## File structure

Create (all under `frontend/src/`):
- `RootSwitch.tsx` + `RootSwitch.test.tsx`; `app/CounselorApp.tsx`; `vite-config.test.ts`
- `api/student.ts`
- `student/paths.ts` + `paths.test.ts`; `student/StudentApp.tsx`, `StudentSession.tsx`, `RequireStudentSession.tsx`, `StudentLayout.tsx`, `SessionEndedPage.tsx`, `StudentNotFound.tsx`, `PinPage.tsx`, `studentErrors.ts`; `student/TodayPage.tsx`, `DayList.tsx`, `TaskProgressList.tsx`, `planView.ts`; `student/ReportPage.tsx`, `ReportTaskFields.tsx`, `reportForm.ts`
- Tests: `student/{PinPage,StudentApp,TodayPage,ReportPage}.test.tsx`, `student/{planView,reportForm,studentErrors}.test.ts`

Modify: `frontend/src/App.tsx`, `frontend/src/api/{client.ts,client.test.ts,types.ts,errors.ts,errors.test.ts,endpoints.test.ts}`, `frontend/src/lib/{format.ts,format.test.ts}`, `frontend/src/components/QueryState.tsx` (+ `components.test.tsx`), `frontend/src/app/useDocumentTitle.ts`, `frontend/src/test/{mockApi.ts,render.tsx,fixtures.ts}`, `frontend/src/styles.css`, `frontend/vite.config.ts`, `nginx/nginx.conf`, `scripts/smoke.sh`, `.github/workflows/ci.yml`, `README.md`.

---

### Task 1: serving the student paths — nginx token location, Vite dev proxy, the root app switch, smoke and CI checks

**Files:**
- Modify: `nginx/nginx.conf`, `frontend/vite.config.ts`, `frontend/src/App.tsx`, `scripts/smoke.sh`, `.github/workflows/ci.yml`
- Create: `frontend/src/student/paths.ts`, `frontend/src/app/CounselorApp.tsx`, `frontend/src/RootSwitch.tsx`, `frontend/src/student/StudentApp.tsx` (placeholder: `<h1>ورود دانش‌آموز</h1>`, replaced in Task 3)
- Test: `frontend/src/student/paths.test.ts`, `frontend/src/RootSwitch.test.tsx`, `frontend/src/vite-config.test.ts`

**Interfaces:**
- Consumes: existing `AppProviders`, `AppRoutes`, `mockApi`, `apiError`.
- Produces:
  - `paths.ts`: `STUDENT_HOME = '/me'`; `isStudentPath(pathname: string): boolean` (true for `/^\/s\/[^/]+\/?$/` and `/^\/me(\/|$)/`); `isAccessToken(s: string): boolean` (`/^[A-Za-z0-9_-]{43}$/`); `pinPath(token: string): string` (`/s/${token}`); `reportPath(date: ISODate): string` (`/me/report/${date}`).
  - `CounselorApp({ queryClient?: QueryClient })` = `<AppProviders queryClient><AppRoutes/></AppProviders>` (named export).
  - `StudentApp({ queryClient?: QueryClient })` (named export; full version in Task 3).
  - `RootSwitch()` — `useLocation().pathname` → lazy `StudentApp` or lazy `CounselorApp` inside one `<Suspense fallback={<div className="page-status" role="status">در حال بارگذاری…</div>}>`; lazy imports map the named exports (`import('./student/StudentApp').then((m) => ({ default: m.StudentApp }))`). `App` = `<BrowserRouter><RootSwitch/></BrowserRouter>`.

- [ ] **Step 1: Write the failing tests**

  - `paths.test.ts`: `isStudentPath` true for `'/s/' + 'A'.repeat(43)`, `'/s/abc/'`, `'/me'`, `'/me/'`, `'/me/report/2026-10-08'`; false for `'/'`, `'/meeting'`, `'/students'`, `'/s/abc/verify-pin'`, `'/s/'`, `'/plans/1'`. `isAccessToken('A'.repeat(43))` true; 42 or 44 characters, `'+'`/`'/'` inside, empty → false.
  - `RootSwitch.test.tsx` (MemoryRouter + `<RootSwitch/>`, `mockApi`): at `/s/<43 A>` the student placeholder heading appears (`findByRole('heading', { name: 'ورود دانش‌آموز' })`) and **no** `GET /auth/me` was requested; at `/plans/1` with `GET /auth/me` → `apiError(401, 'unauthenticated')` the counselor login page appears.
  - `vite-config.test.ts`: import the default export of `../vite.config`; the proxy keys are exactly `['/api/v1', '^/s/[^/]+/verify-pin$', '^/s/logout$']`; `new RegExp(k)` of the second matches `/s/abc/verify-pin` but not `/s/abc`; the third matches `/s/logout` only; every entry has `changeOrigin: true` and the same `target` as `/api/v1`.

- [ ] **Step 2: Run them to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm test -- src/student/paths.test.ts src/RootSwitch.test.tsx src/vite-config.test.ts`
Expected: FAIL (modules and proxy keys missing).

- [ ] **Step 3: Implement the files under Produces, the Vite keys (design decision 5) and the nginx change**

`nginx/nginx.conf`, before `location /s/` (keep the server-level `add_header`; no `add_header` in any location):
```nginx
    # The student's access link (spec §10: GET /s/:access_token is the app's PIN page). Exact token shape
    # (auth.NewAccessToken: 43 base64url chars), so /s/logout and /s/<token>/verify-pin stay proxied below.
    # A regex location wins over the /s/ prefix location. The token is in the path: never log it.
    location ~ "^/s/[A-Za-z0-9_-]{43}/?$" {
        access_log off;
        error_log /var/log/nginx/error.log crit;
        try_files /index.html =404;
    }
```
and add `error_log /var/log/nginx/error.log crit;` to the existing `location /s/` with a comment that upstream errors print the request line (the token) at level `error`.

`scripts/smoke.sh`, before `SMOKE OK` (define `token=$(printf 'k%.0s' $(seq 43))` near the top):
- `7) a student access link serves the SPA shell with no-referrer`: `curl -fsS -D -` on `$base/s/$token`; body contains `dir="rtl"`, headers contain `referrer-policy: no-referrer` (case-insensitive).
- `8) /me serves the SPA shell`: body contains `dir="rtl"`.
- `9) verify-pin is still proxied to the backend`: `curl -sS -X POST -H "Origin: $base" -H 'Content-Type: application/json' -d '{"pin":"0000"}' "$base/s/$token/verify-pin"` contains `"code":"invalid_credentials"`.

`.github/workflows/ci.yml` `compose-smoke`, right after `bash scripts/smoke.sh`: a step `name: nginx never logs the student token` running `if docker compose logs nginx | grep -q "$(printf 'k%.0s' $(seq 43))"; then echo "token leaked into nginx logs"; exit 1; fi`.

- [ ] **Step 4: Run tests, typecheck, lint and build**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend sh -c "npm test && npm run typecheck && npm run lint && npm run build && ls dist/assets/*.js"`
Expected: all pass (the counselor suites and `index-html.test.ts` unchanged); `dist/assets` lists at least three `.js` files (entry + two lazy chunks).

- [ ] **Step 5: Validate the nginx config**

Run: `docker build -f nginx/Dockerfile -t konkoor-nginx-check .` then `docker run --rm konkoor-nginx-check nginx -t` (no compose, so no `.env` is needed; the image build also runs `npm ci && npm run build`)
Expected: `syntax is ok` / `test is successful`. (The full smoke run is Task 6.)

- [ ] **Step 6: Commit**

```bash
git add nginx/nginx.conf frontend/vite.config.ts frontend/src/App.tsx frontend/src/RootSwitch.tsx frontend/src/RootSwitch.test.tsx frontend/src/vite-config.test.ts frontend/src/app/CounselorApp.tsx frontend/src/student scripts/smoke.sh .github/workflows/ci.yml
git commit -m "feat(web): serve the student access link as the SPA and split the bundle into counselor and student apps"
```

---

### Task 2: student API layer — PUT and root requests, wire types, endpoints, student error text, duration formatting, harness and shared-component props

**Files:**
- Modify: `frontend/src/api/{client.ts,types.ts,errors.ts}`, `frontend/src/lib/format.ts`, `frontend/src/components/QueryState.tsx`, `frontend/src/app/useDocumentTitle.ts`, `frontend/src/test/{mockApi.ts,fixtures.ts}`
- Create: `frontend/src/api/student.ts`, `frontend/src/student/studentErrors.ts`
- Test: `frontend/src/api/{client.test.ts,errors.test.ts,endpoints.test.ts}`, `frontend/src/lib/format.test.ts`, `frontend/src/components/components.test.tsx`, `frontend/src/student/studentErrors.test.ts`

**Interfaces:**
- Consumes: existing `ApiError`, `errorMessage`, `fieldMessage`, `formatCount`, `toFaDigits`.
- Produces:
  - `client.ts`: the method union becomes `'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'` (exported as `HttpMethod`); `apiRequest` unchanged in behavior; new `rootRequest<T>(method: HttpMethod, path: string, body?: unknown): Promise<T>` — identical handling but `path` is used as is (for `/s/...`). Both share one private `send<T>(method, url, body)`.
  - `types.ts` (mirrors `reporting/read.go` and `httpapi/student_auth.go`):

```ts
export interface StudentProfile { name: string; track: string; grade: string }
export interface StudentPlanSummary { id: number; start_date: ISODate; end_date: ISODate; activated_at: Timestamp | null }
export interface StudentPlanTask {
  id: number; subject_id: number; subject_name: string; title: string; task_type: TaskType;
  target_value: number; unit: Unit; weight: number; done_so_far: number; progress_pct: number;
  correct_total: number | null; wrong_total: number | null; blank_total: number | null;
}
export interface StudentPlan {
  plan: StudentPlanSummary; tasks: StudentPlanTask[]; today: ISODate;
  earliest_report_date: ISODate | null; latest_report_date: ISODate | null;
}
export type ReportEntryInput =
  | { task_id: number; amount: number }
  | { task_id: number; correct: number; wrong: number; blank: number };
export interface ReportInput { note: string | null; entries: ReportEntryInput[] }
```

  - `student.ts`: `verifyPin(token: string, pin: string): Promise<void>` (`rootRequest('POST', \`/s/${encodeURIComponent(token)}/verify-pin\`, { pin })`); `studentLogout(): Promise<void>` (`rootRequest('POST', '/s/logout')`, no body); `getStudentMe(): Promise<StudentProfile>` (`GET /s/me`); `getMyPlan(): Promise<StudentPlan>` (`GET /s/me/plan`); `listMyReports(): Promise<Report[]>` (`GET /s/me/reports`, no query, unwraps `{reports}`); `putMyReport(date: ISODate, input: ReportInput): Promise<Report>` (`PUT /s/me/reports/${date}`). `sqk = { me: ['student', 'me'], plan: ['student', 'plan'], reports: ['student', 'reports'] } as const`.
  - `errors.ts` `FIELD_REASONS` gains (exact copy): `in_the_future` «تاریخ آینده مجاز نیست»; `too_old` «مهلت ثبت گزارش این روز گذشته است»; `outside_plan_range` «این روز بیرون از بازهٔ برنامه است»; `unknown_task` «این تسک در برنامهٔ فعال شما نیست»; `invalid_number` «عدد نامعتبر است (نامنفی، حداکثر دو رقم اعشار)»; `invalid_count` «باید عدد صحیح بین ۰ و ۱٬۰۰۰٬۰۰۰ باشد»; `mixed_shape` and `shape_mismatch` «مقادیر با نوع تسک سازگار نیست»; `empty_entry` «مقداری وارد نشده است»; `after_to` «تاریخ شروع بعد از تاریخ پایان است»; `range_too_large` «بازهٔ تاریخ بیش از حد بزرگ است». No existing entry changes.
  - `studentErrors.ts`: `studentErrorMessage(err: unknown): string` — student wording first, then `errorMessage(err)`: `invalid_credentials` «PIN یا لینک نامعتبر است.»; `pin_locked` «به دلیل تلاش‌های ناموفق، ورود موقتاً قفل شده است؛ {d} دیگر دوباره تلاش کنید.»; `rate_limited` «تلاش‌ها بیش از حد مجاز بود؛ {d} دیگر دوباره تلاش کنید.» (`{d}` = `formatDuration(details.retry_after_seconds)`; without a number the sentence ends after «…قفل شده است.» / «…مجاز بود.»); `plan_not_active` «در حال حاضر برنامهٔ فعالی ندارید؛ گزارش ثبت نشد.»; `student_archived` «حساب شما غیرفعال شده است؛ با مشاورتان تماس بگیرید.»; `unauthenticated` «نشست شما پایان یافته است؛ دوباره PIN را وارد کنید.». Also `retryAfterSeconds(err: unknown): number | null` (the positive integer `details.retry_after_seconds` of a `429`, else `null`).
  - `format.ts`: `formatDuration(seconds: number): string` — rounds up to whole seconds; `< 60` → «<s> ثانیه»; whole minutes → «<m> دقیقه»; otherwise «<m> دقیقه و <s> ثانیه»; Persian digits.
  - `QueryState` gains `home?: { to: string; label: string }` (default `{ to: '/', label: 'بازگشت به داشبورد' }`) used by its 404 branch.
  - `useDocumentTitle(title: string, appName: string = APP_NAME)`; export `STUDENT_APP_NAME = 'برنامهٔ مطالعهٔ من'`.
  - `mockApi`: each `calls` entry gains `url: string` (the request's pathname + search **before** `/api/v1` stripping) so tests can tell `/s/logout` from `/api/v1/s/logout`; matching is unchanged.
  - `fixtures.ts`: `ACCESS_TOKEN = 'A'.repeat(43)`; `aStudentProfile(over?)` (`{ name: 'سارا احمدی', track: 'ریاضی', grade: 'دوازدهم' }`); `aStudentPlanTask(over?)` (study task id 100, `subject_name: 'ریاضی'`, `title: 'فصل ۲ مشتق'`, `target_value: 120`, `unit: 'page'`, `weight: 2`, `done_so_far: 30`, `progress_pct: 25`, totals `null`); `aStudentPlan(over?)` (plan id 7, `2026-10-01..2026-10-14`, `today: TODAY`, `earliest_report_date: '2026-10-01'`, `latest_report_date: TODAY`, tasks: that study task plus test task id 101 `unit: 'question'`, `target_value: 200`, `done_so_far: 50`, `progress_pct: 25`, `correct_total: 30`, `wrong_total: 15`, `blank_total: 5`).

- [ ] **Step 1: Write the failing tests**

  - `client.test.ts`: `apiRequest('PUT', '/s/me/reports/2026-10-08', {note: null, entries: []})` calls `fetch('/api/v1/s/me/reports/2026-10-08', …method 'PUT', Content-Type JSON, body)`; `rootRequest('POST', '/s/x/verify-pin', {pin: '1234'})` calls `fetch('/s/x/verify-pin', …)` (no `/api/v1`) and resolves `undefined` on `204`; `rootRequest` with a `429 pin_locked` envelope rejects with `ApiError` `status 429`, `details.retry_after_seconds 900`; a `401 unauthenticated` from `rootRequest` also calls the registered handler; no `Storage.prototype.setItem` call.
  - `endpoints.test.ts` (table rows, asserting `calls[0].method`, `calls[0].url`, `calls[0].body`): `verifyPin(ACCESS_TOKEN, '1234')` → `POST`, `/s/<token>/verify-pin`, `{pin: '1234'}`; `studentLogout()` → `POST`, `/s/logout`, `undefined`; `getStudentMe()` → `GET /api/v1/s/me`; `getMyPlan()` → `GET /api/v1/s/me/plan`; `listMyReports()` → `GET /api/v1/s/me/reports` and unwraps `{reports: [aReport()]}` to an array; `putMyReport('2026-10-08', {note: 'خوب', entries: [{task_id: 100, amount: 12.5}]})` → `PUT /api/v1/s/me/reports/2026-10-08` with that body.
  - `errors.test.ts`: `fieldMessage('date', 'too_old') === 'مهلت ثبت گزارش این روز گذشته است'`; `fieldMessage('entries[0].amount', 'invalid_number')` and `('entries[1]', 'shape_mismatch')` return the copy above; an existing counselor reason (`must_be_4_digits`) is unchanged.
  - `studentErrors.test.ts`: `invalid_credentials` (401) → «PIN یا لینک نامعتبر است.»; `pin_locked` with `retry_after_seconds: 900` → contains «۱۵ دقیقه»; `rate_limited` with `45` → contains «۴۵ ثانیه»; `pin_locked` without details → «به دلیل تلاش‌های ناموفق، ورود موقتاً قفل شده است.»; `plan_not_active` → the student text (not the counselor's «فقط برنامهٔ فعال را می‌توان بست.»); `network_error` → «ارتباط با سرور برقرار نشد.»; `retryAfterSeconds` → `900`, and `null` for a 401 or a missing/negative value.
  - `format.test.ts`: `formatDuration(900) === '۱۵ دقیقه'`; `(845) === '۱۴ دقیقه و ۵ ثانیه'`; `(45) === '۴۵ ثانیه'`; `(44.2) === '۴۵ ثانیه'`; `(0) === '۰ ثانیه'`.
  - `components.test.tsx`: `QueryState` with a 404 error and `home={{ to: '/me', label: 'بازگشت به برنامه' }}` renders a link «بازگشت به برنامه» to `/me`; without `home` the link is still «بازگشت به داشبورد» to `/`.

- [ ] **Step 2: Run them to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm test -- src/api src/lib/format.test.ts src/components src/student/studentErrors.test.ts`
Expected: FAIL.

- [ ] **Step 3: Implement everything under Produces**

- [ ] **Step 4: Run the whole suite, typecheck and lint**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend sh -c "npm test && npm run typecheck && npm run lint"`
Expected: all pass (the counselor suites still green: `apiRequest` behavior, `QueryState` default and `useDocumentTitle` default unchanged).

- [ ] **Step 5: Commit**

```bash
git add frontend/src/api frontend/src/lib frontend/src/components frontend/src/app/useDocumentTitle.ts frontend/src/test frontend/src/student
git commit -m "feat(web): add the student API endpoints, wire types, student error text and duration formatting"
```

---

### Task 3: student session, PIN page with lockout countdown, session guard, layout and logout

**Files:**
- Create: `frontend/src/student/{StudentSession.tsx,RequireStudentSession.tsx,StudentLayout.tsx,SessionEndedPage.tsx,StudentNotFound.tsx,PinPage.tsx}`; placeholder `frontend/src/student/TodayPage.tsx` (`<h1>برنامهٔ من</h1>`) and `ReportPage.tsx` (`<h1>گزارش روزانه</h1>`), replaced in Tasks 4-5
- Modify: `frontend/src/student/StudentApp.tsx` (full version), `frontend/src/test/render.tsx`, `frontend/src/styles.css`, `frontend/src/RootSwitch.test.tsx` (expects the real PIN page heading)
- Test: `frontend/src/student/{PinPage.test.tsx,StudentApp.test.tsx}`

**Interfaces:**
- Consumes: Task 1 (`paths.ts`, `StudentApp` slot in `RootSwitch`), Task 2 (`verifyPin`, `studentLogout`, `getStudentMe`, `studentErrorMessage`, `retryAfterSeconds`, `formatDuration`, `STUDENT_APP_NAME`, `useDocumentTitle`, `ACCESS_TOKEN`, `aStudentProfile`), existing `createQueryClient`, `setUnauthenticatedHandler`, `RouteNotice`, `fieldProps`, `FieldMessage`.
- Produces:
  - `StudentSession.tsx`: `StudentSessionProvider({ children })` and `useStudentSession(): { status: 'loading' | 'authenticated' | 'anonymous'; profile: StudentProfile | null; anonymousReason: 'signed_out' | 'expired' | null; token: string | null; rememberToken(token: string): void; signIn(token: string, pin: string): Promise<void>; signOut(): Promise<void> }`. On mount `getStudentMe()` → `authenticated` / `anonymous ('expired')`. Registers `setUnauthenticatedHandler` (clear the query cache, `anonymous ('expired')`) and unregisters on unmount. `signIn`: `verifyPin`, then `queryClient.clear()`, then `getStudentMe()`, then `authenticated` (errors propagate to the caller). `signOut`: `studentLogout()` (failure ignored), `queryClient.clear()`, `anonymous ('signed_out')`. The token is plain `useState`; nothing touches web storage.
  - `StudentApp({ queryClient? })`: `QueryClientProvider` (own `createQueryClient()` unless given) → `StudentSessionProvider` → `<Routes>`: `/s/:token` → `PinPage`; `/me` → `<RequireStudentSession><StudentLayout/></RequireStudentSession>` with index `TodayPage` and `report/:date` → `ReportPage`; `*` → `StudentNotFound` («صفحه پیدا نشد» + link «بازگشت به برنامه» to `/me`).
  - `RequireStudentSession`: `loading` → `role="status"` «در حال بارگذاری…»; `anonymous` with a token → `<Navigate to={pinPath(token)} replace state={{ notice }}/>` (notice «نشست شما پایان یافته است؛ دوباره PIN را وارد کنید.» for `expired`, «از حساب خارج شدید.» for `signed_out`); `anonymous` without a token → `<SessionEndedPage reason/>` (`expired`: h1 «نشست شما پایان یافته است», `signed_out`: h1 «از حساب خارج شدید», both with «برای ورود دوباره، لینک اختصاصی‌ای را که مشاورتان فرستاده باز کنید.»).
  - `StudentLayout`: skip link «پرش به محتوای اصلی»; header with «برنامهٔ مطالعهٔ من», `profile.name`, button «خروج» (disabled while pending; after `signOut` the guard redirects); `<main id="main" tabIndex={-1}>` with `<RouteNotice/>` and `<Outlet/>`.
  - `PinPage`: h1 «ورود به برنامهٔ مطالعه»; title via `useDocumentTitle('ورود', STUDENT_APP_NAME)`; `rememberToken(token)` in an effect; invalid shape (`!isAccessToken`) → only «این لینک معتبر نیست؛ لینک را دوباره از مشاورتان بگیرید.»; `<RouteNotice/>`; when `authenticated`, design decision 4 box with link «ادامه» to `/me`; form: input labelled «PIN چهاررقمی» (`type="password"`, `inputMode="numeric"`, `autoComplete="off"`, `maxLength={4}`), hint «پس از ۵ تلاش نادرست، ورود به مدت ۱۵ دقیقه قفل می‌شود.», button «ورود» («در حال بررسی…» while pending). Client check: `toLatinDigits(pin).trim()` must match `/^\d{4}$/`, else the field error «PIN باید ۴ رقم باشد» and no request. Success → `navigate(STUDENT_HOME, { replace: true })`. Failure → PIN cleared, input focused, `studentErrorMessage` in `role="alert"`; with `retryAfterSeconds(err)` the button stays disabled and a line «زمان باقی‌مانده: <formatDuration>» counts down each second (design decision 9) until it re-enables and the line disappears.
  - `render.tsx`: `renderStudentApp(path: string): { user: UserEvent; queryClient: QueryClient }` — `MemoryRouter` at `path` + `<StudentApp queryClient={testClient}/>` + `LocationProbe`; `user` from `userEvent.setup({ advanceTimers: vi.advanceTimersByTime })` so it works with fake timers.
  - `styles.css`: `.student-*` classes per Global Constraints (mobile first, tap targets, 1rem inputs), logical properties only.

- [ ] **Step 1: Write the failing tests**

  - `PinPage.test.tsx` (`renderStudentApp('/s/' + ACCESS_TOKEN)`, `GET /s/me` → `apiError(401, 'unauthenticated')` unless stated):
    - the PIN input is labelled «PIN چهاررقمی», `type="password"`, `inputMode="numeric"`; typing `۱۲۳۴` and submitting sends exactly one request with `url === '/s/' + ACCESS_TOKEN + '/verify-pin'` and body `{pin: '1234'}`; on `204` (then `GET /s/me` → `aStudentProfile()`) the location becomes `/me`.
    - `123` or `12a4` → «PIN باید ۴ رقم باشد», no verify request.
    - `401 invalid_credentials` → alert «PIN یا لینک نامعتبر است.», the input is empty and has focus.
    - with `vi.useFakeTimers()`: `429 pin_locked {retry_after_seconds: 3}` → alert contains «۳ ثانیه», «زمان باقی‌مانده: ۳ ثانیه» is shown, the button is disabled; after `vi.advanceTimersByTime(1000)` → «۲ ثانیه»; after 3 s in total the button is enabled and the countdown is gone; same disabled behavior for `429 rate_limited`.
    - a second click while the first request is pending sends no second request.
    - `'/s/short'` → «این لینک معتبر نیست…» and no form; no request other than `GET /s/me`.
    - with `GET /s/me` → profile «مریم» at mount: the box «شما با نام مریم وارد شده‌اید.» and a link «ادامه» to `/me` are shown **and** the PIN form is shown; verifying (then `GET /s/me` → «سارا») leads to `/me`, and data cached before the verify is gone (seed `queryClient.setQueryData(sqk.plan, aStudentPlan())` before submitting; after success, before any refetch, `queryClient.getQueryData(sqk.plan)` is `undefined`).
    - no `localStorage`/`sessionStorage` writes (spy `Storage.prototype.setItem`) during the whole flow; the URL never gains a query string.
  - `StudentApp.test.tsx`:
    - `/me` with `GET /s/me` → 401 and no token known → «نشست شما پایان یافته است» + the reopen-link sentence.
    - `/me` authenticated → the layout shows «سارا احمدی» and the today placeholder; «خروج» → one `POST` with `url === '/s/logout'`, then the signed-out page («از حساب خارج شدید»); also when logout answers 500.
    - token known: start at `/s/<token>`, sign in, reach `/me`; make the next `GET /s/me/plan`… (placeholder page has no query, so trigger via `queryClient.fetchQuery({ queryKey: sqk.plan, queryFn: getMyPlan })` with the route answering `apiError(401, 'unauthenticated')`) → location becomes `/s/<token>`, notice «نشست شما پایان یافته است؛ دوباره PIN را وارد کنید.» is shown, and the query cache is empty.
    - `/me/nope` → «صفحه پیدا نشد» with a link to `/me`.
    - `document.title` on the PIN page ends with `| برنامهٔ مطالعهٔ من`.

- [ ] **Step 2: Run them to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm test -- src/student`
Expected: FAIL.

- [ ] **Step 3: Implement the files under Produces**

- [ ] **Step 4: Run tests, typecheck, lint and build**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend sh -c "npm test && npm run typecheck && npm run lint && npm run build"`
Expected: all pass (`RootSwitch.test.tsx` updated to look for «ورود به برنامهٔ مطالعه» instead of the Task 1 placeholder heading).

- [ ] **Step 5: Commit**

```bash
git add frontend/src/student frontend/src/test/render.tsx frontend/src/styles.css frontend/src/RootSwitch.test.tsx
git commit -m "feat(web): add the student PIN login with the lockout countdown, the session guard, layout and logout"
```

---

### Task 4: the today page — plan range, reportable days with their report status, and task progress

**Files:**
- Create: `frontend/src/student/{planView.ts,DayList.tsx,TaskProgressList.tsx}`
- Modify: `frontend/src/student/TodayPage.tsx` (full version), `frontend/src/styles.css`
- Test: `frontend/src/student/{planView.test.ts,TodayPage.test.tsx}`

**Interfaces:**
- Consumes: Task 2 (`getMyPlan`, `listMyReports`, `sqk`, `studentErrorMessage`, fixtures), Task 3 (`renderStudentApp`, layout, `reportPath`), existing `QueryState` (with `home={{ to: '/me', label: 'بازگشت به برنامه' }}`), `JalaliDate`, `Pct`, `formatNumber`, `formatJalali`, `UNIT_LABEL`, `TASK_TYPE_LABEL`, `addDays`, `datesInRange`, `isApiError`.
- Produces (`planView.ts`, pure; Task 5 uses the first three):
  - `reportableDays(p: StudentPlan): ISODate[]` — `datesInRange(earliest, latest)` newest first; `[]` when either bound is `null`.
  - `isReportable(p: StudentPlan, date: string): boolean` — `isIsoDate(date)` and inside `earliest..latest`.
  - `reportFor(reports: Report[], planId: number, date: ISODate): Report | undefined`.
  - `dayLabel(date: ISODate, today: ISODate): string` — «امروز»، «دیروز» (`addDays(today, -1)`), else `formatJalali(date, { weekday: true })`.
  - `planPhase(p: StudentPlan): 'not_started' | 'open' | 'closed'` — `open` when both bounds are set; else `not_started` when `today < plan.start_date` (ISO string comparison), else `closed`.
- `TodayPage`: two queries (`sqk.plan` → `getMyPlan`, `sqk.reports` → `listMyReports`); `409 plan_not_active` on the plan query renders the empty state of design decision 7 (h1 «برنامهٔ من»), not the error branch. Otherwise h1 «برنامهٔ من», the range «از <JalaliDate start> تا <JalaliDate end>», «امروز: <weekday date of today>», a section «گزارش روزانه» (`DayList` or the not-started / closed sentence), a section «پیشرفت تسک‌ها» (`TaskProgressList`). `DayList` rows: label, then for a non-today/yesterday label nothing else, for «امروز»/«دیروز» also the Jalali date; status text «ثبت شده» / «ثبت نشده» (distinct classes); a link «ثبت گزارش» / «ویرایش گزارش» to `reportPath(date)`; the row of `today` is first and its link is styled as the primary button. `TaskProgressList` cards: `subject_name` — `title`, type label, `<progress max={100} value={progress_pct} aria-label="پیشرفت <title>">`, `<Pct value={progress_pct}/>`, «<formatNumber(done_so_far)> از <formatNumber(target_value)> <UNIT_LABEL>»; test tasks also «درست <n> · غلط <n> · نزده <n>» from the three totals.

- [ ] **Step 1: Write the failing tests**

  - `planView.test.ts`: with `aStudentPlan()` `reportableDays` is the 8 dates `2026-10-08` … `2026-10-01` newest first; with `earliest_report_date: null` → `[]`; `isReportable(p, '2026-10-08')` true, `'2026-10-09'`, `'2026-09-30'`, `'2026-02-30'`, `'x'` false; `reportFor` ignores a report with the same date but another `plan_id`; `dayLabel('2026-10-08', '2026-10-08') === 'امروز'`, `('2026-10-07', …) === 'دیروز'`, `('2026-10-06', …) === 'سه‌شنبه ۱۴ مهر ۱۴۰۵'`; `planPhase` → `open` by default, `not_started` for start `2026-10-10` with both bounds `null`, `closed` for end `2026-09-20` with both bounds `null`.
  - `TodayPage.test.tsx` (`renderStudentApp('/me')`, `GET /s/me` → profile, `GET /s/me/plan` → `aStudentPlan()`, `GET /s/me/reports` → `{reports: [aReport({plan_id: 7, report_date: '2026-10-07'})]}`):
    - the heading «برنامهٔ من» and «امروز: پنجشنبه ۱۶ مهر ۱۴۰۵» show — also with `vi.setSystemTime(new Date('2026-10-20T12:00:00Z'))` (the browser clock is ignored);
    - 8 day rows; the first is «امروز» with «ثبت نشده» and a link «ثبت گزارش» to `/me/report/2026-10-08`; the «دیروز» row says «ثبت شده» with «ویرایش گزارش»;
    - the study card shows `۲۵٪`, «۳۰ از ۱۲۰ صفحه» and a `progressbar` named «پیشرفت فصل ۲ مشتق» with value 25; the test card shows «درست ۳۰ · غلط ۱۵ · نزده ۵» and no score or `—`;
    - a task with `done_so_far: 150, target_value: 120, progress_pct: 100` shows «۱۵۰ از ۱۲۰ صفحه» and `۱۰۰٪` (not capped, not recomputed); `progress_pct: 0` shows `۰٪`;
    - `GET /s/me/plan` → `apiError(409, 'plan_not_active')` → «هنوز برنامهٔ فعالی برای شما ثبت نشده است.» and no `role="alert"`;
    - not-started (`start_date: '2026-10-10'`, both bounds `null`) → «برنامهٔ شما از شنبه ۱۸ مهر ۱۴۰۵ شروع می‌شود…» wording with the Jalali start date and no day rows; closed → «مهلت ثبت گزارش برای این برنامه تمام شده است.»;
    - `GET /s/me/plan` → 500 → `role="alert"` with «تلاش دوباره»; retrying with a 200 renders the page.

- [ ] **Step 2: Run them to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm test -- src/student/planView.test.ts src/student/TodayPage.test.tsx`
Expected: FAIL.

- [ ] **Step 3: Implement `planView.ts`, `DayList`, `TaskProgressList` and `TodayPage`**

- [ ] **Step 4: Run tests, typecheck and lint**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend sh -c "npm test && npm run typecheck && npm run lint"`
Expected: all pass.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/student frontend/src/styles.css
git commit -m "feat(web): add the student today page with reportable days and task progress"
```

---

### Task 5: the daily report form — prefill, empty-versus-zero entries, validation, submit and server error mapping

**Files:**
- Create: `frontend/src/student/{reportForm.ts,ReportTaskFields.tsx}`
- Modify: `frontend/src/student/ReportPage.tsx` (full version), `frontend/src/styles.css`
- Test: `frontend/src/student/{reportForm.test.ts,ReportPage.test.tsx}`

**Interfaces:**
- Consumes: Task 2 (`putMyReport`, `sqk`, `ReportInput`, `ReportEntryInput`, `studentErrorMessage`, `fieldMessage`), Task 4 (`isReportable`, `reportFor`, `dayLabel`), existing `ConfirmDialog`, `fieldProps`, `FieldMessage`, `parseLatinNumber`, `toLatinDigits`, `formatJalali`, `formatNumber`, `UNIT_LABEL`.
- Produces (`reportForm.ts`, pure):
  - `type FieldValues = Record<string, string>` keyed `"<taskId>.amount"`, `"<taskId>.correct"`, `"<taskId>.wrong"`, `"<taskId>.blank"`, plus `note`.
  - `initialValues(tasks: StudentPlanTask[], report: Report | undefined): FieldValues` — every key present; values from the report's entries as Latin strings (`String(n)`), `''` where the task has no entry; `note` from the report or `''`.
  - `buildReportInput(tasks: StudentPlanTask[], values: FieldValues): { input?: ReportInput; errors: Record<string, string> }` — entries in task order; study: blank → omitted, else `parseLatinNumber`; not a number or negative → «عدد نامعتبر است»; more than two decimals → «حداکثر دو رقم اعشار مجاز است»; above `99_999_999.99` → «عدد بیش از حد بزرگ است». Test: all three blank → omitted; some blank → each blank one gets «هر سه مقدار را وارد کنید (صفر هم مجاز است)»; a non-integer or above `1_000_000` → «باید عدد صحیح بین ۰ و ۱٬۰۰۰٬۰۰۰ باشد». Note: trimmed; `''` → `null`; more than 2000 characters (`[...note].length`) → `errors.note` «یادداشت حداکثر ۲۰۰۰ نویسه است». `input` is set only when `errors` is empty.
  - `mapServerErrors(err: unknown, sent: ReportInput): { fields: Record<string, string>; form: string | null }` — `details.fields` keys `entries[i].<f>` → `"<sent.entries[i].task_id>.<f>"`, `entries[i]` and `entries[i].task_id` → `"<task_id>.entry"`, `note` → `note`, each via `fieldMessage`; `date` and `entries` → `form` (`fieldMessage`); a non-validation error → `form = studentErrorMessage(err)`.
- `ReportPage` (`/me/report/:date`): queries `sqk.plan` and `sqk.reports` (same as Task 4); `409 plan_not_active` → the same empty state as Task 4; `!isReportable(plan, date)` → «برای این روز نمی‌توان گزارش ثبت کرد.» + link «بازگشت به برنامه»; else h1 «گزارش <dayLabel> — <formatJalali(date, {weekday: true})>» (just the Jalali part when the label is the date itself), status line «این روز قبلاً ثبت شده؛ با ذخیره، گزارش قبلی جایگزین می‌شود.» when a report exists. Form state is initialized once per `date` from `initialValues` (not reset by background refetches). `ReportTaskFields` per task: `<fieldset>` with legend «<subject_name> — <title>» and the hint «هدف: <target> <unit> · تا امروز: <done_so_far>»; study: one input «مقدار این روز (<unit>)» (`inputMode="decimal"`); test: «درست»، «غلط»، «نزده» (`inputMode="numeric"`); task-level error under the fieldset. Textarea «یادداشت (اختیاری)». Submit «ثبت گزارش» («در حال ثبت…» while pending, disabled). With no entries and a `null` note, a `ConfirmDialog` titled «ثبت روز بدون مطالعه» (body «هیچ مقداری وارد نشده است. این روز به‌عنوان روز بدون مطالعه ثبت شود؟», confirm «ثبت») comes first. Success → invalidate `sqk.plan` and `sqk.reports`, `navigate('/me', { state: { notice: \`گزارش ${formatJalali(date)} ثبت شد.\` } })`. Failure → `mapServerErrors`; values kept; a `form` message in `role="alert"` above the button; on `409 plan_not_active` or a `date` field error also invalidate `sqk.plan`.

- [ ] **Step 1: Write the failing tests**

  - `reportForm.test.ts` (tasks from `aStudentPlan()`: study 100, test 101):
    - all blank → `input.entries` `[]`, `note: null`;
    - `100.amount: '0'` → `[{task_id: 100, amount: 0}]` (zero is an entry);
    - `'۲٫۵'` → `amount: 2.5`; `'12.345'` → error on `100.amount` «حداکثر دو رقم اعشار مجاز است»; `'-1'`, `'abc'` → «عدد نامعتبر است»; `'100000000'` → «عدد بیش از حد بزرگ است»;
    - test `'۳۰'`, `'0'`, `'5'` → `{task_id: 101, correct: 30, wrong: 0, blank: 5}`; only `correct` filled → errors on `101.wrong` and `101.blank`, no `input`; `'2.5'` → «باید عدد صحیح…»;
    - note `'  '` → `null`; 2001 characters → `errors.note`;
    - `initialValues` with `aReport({entries: [{task_id: 100, amount: 12.5, correct: null, wrong: null, blank: null}], note: 'خوب'})` → `'100.amount': '12.5'`, `'101.correct': ''`, `note: 'خوب'`; round trip `buildReportInput(tasks, initialValues(tasks, r))` reproduces `r`'s entries;
    - `mapServerErrors` of `validation_failed` `{ 'entries[0].amount': 'invalid_number', 'entries[1]': 'shape_mismatch', date: 'too_old' }` with `sent.entries` task ids `[101, 100]` → `fields['101.amount']`, `fields['100.entry']`, `form === 'مهلت ثبت گزارش این روز گذشته است'`.
  - `ReportPage.test.tsx` (`renderStudentApp('/me/report/2026-10-08')`, plan and reports mocked as in Task 4):
    - typing `۱۵` into «مقدار این روز (صفحه)» and submitting sends one `PUT /s/me/reports/2026-10-08` with `{note: null, entries: [{task_id: 100, amount: 15}]}`; on 200 the location is `/me` and the notice «گزارش ۱۶ مهر ۱۴۰۵ ثبت شد.» shows; the plan and reports queries were refetched (a second `GET /s/me/plan` in `calls`);
    - editing `/me/report/2026-10-07` (existing report with task 100 amount 12.5 and task 101 counts 10/2/0): fields are prefilled; clearing the amount and submitting sends only the task-101 entry;
    - submitting with nothing filled opens «ثبت روز بدون مطالعه»; «انصراف» sends nothing; «ثبت» sends `{note: null, entries: []}`;
    - `PUT` → `apiError(400, 'validation_failed', { fields: { date: 'too_old' } })` → alert «مهلت ثبت گزارش این روز گذشته است», the typed value is still in the input, and `GET /s/me/plan` is requested again;
    - `PUT` → `apiError(409, 'plan_not_active')` → «در حال حاضر برنامهٔ فعالی ندارید؛ گزارش ثبت نشد.»;
    - a double click sends one `PUT`;
    - `/me/report/2026-10-09` and `/me/report/garbage` → «برای این روز نمی‌توان گزارش ثبت کرد.» and no `PUT`;
    - a background refetch of the plan while the student is typing does not reset the typed value (invalidate `sqk.plan` in the test, then assert the input value).

- [ ] **Step 2: Run them to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm test -- src/student/reportForm.test.ts src/student/ReportPage.test.tsx`
Expected: FAIL.

- [ ] **Step 3: Implement `reportForm.ts`, `ReportTaskFields` and `ReportPage`**

- [ ] **Step 4: Run tests, typecheck and lint**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend sh -c "npm test && npm run typecheck && npm run lint"`
Expected: all pass.

- [ ] **Step 5: Commit**

```bash
git add frontend/src/student frontend/src/styles.css
git commit -m "feat(web): add the student daily report form with prefill, empty-versus-zero entries and server error mapping"
```

---

### Task 6: documentation, full verification, production smoke and the mobile walkthrough

**Files:**
- Modify: `README.md`

**Interfaces:**
- Consumes: everything above.
- Produces: README section «Student web app» (English, after «Counselor web app»): the link `/s/<token>` (copied from the counselor's student page), PIN entry and the lock rules (5 failures → 15 minutes; the counselor unlocks by setting a PIN or regenerating the link), the pages (`/me`, `/me/report/<date>`), the reporting rules as the student sees them (server "today", backfill window, empty field versus `0`, empty day confirmation, editing replaces the day), the path scheme and why (design decisions 1-3: nginx regex location, `/me` prefix, token kept in memory only, session-ended page after a reload), the dev proxy keys, and the smoke steps 7-9 plus the CI log check. Update the «Authentication and access security» bullet about `/s/` logging to mention the `error_log` scrub.

- [ ] **Step 1: Write the README section**

- [ ] **Step 2: Full frontend verification (exactly the CI job)**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend sh -c "npm ci && npm run typecheck && npm run lint && npm test && npm run build"`
Expected: every step succeeds.

- [ ] **Step 3: Production image build and smoke**

Run: `docker compose build nginx`, then, only if a production-like `.env` is already in place (never create or edit `.env`), `docker compose up -d --build --wait`, `bash scripts/smoke.sh`, and `docker compose logs nginx | grep -c "$(printf 'k%.0s' $(seq 43))"`.
Expected: the image builds; smoke prints `SMOKE OK` including steps 7-9; the grep count is `0`. If no prod-like `.env` exists, record that the smoke run was skipped.

- [ ] **Step 4: Mobile walkthrough in the dev stack**

With `docker compose -f docker-compose.dev.yml up` running, in a browser at `http://localhost:5173` sized to 375×812: as the counselor, create a student (note the PIN), add a subject, create a draft starting today with one study and one test task, approve, copy the access link, log out. Open the link: PIN page in RTL with Persian digits → a wrong PIN shows the error and clears the field → the right PIN typed with Persian digits lands on `/me` and the address bar no longer shows the token → today's row says «ثبت نشده» → file today's report with `۰` for the study task and counts for the test task → back on `/me` with the notice, «ثبت شده», progress updated → reopen today and clear the study value → the day still «ثبت شده» and the study task loses that entry → «خروج» returns to the PIN page. Five wrong PINs → the lock message with a countdown and a disabled button. In the counselor app the dashboard shows the PIN lock badge. Check that every input opens a numeric keyboard (`inputMode`), nothing scrolls horizontally, and Tab order is sensible. Expected: every step behaves as described; record anything that does not as a finding.

- [ ] **Step 5: Commit**

```bash
git add README.md
git commit -m "docs: document the student web app, its path scheme and smoke checks"
```

---

## Deferred (touch Phase 8 files, not done here)

- `apiRequest`/`rootRequest` accept no `AbortSignal` (Phase 7 minor; `client.ts` is touched in Task 2 only for `PUT` and the root request).
- `Modal`/`ConfirmDialog` have no scroll lock or `inert` background (Phase 7 minor; the student app reuses `ConfirmDialog` for the empty-day confirmation).
- No focus management on route change (Phase 7 minor; applies to the student pages too).
- `refetchOnWindowFocus` on every query (Phase 7 minor; the student app relies on it to pick up a new Tehran day, so it stays on there).
- nginx `limit_req` on `/s/` and `/api/v1/auth/`, CSP, cache headers for `/assets/` and `index.html` (Phase 10; `nginx/nginx.conf` is touched in Task 1 only for the token location and `error_log`).
