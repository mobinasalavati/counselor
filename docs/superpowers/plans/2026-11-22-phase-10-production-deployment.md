# Phase 10 — Production Deployment and Launch Readiness Implementation Plan
> phased-delivery: stage=phase-plan phase=10 roadmap=docs/superpowers/plans/2026-10-07-exam-counselor-assistant-roadmap.md planning_baseline=465b948b4f240f373016ec17da53ccaedbd75cd1

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The prod stack (`docker-compose.yml`) is hardened, TLS-ready for any user-supplied domain, rate-limited at the edge, observable through structured logs, backed up nightly off-site with a tested restore, and proven by an end-to-end counselor + student smoke — so it can be deployed on whatever VPS the user picks, with AI off until a provider is chosen.

**Architecture:** Everything provider- and host-agnostic is done in Tasks 1-8 and verified locally on a prod-like stack started under its own compose project with a scratch `--env-file`. nginx becomes an envsubst template with two variants (plain HTTP for local/CI, TLS for production) sharing one app-locations snippet; TLS certificates come either from a certbot sidecar (ACME HTTP-01 webroot, compose profile `letsencrypt`) or from files the user drops in (bring-your-own-cert). Backups are a `backup` compose service (profile `backup`) running `pg_dump` into a restic repository the user points at any off-site target. The VPS deployment itself and AI enablement are the gated Tasks 9-10, which nothing else depends on.

**Tech Stack:** Docker Compose v2 (profiles, `deploy.resources.limits`, `ipam`), nginx (official image `/etc/nginx/templates` envsubst, `limit_req`, `log_format escape=json`), certbot (official image, webroot), restic (+ optional rclone) on a `postgres:16.x-alpine` base with busybox `crond`, bash + curl + jq for smoke scripts, Go 1.25 (small backend change), React/TS/Vitest (small frontend change), GitHub Actions.

**Spec:** `docs/superpowers/specs/2026-10-07-exam-counselor-assistant-design-v2.md` — §4 (nginx: TLS, reverse proxy, SPA; one VPS with docker compose; `proxy_read_timeout 120s`; `Referrer-Policy: no-referrer` on `/s/`), §7 (rate limits, PIN protection), §8-5 (synchronous LLM calls, 90 s), §8-8 (VPS/provider blocker), §11-1 (env vars; no secret in `docker-compose.yml`), §11-3 (backups), §11-4 (logging/health/cost query), §11-5 (end-to-end smoke), §13 (the counselor uses it weekly). Roadmap: Phase 10 milestone and every carry-over in it (listed in "Carry-over coverage" below).

## Global Constraints

- **Toolchain is Docker-only** (the host has no Go/Node). Backend tests: `docker compose -f docker-compose.dev.yml run --rm backend go test <pkg> -count=1`; frontend: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm test -- --maxWorkers=3 <files>` plus `npm run typecheck`, `npm run lint`, `npm run build`. If a dev `run backend` starts the server instead of tests, `docker compose -f docker-compose.dev.yml build backend`.
- **Never edit `.env`** (it is the user's dev file). The prod-like stack is verified with a scratch env file: copy `.env.example` to `<scratchpad>/prod-local.env`, set `SESSION_COOKIE_SECURE=false`, `TRUSTED_PROXIES=172.31.250.10`, `ALLOWED_ORIGINS=` and run `docker compose --env-file <scratchpad>/prod-local.env …`. After Task 1 every backend/postgres value comes from interpolation, so `--env-file` is sufficient.
- **Never `docker compose down -v`** locally (the CI runner's own `down -v` in `ci.yml` stays; it is an ephemeral machine). Never run two compose commands concurrently. Stop the prod-like stack with plain `down` when a task is done.
- **AI stays OFF** in everything this plan ships and verifies: `AI_API_KEY` empty. No task may name or assume an AI vendor, VPS vendor, or domain. Placeholders: `app.example.com`, `you@example.com`.
- **No secret in a compose file or image**; secrets reach containers only through `${VAR}` interpolation from the deploy host's `.env` or read-only mounted files.
- **Token hygiene (spec §4, §11-4):** the student access token and PIN never appear in nginx access/error logs, backend logs, or backup logs. `/s/` keeps `access_log off` + `error_log … crit` in every location that matches it.
- **nginx `add_header` rule:** any `add_header` in a location discards the server-level ones, so every location (or named location) that adds a header must `include /etc/nginx/snippets/security-headers.conf` as well.
- **The GitHub workflow has never run** (no remote). Each CI step added here must also be run locally (Git Bash on Windows; `jq` is used inside containers when the host lacks it) and its output recorded in the task's commit message body.
- Persian text only through the Write/Edit tools, never shell heredocs.

## Review Focus

1. **A redeploy or `docker compose restart backend` while a counselor waits on a 90 s AI call** (relevant once AI is on): the in-flight request finishes; compose waits `stop_grace_period: 120s`, the server drains for `min(AI_TIMEOUT + 10 s, 115 s)`. Test: `TestShutdownTimeout` table in Task 1.
2. **Certificate lifecycle on an unknown domain:** first boot with no certificate must still start nginx (placeholder self-signed), a renewed certificate must be picked up without a manual restart, and a bring-your-own certificate must work with certbot never running. Tests: `scripts/tls-check.sh` in Task 3 (placeholder boot, reload picks up a replaced cert, HTTP→HTTPS redirect keeps `/.well-known/acme-challenge/` reachable).
3. **A backup that silently fails** (wrong repository password, unreachable target, `pg_dump` dying mid-stream): the run exits non-zero, logs one JSON error line, does **not** refresh the success marker, and the container turns unhealthy after 26 h without a success. Test: the `drill` failure case in Task 6 (`PGPASSWORD` wrong → exit ≠ 0, marker unchanged).
4. **Many students behind one carrier NAT IP** (common on Iranian mobile networks): the edge limit on `/s/` must sit above the backend's own per-client verify-pin cap (60/min), so legitimate students are never blocked by nginx before the backend's finer limits apply. Test: smoke step "20 verify-pin calls with distinct tokens inside 10 s are never answered by the edge 429" in Task 5.
5. **A mistyped or truncated student link `/s/<not-43-chars>`** must show the SPA (its PIN page / invalid-link state), not a raw JSON 404, while `POST /s/logout` and `POST /s/<token>/verify-pin` stay proxied. Test: smoke steps in Task 5 (`GET /s/abc` → 200 RTL shell; `POST /s/logout` → JSON from the backend).

---

## Ground truth at the start of Phase 10 (`git log 1abed1e..HEAD --stat`, HEAD `465b948`)

The range is Phase 9 only: plan `3a1caa3`; `bfbcd79` (provider-agnostic `internal/ai` client, fakes, `ai_generations` recorder, migration `00010_ai_generations_created_at_index.sql`, AI config validation in `config.go`, `cmd/server/warnings.go`); `a8904d3` + `9792469` (prompt/parse/clamp/sanitize); the insights service, notes-on-complete, generate-next AI targets and Copy Message commits; `74e4cad` (`cmd/server/e2e_ai_test.go`, fake-AI end-to-end); `b35e46c` + `d3b8cbb` (frontend AI states, `AiNotesSection.tsx`, `PlanActions.tsx` 90 s texts, `CopyMessagePanel.tsx`); `9c0e758` (**ops**: `nginx/nginx.conf` +17 — `error_page 502 503 = @api_unavailable` / `504 = @api_timeout` JSON named locations on `/api/v1/plans/` and `/api/v1/`; `.github/workflows/ci.yml` +14 — "nginx answers a dead backend with a JSON 502" step using `sleep 6`; `README.md` «AI (Phase 9)» section; `.env.example` +5 AI comment lines); `e7d9e40` (copy-message digit rejection, startup warning for `AI_TIMEOUT_SECONDS` > 110 s in `warnings.go`); marker `465b948`.

Current state the tasks build on:
- `docker-compose.yml`: services `postgres` (`postgres:16-alpine`, volume `pgdata`), `backend` (`build: ./backend`, **`env_file: .env`**, healthcheck `/server healthcheck`), `nginx` (port `80:80`). No `name:`, no `image:`, no network settings, no hardening, no `stop_grace_period`. Shares the default project name `konkoor` with `docker-compose.dev.yml` (volumes `pgdata_dev`, `gomod_cache`, `gobuild_cache`, `frontend_node_modules`; backend `Dockerfile.dev` on `golang:1.25.14`).
- `backend/Dockerfile`: `golang:1.25` → `gcr.io/distroless/static:nonroot`. `nginx/Dockerfile`: `node:22-alpine` → `nginx:alpine`, copies `nginx/proxy.conf` to `/etc/nginx/snippets/proxy.conf` and `nginx/nginx.conf` to `conf.d/default.conf`.
- `nginx/nginx.conf`: one `server { listen 80; }`, `resolver 127.0.0.11 valid=5s`, hard-coded `http://backend:8080`, server-level `Referrer-Policy`, gzip; locations `/api/v1/plans/` (120 s), `/api/v1/`, `@api_unavailable`, `@api_timeout`, regex `^/s/[A-Za-z0-9_-]{43}/?$` (SPA shell), `/s/` (proxied, **no `error_page`** → nginx HTML 502), `/` SPA fallback (also catches missing `/assets/*`). The comment blocks above the plans location run together. `proxy.conf` sends `Host $host` (drops the port).
- `cmd/server/main.go`: JSON `slog` to stdout, `srv.Shutdown` with a fixed **10 s** context; `WriteTimeout` 130 s. `httpapi.AccessLog` logs `request_id, method, route (template), status, duration_ms`. `GET /api/v1/auth/me` returns `{id, email, name}` only; there is no AI capability flag, so the UI offers «تولید دوباره» on the analysis page even when regenerate answers `503 ai_not_configured`.
- `scripts/smoke.sh` steps 1-9; steps 7-9 (Phase 8) and the CI token-leak step have **never been run end to end**. `ci.yml` `compose-smoke` uses `sleep 6` and its `run:` blocks rely on the default `bash -e` (no `pipefail`).
- `README.md` «Production-like stack» ends with "TLS, backups, and the VPS deployment are covered in Phase 10"; «AI (Phase 9)» says the shutdown waits 10 s and mentions `host.docker.internal` without the Linux caveat.

## Carry-over coverage (roadmap Phase 10 + recorded deferrals)

| Item | Task |
|---|---|
| TLS + HSTS, CSP, `X-Content-Type-Options`, frame-ancestors via one header snippet | 2, 3 |
| Cache-Control (immutable `/assets/`, no-cache `index.html`), 404 for missing assets | 2 |
| Pin golang/nginx/node/postgres/distroless tags to minor versions | 1 |
| Compose hardening (`no-new-privileges`, `cap_drop`, read-only backend, memory limits), `environment:` allowlist | 1 |
| nginx upstream port follows `HTTP_ADDR` | 1 (`BACKEND_PORT`), 2 (template) |
| Distinct compose `name:` and `image:` names (without orphaning dev volumes) | 1 |
| nginx `limit_req` on `/s/` and `/api/v1/auth/` with `limit_req_status 429` (an nginx 503 would be masked by `error_page 503`) | 2 |
| bcrypt concurrency cap — **Ruling: not added**; the edge `limit_req` plus the existing per-key limiters bound the load at this scale (one counselor, tens of students); revisit if CPU alarms | — |
| `proxy_set_header Host $http_host` | 2 |
| Smoke + CI auth checks (Origin login not 403; six spoofed-XFF logins → 429) | 5 |
| Pin the compose subnet / nginx IP so `TRUSTED_PROXIES` is one address; verify `$remote_addr` is the real client | 1, 5, 9 |
| `set_real_ip_from`/`real_ip_header` if TLS terminates in front of nginx | 8 (documented option) |
| `Retry-After` from the DB clock — **deferred** (optional in roadmap; in-memory limiter answers are already correct per process) | — |
| VPS + AI provider choice, `json_schema` strict + `usage` check, prod `AI_*`, one real call per purpose | 9, 10 (gated) |
| In-flight LLM calls cut by the 10 s shutdown | 1 |
| CI `sleep 6` + missing pipefail → bounded retry | 5 |
| `/s/` gets nginx's HTML 502 | 2 |
| `scripts/smoke.sh` steps 7-9 and the CI token-leak step never run end to end | 5 |
| AI capability flag — **Ruling: expose `ai_enabled` on `GET /auth/me` and hide AI-only controls** | 4 |
| README `host.docker.internal` footnote for Linux; stale 10 s / `| grep` notes | 8 |
| nginx comment blocks run together | 2 |
| Structured logging check, off-site nightly backup + restore drill, launch runbook, final e2e smoke | 7, 6, 8, 7 |
| Phase 8 deferral: malformed `/s/<x>` shows backend JSON 404 | 2 |

Not in this phase (stay deferred, unchanged): the Phase 9 prompt/clamp minors (clamp per task vs subject+unit, `SuggestionOK` on empty map, `decodeStrict` case/dup keys, `RedactName` alef/heh variants, `WriteNotes` DB error leaving `pending`, `generated_at` on regenerate), Phase 3 hardening minors, Phase 7/8 UI minors.

---

### Task 1: compose and image hardening — distinct project/image names, pinned bases, `environment:` allowlist, fixed nginx IP, container hardening, and shutdown aligned with the AI timeout

**Files:**
- Modify: `docker-compose.yml`, `docker-compose.dev.yml`, `backend/Dockerfile`, `backend/Dockerfile.dev` (tag check only), `nginx/Dockerfile`, `.github/workflows/ci.yml` (postgres service tag), `backend/cmd/server/main.go`
- Create: `backend/cmd/server/shutdown.go`, `backend/cmd/server/shutdown_test.go`

**Interfaces:**
- Produces: compose project `konkoor-prod` (prod) / `konkoor` (dev, explicit — keeps the existing `konkoor_pgdata_dev` etc. volumes); images `konkoor-backend:prod`, `konkoor-nginx:prod`, `konkoor-backend:dev`, `konkoor-frontend:dev`; network `edge` with subnet `172.31.250.0/24`, nginx at `172.31.250.10`; env var `BACKEND_PORT` (default `8080`) feeding backend `HTTP_ADDR=":${BACKEND_PORT}"` and nginx `BACKEND_PORT`; `func shutdownTimeout(aiTimeout time.Duration) time.Duration` in `package main`.

- [ ] **Step 1: Write the failing test** `TestShutdownTimeout` in `backend/cmd/server/shutdown_test.go` (table): `1s → 11s`, `90s → 100s`, `105s → 115s`, `110s → 115s`, `3600s → 115s`, `0 → 10s`.
- [ ] **Step 2: Run it** — `docker compose -f docker-compose.dev.yml run --rm backend go test ./cmd/server -run TestShutdownTimeout -count=1`. Expected: FAIL (undefined `shutdownTimeout`).
- [ ] **Step 3: Implement `shutdownTimeout`** in `shutdown.go`: `aiTimeout + 10s`, floor `10s`, ceiling `115s` (constant `maxShutdown = 115 * time.Second`, documented as "below compose `stop_grace_period: 120s`"). In `main.go` replace the fixed `10*time.Second` with `shutdownTimeout(cfg.AITimeout)` and log `shutting down` with `slog.Duration("drain", …)`.
- [ ] **Step 4: Run it** — same command. Expected: PASS.
- [ ] **Step 5: Pin base images.** Resolve the versions currently behind the floating tags (`docker run --rm <image> <version cmd>` / `docker image inspect`) and pin: `golang:1.25.<patch>` in `backend/Dockerfile` (match `Dockerfile.dev`'s `1.25.14` unless a newer 1.25 patch is already cached), `gcr.io/distroless/static-debian12:nonroot`, `node:22.<minor>-alpine`, `nginx:1.<minor>-alpine` (stable line), `postgres:16.<minor>-alpine` in `docker-compose.yml`, `docker-compose.dev.yml` and the CI `services.postgres.image`. Do not switch the dev postgres image family.
- [ ] **Step 6: Rewrite `docker-compose.yml`:**
  - top-level `name: konkoor-prod`; `docker-compose.dev.yml` gets `name: konkoor` and `image:` names `konkoor-backend:dev` / `konkoor-frontend:dev`.
  - backend: `image: konkoor-backend:prod`; **remove `env_file`**; `environment:` exactly `HTTP_ADDR: ":${BACKEND_PORT:-8080}"`, `DATABASE_URL`, `SESSION_COOKIE_SECURE: ${SESSION_COOKIE_SECURE:-true}`, `AI_BASE_URL`, `AI_API_KEY: ${AI_API_KEY:-}`, `AI_MODEL`, `AI_TIMEOUT_SECONDS`, `APP_TIMEZONE`, `REPORT_BACKFILL_DAYS`, `TREND_MIN_ATTEMPTED`, `TREND_DELTA_THRESHOLD`, `TRUSTED_PROXIES: ${TRUSTED_PROXIES:-172.31.250.10}`, `ALLOWED_ORIGINS: ${ALLOWED_ORIGINS:-}` (each `${VAR:-}` so a missing value falls back to `config.Load`'s default; `TEST_DATABASE_URL` is deliberately absent); `read_only: true`, `tmpfs: [/tmp]`, `cap_drop: [ALL]`, `security_opt: [no-new-privileges:true]`, `deploy.resources.limits.memory: 256m`, `stop_grace_period: 120s`.
  - postgres: `security_opt: [no-new-privileges:true]`, memory `512m`.
  - nginx: `image: konkoor-nginx:prod`, `environment: BACKEND_PORT: ${BACKEND_PORT:-8080}`, `networks.edge.ipv4_address: 172.31.250.10`, `security_opt: [no-new-privileges:true]`, `cap_drop: [ALL]` + `cap_add: [CHOWN, SETUID, SETGID, NET_BIND_SERVICE, DAC_OVERRIDE]` (drop any of these the stack proves unnecessary), memory `128m`.
  - `networks: edge: ipam: config: [{subnet: 172.31.250.0/24}]`, all three services on `edge`.
- [ ] **Step 7: Verify** — `docker compose config -q`, `docker compose -f docker-compose.dev.yml config -q`; `docker compose --env-file <scratchpad>/prod-local.env up -d --build --wait` (Global Constraints), then `docker compose --env-file … exec backend /server healthcheck; echo $?` → `0`, `docker inspect` shows `ReadonlyRootfs=true` for the backend, `docker compose --env-file … stop backend` takes < 15 s with AI off (no in-flight work) and the backend log has one JSON `shutting down` line with `drain` `100s`. `docker volume ls` still lists `konkoor_pgdata_dev`. Full backend suite: `… go test ./... -race -count=1` passes. `down` (no `-v`).
- [ ] **Step 8: Commit** — `chore(ops): name and pin the compose stacks and images, allowlist backend env, pin the nginx IP, harden containers and drain for the AI timeout on shutdown`.

### Task 2: nginx edge hardening — templated upstream, security-header snippet, cache rules and asset 404, edge rate limits with JSON 429, JSON gateway errors on `/s/`, friendly malformed student links, JSON access log

**Files:**
- Create: `nginx/templates/http/default.conf.template`, `nginx/snippets/app-locations.conf`, `nginx/snippets/security-headers.conf`, `nginx/snippets/edge-limits.conf` (http-context `limit_req_zone`s + `log_format`)
- Modify: `nginx/Dockerfile`, `nginx/proxy.conf`
- Delete: `nginx/nginx.conf` (its content moves into the template + snippet)

**Interfaces:**
- Consumes: `BACKEND_PORT` env and fixed nginx IP (Task 1).
- Produces: image layout `/etc/nginx/templates-http/default.conf.template`, `/etc/nginx/snippets/{app-locations,security-headers,proxy}.conf`, `/etc/nginx/conf.d/00-edge-limits.conf`; image env `NGINX_ENVSUBST_TEMPLATE_DIR=/etc/nginx/templates-http` (Task 3 overrides it); JSON error bodies `{"error":{"code":"rate_limited",…}}` (429), `backend_unavailable` (502), `gateway_timeout` (504) on `/api/v1/` **and** proxied `/s/`; named locations `@api_unavailable`, `@api_timeout`, `@rate_limited`.

- [ ] **Step 1: Split the config.** `app-locations.conf` holds every location of today's `nginx.conf` (no `listen`/`server_name`); the HTTP template is `server { listen 80; server_name _; server_tokens off; resolver …; set $backend_upstream http://backend:${BACKEND_PORT}; include security-headers.conf; include app-locations.conf; }`. Rewrite the comments as separate blocks, one per location, with a blank line between blocks. The Dockerfile copies templates/snippets and sets `NGINX_ENVSUBST_TEMPLATE_DIR`; the image no longer ships `conf.d/default.conf`.
- [ ] **Step 2: `security-headers.conf`** (`always` on each): `Referrer-Policy no-referrer`, `X-Content-Type-Options nosniff`, `Content-Security-Policy "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"`, `X-Frame-Options DENY` (legacy browsers), and `add_header Strict-Transport-Security $hsts always;` — the HTTP template sets `set $hsts "";` at server level (nginx omits a header whose value is empty), Task 3's TLS template sets it to the real value. Check the built `dist/index.html` and the running app in the built-in browser for CSP console violations; relax only the directive that is proven necessary and say so in the commit body.
- [ ] **Step 3: Cache rules.** `location /assets/ { try_files $uri =404; include security-headers.conf; add_header Cache-Control "public, max-age=31536000, immutable" always; }`; `location = /index.html` and the `/s/<token>` shell location add `Cache-Control "no-cache"` (with the header include). The `/` fallback stays `try_files $uri /index.html` (its internal redirect lands in `= /index.html`).
- [ ] **Step 4: Edge limits** (`edge-limits.conf`, http context): `limit_req_zone $binary_remote_addr zone=student_edge:10m rate=120r/m;` and `zone=auth_edge:10m rate=30r/m;`, `limit_req_status 429;`, `limit_req_log_level warn;`. Apply `limit_req zone=auth_edge burst=10 nodelay;` on a new `location /api/v1/auth/` (proxied like `/api/v1/`) and `limit_req zone=student_edge burst=60 nodelay;` on the proxied `/s/` location only (not on the SPA shell). Each limited location: `error_page 429 = @rate_limited;` where `@rate_limited` returns `429` JSON `{"error":{"code":"rate_limited","message":"تعداد درخواست‌ها بیش از حد مجاز است؛ کمی بعد دوباره تلاش کنید","details":{}}}` with `include security-headers.conf; add_header Retry-After 60 always;` and `default_type application/json`.
- [ ] **Step 5: `/s/` gateway errors.** The proxied `/s/` location gets `error_page 502 503 = @api_unavailable; error_page 504 = @api_timeout;` (same JSON as `/api/v1/`), keeping `access_log off` and `error_log … crit`.
- [ ] **Step 6: Malformed student links.** Replace the 43-char regex with `location ~ "^/s/(?!logout/?$)[A-Za-z0-9_-]{1,128}/?$"` serving the SPA shell (same `access_log off`, `error_log crit`, no-cache). Multi-segment paths (`/s/<x>/verify-pin`) and `/s/logout` still fall through to the proxied `/s/` location.
- [ ] **Step 7: `proxy.conf`:** `proxy_set_header Host $http_host;` (keeps the port so `OriginCheck` compares `host:port`). Add `log_format json_edge escape=json '{"time":"$time_iso8601","remote_addr":"$remote_addr","method":"$request_method","uri":"$uri","status":$status,"bytes":$body_bytes_sent,"request_time":$request_time,"upstream_status":"$upstream_status","request_id":"$upstream_http_x_request_id"}';` in `edge-limits.conf` and `access_log /var/log/nginx/access.log json_edge;` at server level (`$uri`, never `$request_uri`/`$args`).
- [ ] **Step 8: Verify** — `docker compose --env-file … up -d --build --wait`; `docker compose --env-file … exec nginx nginx -T` shows `http://backend:8080` and the three includes; `bash scripts/smoke.sh` (existing steps) passes; by hand: `curl -sI /assets/does-not-exist.js` → `404`; a real asset → `immutable`; `/` → `no-cache` + CSP + nosniff + `Referrer-Policy`; `GET /s/abc` → 200 RTL shell; `docker compose --env-file … stop backend` then (with a retry loop, ≤ 15 s) `POST /s/x/verify-pin` → `502` JSON `backend_unavailable`; restart backend. `down`.
- [ ] **Step 9: Commit** — `feat(nginx): template the upstream port, add one security-header snippet, cache rules, edge rate limits with JSON 429, JSON gateway errors on /s/, SPA for malformed student links and a JSON access log`.

### Task 3: TLS for a user-supplied domain — TLS template with HSTS, ACME webroot + certbot renewal profile, bring-your-own-cert, placeholder bootstrap and a TLS check script

**Files:**
- Create: `nginx/templates/tls/default.conf.template`, `nginx/reload-loop.sh` (copied to `/docker-entrypoint.d/90-reload-loop.sh`), `docker-compose.tls.yml`, `scripts/tls-init.sh`, `scripts/tls-install-cert.sh`, `scripts/tls-check.sh`
- Modify: `nginx/Dockerfile`, `.env.example` (TLS block: `SERVER_NAME=`, `ACME_EMAIL=`)

**Interfaces:**
- Consumes: Task 2 snippets and template layout.
- Produces: overlay `docker-compose.tls.yml` (nginx `ports: 443:443`, `NGINX_ENVSUBST_TEMPLATE_DIR=/etc/nginx/templates-tls`, `SERVER_NAME`, volumes `tls:/etc/nginx/tls:ro`, `acme-webroot:/var/www/acme:ro`; service `certbot` under `profiles: [letsencrypt]` with volumes `letsencrypt:/etc/letsencrypt`, `acme-webroot:/var/www/acme`, `tls:/tls`); certificate files always at `/etc/nginx/tls/fullchain.pem` + `/etc/nginx/tls/privkey.pem`; scripts `tls-init.sh` (env `SERVER_NAME`, `ACME_EMAIL`), `tls-install-cert.sh <fullchain> <privkey>`, `tls-check.sh <https_base> [--cacert FILE]`. Production command: `docker compose -f docker-compose.yml -f docker-compose.tls.yml …` (written into `COMPOSE_FILE` in the prod `.env`, Task 8).

- [ ] **Step 1: Write `scripts/tls-check.sh`** first (it is the test): asserts on `<https_base>` — HTTPS `GET /` 200 with `Strict-Transport-Security: max-age=31536000` (no `includeSubDomains`: **Ruling**, the user's other subdomains are unknown) plus the Task 2 headers; `http://<host>/plans/1` → `301` to `https://<host>/plans/1`; `http://<host>/.well-known/acme-challenge/tls-check` → 200 with the body the script wrote into the webroot volume beforehand (via `docker compose … run --rm --no-deps certbot sh -c 'echo ok > /var/www/acme/.well-known/acme-challenge/tls-check'` or a `docker run` with the volume); `/api/v1/healthz` over HTTPS → `"status":"ok"`.
- [ ] **Step 2: Run it** against the current stack — expected FAIL (no 443).
- [ ] **Step 3: TLS template:** server 80 → `location /.well-known/acme-challenge/ { root /var/www/acme; }` and `location / { return 301 https://$host$request_uri; }`; server 443 `ssl` + `http2 on`, `server_name ${SERVER_NAME}`, `ssl_certificate /etc/nginx/tls/fullchain.pem`, `ssl_certificate_key /etc/nginx/tls/privkey.pem`, `ssl_protocols TLSv1.2 TLSv1.3`, `ssl_session_cache shared:SSL:10m`, `set $hsts "max-age=31536000";` at server level, then `include security-headers.conf; include app-locations.conf;` — every header-adding location already includes the snippet, so HSTS reaches all responses on 443 and never on plain HTTP.
- [ ] **Step 4: Reload loop** `90-reload-loop.sh`: when `NGINX_ENVSUBST_TEMPLATE_DIR` is the TLS dir, background `while sleep 6h; do nginx -s reload; done &` so renewed files are picked up.
- [ ] **Step 5: certbot service** (`certbot/certbot:v<pinned>`): entrypoint loop `trap exit TERM; while :; do certbot renew --webroot -w /var/www/acme --deploy-hook 'cp -L "$RENEWED_LINEAGE"/fullchain.pem "$RENEWED_LINEAGE"/privkey.pem /tls/'; sleep 12h & wait $!; done`.
- [ ] **Step 6: `tls-init.sh`:** (a) if `/etc/nginx/tls/fullchain.pem` is absent in the `tls` volume, write a 1-day self-signed placeholder for `$SERVER_NAME` (`docker run --rm -v <project>_tls:/tls alpine:3.<pinned> sh -c 'apk add --no-cache openssl && openssl req -x509 …'`); (b) `up -d --wait nginx`; (c) unless `--self-signed-only`, `docker compose … --profile letsencrypt run --rm certbot certonly --webroot -w /var/www/acme -d "$SERVER_NAME" --cert-name konkoor --email "$ACME_EMAIL" --agree-tos --no-eff-email --non-interactive --deploy-hook 'cp -L …/tls/'` — the script prints that running it means the operator accepts the Let's Encrypt subscriber agreement; (d) `nginx -s reload`; (e) `up -d` with the `letsencrypt` profile so renewal runs. `tls-install-cert.sh` copies a user's PEM pair into the volume (mode 0600 key), validates the key matches the cert (`openssl x509 -noout -modulus` vs `openssl rsa|pkey`), and reloads nginx — certbot is then never started.
- [ ] **Step 7: Verify locally** with `SERVER_NAME=localhost` in the scratch env: `bash scripts/tls-init.sh --self-signed-only`; copy the placeholder cert out of the volume; `bash scripts/tls-check.sh https://localhost --cacert <copied>` → all pass; replace the cert with a second self-signed one via `tls-install-cert.sh`, confirm `openssl s_client -connect localhost:443 </dev/null | openssl x509 -noout -serial` changes without restarting the container. Plain `docker compose` (HTTP variant) still passes `scripts/smoke.sh`. `down` (both file sets).
- [ ] **Step 8: Commit** — `feat(ops): add a TLS overlay for a user-supplied domain with HSTS, Let's Encrypt webroot renewal or bring-your-own certificate, and a TLS check script`.

### Task 4: AI capability flag — `ai_enabled` on `GET /auth/me` and AI-only controls hidden when AI is off

**Files:**
- Modify: `backend/internal/httpapi/router.go` (`Deps.AIEnabled bool`), `backend/internal/httpapi/auth_api.go` (`me`), `backend/internal/httpapi/auth_routes.go` (pass the flag), `backend/cmd/server/main.go` (`AIEnabled: cfg.AIEnabled()`), `frontend/src/api/types.ts`, `frontend/src/features/review/AiNotesSection.tsx`, `frontend/src/features/plans/PlanActions.tsx`, `README.md` (auth/me line)
- Test: `backend/internal/httpapi/counselor_auth_test.go`, `frontend/src/features/review/AnalysisPage.test.tsx`, `frontend/src/features/plans/PlanActions.test.tsx`

**Interfaces:**
- Produces: `GET /api/v1/auth/me` → `{id, email, name, ai_enabled: boolean}` (login response unchanged); TS `Counselor.ai_enabled: boolean`.

- [ ] **Step 1: Failing backend test** `TestMe_ReportsAIEnabled`: router built with `Deps{AIEnabled: true}` → `me` JSON has `"ai_enabled":true`; with `false` → `false`.
- [ ] **Step 2: Run** `… go test ./internal/httpapi -run TestMe_ReportsAIEnabled -count=1` → FAIL.
- [ ] **Step 3: Implement** — `me` returns `counselorJSON(...)` plus `ai_enabled`; wire `Deps.AIEnabled` from `buildRouter`. Run → PASS; `go test ./internal/httpapi ./cmd/server -count=1` → PASS (route-table test unchanged).
- [ ] **Step 4: Failing frontend tests:** AnalysisPage with `ai_enabled: false` and `ai_status: "skipped"` shows «تحلیل کیفی خاموش است؛ سرویس هوش مصنوعی تنظیم نشده.» and **no** «تولید دوباره» button; with `ai_enabled: true` the existing behaviour is unchanged. PlanActions with `ai_enabled: false`: generate-next/complete pending texts are «در حال تولید برنامهٔ بعدی…» / «در حال بستن برنامه…» (no «تا ۹۰ ثانیه»). Fixtures in `src/test/fixtures.ts` default `ai_enabled: true`.
- [ ] **Step 5: Run** them → FAIL. **Step 6: Implement** reading `ai_enabled` from the existing counselor-session query (no new request). **Step 7: Run** the two files, then `npm run typecheck`, `npm run lint`, full `npm test -- --maxWorkers=3`, `npm run build` → all green.
- [ ] **Step 8: Commit** — `feat: expose ai_enabled on auth/me and hide AI-only controls when AI is off`.

### Task 5: smoke and CI hardening — new edge/auth checks in `scripts/smoke.sh`, bounded retries with pipefail in CI, and the first full run of smoke 1-9 plus the token-leak step

**Files:**
- Modify: `scripts/smoke.sh`, `.github/workflows/ci.yml`
- Create: `scripts/wait-for.sh` (bounded retry helper)

**Interfaces:**
- Consumes: Tasks 1-2 (headers, limits, `/s/` JSON 502, malformed-link SPA).
- Produces: `scripts/wait-for.sh <seconds> <cmd…>` (re-runs `cmd` every second until exit 0 or the deadline; exit 1 with the last output on timeout); smoke step numbering 1-16 used by README.

- [ ] **Step 1: Run the existing smoke end to end** against the prod-like stack (Global Constraints) and the token-leak step by hand (`docker compose --env-file … logs nginx | grep -c "$(printf 'k%.0s' $(seq 43))"` → `0`). Record the output; if 7-9 fail, fix the cause in this task before going on.
- [ ] **Step 2: Add smoke steps** (every step keeps `set -euo pipefail`; numbering continues after 9):
  - 10) `/` carries `Content-Security-Policy` with `frame-ancestors 'none'` and `X-Content-Type-Options: nosniff`.
  - 11) a missing `/assets/nope.js` is `404`; `index.html` is `Cache-Control: no-cache`.
  - 12) `GET /s/abc` serves the RTL shell; `POST /s/logout` (with `Origin: $base`) answers JSON (not HTML).
  - 13) a login POST with `Origin: $base` and a wrong password is `401`, not `403`.
  - 14) twenty `POST /s/<distinct 43-char token>/verify-pin` within 10 s: none answers the edge JSON 429 with `Retry-After: 60` (Review Focus 4).
  - 15) six logins with six different spoofed `X-Forwarded-For` values: the last is `429` (proves nginx overwrites XFF and the backend keys on the real IP).
  - 16) 100 rapid `POST /s/logout` (unlimited in the backend): at least one `429` with `content-type: application/json` and `"code":"rate_limited"` (edge limiter). Steps 15-16 run last because they spend the client's budgets; print a note that logins from this IP are limited for ~1 minute.
- [ ] **Step 3: CI.** Set `defaults.run.shell: bash --noprofile --norc -eo pipefail {0}` on `compose-smoke`. Replace `sleep 6` with `bash scripts/wait-for.sh 30 sh -c 'curl -sS --max-time 5 -o /dev/null -w "%{http_code}" http://localhost/api/v1/healthz | grep -qx 502'` before the 502 assertions, and add the same JSON-502 assertion for `POST /s/<token>/verify-pin`. Token-leak step: also scan `docker compose logs backend`.
- [ ] **Step 4: Verify locally** — fresh prod-like stack: `bash scripts/smoke.sh` → `SMOKE OK`; then run each modified CI `run:` block verbatim in Git Bash in order (cp/env steps adapted to `--env-file`), including the stop-backend block. Paste the pass output into the commit body. `down`.
- [ ] **Step 5: Commit** — `test(ops): extend the smoke with headers, cache, malformed links, auth and edge-limit checks, and replace the CI sleep with a bounded retry under pipefail`.

### Task 6: off-site nightly backup and restore drill — `backup` service (pg_dump → restic), 03:00 Tehran schedule, 14 daily + 3 monthly retention, freshness healthcheck, restore script and an automated round-trip drill

**Files:**
- Create: `backup/Dockerfile`, `backup/entrypoint.sh`, `backup/backup.sh`, `backup/restore.sh`, `backup/healthcheck.sh`, `backup/crontab`, `scripts/backup-drill.sh`
- Modify: `docker-compose.yml` (service `backup`, `profiles: [backup]`, volume `backup_state`), `.env.example` (backup block), `.github/workflows/ci.yml` (drill step)

**Interfaces:**
- Produces: service `backup` (image `konkoor-backup:prod`, base `postgres:16.<same minor as Task 1>-alpine` + `restic` (+ `rclone`, `tzdata`), `TZ=Asia/Tehran`); commands `cron` (default: one backup at start, then crond `0 3 * * *`), `backup`, `init`, `snapshots`, `restore-check [snapshot|latest]`, `restore --target-db NAME [--replace-live] [snapshot]`, `drill`; env allowlist `PGHOST=postgres`, `PGUSER=${POSTGRES_USER}`, `PGPASSWORD=${POSTGRES_PASSWORD}`, `PGDATABASE=${POSTGRES_DB}`, `RESTIC_REPOSITORY`, `RESTIC_PASSWORD`, `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `AWS_DEFAULT_REGION`, `B2_ACCOUNT_ID`, `B2_ACCOUNT_KEY`, `RCLONE_CONFIG=/secrets/rclone.conf`, `BACKUP_ON_START=${BACKUP_ON_START:-true}`; optional read-only mount `./backup/secrets:/secrets:ro` (gitignored) for rclone config / SFTP key; marker `/state/last-success` (epoch seconds).

- [ ] **Step 1: Write `scripts/backup-drill.sh`** first (the test). It runs `docker compose --profile backup run --rm -e RESTIC_REPOSITORY=/tmp/drill-repo -e RESTIC_PASSWORD=drill-only backup drill` and asserts exit 0 and a final JSON line `"msg":"drill ok"`; then the failure case: same with `-e PGPASSWORD=wrong` must exit ≠ 0, print a JSON `"level":"ERROR"` line, and leave `/state/last-success` unchanged (read it before/after with `run --rm --entrypoint cat backup /state/last-success`).
- [ ] **Step 2: Run** → FAIL (no service).
- [ ] **Step 3: Implement.**
  - `backup.sh`: `restic backup --stdin-from-command --stdin-filename konkoor.dump --tag nightly -- pg_dump -Fc --no-owner` (restic ≥ 0.17 propagates the dump's exit code; if the pinned Alpine restic is older, use `set -o pipefail` with `pg_dump | restic backup --stdin`), then `restic forget --tag nightly --keep-daily 14 --keep-monthly 3 --prune`, then write the marker; every outcome is one JSON line on stdout (`time`, `level`, `msg`, `snapshot`/`error_class`), never the repository password or credentials.
  - `restore.sh`: `restore-check` creates `konkoor_restore_check`, `restic dump <snap> konkoor.dump | pg_restore --no-owner --exit-on-error -d konkoor_restore_check`, compares `max(version_id)` of `goose_db_version` and the row counts of `counselors`, `students`, `study_plans`, `daily_reports` with the live DB (restored ≥ 1 table, version equal), prints the counts, drops the scratch DB. `restore --target-db X` refuses `X = $PGDATABASE` unless `--replace-live` (then `--clean --if-exists`; the runbook stops the backend first).
  - `drill` = `init` (if the repo is uninitialised) + `backup` + `restore-check latest`, ending `drill ok`.
  - `healthcheck.sh`: healthy if the marker is < 26 h old; while no marker exists, healthy only during the first 10 min after start (the start-up backup).
  - `entrypoint.sh` dispatches the commands; `cron` runs `backup.sh` once if `BACKUP_ON_START=true`, then `crond -f -l 8`.
  - compose: `depends_on: postgres: service_healthy`, `security_opt: [no-new-privileges:true]`, memory `256m`, `restart: unless-stopped`, logging like the others.
- [ ] **Step 4: Run** `bash scripts/backup-drill.sh` against the prod-like stack after `bash scripts/smoke.sh` has created traffic → PASS (both cases). Also run `docker compose --profile backup up -d --wait backup` with a local-volume repository in the scratch env and confirm `healthy` plus one `backup ok` line.
- [ ] **Step 5: CI** — after the smoke step: `bash scripts/backup-drill.sh`.
- [ ] **Step 6: Commit** — `feat(ops): add a nightly off-site pg_dump backup to a restic repository with 14 daily and 3 monthly snapshots, a freshness healthcheck, and a tested restore drill`.

### Task 7: end-to-end launch smoke and structured-log audit — counselor + student flows through nginx, then a log check that every backend line is structured and no secret leaked

**Files:**
- Create: `scripts/e2e-smoke.sh`, `scripts/e2e-run.sh`, `scripts/check-logs.sh`
- Modify: `.github/workflows/ci.yml` (run both after the smoke, before the stop-backend step)

**Interfaces:**
- Consumes: `create-counselor` (`/server create-counselor <email> <name>`, password on stdin), the API in README, `ai_enabled` (Task 4), JSON access log (Task 2).
- Produces: `scripts/e2e-run.sh [compose args…]` — creates counselor `e2e-<unix time>@example.test` with a random password, then runs `e2e-smoke.sh http://nginx` inside `docker run --rm --network konkoor-prod_edge -v "$PWD/scripts:/w:ro" alpine:3.<pinned> sh -c 'apk add --no-cache bash curl jq >/dev/null && bash /w/e2e-smoke.sh http://nginx'` with `E2E_EMAIL`/`E2E_PASSWORD` passed by `-e`; on success it prints the created token and PIN **only** to a temp file the next step reads (never stdout). `scripts/check-logs.sh [compose args…] [--secret-file FILE]`.

- [ ] **Step 1: Write `e2e-smoke.sh`** (bash, `set -euo pipefail`, curl cookie jars, `jq -e` on every response, every mutating call sends `Origin: $base`). Flow and assertions:
  1. counselor login 200; `GET /api/v1/auth/me` → `.ai_enabled == false`.
  2. create a student (fields per README) → capture `access_token` (43 chars) and PIN; create two subjects.
  3. create a plan from Tehran today to today+6, add one `test` task and one `study` task, approve → `status == "active"`.
  4. `GET /s/<token>` → RTL shell; `POST /s/<token>/verify-pin` with the PIN → 200; `GET /api/v1/s/me/plan` → the plan id; `PUT /api/v1/s/me/reports/<today>` with an entry for each task → 200; `GET /api/v1/s/me/reports` contains today.
  5. counselor: `GET /api/v1/plans/:id/reports` contains today; `GET /api/v1/dashboard` lists the student with `active_plan.id`; `GET /api/v1/plans/:id/copy-message` → `source == "template"` and the message contains no access token.
  6. `POST /api/v1/plans/:id/complete` → 200, `.analysis.ai_status == "skipped"`; `GET /api/v1/plans/:id/analysis` has both subjects; `POST /plans/:id/generate-next` → 201, `.ai_status == "skipped"`, `.plan.status == "draft"`; repeating it → 200 `already_existed == true`; `POST /plans/:id/analysis/regenerate-notes` → 503 `ai_not_configured`.
  7. student logout, counselor logout → `GET /auth/me` 401; archive the student (cleanup).
  8. `echo E2E OK`.
- [ ] **Step 2: Write `check-logs.sh`:** every line of `docker compose logs --no-log-prefix backend` parses with `jq -e .` (non-JSON lines fail); every `"msg":"request"` line has `request_id`, `method`, `route`, `status`, `duration_ms`; no backend line contains `/s/` followed by a 43-char token or the word `"pin"` with a value; nginx access lines parse as JSON and none has a `uri` starting `/s/`; with `--secret-file` (token + PIN from `e2e-run.sh`) neither value appears in backend, nginx or backup logs.
- [ ] **Step 3: Run** on a fresh prod-like stack, in this order (the smoke's last steps spend the login budget): `e2e-run.sh`, then `check-logs.sh --secret-file …`, then `smoke.sh`. Expected: `E2E OK`, `LOGS OK`, `SMOKE OK`. Fix any failure at its cause (not by loosening the assertion).
- [ ] **Step 4: CI** — same order: e2e-run, check-logs, smoke, backup drill, then the stop-backend JSON-502 steps.
- [ ] **Step 5: Commit** — `test(ops): add the end-to-end counselor and student launch smoke and a structured-log audit`.

### Task 8: launch runbook and production docs — README «Production deployment» runbook, production `.env.example` block, real-IP option, and the stale-note fixes

**Files:**
- Modify: `README.md` («Production-like stack» → «Production deployment», «AI (Phase 9)» shutdown + `host.docker.internal`, «Student web app» Checks paragraph), `.env.example`, `.gitignore` (`backup/secrets/`)

**Interfaces:**
- Consumes: every command and variable from Tasks 1-7 (names must match exactly).

- [ ] **Step 1: `.env.example`** — a "PRODUCTION (copy into the VPS .env)" block: `COMPOSE_FILE=docker-compose.yml:docker-compose.tls.yml`, `COMPOSE_PROFILES=backup,letsencrypt` (drop `letsencrypt` for bring-your-own-cert), `SERVER_NAME=app.example.com`, `ACME_EMAIL=you@example.com`, `SESSION_COOKIE_SECURE=true`, `TRUSTED_PROXIES=172.31.250.10`, `ALLOWED_ORIGINS=`, `BACKEND_PORT=8080`, `AI_API_KEY=` (off until Task 10), backup vars with dummy values and one example `RESTIC_REPOSITORY` per backend type (`s3:https://…/bucket/konkoor`, `sftp:user@host:/srv/konkoor-restic`, `rclone:remote:konkoor`). Note that `HTTP_ADDR` and `TEST_DATABASE_URL` are ignored by the prod stack.
- [ ] **Step 2: README runbook** (ordered, copy-pasteable, vendor-neutral): VPS requirements (any Linux with Docker Engine + compose v2, 2 GB RAM, ports 22/80/443 open, everything else closed; a DNS A/AAAA record → VPS before TLS); clone; create `.env` from the production block; `docker compose up -d --build --wait`; `bash scripts/tls-init.sh` (or `tls-install-cert.sh` for BYO); `docker compose --profile backup run --rm backup init`; `create-counselor`; `bash scripts/e2e-run.sh` then `check-logs.sh`; `bash scripts/smoke.sh https://<domain>`; `bash scripts/tls-check.sh https://<domain>`; `bash scripts/backup-drill.sh` **and** a real off-site restore check (`docker compose --profile backup run --rm backup restore-check latest` against the configured repository); verify `$remote_addr` is a public client IP in `docker compose logs nginx` after a request from a phone (if it shows `172.31.250.1`, disable Docker's userland proxy — `"userland-proxy": false` in `/etc/docker/daemon.json` — and re-check). Sections: updating (`git pull && docker compose up -d --build --wait`, graceful drain up to 115 s), restoring into the live DB (stop backend → `restore --target-db konkoor --replace-live` → start backend → smoke), monitoring (`docker compose ps` health incl. backup freshness, `docker compose logs` JSON, the AI cost query), «TLS terminated in front of nginx» (add `set_real_ip_from <proxy CIDR>; real_ip_header X-Forwarded-For; real_ip_recursive on;` to the TLS template server and keep `TRUSTED_PROXIES` at the nginx IP), and a warning box: never `docker compose down -v`.
- [ ] **Step 3: Stale notes** — «AI (Phase 9)»: drain is now `min(AI_TIMEOUT_SECONDS + 10 s, 115 s)` with `stop_grace_period: 120s`; footnote: on Linux Docker Engine `host.docker.internal` needs `extra_hosts: ["host.docker.internal:host-gateway"]` on the backend (dev compose) — add that line to `docker-compose.dev.yml` too. «Student web app» Checks: the CI step scans nginx **and** backend logs, and `check-logs.sh` does the full audit. Document `ai_enabled` on `GET /auth/me`.
- [ ] **Step 4: Verify** — every command in the runbook that can run locally is run once against the prod-like stack (TLS with `--self-signed-only`, backup with a local-volume repo); `grep -n` that each script, variable and profile named in README exists. `down`.
- [ ] **Step 5: Commit** — `docs(ops): add the production deployment runbook, production env block and real-IP option, and fix stale shutdown and log-check notes`.

---

## Deferred until decided (gated — must not block Tasks 1-8)

Tasks 9 and 10 start only after the user answers, in chat, the corresponding question. Phase 10 is complete for the provider-agnostic scope when Tasks 1-8 are done; the phase marker gets `status=complete` only after Task 9 (the milestone says "deployed"). Task 10 may land after launch; until then production runs with AI off, which is a supported mode.

### Task 9: GATED on the VPS decision — provision the chosen host, deploy with the runbook, real TLS, real off-site backup target, and the launch smoke on production

**Gate:** the user names (1) the VPS (location/vendor), (2) the domain (or BYO certificate), (3) the off-site backup target (S3-compatible / B2 / SFTP / rclone remote) and supplies its credentials directly into the VPS `.env` themselves — agents never type or see secret values.

- [ ] **Step 1:** Follow README «Production deployment» exactly, with `AI_API_KEY` empty. Any deviation is fixed in README in the same task.
- [ ] **Step 2: Verify on production:** `scripts/smoke.sh https://<domain>` → `SMOKE OK`; `scripts/tls-check.sh https://<domain>` → pass with the public CA; `scripts/e2e-run.sh` → `E2E OK` (run before the counselor's real account exists; the e2e student is archived by the script); `scripts/check-logs.sh` → `LOGS OK`; `backup restore-check latest` against the off-site repository → counts printed, versions equal; the first nightly run at 03:00 Tehran appears in `docker compose logs backup` the next day and the container is `healthy`; nginx logs show the real public client IP; SSL Labs (or `testssl.sh`) grade recorded.
- [ ] **Step 3:** Record in the README runbook the date of the restore drill and the commands used (no secrets); commit `docs(ops): record the production launch checks`.

### Task 10: GATED on the AI provider decision — confirm the provider contract, set `AI_*` in production, and smoke one real call per purpose

**Gate:** the user names the provider path (VPS outside Iran → direct; OpenAI-compatible intermediary; or an egress proxy in front of `AI_BASE_URL`) and the model, and puts `AI_API_KEY` into the VPS `.env` themselves.

- [ ] **Step 1: Contract check** before enabling: from the backend container's network, one `POST <AI_BASE_URL>/chat/completions` with a tiny `response_format: {type: json_schema, json_schema: {strict: true, …}}` request (run by the user or via a throwaway script that reads the key from the container env and prints only `HTTP status`, `finish_reason`, whether the content parses against the schema, and whether `usage.prompt_tokens`/`completion_tokens` are present). If strict `json_schema` or `usage` is unsupported, stop: that is a code change to plan separately.
- [ ] **Step 2:** Set `AI_BASE_URL`, `AI_MODEL`, `AI_TIMEOUT_SECONDS` (≤ 110) in the VPS `.env`; `docker compose up -d --wait backend`; no AI warning other than expected ones in the startup log; `GET /auth/me` → `ai_enabled: true`.
- [ ] **Step 3: One real call per purpose** on an e2e student (not a real student): complete a plan → `ai_status: "ok"` with Persian `ai_summary`; `regenerate-notes` → 200 `ok`; `generate-next` → `ai_status: "ok"` with at least one `source: "ai"` task, still `draft`; `copy-message` on an active plan → `source: "ai"`. Then `SELECT purpose, status, prompt_tokens, completion_tokens FROM ai_generations ORDER BY id DESC LIMIT 4;` shows four `ok` rows with token counts; `check-logs.sh` → no prompt/reply text in logs.
- [ ] **Step 4:** Update README «AI (Phase 9)» "Phase 10 blocker" paragraph to the decision taken (provider path, model, date verified); commit `docs(ai): record the production AI provider and its verification`.
