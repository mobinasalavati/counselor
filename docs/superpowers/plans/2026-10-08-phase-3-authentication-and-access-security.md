# Phase 3 — Authentication and Access Security Implementation Plan
> phased-delivery: stage=phase-plan phase=3 roadmap=docs/superpowers/plans/2026-10-07-exam-counselor-assistant-roadmap.md planning_baseline=21537847ab5eba18e5e3ea9a8e3e8d024ebe0bfa status=complete

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Counselors and students can sign in securely with database-backed cookie sessions, and the student PIN protections, rate limits, CSRF/origin checks and ownership-scoped authorization of spec §3-4 and §7 are enforced and proven by tests.

**Architecture:** A new `internal/auth` service owns tokens, bcrypt, counselor accounts, student PIN verification (atomic attempt reservation so concurrent guesses are budgeted), sessions and the expiry purge; all SQL lives in sqlc query files and every ownership check is part of the main `WHERE` clause. The `httpapi` layer adds cookie helpers, session middleware, an in-memory sliding-window rate limiter (`internal/ratelimit`), an `Origin` check and trusted-proxy configuration, then exposes the spec §10 auth endpoints. Phase 3 stops at authentication/authorization primitives plus the two student-credential endpoints (`POST /students/:id/pin`, `POST /students/:id/regenerate-token`); student/subject/plan CRUD stays in Phase 4.

**Tech Stack:** Go 1.25, Gin v1.12, pgx v5, goose (new migration `00007`), sqlc v1.27.0, `golang.org/x/crypto/bcrypt`, PostgreSQL 16. Tests run only through Docker.

---

## Ground truth at the start of Phase 3 (from `git log d6d8db8..HEAD --stat`)

Phase 2 is fully landed: migrations `00001`–`00006` (counselors, counselor_sessions, students, student_sessions, subjects, study_plans, tasks, daily_reports, task_progress, plan_analyses, plan_subject_analyses, ai_generations, integrity triggers), `backend/internal/store/models.go` (sqlc-generated models only; the only generated query so far is `Ping`), per-test throwaway databases via `testdb.New(t)`, and the `fx` fixture helpers in `backend/internal/store/fixtures_test.go` (lowercase emails already). Not yet present: any auth code, any rate-limit code, `x/crypto` as a direct dependency (it is an `// indirect` entry in `go.mod`, `go mod tidy` promotes it), trusted-proxy configuration (Gin currently trusts every proxy).

Existing facts this plan relies on:
- `config.Load(getenv)` collects all errors with `errors.Join`; `SessionCookieSecure` already exists (default `true`).
- `httpapi.NewRouter(Deps{Logger, DB})` returns a single `*gin.Engine`; existing tests call it with only those two fields, so every new `Deps` field must be optional.
- `AccessLog` logs the route template, never the raw path, so access tokens/PINs cannot reach logs. New routes keep that property (`/s/:access_token/verify-pin`).
- `nginx/proxy.conf` overwrites `X-Forwarded-For` with `$remote_addr`; the backend is not published in the prod-like compose file, only nginx can reach it.
- Dev backend is published on `127.0.0.1:8080`; the Vite dev server (`:5173`) proxies to it without rewriting `Origin`.
- Counselor/student ids in sqlc rows are `int64`; timestamps are `pgtype.Timestamptz`.
- Tests run with: `docker compose -f docker-compose.dev.yml run --rm backend go test ./... -count=1` (from the repo root `<repo root>`). Never use `down -v`.

## Roadmap carry-overs honored by this phase

| Carry-over | Where handled |
|---|---|
| Configure Gin trusted proxies (`TRUSTED_PROXIES`) before any `c.ClientIP()` rate limiting | Task 1 (config + `ConfigureProxies`), proven in Task 1 and Task 6 (spoofed XFF cannot bypass the login IP limit) |
| `counselors.email` case-sensitive UNIQUE: lowercase on write and lookup **and** add `CHECK (email = lower(email))` | Task 2 (CHECK), Task 4 (`NormalizeEmail` on create and login) |
| Decide in-memory limiter vs DB table for spec §7 limits | Decision recorded below; Task 3 implements the in-memory limiter |
| Expiry-purge indexes on `counselor_sessions(expires_at)` and `student_sessions(expires_at)` with the purge job | Task 2 (indexes), Task 5 (`PurgeExpiredSessions`, `RunPurgeLoop`), Task 8 (started from `main`) |
| Optional `failed_pin_attempts >= 0` CHECK | Task 2 |

## Design decisions (recorded so reviewers can challenge them)

1. **Rate limits are in-memory (single process).** The system is one backend container on one VPS. The security-critical protection (PIN lockout, spec §7-3 layer 1) lives in the database and survives restarts; the rate limits are the second layer, and losing counters on restart only resets a window. A DB table would add writes to every unauthenticated request. Memory is bounded by a max-keys cap that fails closed. Phase 9 reuses the same limiter for the per-counselor hourly generation limit (that carry-over is not handled here).
2. **Login limits:** every attempt counts toward the per-IP limit (5/min). Every attempt also counts toward the per-email limit (10/hour), and a *successful* login clears that email's counter. Known trade-off accepted by the spec: someone who can send 10 requests/hour at a victim's email can temporarily block that login; the per-IP limit makes this cost ~2 minutes of effort per hour.
3. **PIN attempts are reserved before the bcrypt comparison** by one `UPDATE ... RETURNING` (row-locked), so N parallel guesses cannot exceed the 5-attempt budget; a correct PIN resets the counter and clears the lock.
4. **Unknown access token, archived student and wrong PIN return the same 401** with bcrypt run against a dummy hash (equalised timing). Only a *locked* student (valid token) gets `429 pin_locked` + `Retry-After`.
5. **Archived students cannot sign in and their sessions stop working.** Setting a new PIN or regenerating the access token also deletes all of that student's sessions; setting a PIN clears the lock (this is the counselor's unlock path).
6. **CSRF:** `SameSite=Lax` cookies plus an `Origin` check on all non-GET/HEAD/OPTIONS requests. A missing or `null` Origin is rejected; same-host origins and the `ALLOWED_ORIGINS` list are accepted. Non-browser clients (curl, scripts) must send an `Origin` header on mutating requests.
7. **Database time is the clock for sessions and locks** (`now()` in SQL), so only the rate limiter needs an injectable clock in tests.
8. Cross-resource access returns **404**, never 403 (spec §3-3), and ownership is in the query's `WHERE`, never a separate `SELECT`.

## File structure

Create:
- `backend/db/migrations/00007_harden_auth_constraints.sql`
- `backend/db/queries/auth_counselor.sql`, `backend/db/queries/auth_student.sql` (+ generated `backend/internal/store/auth_counselor.sql.go`, `auth_student.sql.go`)
- `backend/internal/ratelimit/ratelimit.go`, `ratelimit_test.go`
- `backend/internal/auth/service.go` (Service, errors, tx helper), `token.go`, `password.go`, `counselor.go`, `student.go`, `purge.go`
- `backend/internal/auth/helpers_test.go`, `token_test.go`, `counselor_test.go`, `student_test.go`, `purge_test.go`
- `backend/internal/httpapi/proxies.go`, `origin.go`, `cookies.go`, `limits.go`, `authmw.go`, `auth_api.go`, `auth_routes.go`, `student_auth.go`, `student_credentials.go`
- `backend/internal/httpapi/security_test.go`, `authenv_test.go`, `counselor_auth_test.go`, `student_auth_test.go`, `student_credentials_test.go`
- `backend/internal/store/auth_schema_test.go`
- `backend/cmd/server/counselor_cmd.go`, `counselor_cmd_test.go`

Modify:
- `backend/internal/config/config.go`, `config_test.go`
- `backend/internal/httpapi/router.go`, `errors.go`, `middleware.go`
- `backend/cmd/server/main.go`
- `backend/go.mod` (via `go mod tidy`)
- `.env.example`, `README.md`

Conventions: new files in the existing package style; Persian user-facing messages with stable English `code` values; constraint names are part of the test contract.

---

### Task 1: trusted proxies, Origin (CSRF) check and body limit — config + middleware

**Files:**
- Modify: `backend/internal/config/config.go`
- Modify: `backend/internal/config/config_test.go`
- Create: `backend/internal/httpapi/proxies.go`
- Create: `backend/internal/httpapi/origin.go`
- Modify: `backend/internal/httpapi/middleware.go` (append `BodyLimit`)
- Modify: `backend/internal/httpapi/router.go`
- Create: `backend/internal/httpapi/security_test.go`
- Modify: `.env.example`

- [ ] **Step 1: Write the failing config tests**

Append to `backend/internal/config/config_test.go` (add `"slices"` to its imports):

```go
func TestLoad_ProxyAndOriginDefaultsTrustNothing(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{"DATABASE_URL": "postgres://x"}))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.TrustedProxies) != 0 || len(cfg.AllowedOrigins) != 0 {
		t.Errorf("defaults must be empty: %v %v", cfg.TrustedProxies, cfg.AllowedOrigins)
	}
}

func TestLoad_ProxyAndOriginParsing(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{
		"DATABASE_URL":    "postgres://x",
		"TRUSTED_PROXIES": " 172.16.0.0/12, 10.0.0.1 ,",
		"ALLOWED_ORIGINS": "http://localhost:5173, https://App.Example.com/",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"172.16.0.0/12", "10.0.0.1"}; !slices.Equal(cfg.TrustedProxies, want) {
		t.Errorf("TrustedProxies = %v, want %v", cfg.TrustedProxies, want)
	}
	if want := []string{"http://localhost:5173", "https://app.example.com"}; !slices.Equal(cfg.AllowedOrigins, want) {
		t.Errorf("AllowedOrigins = %v, want %v", cfg.AllowedOrigins, want)
	}
}

func TestLoad_RejectsMalformedProxyAndOrigin(t *testing.T) {
	_, err := config.Load(env(map[string]string{
		"DATABASE_URL":    "postgres://x",
		"TRUSTED_PROXIES": "not-an-ip",
		"ALLOWED_ORIGINS": "localhost:5173",
	}))
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, want := range []string{"TRUSTED_PROXIES", "ALLOWED_ORIGINS"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q should mention %s", err, want)
		}
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps backend go test ./internal/config/ -count=1`
Expected: FAIL (compile error: `cfg.TrustedProxies undefined`).

- [ ] **Step 3: Implement config**

In `backend/internal/config/config.go`: add imports `"net/netip"` and `"net/url"`; add to `Config`:

```go
	TrustedProxies      []string // IPs/CIDRs whose X-Forwarded-For is trusted; empty = trust none
	AllowedOrigins      []string // extra browser origins allowed on mutating requests (same-host is always allowed)
```

Inside `Load`, after the `positiveInt` closure add:

```go
	list := func(key string) []string {
		var out []string
		for _, p := range strings.Split(getenv(key), ",") {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
		return out
	}
```

After the `cfg := Config{...}` literal and before the `DATABASE_URL` check add:

```go
	for _, p := range list("TRUSTED_PROXIES") {
		if _, err := netip.ParsePrefix(p); err != nil {
			if _, err2 := netip.ParseAddr(p); err2 != nil {
				errs = append(errs, fmt.Errorf("TRUSTED_PROXIES: %q is not an IP address or CIDR", p))
				continue
			}
		}
		cfg.TrustedProxies = append(cfg.TrustedProxies, p)
	}
	for _, o := range list("ALLOWED_ORIGINS") {
		u, err := url.Parse(o)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
			(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.User != nil {
			errs = append(errs, fmt.Errorf("ALLOWED_ORIGINS: %q is not an origin such as https://example.com", o))
			continue
		}
		cfg.AllowedOrigins = append(cfg.AllowedOrigins, strings.ToLower(u.Scheme+"://"+u.Host))
	}
```

- [ ] **Step 4: Run config tests**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps backend go test ./internal/config/ -count=1`
Expected: PASS.

- [ ] **Step 5: Write the failing HTTP security tests**

Create `backend/internal/httpapi/security_test.go`:

```go
package httpapi_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"konkoor/internal/httpapi"
)

func send(h http.Handler, method, target string, mut func(*http.Request)) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	if mut != nil {
		mut(req)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func ipEngine(t *testing.T, trusted []string) *gin.Engine {
	t.Helper()
	r := gin.New()
	if err := httpapi.ConfigureProxies(r, trusted); err != nil {
		t.Fatal(err)
	}
	r.GET("/ip", func(c *gin.Context) { c.String(http.StatusOK, c.ClientIP()) })
	return r
}

func TestClientIP_UntrustedPeerCannotSpoofForwardedFor(t *testing.T) {
	r := ipEngine(t, nil)
	rec := send(r, http.MethodGet, "/ip", func(q *http.Request) {
		q.RemoteAddr = "203.0.113.9:5555"
		q.Header.Set("X-Forwarded-For", "1.2.3.4")
		q.Header.Set("X-Real-IP", "1.2.3.4")
	})
	if got := rec.Body.String(); got != "203.0.113.9" {
		t.Fatalf("ClientIP = %q, want the TCP peer 203.0.113.9", got)
	}
}

func TestClientIP_PeerOutsideTrustedRangeIsNotTrusted(t *testing.T) {
	r := ipEngine(t, []string{"172.16.0.0/12"})
	rec := send(r, http.MethodGet, "/ip", func(q *http.Request) {
		q.RemoteAddr = "203.0.113.9:5555"
		q.Header.Set("X-Forwarded-For", "1.2.3.4")
	})
	if got := rec.Body.String(); got != "203.0.113.9" {
		t.Fatalf("ClientIP = %q", got)
	}
}

func TestClientIP_TrustedProxyForwardedForIsHonoured(t *testing.T) {
	r := ipEngine(t, []string{"172.16.0.0/12"})
	rec := send(r, http.MethodGet, "/ip", func(q *http.Request) {
		q.RemoteAddr = "172.18.0.5:4000"
		q.Header.Set("X-Forwarded-For", "198.51.100.7")
	})
	if got := rec.Body.String(); got != "198.51.100.7" {
		t.Fatalf("ClientIP = %q", got)
	}
}

func TestClientIP_ClientPrependedForwardedForEntriesAreIgnored(t *testing.T) {
	r := ipEngine(t, []string{"172.16.0.0/12"})
	rec := send(r, http.MethodGet, "/ip", func(q *http.Request) {
		q.RemoteAddr = "172.18.0.5:4000"
		q.Header.Set("X-Forwarded-For", "9.9.9.9, 198.51.100.7") // 9.9.9.9 was written by the client
	})
	if got := rec.Body.String(); got != "198.51.100.7" {
		t.Fatalf("ClientIP = %q, want the right-most untrusted entry", got)
	}
}

func originEngine(allowed []string) *gin.Engine {
	r := gin.New()
	r.Use(httpapi.OriginCheck(allowed))
	r.GET("/x", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	r.POST("/x", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	return r
}

func TestOriginCheck(t *testing.T) {
	r := originEngine([]string{"http://localhost:5173"})
	cases := []struct {
		name, method, origin string
		set                  bool
		want                 int
	}{
		{"GET needs no origin", http.MethodGet, "", false, http.StatusNoContent},
		{"POST without origin is rejected", http.MethodPost, "", false, http.StatusForbidden},
		{"POST with null origin is rejected", http.MethodPost, "null", true, http.StatusForbidden},
		{"POST from foreign origin is rejected", http.MethodPost, "https://evil.example", true, http.StatusForbidden},
		{"POST same host is accepted", http.MethodPost, "http://example.com", true, http.StatusNoContent}, // httptest default Host
		{"POST same host different scheme is accepted", http.MethodPost, "https://example.com", true, http.StatusNoContent},
		{"POST allow-listed origin is accepted", http.MethodPost, "http://localhost:5173", true, http.StatusNoContent},
		{"POST allow-list is exact on port", http.MethodPost, "http://localhost:9999", true, http.StatusForbidden},
		{"POST origin with a path is rejected", http.MethodPost, "http://example.com/x", true, http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := send(r, tc.method, "/x", func(q *http.Request) {
				if tc.set {
					q.Header.Set("Origin", tc.origin)
				}
			})
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tc.want, rec.Body.String())
			}
			if tc.want == http.StatusForbidden && !strings.Contains(rec.Body.String(), `"code":"origin_not_allowed"`) {
				t.Errorf("want origin_not_allowed envelope, got %s", rec.Body.String())
			}
		})
	}
}

func TestBodyLimit_RejectsOversizedBodies(t *testing.T) {
	r := gin.New()
	r.Use(httpapi.BodyLimit(64 << 10))
	r.POST("/echo", func(c *gin.Context) {
		var v map[string]string
		if err := c.ShouldBindJSON(&v); err != nil {
			c.Status(http.StatusBadRequest)
			return
		}
		c.Status(http.StatusNoContent)
	})
	big := `{"x":"` + strings.Repeat("a", 70<<10) + `"}`
	req := httptest.NewRequest(http.MethodPost, "/echo", io.NopCloser(strings.NewReader(big)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}
```

- [ ] **Step 6: Run to verify failure**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/httpapi/ -count=1`
Expected: FAIL (compile error: `httpapi.ConfigureProxies`, `OriginCheck`, `BodyLimit` undefined).

- [ ] **Step 7: Implement proxies, origin check, body limit, router wiring**

Create `backend/internal/httpapi/proxies.go`:

```go
package httpapi

import "github.com/gin-gonic/gin"

// ConfigureProxies makes c.ClientIP() trustworthy (Phase 1 review carry-over).
// gin.New() trusts every proxy by default, so any client could send its own
// X-Forwarded-For and choose the "IP" our rate limits see. Here nothing is trusted
// unless TRUSTED_PROXIES lists it (the nginx container), and only X-Forwarded-For
// is read, which nginx overwrites with the real peer address (nginx/proxy.conf).
// SetTrustedProxies(nil) means "trust no proxy".
func ConfigureProxies(r *gin.Engine, trusted []string) error {
	r.ForwardedByClientIP = true
	r.RemoteIPHeaders = []string{"X-Forwarded-For"}
	if len(trusted) == 0 {
		trusted = nil
	}
	return r.SetTrustedProxies(trusted)
}
```

Create `backend/internal/httpapi/origin.go`:

```go
package httpapi

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
)

// OriginCheck is the CSRF defence that complements SameSite=Lax cookies (spec §7-1):
// every request that is not GET/HEAD/OPTIONS must carry an Origin header that is
// either the request's own host or one of the allowed origins. A missing or "null"
// Origin is rejected; browsers always send Origin on cross-origin and same-origin
// non-GET requests, so only non-browser clients have to add the header themselves.
func OriginCheck(allowed []string) gin.HandlerFunc {
	set := make(map[string]struct{}, len(allowed))
	for _, o := range allowed {
		set[strings.ToLower(o)] = struct{}{}
	}
	return func(c *gin.Context) {
		switch c.Request.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			c.Next()
			return
		}
		if originAllowed(c.GetHeader("Origin"), c.Request.Host, set) {
			c.Next()
			return
		}
		WriteError(c, http.StatusForbidden, "origin_not_allowed", "درخواست از مبدأ نامعتبر ارسال شده است", nil)
	}
}

func originAllowed(origin, host string, allowed map[string]struct{}) bool {
	if origin == "" || origin == "null" {
		return false
	}
	if _, ok := allowed[strings.ToLower(origin)]; ok {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" || u.User != nil {
		return false
	}
	return strings.EqualFold(u.Host, host)
}
```

Append to `backend/internal/httpapi/middleware.go`:

```go
// maxBodyBytes bounds every request body; the largest legitimate payload (a plan with tasks) is far smaller.
const maxBodyBytes = 64 << 10

// BodyLimit makes reads past n bytes fail, so JSON binding returns an error instead of buffering.
func BodyLimit(n int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, n)
		c.Next()
	}
}
```

Replace `Deps` and `NewRouter` in `backend/internal/httpapi/router.go` with:

```go
type Deps struct {
	Logger         *slog.Logger
	DB             Pinger
	TrustedProxies []string // validated by config.Load; empty = trust no proxy
	AllowedOrigins []string // extra allowed Origin values for mutating requests
}

// NewRouter builds the engine. All API routes live under /api/v1 (spec §3-3).
func NewRouter(d Deps) *gin.Engine {
	r := gin.New()
	if err := ConfigureProxies(r, d.TrustedProxies); err != nil {
		// config.Load already rejected malformed values, so this is a programming error.
		panic("httpapi: invalid trusted proxies: " + err.Error())
	}
	// Order matters: Recovery sits inside AccessLog so panics are logged as 500.
	r.Use(RequestID(), AccessLog(d.Logger), Recovery(d.Logger), BodyLimit(maxBodyBytes), OriginCheck(d.AllowedOrigins))
	r.NoRoute(func(c *gin.Context) {
		WriteError(c, http.StatusNotFound, "not_found", "منبع یافت نشد", nil)
	})

	v1 := r.Group("/api/v1")
	v1.GET("/healthz", HealthHandler(d.Logger, d.DB))
	return r
}
```

Append to `.env.example` (before the "Tests only" block):

```
# --- Security (Phase 3) ---
# Reverse proxies whose X-Forwarded-For is trusted (comma-separated IPs/CIDRs). Empty = trust none.
# These are the private Docker network ranges; the prod-like backend is only reachable from nginx.
TRUSTED_PROXIES=172.16.0.0/12,192.168.0.0/16,10.0.0.0/8
# Extra browser origins allowed to make state-changing requests (same-host is always allowed).
# The Vite dev server proxies to the backend without rewriting Origin.
ALLOWED_ORIGINS=http://localhost:5173
```

- [ ] **Step 8: Run all backend tests**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./... -count=1`
Expected: PASS (existing health/recovery tests still pass because their requests are GET).

- [ ] **Step 9: Commit**

```bash
git add backend/internal/config backend/internal/httpapi .env.example
git commit -m "feat(http): trust no proxy by default, check Origin on mutating requests, limit body size"
```

---

### Task 2: migration 00007 — lowercase-email CHECK, session expiry indexes, non-negative attempts

**Files:**
- Create: `backend/db/migrations/00007_harden_auth_constraints.sql`
- Create: `backend/internal/store/auth_schema_test.go`

- [ ] **Step 1: Write the failing tests**

Create `backend/internal/store/auth_schema_test.go`:

```go
package store_test

import "testing"

func TestCounselors_EmailMustBeLowercase(t *testing.T) {
	f := newFx(t)
	err := f.exec(`INSERT INTO counselors (email, password_hash, name) VALUES ('Mixed@Example.test', 'h', 'A')`)
	requireViolation(t, err, checkViolation, "counselors_email_lowercase_check")
	f.must(`INSERT INTO counselors (email, password_hash, name) VALUES ('mixed@example.test', 'h', 'A')`)
}

func TestStudents_FailedPinAttemptsCannotBeNegative(t *testing.T) {
	f := newFx(t)
	s := f.student(f.counselor())
	err := f.exec(`UPDATE students SET failed_pin_attempts = -1 WHERE id = $1`, s)
	requireViolation(t, err, checkViolation, "students_failed_pin_attempts_check")
}

func TestSessions_ExpiryPurgeIndexesExist(t *testing.T) {
	f := newFx(t)
	n := f.count(`SELECT count(*) FROM pg_indexes WHERE schemaname = 'public'
	              AND indexname IN ('counselor_sessions_expires_at_idx', 'student_sessions_expires_at_idx')`)
	if n != 2 {
		t.Fatalf("expiry indexes found = %d, want 2", n)
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/store/ -run 'TestCounselors_EmailMustBeLowercase|TestStudents_FailedPin|TestSessions_Expiry' -count=1`
Expected: FAIL ("expected SQLSTATE 23514 ... but the statement succeeded", index count 0).

- [ ] **Step 3: Write the migration**

Create `backend/db/migrations/00007_harden_auth_constraints.sql`:

```sql
-- +goose Up

-- counselors.email is a case-sensitive UNIQUE; the application lowercases on write and
-- lookup, and the database now refuses anything else so the per-email login limit and
-- the uniqueness guarantee cannot be bypassed by changing case. (The UPDATE would fail
-- on a pre-existing case-only duplicate; none can exist before Phase 3 creates accounts.)
UPDATE counselors SET email = lower(email) WHERE email <> lower(email);
ALTER TABLE counselors
  ADD CONSTRAINT counselors_email_lowercase_check CHECK (email = lower(email));

-- The hourly purge job deletes by expiry; without these it scans the whole table.
CREATE INDEX counselor_sessions_expires_at_idx ON counselor_sessions (expires_at);
CREATE INDEX student_sessions_expires_at_idx ON student_sessions (expires_at);

ALTER TABLE students
  ADD CONSTRAINT students_failed_pin_attempts_check CHECK (failed_pin_attempts >= 0);

-- +goose Down
ALTER TABLE students DROP CONSTRAINT students_failed_pin_attempts_check;
DROP INDEX student_sessions_expires_at_idx;
DROP INDEX counselor_sessions_expires_at_idx;
ALTER TABLE counselors DROP CONSTRAINT counselors_email_lowercase_check;
```

- [ ] **Step 4: Run schema and migration round-trip tests**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/store/ ./internal/database/ -count=1`
Expected: PASS (the existing `TestMigrations_DownThenUpRoundTrip` rolls 00007 back and forward; table/function inventories are unchanged).

- [ ] **Step 5: Commit**

```bash
git add backend/db/migrations/00007_harden_auth_constraints.sql backend/internal/store/auth_schema_test.go
git commit -m "feat(db): add lowercase email check, session expiry indexes and non-negative pin attempts"
```

---

### Task 3: in-memory sliding-window rate limiter

**Files:**
- Create: `backend/internal/ratelimit/ratelimit.go`
- Create: `backend/internal/ratelimit/ratelimit_test.go`

- [ ] **Step 1: Write the failing tests**

Create `backend/internal/ratelimit/ratelimit_test.go`:

```go
package ratelimit_test

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"konkoor/internal/ratelimit"
)

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func newClock() *clock { return &clock{t: time.Date(2026, 10, 8, 9, 0, 0, 0, time.UTC)} }

func TestAllow_DeniesAfterLimitWithRetryAfter(t *testing.T) {
	c := newClock()
	l := ratelimit.New(3, time.Minute, ratelimit.WithClock(c.Now))
	for i := 0; i < 3; i++ {
		if ok, _ := l.Allow("k"); !ok {
			t.Fatalf("attempt %d should be allowed", i+1)
		}
		c.Advance(10 * time.Second)
	}
	ok, retry := l.Allow("k") // first hit was 30s ago, so it expires in 30s
	if ok {
		t.Fatal("4th attempt should be denied")
	}
	if retry != 30*time.Second {
		t.Errorf("retryAfter = %v, want 30s", retry)
	}
}

func TestAllow_WindowSlides(t *testing.T) {
	c := newClock()
	l := ratelimit.New(2, time.Minute, ratelimit.WithClock(c.Now))
	l.Allow("k")
	l.Allow("k")
	if ok, _ := l.Allow("k"); ok {
		t.Fatal("should be denied inside the window")
	}
	c.Advance(61 * time.Second)
	if ok, _ := l.Allow("k"); !ok {
		t.Fatal("should be allowed once the window has passed")
	}
}

func TestAllow_KeysAreIndependent(t *testing.T) {
	l := ratelimit.New(1, time.Minute, ratelimit.WithClock(newClock().Now))
	if ok, _ := l.Allow("a"); !ok {
		t.Fatal("a first")
	}
	if ok, _ := l.Allow("b"); !ok {
		t.Fatal("b is a different key")
	}
	if ok, _ := l.Allow("a"); ok {
		t.Fatal("a second should be denied")
	}
}

func TestReset_ClearsKey(t *testing.T) {
	l := ratelimit.New(1, time.Minute, ratelimit.WithClock(newClock().Now))
	l.Allow("k")
	l.Reset("k")
	if ok, _ := l.Allow("k"); !ok {
		t.Fatal("Reset should clear the counter")
	}
}

func TestAllow_FailsClosedAtMaxKeysAndRecoversAfterSweep(t *testing.T) {
	c := newClock()
	l := ratelimit.New(5, time.Minute, ratelimit.WithClock(c.Now), ratelimit.WithMaxKeys(2))
	l.Allow("a")
	l.Allow("b")
	if ok, _ := l.Allow("c"); ok {
		t.Fatal("a new key beyond the cap must be denied")
	}
	if ok, _ := l.Allow("a"); !ok {
		t.Fatal("existing keys keep working at the cap")
	}
	c.Advance(2 * time.Minute) // everything has expired, the sweep frees the slots
	if ok, _ := l.Allow("c"); !ok {
		t.Fatal("expired keys should be swept to make room")
	}
}

func TestAllow_ConcurrentCallsNeverExceedLimit(t *testing.T) {
	l := ratelimit.New(10, time.Minute, ratelimit.WithClock(newClock().Now))
	var allowed atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ok, _ := l.Allow("k"); ok {
				allowed.Add(1)
			}
		}()
	}
	wg.Wait()
	if allowed.Load() != 10 {
		t.Fatalf("allowed = %d, want exactly 10", allowed.Load())
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps backend go test ./internal/ratelimit/ -count=1`
Expected: FAIL (package has no non-test files / `ratelimit.New` undefined).

- [ ] **Step 3: Implement the limiter**

Create `backend/internal/ratelimit/ratelimit.go`:

```go
// Package ratelimit is a small in-memory sliding-window limiter for spec §7-5.
//
// Decision (Phase 3): in-memory rather than a database table. The system is a single
// backend process, the security-critical PIN lockout is persisted in PostgreSQL, and a
// restart merely resets a window. Memory is bounded: when maxKeys is reached, expired
// keys are swept and, if still full, new keys are denied (fail closed).
package ratelimit

import (
	"sync"
	"time"
)

const defaultMaxKeys = 100_000

type Limiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	maxKeys int
	now     func() time.Time
	hits    map[string][]time.Time // per key, oldest first
}

type Option func(*Limiter)

// WithClock injects the time source (tests).
func WithClock(now func() time.Time) Option { return func(l *Limiter) { l.now = now } }

// WithMaxKeys bounds the number of distinct keys kept in memory.
func WithMaxKeys(n int) Option { return func(l *Limiter) { l.maxKeys = n } }

// New allows at most limit events per key inside any window-long period.
func New(limit int, window time.Duration, opts ...Option) *Limiter {
	l := &Limiter{limit: limit, window: window, maxKeys: defaultMaxKeys, now: time.Now, hits: make(map[string][]time.Time)}
	for _, o := range opts {
		o(l)
	}
	return l
}

// Allow records an attempt for key and reports whether it is within the limit.
// When denied, retryAfter is how long until the oldest recorded attempt leaves the window.
func (l *Limiter) Allow(key string) (ok bool, retryAfter time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	cutoff := now.Add(-l.window)
	h := prune(l.hits[key], cutoff)

	if len(h) >= l.limit {
		l.hits[key] = h
		return false, h[0].Add(l.window).Sub(now)
	}
	if _, exists := l.hits[key]; !exists && len(l.hits) >= l.maxKeys {
		l.sweep(cutoff)
		if len(l.hits) >= l.maxKeys {
			return false, l.window
		}
	}
	l.hits[key] = append(h, now)
	return true, 0
}

// Reset forgets key (used after a successful login).
func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.hits, key)
}

// prune drops attempts that are no longer inside the window.
func prune(h []time.Time, cutoff time.Time) []time.Time {
	i := 0
	for i < len(h) && !h[i].After(cutoff) {
		i++
	}
	return h[i:]
}

func (l *Limiter) sweep(cutoff time.Time) {
	for k, h := range l.hits {
		if len(prune(h, cutoff)) == 0 {
			delete(l.hits, k)
		}
	}
}
```

- [ ] **Step 4: Run tests**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps backend go test ./internal/ratelimit/ -count=1`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add backend/internal/ratelimit
git commit -m "feat(ratelimit): add bounded in-memory sliding-window limiter"
```

---

### Task 4: auth service core — tokens, bcrypt, counselor accounts, login and sessions

**Files:**
- Create: `backend/db/queries/auth_counselor.sql`
- Create (generated): `backend/internal/store/auth_counselor.sql.go`
- Create: `backend/internal/auth/service.go`, `token.go`, `password.go`, `counselor.go`
- Create: `backend/internal/auth/helpers_test.go`, `token_test.go`, `counselor_test.go`
- Modify: `backend/go.mod` (via `go mod tidy`)

- [ ] **Step 1: Write the counselor queries**

Create `backend/db/queries/auth_counselor.sql`:

```sql
-- name: CreateCounselor :one
INSERT INTO counselors (email, password_hash, name)
VALUES (sqlc.arg(email), sqlc.arg(password_hash), sqlc.arg(name))
RETURNING id, email, name;

-- name: GetCounselorForLogin :one
SELECT id, email, name, password_hash FROM counselors WHERE email = sqlc.arg(email);

-- name: CreateCounselorSession :exec
INSERT INTO counselor_sessions (token_hash, counselor_id, expires_at)
VALUES (sqlc.arg(token_hash), sqlc.arg(counselor_id), now() + sqlc.arg(ttl_seconds)::int * interval '1 second');

-- Expiry is evaluated by the database clock so session lifetime never depends on app clock skew.
-- name: GetCounselorBySession :one
SELECT c.id, c.email, c.name
FROM counselor_sessions s
JOIN counselors c ON c.id = s.counselor_id
WHERE s.token_hash = sqlc.arg(token_hash) AND s.expires_at > now();

-- name: DeleteCounselorSession :exec
DELETE FROM counselor_sessions WHERE token_hash = sqlc.arg(token_hash);

-- name: DeleteExpiredCounselorSessions :execrows
DELETE FROM counselor_sessions WHERE expires_at <= now();
```

- [ ] **Step 2: Generate the store code**

Run:
```bash
docker compose -f docker-compose.dev.yml run --rm --no-deps backend go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.27.0 generate
```
Expected: `backend/internal/store/auth_counselor.sql.go` appears. Single-parameter queries take a plain argument (e.g. `GetCounselorBySession(ctx, tokenHash []byte)`, `GetCounselorForLogin(ctx, email string)`); multi-parameter ones take a params struct (`CreateCounselorParams{Email, PasswordHash, Name}`, `CreateCounselorSessionParams{TokenHash, CounselorID, TtlSeconds int32}`). Row types: `CreateCounselorRow{ID, Email, Name}`, `GetCounselorForLoginRow{ID, Email, Name, PasswordHash}`, `GetCounselorBySessionRow{ID, Email, Name}`. If generated names differ, adapt the call sites below, not the SQL.

- [ ] **Step 3: Write the failing tests**

Create `backend/internal/auth/helpers_test.go`:

```go
package auth_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"konkoor/internal/auth"
	"konkoor/internal/testdb"
)

var ctx = context.Background()

// newService returns a service on a fresh migrated database; MinCost keeps bcrypt fast in tests.
func newService(t *testing.T) (*auth.Service, *pgxpool.Pool) {
	t.Helper()
	pool := testdb.New(t)
	svc, err := auth.New(pool, auth.Options{BcryptCost: bcrypt.MinCost})
	if err != nil {
		t.Fatal(err)
	}
	return svc, pool
}

func seedCounselor(t *testing.T, svc *auth.Service, email string) auth.Counselor {
	t.Helper()
	c, err := svc.CreateCounselor(ctx, email, "Counselor", "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func insertStudent(t *testing.T, pool *pgxpool.Pool, counselorID int64, accessToken, pin string) int64 {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(pin), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	var id int64
	err = pool.QueryRow(ctx,
		`INSERT INTO students (counselor_id, name, track, grade, access_token, pin_hash)
		 VALUES ($1, 'Student', 'math', '12', $2, $3) RETURNING id`,
		counselorID, accessToken, string(hash)).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func count(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}
```

Create `backend/internal/auth/token_test.go`:

```go
package auth_test

import (
	"bytes"
	"testing"

	"konkoor/internal/auth"
)

func TestNewToken_IsRandomBase64URLAndHashMatches(t *testing.T) {
	a, ha, err := auth.NewToken()
	if err != nil {
		t.Fatal(err)
	}
	b, _, _ := auth.NewToken()
	if len(a) != 43 || len(ha) != 32 || a == b {
		t.Fatalf("token len=%d hashlen=%d equal=%v", len(a), len(ha), a == b)
	}
	if !bytes.Equal(ha, auth.HashToken(a)) {
		t.Fatal("returned hash must equal HashToken(token)")
	}
}
```

Create `backend/internal/auth/counselor_test.go`:

```go
package auth_test

import (
	"errors"
	"strings"
	"testing"

	"konkoor/internal/auth"
)

func TestCreateCounselor_LowercasesEmailAndHashesPassword(t *testing.T) {
	svc, pool := newService(t)
	c, err := svc.CreateCounselor(ctx, "  Mixed@Example.TEST ", "Mina", "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if c.Email != "mixed@example.test" {
		t.Errorf("email = %q", c.Email)
	}
	var stored string
	if err := pool.QueryRow(ctx, `SELECT password_hash FROM counselors WHERE id = $1`, c.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored == "correct horse battery" || !strings.HasPrefix(stored, "$2") {
		t.Errorf("password must be stored as a bcrypt hash, got %q", stored)
	}
}

func TestCreateCounselor_DuplicateEmailInAnyCaseIsRejected(t *testing.T) {
	svc, _ := newService(t)
	seedCounselor(t, svc, "a@example.test")
	_, err := svc.CreateCounselor(ctx, "A@EXAMPLE.test", "Other", "correct horse battery")
	if !errors.Is(err, auth.ErrEmailTaken) {
		t.Fatalf("err = %v, want ErrEmailTaken", err)
	}
}

func TestCreateCounselor_Validation(t *testing.T) {
	svc, _ := newService(t)
	cases := map[string][3]string{
		"not an email":        {"not-an-email", "N", "correct horse battery"},
		"non-ascii email":     {"übér@example.test", "N", "correct horse battery"},
		"short password":      {"a@example.test", "N", "short"},
		"password over 72 B":  {"a@example.test", "N", strings.Repeat("x", 73)},
		"blank name":          {"a@example.test", "  ", "correct horse battery"},
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := svc.CreateCounselor(ctx, in[0], in[1], in[2]); !errors.Is(err, auth.ErrInvalidInput) {
				t.Fatalf("err = %v, want ErrInvalidInput", err)
			}
		})
	}
}

func TestLoginCounselor_SuccessStoresOnlyTokenHash(t *testing.T) {
	svc, pool := newService(t)
	seedCounselor(t, svc, "a@example.test")

	token, c, err := svc.LoginCounselor(ctx, " A@Example.test ", "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if c.Email != "a@example.test" || token == "" {
		t.Fatalf("got %+v / %q", c, token)
	}
	if n := count(t, pool, `SELECT count(*) FROM counselor_sessions WHERE token_hash = $1`, auth.HashToken(token)); n != 1 {
		t.Errorf("sessions keyed by SHA-256(token) = %d, want 1", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM counselor_sessions WHERE token_hash = convert_to($1, 'UTF8')`, token); n != 0 {
		t.Error("the raw token must never be stored")
	}
}

func TestLoginCounselor_WrongPasswordAndUnknownEmailAreIndistinguishable(t *testing.T) {
	svc, pool := newService(t)
	seedCounselor(t, svc, "a@example.test")

	_, _, err1 := svc.LoginCounselor(ctx, "a@example.test", "wrong password!!")
	_, _, err2 := svc.LoginCounselor(ctx, "nobody@example.test", "correct horse battery")
	if !errors.Is(err1, auth.ErrInvalidCredentials) || !errors.Is(err2, auth.ErrInvalidCredentials) {
		t.Fatalf("errors = %v / %v", err1, err2)
	}
	if n := count(t, pool, `SELECT count(*) FROM counselor_sessions`); n != 0 {
		t.Errorf("failed logins created %d sessions", n)
	}
}

func TestCounselorBySession_ValidExpiredAndUnknown(t *testing.T) {
	svc, pool := newService(t)
	seedCounselor(t, svc, "a@example.test")
	token, _, err := svc.LoginCounselor(ctx, "a@example.test", "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}

	if c, err := svc.CounselorBySession(ctx, token); err != nil || c.Email != "a@example.test" {
		t.Fatalf("valid session: %+v %v", c, err)
	}
	if _, err := svc.CounselorBySession(ctx, "garbage"); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("unknown token err = %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE counselor_sessions SET expires_at = now() - interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CounselorBySession(ctx, token); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("expired session err = %v", err)
	}
}

func TestLogoutCounselor_RevokesSession(t *testing.T) {
	svc, _ := newService(t)
	seedCounselor(t, svc, "a@example.test")
	token, _, _ := svc.LoginCounselor(ctx, "a@example.test", "correct horse battery")

	if err := svc.LogoutCounselor(ctx, token); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CounselorBySession(ctx, token); !errors.Is(err, auth.ErrNoSession) {
		t.Fatalf("err = %v, want ErrNoSession after logout", err)
	}
}
```

- [ ] **Step 4: Run to verify failure**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/auth/ -count=1`
Expected: FAIL (package `auth` does not exist / undefined symbols).

- [ ] **Step 5: Implement the service core**

Create `backend/internal/auth/service.go`:

```go
// Package auth implements counselor and student authentication (spec §7): password and
// PIN verification, opaque database-backed sessions, and PIN lockout. HTTP concerns
// (cookies, status codes, rate limits) live in package httpapi.
package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"konkoor/internal/store"
)

const (
	DefaultBcryptCost = 12 // spec §7-1
	SessionTTL        = 30 * 24 * time.Hour

	uniqueViolation = "23505"
)

var (
	ErrInvalidCredentials = errors.New("auth: invalid credentials")
	ErrNoSession          = errors.New("auth: no valid session")
	ErrNotFound           = errors.New("auth: not found")
	ErrInvalidInput       = errors.New("auth: invalid input")
	ErrEmailTaken         = errors.New("auth: email already registered")
)

type Options struct {
	BcryptCost int // 0 means DefaultBcryptCost; tests pass bcrypt.MinCost
}

type Service struct {
	pool *pgxpool.Pool
	q    *store.Queries
	cost int
	// dummyHash is compared against when the account/token does not exist, so unknown
	// and known identities take the same time (no user enumeration by timing).
	dummyHash string
}

func New(pool *pgxpool.Pool, opts Options) (*Service, error) {
	cost := opts.BcryptCost
	if cost == 0 {
		cost = DefaultBcryptCost
	}
	dummy, err := hashSecret("not-a-real-secret", cost)
	if err != nil {
		return nil, fmt.Errorf("auth: create dummy hash: %w", err)
	}
	return &Service{pool: pool, q: store.New(pool), cost: cost, dummyHash: dummy}, nil
}

// inTx runs fn in one transaction, rolling back on error.
func (s *Service) inTx(ctx context.Context, fn func(q *store.Queries) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op after Commit
	if err := fn(s.q.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
```

Create `backend/internal/auth/token.go`:

```go
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
)

const tokenBytes = 32

// NewToken returns a random 32-byte token (base64url, 43 chars) for a cookie and the
// SHA-256 hash that is stored in the sessions table (spec §7-1: the DB never sees the token).
func NewToken() (token string, hash []byte, err error) {
	b := make([]byte, tokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", nil, fmt.Errorf("auth: read random: %w", err)
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, HashToken(token), nil
}

// HashToken is the lookup key for a presented session token.
func HashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// NewAccessToken returns a new student access_token (32 random bytes, base64url; spec §5-1).
func NewAccessToken() (string, error) {
	t, _, err := NewToken()
	return t, err
}
```

Create `backend/internal/auth/password.go`:

```go
package auth

import "golang.org/x/crypto/bcrypt"

const (
	MinPasswordBytes = 10
	MaxPasswordBytes = 72 // bcrypt ignores/rejects anything longer
)

func hashSecret(secret string, cost int) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(secret), cost)
	return string(b), err
}

// secretMatches reports whether secret matches the bcrypt hash; any error (including
// an over-long secret) is a mismatch.
func secretMatches(hash, secret string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(secret)) == nil
}
```

Create `backend/internal/auth/counselor.go`:

```go
package auth

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"konkoor/internal/store"
)

type Counselor struct {
	ID    int64
	Email string
	Name  string
}

// ASCII only: the database CHECK is email = lower(email), and Go's and PostgreSQL's
// lowercasing of non-ASCII letters can disagree.
var emailPattern = regexp.MustCompile(`^[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}$`)

// NormalizeEmail is applied on every write and lookup (Phase 2 review carry-over).
func NormalizeEmail(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// CreateCounselor registers an account (there is no public signup; spec §7-1.3).
func (s *Service) CreateCounselor(ctx context.Context, email, name, password string) (Counselor, error) {
	email = NormalizeEmail(email)
	name = strings.TrimSpace(name)
	switch {
	case len(email) > 254 || !emailPattern.MatchString(email):
		return Counselor{}, fmt.Errorf("%w: email", ErrInvalidInput)
	case name == "":
		return Counselor{}, fmt.Errorf("%w: name", ErrInvalidInput)
	case len(password) < MinPasswordBytes || len(password) > MaxPasswordBytes:
		return Counselor{}, fmt.Errorf("%w: password must be %d-%d bytes", ErrInvalidInput, MinPasswordBytes, MaxPasswordBytes)
	}
	hash, err := hashSecret(password, s.cost)
	if err != nil {
		return Counselor{}, fmt.Errorf("hash password: %w", err)
	}
	row, err := s.q.CreateCounselor(ctx, store.CreateCounselorParams{Email: email, PasswordHash: hash, Name: name})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return Counselor{}, ErrEmailTaken
	}
	if err != nil {
		return Counselor{}, fmt.Errorf("create counselor: %w", err)
	}
	return Counselor{ID: row.ID, Email: row.Email, Name: row.Name}, nil
}

// LoginCounselor verifies the password and opens a session. It returns the raw token for
// the cookie. bcrypt always runs (against a dummy hash for unknown emails).
func (s *Service) LoginCounselor(ctx context.Context, email, password string) (string, Counselor, error) {
	row, err := s.q.GetCounselorForLogin(ctx, NormalizeEmail(email))
	hash, found := s.dummyHash, err == nil
	switch {
	case found:
		hash = row.PasswordHash
	case !errors.Is(err, pgx.ErrNoRows):
		return "", Counselor{}, fmt.Errorf("look up counselor: %w", err)
	}
	if matched := secretMatches(hash, password); !found || !matched {
		return "", Counselor{}, ErrInvalidCredentials
	}
	token, tokenHash, err := NewToken()
	if err != nil {
		return "", Counselor{}, err
	}
	err = s.q.CreateCounselorSession(ctx, store.CreateCounselorSessionParams{
		TokenHash: tokenHash, CounselorID: row.ID, TtlSeconds: int32(SessionTTL.Seconds()),
	})
	if err != nil {
		return "", Counselor{}, fmt.Errorf("create session: %w", err)
	}
	return token, Counselor{ID: row.ID, Email: row.Email, Name: row.Name}, nil
}

// CounselorBySession resolves a cookie token; unknown and expired tokens are ErrNoSession.
func (s *Service) CounselorBySession(ctx context.Context, token string) (Counselor, error) {
	row, err := s.q.GetCounselorBySession(ctx, HashToken(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return Counselor{}, ErrNoSession
	}
	if err != nil {
		return Counselor{}, fmt.Errorf("look up session: %w", err)
	}
	return Counselor{ID: row.ID, Email: row.Email, Name: row.Name}, nil
}

// LogoutCounselor deletes the session (spec §7-1: DELETE = immediate revocation). Idempotent.
func (s *Service) LogoutCounselor(ctx context.Context, token string) error {
	if err := s.q.DeleteCounselorSession(ctx, HashToken(token)); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}
```

- [ ] **Step 6: Promote x/crypto to a direct dependency**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps backend go mod tidy`
Expected: `backend/go.mod` lists `golang.org/x/crypto` in the direct `require` block; `go.sum` unchanged or extended.

- [ ] **Step 7: Run tests**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/auth/ -count=1`
Expected: PASS. (`student.go` does not exist yet, so only counselor tests exist in the package; that is fine.)

- [ ] **Step 8: Commit**

```bash
git add backend/db/queries/auth_counselor.sql backend/internal/store backend/internal/auth backend/go.mod backend/go.sum
git commit -m "feat(auth): add tokens, bcrypt helpers, counselor accounts, login and sessions"
```

---

### Task 5: student PIN lockout, student sessions, credential management and session purge

**Files:**
- Create: `backend/db/queries/auth_student.sql`
- Create (generated): `backend/internal/store/auth_student.sql.go`
- Create: `backend/internal/auth/student.go`, `purge.go`
- Create: `backend/internal/auth/student_test.go`, `purge_test.go`

- [ ] **Step 1: Write the student queries**

Create `backend/db/queries/auth_student.sql`:

```sql
-- Reserves one PIN attempt BEFORE the bcrypt comparison, in a single row-locked UPDATE.
-- Concurrent guesses therefore serialise: attempt #5 sets the 15-minute lock and every
-- later attempt matches zero rows. An expired lock restarts the count at 1.
-- Zero rows means: unknown token, archived student, or currently locked.
-- name: ReservePinAttempt :one
UPDATE students SET
  failed_pin_attempts = CASE WHEN pin_locked_until IS NULL THEN failed_pin_attempts + 1 ELSE 1 END,
  pin_locked_until = CASE
    WHEN (CASE WHEN pin_locked_until IS NULL THEN failed_pin_attempts + 1 ELSE 1 END) >= sqlc.arg(max_attempts)::int
    THEN now() + sqlc.arg(lock_seconds)::int * interval '1 second'
    ELSE NULL
  END
WHERE access_token = sqlc.arg(access_token)
  AND is_archived = false
  AND (pin_locked_until IS NULL OR pin_locked_until <= now())
RETURNING id, pin_hash;

-- name: GetStudentPinLock :one
SELECT pin_locked_until FROM students WHERE access_token = sqlc.arg(access_token) AND is_archived = false;

-- name: ResetPinAttempts :exec
UPDATE students SET failed_pin_attempts = 0, pin_locked_until = NULL WHERE id = sqlc.arg(id);

-- name: CreateStudentSession :exec
INSERT INTO student_sessions (token_hash, student_id, expires_at)
VALUES (sqlc.arg(token_hash), sqlc.arg(student_id), now() + sqlc.arg(ttl_seconds)::int * interval '1 second');

-- name: GetStudentBySession :one
SELECT st.id, st.name, st.track, st.grade
FROM student_sessions s
JOIN students st ON st.id = s.student_id
WHERE s.token_hash = sqlc.arg(token_hash) AND s.expires_at > now() AND st.is_archived = false;

-- name: DeleteStudentSession :exec
DELETE FROM student_sessions WHERE token_hash = sqlc.arg(token_hash);

-- name: DeleteExpiredStudentSessions :execrows
DELETE FROM student_sessions WHERE expires_at <= now();

-- Ownership (spec §3-4) is part of the WHERE clause; zero rows affected means 404.
-- name: SetStudentPinForCounselor :execrows
UPDATE students
SET pin_hash = sqlc.arg(pin_hash), failed_pin_attempts = 0, pin_locked_until = NULL
WHERE id = sqlc.arg(student_id) AND counselor_id = sqlc.arg(counselor_id);

-- name: RegenerateStudentAccessTokenForCounselor :one
UPDATE students SET access_token = sqlc.arg(access_token)
WHERE id = sqlc.arg(student_id) AND counselor_id = sqlc.arg(counselor_id)
RETURNING access_token;

-- name: DeleteStudentSessionsForCounselor :execrows
DELETE FROM student_sessions ss
USING students s
WHERE ss.student_id = s.id AND s.id = sqlc.arg(student_id) AND s.counselor_id = sqlc.arg(counselor_id);
```

- [ ] **Step 2: Generate the store code**

Run:
```bash
docker compose -f docker-compose.dev.yml run --rm --no-deps backend go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.27.0 generate
```
Expected: `backend/internal/store/auth_student.sql.go` appears with `ReservePinAttemptParams{MaxAttempts, LockSeconds int32, AccessToken string}`, `ReservePinAttemptRow{ID int64, PinHash string}`, `GetStudentPinLock(ctx, accessToken string) (pgtype.Timestamptz, error)`, `ResetPinAttempts(ctx, id int64)`, `CreateStudentSessionParams{TokenHash, StudentID, TtlSeconds}`, `GetStudentBySessionRow{ID, Name, Track, Grade}`, `SetStudentPinForCounselorParams{PinHash, StudentID, CounselorID}`, `RegenerateStudentAccessTokenForCounselorParams{AccessToken, StudentID, CounselorID}`, `DeleteStudentSessionsForCounselorParams{StudentID, CounselorID}`.

- [ ] **Step 3: Write the failing tests**

Create `backend/internal/auth/student_test.go`:

```go
package auth_test

import (
	"errors"
	"regexp"
	"sync"
	"testing"
	"time"

	"konkoor/internal/auth"
)

func TestVerifyStudentPin_CorrectPinOpensSession(t *testing.T) {
	svc, pool := newService(t)
	cid := seedCounselor(t, svc, "a@example.test").ID
	sid := insertStudent(t, pool, cid, "tok-1", "1234")

	token, err := svc.VerifyStudentPin(ctx, "tok-1", "1234")
	if err != nil {
		t.Fatal(err)
	}
	st, err := svc.StudentBySession(ctx, token)
	if err != nil || st.ID != sid {
		t.Fatalf("session student = %+v, %v", st, err)
	}
}

func TestVerifyStudentPin_FifthFailureLocksForFifteenMinutes(t *testing.T) {
	svc, pool := newService(t)
	cid := seedCounselor(t, svc, "a@example.test").ID
	insertStudent(t, pool, cid, "tok-1", "1234")

	for i := 1; i <= auth.MaxPinAttempts; i++ {
		if _, err := svc.VerifyStudentPin(ctx, "tok-1", "0000"); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Fatalf("attempt %d err = %v", i, err)
		}
	}
	_, err := svc.VerifyStudentPin(ctx, "tok-1", "1234") // correct PIN, but locked
	var locked *auth.PinLockedError
	if !errors.As(err, &locked) {
		t.Fatalf("err = %v, want *PinLockedError", err)
	}
	if d := time.Until(locked.Until); d < 14*time.Minute || d > 15*time.Minute+5*time.Second {
		t.Errorf("lock remaining = %v, want about 15m", d)
	}
	if n := count(t, pool, `SELECT count(*) FROM student_sessions`); n != 0 {
		t.Errorf("locked student got %d sessions", n)
	}
}

func TestVerifyStudentPin_ExpiredLockRestartsCounting(t *testing.T) {
	svc, pool := newService(t)
	cid := seedCounselor(t, svc, "a@example.test").ID
	insertStudent(t, pool, cid, "tok-1", "1234")
	pool.Exec(ctx, `UPDATE students SET failed_pin_attempts = 5, pin_locked_until = now() - interval '1 minute'`)

	if _, err := svc.VerifyStudentPin(ctx, "tok-1", "0000"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("err = %v", err)
	}
	if n := count(t, pool, `SELECT failed_pin_attempts FROM students WHERE pin_locked_until IS NULL`); n != 1 {
		t.Fatalf("failed_pin_attempts after expired lock = %d, want 1 (restart) with no lock", n)
	}
	if _, err := svc.VerifyStudentPin(ctx, "tok-1", "1234"); err != nil {
		t.Fatalf("correct PIN after expiry: %v", err)
	}
}

func TestVerifyStudentPin_SuccessResetsFailureCount(t *testing.T) {
	svc, pool := newService(t)
	cid := seedCounselor(t, svc, "a@example.test").ID
	insertStudent(t, pool, cid, "tok-1", "1234")
	for i := 0; i < 3; i++ {
		svc.VerifyStudentPin(ctx, "tok-1", "0000")
	}
	if _, err := svc.VerifyStudentPin(ctx, "tok-1", "1234"); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT failed_pin_attempts FROM students`); n != 0 {
		t.Fatalf("failed_pin_attempts = %d, want 0", n)
	}
}

func TestVerifyStudentPin_ConcurrentGuessesAreBudgeted(t *testing.T) {
	svc, pool := newService(t)
	cid := seedCounselor(t, svc, "a@example.test").ID
	insertStudent(t, pool, cid, "tok-1", "1234")

	const workers = 30
	results := make(chan error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.VerifyStudentPin(ctx, "tok-1", "0000")
			results <- err
		}()
	}
	wg.Wait()
	close(results)

	var wrong, locked int
	for err := range results {
		var pl *auth.PinLockedError
		switch {
		case errors.As(err, &pl):
			locked++
		case errors.Is(err, auth.ErrInvalidCredentials):
			wrong++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if wrong != auth.MaxPinAttempts || locked != workers-auth.MaxPinAttempts {
		t.Fatalf("wrong=%d locked=%d, want exactly %d guesses evaluated", wrong, locked, auth.MaxPinAttempts)
	}
}

func TestVerifyStudentPin_UnknownTokenArchivedStudentAndMalformedPin(t *testing.T) {
	svc, pool := newService(t)
	cid := seedCounselor(t, svc, "a@example.test").ID
	insertStudent(t, pool, cid, "tok-1", "1234")
	insertStudent(t, pool, cid, "tok-archived", "1234")
	pool.Exec(ctx, `UPDATE students SET is_archived = true WHERE access_token = 'tok-archived'`)

	for name, in := range map[string][2]string{
		"unknown token": {"nope", "1234"},
		"archived":      {"tok-archived", "1234"},
		"malformed pin": {"tok-1", "12"},
	} {
		if _, err := svc.VerifyStudentPin(ctx, in[0], in[1]); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Errorf("%s: err = %v, want ErrInvalidCredentials", name, err)
		}
	}
	if n := count(t, pool, `SELECT failed_pin_attempts FROM students WHERE access_token = 'tok-1'`); n != 0 {
		t.Errorf("a malformed PIN must not consume an attempt, got %d", n)
	}
}

func TestStudentBySession_ExpiredAndArchived(t *testing.T) {
	svc, pool := newService(t)
	cid := seedCounselor(t, svc, "a@example.test").ID
	insertStudent(t, pool, cid, "tok-1", "1234")
	token, _ := svc.VerifyStudentPin(ctx, "tok-1", "1234")

	pool.Exec(ctx, `UPDATE students SET is_archived = true`)
	if _, err := svc.StudentBySession(ctx, token); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("archived: err = %v", err)
	}
	pool.Exec(ctx, `UPDATE students SET is_archived = false`)
	if _, err := svc.StudentBySession(ctx, token); err != nil {
		t.Fatalf("unarchived: %v", err)
	}
	pool.Exec(ctx, `UPDATE student_sessions SET expires_at = now() - interval '1 second'`)
	if _, err := svc.StudentBySession(ctx, token); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("expired: err = %v", err)
	}
}

func TestLogoutStudent_RevokesSession(t *testing.T) {
	svc, pool := newService(t)
	cid := seedCounselor(t, svc, "a@example.test").ID
	insertStudent(t, pool, cid, "tok-1", "1234")
	token, _ := svc.VerifyStudentPin(ctx, "tok-1", "1234")
	if err := svc.LogoutStudent(ctx, token); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.StudentBySession(ctx, token); !errors.Is(err, auth.ErrNoSession) {
		t.Fatalf("err = %v", err)
	}
}

func TestSetStudentPin_GeneratedPinWorksAndRevokesSessionsAndLock(t *testing.T) {
	svc, pool := newService(t)
	cid := seedCounselor(t, svc, "a@example.test").ID
	insertStudent(t, pool, cid, "tok-1", "1234")
	oldSession, _ := svc.VerifyStudentPin(ctx, "tok-1", "1234")
	pool.Exec(ctx, `UPDATE students SET failed_pin_attempts = 5, pin_locked_until = now() + interval '10 minutes'`)

	pin, err := svc.SetStudentPin(ctx, cid, 1, "")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^[0-9]{4}$`).MatchString(pin) {
		t.Fatalf("generated pin = %q", pin)
	}
	if _, err := svc.StudentBySession(ctx, oldSession); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("old session must be revoked, err = %v", err)
	}
	if _, err := svc.VerifyStudentPin(ctx, "tok-1", pin); err != nil {
		t.Fatalf("new pin should work and the lock must be cleared: %v", err)
	}
}

func TestSetStudentPin_SuppliedPinValidated(t *testing.T) {
	svc, pool := newService(t)
	cid := seedCounselor(t, svc, "a@example.test").ID
	insertStudent(t, pool, cid, "tok-1", "1234")

	if _, err := svc.SetStudentPin(ctx, cid, 1, "12a4"); !errors.Is(err, auth.ErrInvalidInput) {
		t.Fatalf("err = %v, want ErrInvalidInput", err)
	}
	if generated, err := svc.SetStudentPin(ctx, cid, 1, "4321"); err != nil || generated != "" {
		t.Fatalf("supplied pin: generated=%q err=%v", generated, err)
	}
	if _, err := svc.VerifyStudentPin(ctx, "tok-1", "4321"); err != nil {
		t.Fatal(err)
	}
}

func TestSetStudentPin_OtherCounselorsStudentIsNotFoundAndUnchanged(t *testing.T) {
	svc, pool := newService(t)
	owner := seedCounselor(t, svc, "a@example.test").ID
	other := seedCounselor(t, svc, "b@example.test").ID
	sid := insertStudent(t, pool, owner, "tok-1", "1234")

	if _, err := svc.SetStudentPin(ctx, other, sid, "9999"); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	if _, err := svc.VerifyStudentPin(ctx, "tok-1", "1234"); err != nil {
		t.Fatalf("original pin must still work: %v", err)
	}
}

func TestRegenerateStudentToken(t *testing.T) {
	svc, pool := newService(t)
	owner := seedCounselor(t, svc, "a@example.test").ID
	other := seedCounselor(t, svc, "b@example.test").ID
	sid := insertStudent(t, pool, owner, "tok-1", "1234")
	session, _ := svc.VerifyStudentPin(ctx, "tok-1", "1234")

	if _, err := svc.RegenerateStudentToken(ctx, other, sid); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("other counselor err = %v, want ErrNotFound", err)
	}
	if _, err := svc.StudentBySession(ctx, session); err != nil {
		t.Fatalf("a rejected regenerate must not revoke sessions: %v", err)
	}

	newToken, err := svc.RegenerateStudentToken(ctx, owner, sid)
	if err != nil {
		t.Fatal(err)
	}
	if len(newToken) != 43 || newToken == "tok-1" {
		t.Fatalf("new token = %q", newToken)
	}
	if _, err := svc.StudentBySession(ctx, session); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("sessions must be revoked, err = %v", err)
	}
	if _, err := svc.VerifyStudentPin(ctx, "tok-1", "1234"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Errorf("old link must stop working, err = %v", err)
	}
	if _, err := svc.VerifyStudentPin(ctx, newToken, "1234"); err != nil {
		t.Errorf("new link must work: %v", err)
	}
}
```

Create `backend/internal/auth/purge_test.go`:

```go
package auth_test

import "testing"

func TestPurgeExpiredSessions_DeletesOnlyExpiredRowsFromBothTables(t *testing.T) {
	svc, pool := newService(t)
	cid := seedCounselor(t, svc, "a@example.test").ID
	sid := insertStudent(t, pool, cid, "tok-1", "1234")
	if _, _, err := svc.LoginCounselor(ctx, "a@example.test", "correct horse battery"); err != nil { // live
		t.Fatal(err)
	}
	if _, err := svc.VerifyStudentPin(ctx, "tok-1", "1234"); err != nil { // live
		t.Fatal(err)
	}
	pool.Exec(ctx, `INSERT INTO counselor_sessions (token_hash, counselor_id, expires_at)
	                VALUES (decode('aa01','hex'), $1, now() - interval '1 hour')`, cid)
	pool.Exec(ctx, `INSERT INTO student_sessions (token_hash, student_id, expires_at)
	                VALUES (decode('bb01','hex'), $1, now() - interval '1 hour')`, sid)

	n, err := svc.PurgeExpiredSessions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Errorf("purged = %d, want 2", n)
	}
	if c, s := count(t, pool, `SELECT count(*) FROM counselor_sessions`), count(t, pool, `SELECT count(*) FROM student_sessions`); c != 1 || s != 1 {
		t.Errorf("live sessions left: counselor=%d student=%d, want 1 and 1", c, s)
	}
}
```

- [ ] **Step 4: Run to verify failure**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/auth/ -count=1`
Expected: FAIL (compile errors: `VerifyStudentPin`, `MaxPinAttempts`, `PinLockedError`, `PurgeExpiredSessions`... undefined).

- [ ] **Step 5: Implement the student service and purge**

Create `backend/internal/auth/student.go`:

```go
package auth

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"

	"konkoor/internal/store"
)

const (
	MaxPinAttempts  = 5                // spec §7-3: lock after 5 failed attempts
	PinLockDuration = 15 * time.Minute // spec §7-3
)

var pinPattern = regexp.MustCompile(`^[0-9]{4}$`)

// ValidPin reports whether s is a 4-digit PIN.
func ValidPin(s string) bool { return pinPattern.MatchString(s) }

type Student struct {
	ID    int64
	Name  string
	Track string
	Grade string
}

// PinLockedError is returned while a student's PIN is locked; Until is when it unlocks.
type PinLockedError struct{ Until time.Time }

func (e *PinLockedError) Error() string { return "auth: pin locked until " + e.Until.Format(time.RFC3339) }

// VerifyStudentPin checks the PIN for an access token and opens a session (returned as a
// raw cookie token). Layer 1 of spec §7-3: the attempt is reserved atomically before the
// bcrypt comparison. Unknown tokens, archived students and wrong PINs all return
// ErrInvalidCredentials after the same bcrypt work.
func (s *Service) VerifyStudentPin(ctx context.Context, accessToken, pin string) (string, error) {
	if !ValidPin(pin) { // can never be correct, so it does not consume an attempt
		_ = secretMatches(s.dummyHash, pin)
		return "", ErrInvalidCredentials
	}
	row, err := s.q.ReservePinAttempt(ctx, store.ReservePinAttemptParams{
		MaxAttempts: MaxPinAttempts,
		LockSeconds: int32(PinLockDuration.Seconds()),
		AccessToken: accessToken,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		lock, lerr := s.q.GetStudentPinLock(ctx, accessToken)
		if lerr == nil && lock.Valid && lock.Time.After(time.Now()) {
			return "", &PinLockedError{Until: lock.Time}
		}
		_ = secretMatches(s.dummyHash, pin)
		return "", ErrInvalidCredentials
	}
	if err != nil {
		return "", fmt.Errorf("reserve pin attempt: %w", err)
	}
	if !secretMatches(row.PinHash, pin) {
		return "", ErrInvalidCredentials // the attempt stays counted
	}
	if err := s.q.ResetPinAttempts(ctx, row.ID); err != nil {
		return "", fmt.Errorf("reset pin attempts: %w", err)
	}
	token, tokenHash, err := NewToken()
	if err != nil {
		return "", err
	}
	err = s.q.CreateStudentSession(ctx, store.CreateStudentSessionParams{
		TokenHash: tokenHash, StudentID: row.ID, TtlSeconds: int32(SessionTTL.Seconds()),
	})
	if err != nil {
		return "", fmt.Errorf("create student session: %w", err)
	}
	return token, nil
}

// StudentBySession resolves a cookie token; unknown, expired and archived-student sessions are ErrNoSession.
func (s *Service) StudentBySession(ctx context.Context, token string) (Student, error) {
	row, err := s.q.GetStudentBySession(ctx, HashToken(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return Student{}, ErrNoSession
	}
	if err != nil {
		return Student{}, fmt.Errorf("look up student session: %w", err)
	}
	return Student{ID: row.ID, Name: row.Name, Track: row.Track, Grade: row.Grade}, nil
}

// LogoutStudent deletes the session. Idempotent.
func (s *Service) LogoutStudent(ctx context.Context, token string) error {
	if err := s.q.DeleteStudentSession(ctx, HashToken(token)); err != nil {
		return fmt.Errorf("delete student session: %w", err)
	}
	return nil
}

// SetStudentPin sets (pin != "") or randomly generates (pin == "") the PIN of a student owned
// by counselorID. It clears any lock and revokes the student's sessions. generated is the
// new PIN when it was generated, so the counselor can be shown it once. A student owned by
// someone else is ErrNotFound (spec §3-3).
func (s *Service) SetStudentPin(ctx context.Context, counselorID, studentID int64, pin string) (generated string, err error) {
	if pin == "" {
		if generated, err = generatePin(); err != nil {
			return "", err
		}
		pin = generated
	} else if !ValidPin(pin) {
		return "", fmt.Errorf("%w: pin must be 4 digits", ErrInvalidInput)
	}
	hash, err := hashSecret(pin, s.cost)
	if err != nil {
		return "", fmt.Errorf("hash pin: %w", err)
	}
	err = s.inTx(ctx, func(q *store.Queries) error {
		n, err := q.SetStudentPinForCounselor(ctx, store.SetStudentPinForCounselorParams{
			PinHash: hash, StudentID: studentID, CounselorID: counselorID,
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		_, err = q.DeleteStudentSessionsForCounselor(ctx, store.DeleteStudentSessionsForCounselorParams{
			StudentID: studentID, CounselorID: counselorID,
		})
		return err
	})
	if err != nil {
		return "", err
	}
	return generated, nil
}

// RegenerateStudentToken replaces the student's access_token and revokes all of their
// sessions in one transaction (spec §7-2.4). Returns the new token.
func (s *Service) RegenerateStudentToken(ctx context.Context, counselorID, studentID int64) (string, error) {
	newToken, err := NewAccessToken()
	if err != nil {
		return "", err
	}
	err = s.inTx(ctx, func(q *store.Queries) error {
		_, err := q.RegenerateStudentAccessTokenForCounselor(ctx, store.RegenerateStudentAccessTokenForCounselorParams{
			AccessToken: newToken, StudentID: studentID, CounselorID: counselorID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		_, err = q.DeleteStudentSessionsForCounselor(ctx, store.DeleteStudentSessionsForCounselorParams{
			StudentID: studentID, CounselorID: counselorID,
		})
		return err
	})
	if err != nil {
		return "", err
	}
	return newToken, nil
}

func generatePin() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(10000))
	if err != nil {
		return "", fmt.Errorf("generate pin: %w", err)
	}
	return fmt.Sprintf("%04d", n.Int64()), nil
}
```

Create `backend/internal/auth/purge.go`:

```go
package auth

import (
	"context"
	"fmt"
	"log/slog"
	"time"
)

// PurgeExpiredSessions deletes expired counselor and student sessions (indexed by expires_at, migration 00007).
func (s *Service) PurgeExpiredSessions(ctx context.Context) (int64, error) {
	c, err := s.q.DeleteExpiredCounselorSessions(ctx)
	if err != nil {
		return 0, fmt.Errorf("purge counselor sessions: %w", err)
	}
	st, err := s.q.DeleteExpiredStudentSessions(ctx)
	if err != nil {
		return c, fmt.Errorf("purge student sessions: %w", err)
	}
	return c + st, nil
}

// RunPurgeLoop purges once immediately and then every interval until ctx is cancelled.
func (s *Service) RunPurgeLoop(ctx context.Context, logger *slog.Logger, every time.Duration) {
	run := func() {
		n, err := s.PurgeExpiredSessions(ctx)
		if err != nil && ctx.Err() == nil {
			logger.Error("session purge failed", slog.String("error", err.Error()))
			return
		}
		if n > 0 {
			logger.Info("purged expired sessions", slog.Int64("count", n))
		}
	}
	run()
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			run()
		}
	}
}
```

- [ ] **Step 6: Run tests**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/auth/ -count=1`
Expected: PASS, including the 30-goroutine budget test (exactly 5 guesses evaluated).

- [ ] **Step 7: Commit**

```bash
git add backend/db/queries/auth_student.sql backend/internal/store backend/internal/auth
git commit -m "feat(auth): add student PIN lockout, student sessions, credential management and session purge"
```

---

### Task 6: counselor auth HTTP — cookies, session middleware, login/logout/me with rate limits

**Files:**
- Modify: `backend/internal/httpapi/errors.go`
- Modify: `backend/internal/httpapi/router.go`
- Create: `backend/internal/httpapi/cookies.go`, `limits.go`, `authmw.go`, `auth_api.go`, `auth_routes.go`
- Create: `backend/internal/httpapi/authenv_test.go`, `counselor_auth_test.go`

- [ ] **Step 1: Write the shared test environment**

Create `backend/internal/httpapi/authenv_test.go`:

```go
package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"konkoor/internal/auth"
	"konkoor/internal/httpapi"
	"konkoor/internal/ratelimit"
	"konkoor/internal/testdb"
)

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func newFakeClock() *fakeClock { return &fakeClock{t: time.Date(2026, 10, 8, 9, 0, 0, 0, time.UTC)} }

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// authEnv is a router over a real migrated database with a controllable rate-limit clock.
type authEnv struct {
	t      *testing.T
	pool   *pgxpool.Pool
	svc    *auth.Service
	clock  *fakeClock
	logs   *bytes.Buffer
	router http.Handler
}

func newAuthEnv(t *testing.T) *authEnv {
	t.Helper()
	pool := testdb.New(t)
	svc, err := auth.New(pool, auth.Options{BcryptCost: bcrypt.MinCost})
	if err != nil {
		t.Fatal(err)
	}
	clock := newFakeClock()
	logger, logs := newLogger()
	router := httpapi.NewRouter(httpapi.Deps{
		Logger:       logger,
		DB:           pool,
		Auth:         svc,
		CookieSecure: true,
		Limits:       httpapi.NewLimits(ratelimit.WithClock(clock.Now)),
	})
	return &authEnv{t: t, pool: pool, svc: svc, clock: clock, logs: logs, router: router}
}

type reqOpt func(*http.Request)

func fromIP(ip string) reqOpt { return func(r *http.Request) { r.RemoteAddr = ip + ":4000" } }
func withHeader(k, v string) reqOpt {
	return func(r *http.Request) { r.Header.Set(k, v) }
}
func withCookie(name, value string) reqOpt {
	return func(r *http.Request) { r.AddCookie(&http.Cookie{Name: name, Value: value}) }
}
func noOrigin() reqOpt { return func(r *http.Request) { r.Header.Del("Origin") } }

// call sends a JSON request from 198.51.100.7 with a same-host Origin unless an option overrides that.
func (e *authEnv) call(method, target string, body any, opts ...reqOpt) *httptest.ResponseRecorder {
	e.t.Helper()
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			e.t.Fatal(err)
		}
		rdr = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, target, rdr)
	req.RemoteAddr = "198.51.100.7:4000"
	req.Header.Set("Origin", "http://example.com") // httptest's default Host is example.com
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, o := range opts {
		o(req)
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec
}

func cookieFrom(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func decodeJSON[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return v
}

type errEnvelope struct {
	Error struct {
		Code    string         `json:"code"`
		Message string         `json:"message"`
		Details map[string]any `json:"details"`
	} `json:"error"`
}

const testPassword = "correct horse battery"

func (e *authEnv) seedCounselor(email string) auth.Counselor {
	e.t.Helper()
	c, err := e.svc.CreateCounselor(context.Background(), email, "Counselor", testPassword)
	if err != nil {
		e.t.Fatal(err)
	}
	return c
}

// loginCounselor logs in over HTTP and returns the cs_session cookie value.
func (e *authEnv) loginCounselor(email string) string {
	e.t.Helper()
	rec := e.call(http.MethodPost, "/api/v1/auth/login", map[string]string{"email": email, "password": testPassword})
	c := cookieFrom(rec, httpapi.CounselorCookie)
	if rec.Code != http.StatusOK || c == nil {
		e.t.Fatalf("login failed: %d %s", rec.Code, rec.Body.String())
	}
	return c.Value
}

func (e *authEnv) seedStudent(counselorID int64, accessToken, pin string) int64 {
	e.t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(pin), bcrypt.MinCost)
	if err != nil {
		e.t.Fatal(err)
	}
	var id int64
	err = e.pool.QueryRow(context.Background(),
		`INSERT INTO students (counselor_id, name, track, grade, access_token, pin_hash)
		 VALUES ($1, 'Student', 'math', '12', $2, $3) RETURNING id`,
		counselorID, accessToken, string(hash)).Scan(&id)
	if err != nil {
		e.t.Fatal(err)
	}
	return id
}
```

- [ ] **Step 2: Write the failing counselor tests**

Create `backend/internal/httpapi/counselor_auth_test.go`:

```go
package httpapi_test

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"konkoor/internal/httpapi"
)

func loginBody(email, password string) map[string]string {
	return map[string]string{"email": email, "password": password}
}

func TestLogin_SuccessSetsHardenedCookieAndHidesSecrets(t *testing.T) {
	e := newAuthEnv(t)
	e.seedCounselor("a@example.test")

	rec := e.call(http.MethodPost, "/api/v1/auth/login", loginBody("a@example.test", testPassword))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	c := cookieFrom(rec, "cs_session")
	if c == nil || c.Value == "" {
		t.Fatal("cs_session cookie missing")
	}
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.MaxAge != 2592000 {
		t.Errorf("cookie attributes wrong: %+v", c)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
	}
	if body := rec.Body.String(); strings.Contains(body, "password") || !strings.Contains(body, `"email":"a@example.test"`) {
		t.Errorf("body = %s", body)
	}
}

func TestLogin_EmailIsCaseInsensitive(t *testing.T) {
	e := newAuthEnv(t)
	e.seedCounselor("a@example.test")
	rec := e.call(http.MethodPost, "/api/v1/auth/login", loginBody("  A@Example.TEST ", testPassword))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestLogin_BadCredentialsAreIndistinguishableAndSetNoCookie(t *testing.T) {
	e := newAuthEnv(t)
	e.seedCounselor("a@example.test")

	wrong := e.call(http.MethodPost, "/api/v1/auth/login", loginBody("a@example.test", "wrong password!!"))
	unknown := e.call(http.MethodPost, "/api/v1/auth/login", loginBody("nobody@example.test", testPassword), fromIP("198.51.100.8"))

	for _, rec := range []string{wrong.Body.String(), unknown.Body.String()} {
		if !strings.Contains(rec, `"code":"invalid_credentials"`) {
			t.Fatalf("body = %s", rec)
		}
	}
	if wrong.Code != http.StatusUnauthorized || unknown.Code != http.StatusUnauthorized || wrong.Body.String() != unknown.Body.String() {
		t.Errorf("responses differ: %d %s vs %d %s", wrong.Code, wrong.Body, unknown.Code, unknown.Body)
	}
	if len(wrong.Result().Cookies()) != 0 {
		t.Error("failed login must not set cookies")
	}
}

func TestLogin_ValidationFailures(t *testing.T) {
	e := newAuthEnv(t)
	for name, body := range map[string]any{
		"missing password": map[string]string{"email": "a@example.test"},
		"missing email":    map[string]string{"password": "x"},
		"not an object":    []int{1},
	} {
		rec := e.call(http.MethodPost, "/api/v1/auth/login", body)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"code":"validation_failed"`) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
		e.clock.Advance(time.Minute) // stay clear of the per-IP limit
	}
}

func TestLogin_DoesNotLogPasswordOrEmail(t *testing.T) {
	e := newAuthEnv(t)
	e.seedCounselor("a@example.test")
	e.call(http.MethodPost, "/api/v1/auth/login", loginBody("a@example.test", testPassword))
	if out := e.logs.String(); strings.Contains(out, testPassword) || strings.Contains(out, "a@example.test") {
		t.Fatalf("log leaked credentials: %s", out)
	}
}

func TestMe_RequiresValidSession(t *testing.T) {
	e := newAuthEnv(t)
	e.seedCounselor("a@example.test")
	token := e.loginCounselor("a@example.test")

	ok := e.call(http.MethodGet, "/api/v1/auth/me", nil, withCookie("cs_session", token))
	if ok.Code != http.StatusOK || !strings.Contains(ok.Body.String(), `"email":"a@example.test"`) {
		t.Fatalf("me: %d %s", ok.Code, ok.Body.String())
	}
	if rec := e.call(http.MethodGet, "/api/v1/auth/me", nil); rec.Code != http.StatusUnauthorized ||
		!strings.Contains(rec.Body.String(), `"code":"unauthenticated"`) {
		t.Errorf("no cookie: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.call(http.MethodGet, "/api/v1/auth/me", nil, withCookie("cs_session", "garbage")); rec.Code != http.StatusUnauthorized {
		t.Errorf("garbage cookie: %d", rec.Code)
	}
	e.pool.Exec(t.Context(), `UPDATE counselor_sessions SET expires_at = now() - interval '1 second'`)
	if rec := e.call(http.MethodGet, "/api/v1/auth/me", nil, withCookie("cs_session", token)); rec.Code != http.StatusUnauthorized {
		t.Errorf("expired session: %d", rec.Code)
	}
}

func TestLogout_RevokesSessionAndClearsCookie(t *testing.T) {
	e := newAuthEnv(t)
	e.seedCounselor("a@example.test")
	token := e.loginCounselor("a@example.test")

	rec := e.call(http.MethodPost, "/api/v1/auth/logout", nil, withCookie("cs_session", token))

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d", rec.Code)
	}
	if c := cookieFrom(rec, "cs_session"); c == nil || c.MaxAge >= 0 {
		t.Errorf("cookie should be cleared: %+v", c)
	}
	if rec := e.call(http.MethodGet, "/api/v1/auth/me", nil, withCookie("cs_session", token)); rec.Code != http.StatusUnauthorized {
		t.Errorf("session still valid after logout: %d", rec.Code)
	}
	if rec := e.call(http.MethodPost, "/api/v1/auth/logout", nil); rec.Code != http.StatusNoContent {
		t.Errorf("logout without a session should still be 204, got %d", rec.Code)
	}
}

func TestLogin_PerIPLimitAllowsFiveAttemptsPerMinute(t *testing.T) {
	e := newAuthEnv(t)
	e.seedCounselor("a@example.test")
	for i := 1; i <= 5; i++ {
		if rec := e.call(http.MethodPost, "/api/v1/auth/login", loginBody("a@example.test", "wrong password!!")); rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d", i, rec.Code)
		}
	}
	rec := e.call(http.MethodPost, "/api/v1/auth/login", loginBody("a@example.test", testPassword))
	if rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), `"code":"rate_limited"`) {
		t.Fatalf("6th attempt: %d %s", rec.Code, rec.Body.String())
	}
	if secs, err := strconv.Atoi(rec.Header().Get("Retry-After")); err != nil || secs < 1 || secs > 60 {
		t.Errorf("Retry-After = %q", rec.Header().Get("Retry-After"))
	}
	// a different IP is unaffected
	if rec := e.call(http.MethodPost, "/api/v1/auth/login", loginBody("a@example.test", testPassword), fromIP("198.51.100.99")); rec.Code != http.StatusOK {
		t.Errorf("other IP: %d", rec.Code)
	}
	e.clock.Advance(61 * time.Second)
	if rec := e.call(http.MethodPost, "/api/v1/auth/login", loginBody("a@example.test", testPassword)); rec.Code != http.StatusOK {
		t.Errorf("after the window: %d", rec.Code)
	}
}

func TestLogin_SpoofedForwardedForDoesNotBypassIPLimit(t *testing.T) {
	e := newAuthEnv(t) // no trusted proxies configured
	e.seedCounselor("a@example.test")
	var last int
	for i := 1; i <= 6; i++ {
		rec := e.call(http.MethodPost, "/api/v1/auth/login", loginBody("a@example.test", "wrong password!!"),
			withHeader("X-Forwarded-For", fmt.Sprintf("10.9.8.%d", i)), withHeader("X-Real-IP", fmt.Sprintf("10.9.8.%d", i)))
		last = rec.Code
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("6th attempt with fresh spoofed X-Forwarded-For got %d, want 429", last)
	}
}

func TestLogin_PerEmailLimitIsTenPerHourAcrossIPs(t *testing.T) {
	e := newAuthEnv(t)
	e.seedCounselor("a@example.test")
	for i := 1; i <= 10; i++ {
		rec := e.call(http.MethodPost, "/api/v1/auth/login", loginBody("A@example.test", "wrong password!!"), fromIP(fmt.Sprintf("198.51.100.%d", i)))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d", i, rec.Code)
		}
	}
	// case changes cannot dodge the limit, and even the right password is refused while limited
	rec := e.call(http.MethodPost, "/api/v1/auth/login", loginBody("a@EXAMPLE.test", testPassword), fromIP("198.51.100.200"))
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("11th attempt: %d %s", rec.Code, rec.Body.String())
	}
	e.clock.Advance(time.Hour + time.Second)
	if rec := e.call(http.MethodPost, "/api/v1/auth/login", loginBody("a@example.test", testPassword), fromIP("198.51.100.201")); rec.Code != http.StatusOK {
		t.Errorf("after an hour: %d", rec.Code)
	}
}

func TestLogin_SuccessResetsPerEmailCounter(t *testing.T) {
	e := newAuthEnv(t)
	e.seedCounselor("a@example.test")
	ip := 0
	attempt := func(password string) int {
		ip++
		return e.call(http.MethodPost, "/api/v1/auth/login", loginBody("a@example.test", password), fromIP(fmt.Sprintf("203.0.113.%d", ip))).Code
	}
	for i := 0; i < 9; i++ {
		if c := attempt("wrong password!!"); c != http.StatusUnauthorized {
			t.Fatalf("setup attempt: %d", c)
		}
	}
	if c := attempt(testPassword); c != http.StatusOK {
		t.Fatalf("login: %d", c)
	}
	for i := 0; i < 9; i++ {
		if c := attempt("wrong password!!"); c != http.StatusUnauthorized {
			t.Fatalf("after a successful login the email budget must be fresh, got %d", c)
		}
	}
}

func TestMutatingRequestsNeedAllowedOrigin(t *testing.T) {
	e := newAuthEnv(t)
	e.seedCounselor("a@example.test")
	body := loginBody("a@example.test", testPassword)

	if rec := e.call(http.MethodPost, "/api/v1/auth/login", body, noOrigin()); rec.Code != http.StatusForbidden {
		t.Errorf("no Origin: %d", rec.Code)
	}
	if rec := e.call(http.MethodPost, "/api/v1/auth/login", body, withHeader("Origin", "https://evil.example")); rec.Code != http.StatusForbidden {
		t.Errorf("foreign Origin: %d", rec.Code)
	}
}

func TestAuthenticatedRoutesAreLimitedTo120PerMinutePerSession(t *testing.T) {
	e := newAuthEnv(t)
	e.seedCounselor("a@example.test")
	token := e.loginCounselor("a@example.test")
	for i := 1; i <= 120; i++ {
		if rec := e.call(http.MethodGet, "/api/v1/auth/me", nil, withCookie("cs_session", token)); rec.Code != http.StatusOK {
			t.Fatalf("request %d: %d", i, rec.Code)
		}
	}
	rec := e.call(http.MethodGet, "/api/v1/auth/me", nil, withCookie("cs_session", token))
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("121st request: %d", rec.Code)
	}
}

var _ = httpapi.CounselorCookie // keep the exported cookie-name contract under test
```

- [ ] **Step 3: Run to verify failure**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/httpapi/ -count=1`
Expected: FAIL (compile errors: `Deps.Auth`, `Deps.Limits`, `Deps.CookieSecure`, `NewLimits`, `CounselorCookie` undefined).

- [ ] **Step 4: Implement helpers (errors, cookies, limits, middleware)**

Append to `backend/internal/httpapi/errors.go` (add imports `"log/slog"`, `"math"`, `"net/http"`, `"strconv"`, `"time"`):

```go
// ValidationFailed answers 400 with the per-field detail of spec §3-3.
func ValidationFailed(c *gin.Context, fields map[string]string) {
	WriteError(c, http.StatusBadRequest, "validation_failed", "ورودی نامعتبر است", map[string]any{"fields": fields})
}

// Unauthenticated answers 401 for a missing, unknown or expired session.
func Unauthenticated(c *gin.Context) {
	WriteError(c, http.StatusUnauthorized, "unauthenticated", "ورود لازم است", nil)
}

// NotFound answers 404; used for missing resources and for resources owned by someone else (spec §3-3).
func NotFound(c *gin.Context) {
	WriteError(c, http.StatusNotFound, "not_found", "منبع یافت نشد", nil)
}

func retryAfterSeconds(d time.Duration) int {
	if s := int(math.Ceil(d.Seconds())); s >= 1 {
		return s
	}
	return 1
}

// RateLimited answers 429 with a Retry-After header (spec §3-3).
func RateLimited(c *gin.Context, retry time.Duration) {
	secs := retryAfterSeconds(retry)
	c.Header("Retry-After", strconv.Itoa(secs))
	WriteError(c, http.StatusTooManyRequests, "rate_limited", "تعداد درخواست‌ها بیش از حد مجاز است؛ کمی بعد دوباره تلاش کنید",
		map[string]any{"retry_after_seconds": secs})
}

// PinLocked answers 429 while a student's PIN is locked (spec §7-3).
func PinLocked(c *gin.Context, retry time.Duration) {
	secs := retryAfterSeconds(retry)
	c.Header("Retry-After", strconv.Itoa(secs))
	WriteError(c, http.StatusTooManyRequests, "pin_locked", "به دلیل تلاش‌های ناموفق، ورود موقتاً قفل شده است",
		map[string]any{"retry_after_seconds": secs})
}

// internalError logs the cause with the request id and answers a generic 500.
func internalError(c *gin.Context, logger *slog.Logger, err error) {
	logger.Error("request failed",
		slog.String("request_id", RequestIDFrom(c)), slog.String("route", c.FullPath()), slog.String("error", err.Error()))
	WriteError(c, http.StatusInternalServerError, "internal_error", "خطای داخلی سرور", nil)
}
```

Create `backend/internal/httpapi/cookies.go`:

```go
package httpapi

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"konkoor/internal/auth"
)

const (
	CounselorCookie = "cs_session" // spec §7-1
	StudentCookie   = "st_session" // spec §7-2

	cookieMaxAge = int(auth.SessionTTL / time.Second)
)

// setSessionCookie sets HttpOnly; SameSite=Lax; Path=/; Max-Age=30d and Secure per SESSION_COOKIE_SECURE.
func setSessionCookie(c *gin.Context, name, token string, secure bool) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(name, token, cookieMaxAge, "/", "", secure, true)
}

func clearSessionCookie(c *gin.Context, name string, secure bool) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(name, "", -1, "/", "", secure, true)
}
```

Create `backend/internal/httpapi/limits.go`:

```go
package httpapi

import (
	"time"

	"github.com/gin-gonic/gin"

	"konkoor/internal/ratelimit"
)

// Limits holds the spec §7-5 limiters.
type Limits struct {
	LoginIP    *ratelimit.Limiter // 5 / minute per client IP
	LoginEmail *ratelimit.Limiter // 10 / hour per email
	VerifyPin  *ratelimit.Limiter // 10 / minute per access_token, independent of IP (spec §7-3)
	Session    *ratelimit.Limiter // 120 / minute per authenticated session
}

func NewLimits(opts ...ratelimit.Option) *Limits {
	return &Limits{
		LoginIP:    ratelimit.New(5, time.Minute, opts...),
		LoginEmail: ratelimit.New(10, time.Hour, opts...),
		VerifyPin:  ratelimit.New(10, time.Minute, opts...),
		Session:    ratelimit.New(120, time.Minute, opts...),
	}
}

// RateLimitBy limits requests on the key returned for each request; denied requests get 429 + Retry-After.
func RateLimitBy(l *ratelimit.Limiter, key func(*gin.Context) string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if ok, retry := l.Allow(key(c)); !ok {
			RateLimited(c, retry)
			return
		}
		c.Next()
	}
}
```

Create `backend/internal/httpapi/authmw.go`:

```go
package httpapi

import (
	"encoding/hex"
	"errors"
	"log/slog"

	"github.com/gin-gonic/gin"

	"konkoor/internal/auth"
)

const counselorKey = "counselor"

// NoStore marks responses as uncacheable (they carry cookies, PINs or tokens).
func NoStore() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Next()
	}
}

// RequireCounselor authenticates the cs_session cookie against the database and applies
// the per-session limit (120/min). Handlers read the caller with CounselorFrom and must
// scope every query by that id (spec §3-4).
func RequireCounselor(svc *auth.Service, l *Limits, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, err := c.Cookie(CounselorCookie)
		if err != nil || token == "" {
			Unauthenticated(c)
			return
		}
		counselor, err := svc.CounselorBySession(c.Request.Context(), token)
		if errors.Is(err, auth.ErrNoSession) {
			Unauthenticated(c)
			return
		}
		if err != nil {
			internalError(c, logger, err)
			return
		}
		if ok, retry := l.Session.Allow("c:" + hex.EncodeToString(auth.HashToken(token))); !ok {
			RateLimited(c, retry)
			return
		}
		c.Set(counselorKey, counselor)
		c.Next()
	}
}

// CounselorFrom returns the authenticated counselor; only valid behind RequireCounselor.
func CounselorFrom(c *gin.Context) auth.Counselor {
	v, _ := c.Get(counselorKey)
	counselor, _ := v.(auth.Counselor)
	return counselor
}
```

- [ ] **Step 5: Implement the counselor handlers and route registration**

Create `backend/internal/httpapi/auth_api.go`:

```go
package httpapi

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"konkoor/internal/auth"
)

// authAPI groups the authentication handlers with their dependencies.
type authAPI struct {
	logger *slog.Logger
	svc    *auth.Service
	limits *Limits
	secure bool
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// login implements POST /api/v1/auth/login (spec §7-1). The per-IP limiter runs as route
// middleware; the per-email limiter is applied here because it needs the parsed body.
func (a *authAPI) login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ValidationFailed(c, map[string]string{"body": "invalid_json"})
		return
	}
	email := auth.NormalizeEmail(req.Email)
	fields := map[string]string{}
	if email == "" || len(email) > 254 {
		fields["email"] = "required"
	}
	if req.Password == "" || len(req.Password) > 128 {
		fields["password"] = "required"
	}
	if len(fields) > 0 {
		ValidationFailed(c, fields)
		return
	}
	if ok, retry := a.limits.LoginEmail.Allow(email); !ok {
		RateLimited(c, retry)
		return
	}
	token, counselor, err := a.svc.LoginCounselor(c.Request.Context(), email, req.Password)
	if errors.Is(err, auth.ErrInvalidCredentials) {
		WriteError(c, http.StatusUnauthorized, "invalid_credentials", "ایمیل یا رمز عبور نادرست است", nil)
		return
	}
	if err != nil {
		internalError(c, a.logger, err)
		return
	}
	a.limits.LoginEmail.Reset(email)
	setSessionCookie(c, CounselorCookie, token, a.secure)
	c.JSON(http.StatusOK, counselorJSON(counselor))
}

// logout implements POST /api/v1/auth/logout: idempotent, always clears the cookie.
func (a *authAPI) logout(c *gin.Context) {
	if token, err := c.Cookie(CounselorCookie); err == nil && token != "" {
		if err := a.svc.LogoutCounselor(c.Request.Context(), token); err != nil {
			internalError(c, a.logger, err)
			return
		}
	}
	clearSessionCookie(c, CounselorCookie, a.secure)
	c.Status(http.StatusNoContent)
}

// me implements GET /api/v1/auth/me.
func (a *authAPI) me(c *gin.Context) {
	c.JSON(http.StatusOK, counselorJSON(CounselorFrom(c)))
}

func counselorJSON(cn auth.Counselor) gin.H {
	return gin.H{"id": cn.ID, "email": cn.Email, "name": cn.Name}
}
```

Create `backend/internal/httpapi/auth_routes.go`:

```go
package httpapi

import "github.com/gin-gonic/gin"

// registerAuthRoutes wires the spec §10 authentication endpoints. It is only called when
// Deps.Auth is set, so health-only routers (and their tests) need no database.
func registerAuthRoutes(v1 *gin.RouterGroup, d Deps, limits *Limits) {
	api := &authAPI{logger: d.Logger, svc: d.Auth, limits: limits, secure: d.CookieSecure}
	requireCounselor := RequireCounselor(d.Auth, limits, d.Logger)

	authGroup := v1.Group("/auth", NoStore())
	authGroup.POST("/login", RateLimitBy(limits.LoginIP, func(c *gin.Context) string { return c.ClientIP() }), api.login)
	authGroup.POST("/logout", api.logout)
	authGroup.GET("/me", requireCounselor, api.me)
}
```

In `backend/internal/httpapi/router.go` extend `Deps` (add import `"konkoor/internal/auth"`):

```go
	Auth         *auth.Service // nil disables all authentication routes
	Limits       *Limits       // nil = production limits
	CookieSecure bool          // SESSION_COOKIE_SECURE
```

and, inside `NewRouter` after the healthz line:

```go
	if d.Auth != nil {
		limits := d.Limits
		if limits == nil {
			limits = NewLimits()
		}
		registerAuthRoutes(v1, d, limits)
	}
```

- [ ] **Step 6: Run tests**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/httpapi/ -count=1`
Expected: PASS (including all earlier health/recovery/security tests).

- [ ] **Step 7: Commit**

```bash
git add backend/internal/httpapi
git commit -m "feat(http): add counselor login, logout and me with cookie sessions and rate limits"
```

---

### Task 7: student auth HTTP and counselor-side PIN / access-token endpoints

**Files:**
- Create: `backend/internal/httpapi/student_auth.go`
- Create: `backend/internal/httpapi/student_credentials.go`
- Modify: `backend/internal/httpapi/auth_routes.go`
- Create: `backend/internal/httpapi/student_auth_test.go`
- Create: `backend/internal/httpapi/student_credentials_test.go`

- [ ] **Step 1: Write the failing student auth tests**

Create `backend/internal/httpapi/student_auth_test.go`:

```go
package httpapi_test

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

func pinBody(pin string) map[string]string { return map[string]string{"pin": pin} }

func TestVerifyPin_CorrectPinSetsCookieAndMeReturnsOnlyStudentData(t *testing.T) {
	e := newAuthEnv(t)
	cid := e.seedCounselor("a@example.test").ID
	e.seedStudent(cid, "tok-1", "1234")

	rec := e.call(http.MethodPost, "/s/tok-1/verify-pin", pinBody("1234"))

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	c := cookieFrom(rec, "st_session")
	if c == nil || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.MaxAge != 2592000 {
		t.Fatalf("cookie wrong: %+v", c)
	}
	me := e.call(http.MethodGet, "/api/v1/s/me", nil, withCookie("st_session", c.Value))
	if me.Code != http.StatusOK {
		t.Fatalf("me: %d %s", me.Code, me.Body.String())
	}
	body := me.Body.String()
	for _, banned := range []string{"counselor", "access_token", "pin_hash", "tok-1"} {
		if strings.Contains(body, banned) {
			t.Errorf("student profile leaks %q: %s", banned, body)
		}
	}
	if !strings.Contains(body, `"name":"Student"`) {
		t.Errorf("body = %s", body)
	}
}

func TestVerifyPin_WrongPinAndUnknownTokenGiveTheSameResponse(t *testing.T) {
	e := newAuthEnv(t)
	cid := e.seedCounselor("a@example.test").ID
	e.seedStudent(cid, "tok-1", "1234")

	wrong := e.call(http.MethodPost, "/s/tok-1/verify-pin", pinBody("0000"))
	unknown := e.call(http.MethodPost, "/s/not-a-token/verify-pin", pinBody("0000"))

	if wrong.Code != http.StatusUnauthorized || wrong.Body.String() != unknown.Body.String() || unknown.Code != http.StatusUnauthorized {
		t.Fatalf("responses differ: %d %s vs %d %s", wrong.Code, wrong.Body, unknown.Code, unknown.Body)
	}
	if !strings.Contains(wrong.Body.String(), `"code":"invalid_credentials"`) {
		t.Errorf("body = %s", wrong.Body.String())
	}
}

func TestVerifyPin_MalformedPinIs400AndDoesNotConsumeAnAttempt(t *testing.T) {
	e := newAuthEnv(t)
	cid := e.seedCounselor("a@example.test").ID
	e.seedStudent(cid, "tok-1", "1234")

	for _, body := range []any{pinBody("12"), pinBody("12345"), pinBody("abcd"), map[string]string{}} {
		rec := e.call(http.MethodPost, "/s/tok-1/verify-pin", body)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"code":"validation_failed"`) {
			t.Errorf("%v: %d %s", body, rec.Code, rec.Body.String())
		}
	}
	var n int
	e.pool.QueryRow(t.Context(), `SELECT failed_pin_attempts FROM students`).Scan(&n)
	if n != 0 {
		t.Errorf("failed_pin_attempts = %d, want 0", n)
	}
}

func TestVerifyPin_LockoutIsPerStudentNotPerIP(t *testing.T) {
	e := newAuthEnv(t)
	cid := e.seedCounselor("a@example.test").ID
	e.seedStudent(cid, "tok-1", "1234")

	for i := 1; i <= 5; i++ { // five different IPs
		rec := e.call(http.MethodPost, "/s/tok-1/verify-pin", pinBody("0000"), fromIP(fmt.Sprintf("198.51.100.%d", i)))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d", i, rec.Code)
		}
	}
	rec := e.call(http.MethodPost, "/s/tok-1/verify-pin", pinBody("1234"), fromIP("203.0.113.77")) // right PIN, new IP
	if rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), `"code":"pin_locked"`) {
		t.Fatalf("locked: %d %s", rec.Code, rec.Body.String())
	}
	if secs, err := strconv.Atoi(rec.Header().Get("Retry-After")); err != nil || secs < 890 || secs > 900 {
		t.Errorf("Retry-After = %q, want about 900", rec.Header().Get("Retry-After"))
	}
	if cookieFrom(rec, "st_session") != nil {
		t.Error("a locked student must not receive a session")
	}
}

func TestVerifyPin_RateLimitPerAccessTokenIgnoresIPAndForwardedFor(t *testing.T) {
	e := newAuthEnv(t)
	for i := 1; i <= 10; i++ {
		rec := e.call(http.MethodPost, "/s/some-token/verify-pin", pinBody("0000"),
			fromIP(fmt.Sprintf("198.51.100.%d", i)), withHeader("X-Forwarded-For", fmt.Sprintf("10.0.0.%d", i)))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d", i, rec.Code)
		}
	}
	rec := e.call(http.MethodPost, "/s/some-token/verify-pin", pinBody("0000"), fromIP("203.0.113.1"))
	if rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), `"code":"rate_limited"`) {
		t.Fatalf("11th attempt: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.call(http.MethodPost, "/s/other-token/verify-pin", pinBody("0000")); rec.Code != http.StatusUnauthorized {
		t.Errorf("another token must be unaffected: %d", rec.Code)
	}
	e.clock.Advance(61 * time.Second)
	if rec := e.call(http.MethodPost, "/s/some-token/verify-pin", pinBody("0000")); rec.Code != http.StatusUnauthorized {
		t.Errorf("after the window: %d", rec.Code)
	}
}

func TestVerifyPin_DoesNotLogTokenOrPin(t *testing.T) {
	e := newAuthEnv(t)
	cid := e.seedCounselor("a@example.test").ID
	e.seedStudent(cid, "SECRET-ACCESS-TOKEN", "4821")
	e.call(http.MethodPost, "/s/SECRET-ACCESS-TOKEN/verify-pin", pinBody("4821"))
	e.call(http.MethodPost, "/s/SECRET-ACCESS-TOKEN/verify-pin", pinBody("0000"))
	if out := e.logs.String(); strings.Contains(out, "SECRET-ACCESS-TOKEN") || strings.Contains(out, "4821") ||
		!strings.Contains(out, `"route":"/s/:access_token/verify-pin"`) {
		t.Fatalf("unexpected log: %s", out)
	}
}

func TestStudentLogout_RevokesSessionAndCoexistsWithVerifyRoute(t *testing.T) {
	e := newAuthEnv(t)
	cid := e.seedCounselor("a@example.test").ID
	e.seedStudent(cid, "tok-1", "1234")
	c := cookieFrom(e.call(http.MethodPost, "/s/tok-1/verify-pin", pinBody("1234")), "st_session")

	rec := e.call(http.MethodPost, "/s/logout", nil, withCookie("st_session", c.Value))

	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout: %d", rec.Code)
	}
	if cleared := cookieFrom(rec, "st_session"); cleared == nil || cleared.MaxAge >= 0 {
		t.Errorf("cookie should be cleared: %+v", cleared)
	}
	if me := e.call(http.MethodGet, "/api/v1/s/me", nil, withCookie("st_session", c.Value)); me.Code != http.StatusUnauthorized {
		t.Errorf("session still valid: %d", me.Code)
	}
}

func TestStudentAndCounselorSessionsAreNotInterchangeable(t *testing.T) {
	e := newAuthEnv(t)
	cid := e.seedCounselor("a@example.test").ID
	e.seedStudent(cid, "tok-1", "1234")
	counselorToken := e.loginCounselor("a@example.test")
	studentToken := cookieFrom(e.call(http.MethodPost, "/s/tok-1/verify-pin", pinBody("1234")), "st_session").Value

	if rec := e.call(http.MethodGet, "/api/v1/s/me", nil, withCookie("cs_session", counselorToken)); rec.Code != http.StatusUnauthorized {
		t.Errorf("counselor cookie on student route: %d", rec.Code)
	}
	if rec := e.call(http.MethodGet, "/api/v1/s/me", nil, withCookie("st_session", counselorToken)); rec.Code != http.StatusUnauthorized {
		t.Errorf("counselor token in the student cookie: %d", rec.Code)
	}
	if rec := e.call(http.MethodGet, "/api/v1/auth/me", nil, withCookie("st_session", studentToken)); rec.Code != http.StatusUnauthorized {
		t.Errorf("student cookie on counselor route: %d", rec.Code)
	}
	if rec := e.call(http.MethodGet, "/api/v1/auth/me", nil, withCookie("cs_session", studentToken)); rec.Code != http.StatusUnauthorized {
		t.Errorf("student token in the counselor cookie: %d", rec.Code)
	}
}

func TestStudentMe_RequiresSessionAndArchivedStudentsLoseAccess(t *testing.T) {
	e := newAuthEnv(t)
	cid := e.seedCounselor("a@example.test").ID
	e.seedStudent(cid, "tok-1", "1234")
	if rec := e.call(http.MethodGet, "/api/v1/s/me", nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("no cookie: %d", rec.Code)
	}
	token := cookieFrom(e.call(http.MethodPost, "/s/tok-1/verify-pin", pinBody("1234")), "st_session").Value
	e.pool.Exec(t.Context(), `UPDATE students SET is_archived = true`)
	if rec := e.call(http.MethodGet, "/api/v1/s/me", nil, withCookie("st_session", token)); rec.Code != http.StatusUnauthorized {
		t.Errorf("archived student: %d", rec.Code)
	}
	if rec := e.call(http.MethodPost, "/s/tok-1/verify-pin", pinBody("1234"), fromIP("203.0.113.5")); rec.Code != http.StatusUnauthorized {
		t.Errorf("archived student verify-pin: %d", rec.Code)
	}
}
```

- [ ] **Step 2: Write the failing credentials tests**

Create `backend/internal/httpapi/student_credentials_test.go`:

```go
package httpapi_test

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
)

func TestSetPin_GeneratedPinIsReturnedOnceAndWorks(t *testing.T) {
	e := newAuthEnv(t)
	cid := e.seedCounselor("a@example.test").ID
	sid := e.seedStudent(cid, "tok-1", "1234")
	cookie := e.loginCounselor("a@example.test")
	oldSession := cookieFrom(e.call(http.MethodPost, "/s/tok-1/verify-pin", pinBody("1234")), "st_session").Value

	rec := e.call(http.MethodPost, "/api/v1/students/"+itoa(sid)+"/pin", map[string]string{}, withCookie("cs_session", cookie))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
	}
	out := decodeJSON[struct {
		Pin       string `json:"pin"`
		Generated bool   `json:"generated"`
	}](t, rec)
	if !out.Generated || !regexp.MustCompile(`^[0-9]{4}$`).MatchString(out.Pin) {
		t.Fatalf("response = %+v", out)
	}
	if me := e.call(http.MethodGet, "/api/v1/s/me", nil, withCookie("st_session", oldSession)); me.Code != http.StatusUnauthorized {
		t.Errorf("existing student session must be revoked: %d", me.Code)
	}
	if v := e.call(http.MethodPost, "/s/tok-1/verify-pin", pinBody(out.Pin)); v.Code != http.StatusNoContent {
		t.Errorf("new pin should work: %d %s", v.Code, v.Body.String())
	}
}

func TestSetPin_SuppliedPinAndEmptyBodyAndValidation(t *testing.T) {
	e := newAuthEnv(t)
	cid := e.seedCounselor("a@example.test").ID
	sid := e.seedStudent(cid, "tok-1", "1234")
	cookie := e.loginCounselor("a@example.test")
	url := "/api/v1/students/" + itoa(sid) + "/pin"

	rec := e.call(http.MethodPost, url, map[string]string{"pin": "4321"}, withCookie("cs_session", cookie))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "4321") || !strings.Contains(rec.Body.String(), `"generated":false`) {
		t.Fatalf("supplied pin: %d %s", rec.Code, rec.Body.String())
	}
	if v := e.call(http.MethodPost, "/s/tok-1/verify-pin", pinBody("4321")); v.Code != http.StatusNoContent {
		t.Errorf("supplied pin should work: %d", v.Code)
	}
	if rec := e.call(http.MethodPost, url, map[string]string{"pin": "12a4"}, withCookie("cs_session", cookie)); rec.Code != http.StatusBadRequest {
		t.Errorf("invalid pin: %d", rec.Code)
	}
	if rec := e.call(http.MethodPost, url, nil, withCookie("cs_session", cookie)); rec.Code != http.StatusOK { // no body = generate
		t.Errorf("empty body: %d %s", rec.Code, rec.Body.String())
	}
}

func TestSetPin_ClearsLock(t *testing.T) {
	e := newAuthEnv(t)
	cid := e.seedCounselor("a@example.test").ID
	sid := e.seedStudent(cid, "tok-1", "1234")
	cookie := e.loginCounselor("a@example.test")
	e.pool.Exec(t.Context(), `UPDATE students SET failed_pin_attempts = 5, pin_locked_until = now() + interval '10 minutes'`)

	e.call(http.MethodPost, "/api/v1/students/"+itoa(sid)+"/pin", map[string]string{"pin": "4321"}, withCookie("cs_session", cookie))

	if v := e.call(http.MethodPost, "/s/tok-1/verify-pin", pinBody("4321")); v.Code != http.StatusNoContent {
		t.Fatalf("unlocked student should sign in: %d %s", v.Code, v.Body.String())
	}
}

func TestStudentCredentialEndpoints_OtherCounselorsStudentIs404AndUntouched(t *testing.T) {
	e := newAuthEnv(t)
	owner := e.seedCounselor("owner@example.test").ID
	e.seedCounselor("intruder@example.test")
	sid := e.seedStudent(owner, "tok-1", "1234")
	intruder := e.loginCounselor("intruder@example.test")

	for _, path := range []string{"/pin", "/regenerate-token"} {
		rec := e.call(http.MethodPost, "/api/v1/students/"+itoa(sid)+path, map[string]string{"pin": "9999"}, withCookie("cs_session", intruder))
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"code":"not_found"`) {
			t.Errorf("%s: %d %s (want 404, never 403)", path, rec.Code, rec.Body.String())
		}
	}
	if v := e.call(http.MethodPost, "/s/tok-1/verify-pin", pinBody("1234")); v.Code != http.StatusNoContent {
		t.Fatalf("owner's pin and link must be unchanged: %d", v.Code)
	}
}

func TestStudentCredentialEndpoints_UnauthenticatedMissingAndMalformedIDs(t *testing.T) {
	e := newAuthEnv(t)
	e.seedCounselor("a@example.test")
	cookie := e.loginCounselor("a@example.test")

	if rec := e.call(http.MethodPost, "/api/v1/students/1/pin", map[string]string{}); rec.Code != http.StatusUnauthorized {
		t.Errorf("unauthenticated: %d", rec.Code)
	}
	for _, id := range []string{"999999", "abc", "0", "-5"} {
		for _, path := range []string{"/pin", "/regenerate-token"} {
			rec := e.call(http.MethodPost, "/api/v1/students/"+id+path, map[string]string{}, withCookie("cs_session", cookie))
			if rec.Code != http.StatusNotFound {
				t.Errorf("id %q %s: %d", id, path, rec.Code)
			}
		}
	}
}

func TestRegenerateToken_ReplacesLinkAndRevokesSessions(t *testing.T) {
	e := newAuthEnv(t)
	cid := e.seedCounselor("a@example.test").ID
	sid := e.seedStudent(cid, "tok-1", "1234")
	cookie := e.loginCounselor("a@example.test")
	session := cookieFrom(e.call(http.MethodPost, "/s/tok-1/verify-pin", pinBody("1234")), "st_session").Value

	rec := e.call(http.MethodPost, "/api/v1/students/"+itoa(sid)+"/regenerate-token", nil, withCookie("cs_session", cookie))

	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	newToken := decodeJSON[struct {
		AccessToken string `json:"access_token"`
	}](t, rec).AccessToken
	if len(newToken) != 43 || newToken == "tok-1" {
		t.Fatalf("access_token = %q", newToken)
	}
	if me := e.call(http.MethodGet, "/api/v1/s/me", nil, withCookie("st_session", session)); me.Code != http.StatusUnauthorized {
		t.Errorf("student sessions must be revoked: %d", me.Code)
	}
	if v := e.call(http.MethodPost, "/s/tok-1/verify-pin", pinBody("1234")); v.Code != http.StatusUnauthorized {
		t.Errorf("old link must stop working: %d", v.Code)
	}
	if v := e.call(http.MethodPost, "/s/"+newToken+"/verify-pin", pinBody("1234")); v.Code != http.StatusNoContent {
		t.Errorf("new link must work: %d", v.Code)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
```

Add `"strconv"` to that file's import block (alongside `net/http`, `regexp`, `strings`, `testing`).

- [ ] **Step 3: Run to verify failure**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/httpapi/ -count=1`
Expected: FAIL (404 for the new routes / compile errors until routes exist).

- [ ] **Step 4: Implement the student handlers**

Create `backend/internal/httpapi/student_auth.go`:

```go
package httpapi

import (
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"konkoor/internal/auth"
)

const studentKey = "student"

type verifyPinRequest struct {
	Pin string `json:"pin"`
}

// verifyPin implements POST /s/:access_token/verify-pin (spec §7-2/§7-3).
func (a *authAPI) verifyPin(c *gin.Context) {
	var req verifyPinRequest
	if err := c.ShouldBindJSON(&req); err != nil || !auth.ValidPin(req.Pin) {
		ValidationFailed(c, map[string]string{"pin": "must_be_4_digits"})
		return
	}
	token, err := a.svc.VerifyStudentPin(c.Request.Context(), c.Param("access_token"), req.Pin)
	var locked *auth.PinLockedError
	switch {
	case errors.As(err, &locked):
		PinLocked(c, time.Until(locked.Until))
	case errors.Is(err, auth.ErrInvalidCredentials):
		WriteError(c, http.StatusUnauthorized, "invalid_credentials", "پین یا لینک نامعتبر است", nil)
	case err != nil:
		internalError(c, a.logger, err)
	default:
		setSessionCookie(c, StudentCookie, token, a.secure)
		c.Status(http.StatusNoContent)
	}
}

// studentLogout implements POST /s/logout: idempotent, always clears the cookie.
func (a *authAPI) studentLogout(c *gin.Context) {
	if token, err := c.Cookie(StudentCookie); err == nil && token != "" {
		if err := a.svc.LogoutStudent(c.Request.Context(), token); err != nil {
			internalError(c, a.logger, err)
			return
		}
	}
	clearSessionCookie(c, StudentCookie, a.secure)
	c.Status(http.StatusNoContent)
}

// studentMe implements GET /api/v1/s/me: the student's own profile, no counselor data.
func (a *authAPI) studentMe(c *gin.Context) {
	st := StudentFrom(c)
	c.JSON(http.StatusOK, gin.H{"name": st.Name, "track": st.Track, "grade": st.Grade})
}

// RequireStudent authenticates the st_session cookie and applies the per-session limit.
// Handlers must use StudentFrom(c).ID and never an id supplied by the client (spec §3-4).
func RequireStudent(svc *auth.Service, l *Limits, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, err := c.Cookie(StudentCookie)
		if err != nil || token == "" {
			Unauthenticated(c)
			return
		}
		st, err := svc.StudentBySession(c.Request.Context(), token)
		if errors.Is(err, auth.ErrNoSession) {
			Unauthenticated(c)
			return
		}
		if err != nil {
			internalError(c, logger, err)
			return
		}
		if ok, retry := l.Session.Allow("s:" + hex.EncodeToString(auth.HashToken(token))); !ok {
			RateLimited(c, retry)
			return
		}
		c.Set(studentKey, st)
		c.Next()
	}
}

// StudentFrom returns the authenticated student; only valid behind RequireStudent.
func StudentFrom(c *gin.Context) auth.Student {
	v, _ := c.Get(studentKey)
	st, _ := v.(auth.Student)
	return st
}
```

Create `backend/internal/httpapi/student_credentials.go`:

```go
package httpapi

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"konkoor/internal/auth"
)

// studentID parses :id; a malformed or non-positive id is simply a resource that does not exist.
func studentID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		NotFound(c)
		return 0, false
	}
	return id, true
}

type setPinRequest struct {
	Pin string `json:"pin"`
}

// setPin implements POST /api/v1/students/:id/pin: { pin } sets it, {} (or no body) generates one.
// The generated PIN is returned exactly once.
func (a *authAPI) setPin(c *gin.Context) {
	id, ok := studentID(c)
	if !ok {
		return
	}
	var req setPinRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		ValidationFailed(c, map[string]string{"body": "invalid_json"})
		return
	}
	generated, err := a.svc.SetStudentPin(c.Request.Context(), CounselorFrom(c).ID, id, req.Pin)
	switch {
	case errors.Is(err, auth.ErrNotFound):
		NotFound(c)
	case errors.Is(err, auth.ErrInvalidInput):
		ValidationFailed(c, map[string]string{"pin": "must_be_4_digits"})
	case err != nil:
		internalError(c, a.logger, err)
	case generated != "":
		c.JSON(http.StatusOK, gin.H{"generated": true, "pin": generated})
	default:
		c.JSON(http.StatusOK, gin.H{"generated": false})
	}
}

// regenerateToken implements POST /api/v1/students/:id/regenerate-token (spec §7-2.4).
func (a *authAPI) regenerateToken(c *gin.Context) {
	id, ok := studentID(c)
	if !ok {
		return
	}
	token, err := a.svc.RegenerateStudentToken(c.Request.Context(), CounselorFrom(c).ID, id)
	switch {
	case errors.Is(err, auth.ErrNotFound):
		NotFound(c)
	case err != nil:
		internalError(c, a.logger, err)
	default:
		c.JSON(http.StatusOK, gin.H{"access_token": token})
	}
}
```

Replace `registerAuthRoutes` in `backend/internal/httpapi/auth_routes.go` with a version taking the engine too:

```go
package httpapi

import "github.com/gin-gonic/gin"

// registerAuthRoutes wires the spec §10 authentication endpoints. It is only called when
// Deps.Auth is set, so health-only routers (and their tests) need no database.
func registerAuthRoutes(r *gin.Engine, v1 *gin.RouterGroup, d Deps, limits *Limits) {
	api := &authAPI{logger: d.Logger, svc: d.Auth, limits: limits, secure: d.CookieSecure}
	requireCounselor := RequireCounselor(d.Auth, limits, d.Logger)
	requireStudent := RequireStudent(d.Auth, limits, d.Logger)

	// Counselor session.
	authGroup := v1.Group("/auth", NoStore())
	authGroup.POST("/login", RateLimitBy(limits.LoginIP, func(c *gin.Context) string { return c.ClientIP() }), api.login)
	authGroup.POST("/logout", api.logout)
	authGroup.GET("/me", requireCounselor, api.me)

	// Counselor-managed student credentials (more /students routes arrive in Phase 4).
	students := v1.Group("/students", NoStore(), requireCounselor)
	students.POST("/:id/pin", api.setPin)
	students.POST("/:id/regenerate-token", api.regenerateToken)

	// Student session. /s/... stays outside /api/v1 (spec §3-3). The verify-pin limiter is keyed
	// by access_token only (never by IP, spec §7-3); the key is truncated to bound memory.
	s := r.Group("/s", NoStore())
	s.POST("/logout", api.studentLogout)
	s.POST("/:access_token/verify-pin",
		RateLimitBy(limits.VerifyPin, func(c *gin.Context) string { return "pin:" + truncate(c.Param("access_token"), 64) }),
		api.verifyPin)
	v1.GET("/s/me", NoStore(), requireStudent, api.studentMe)
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
```

and update the call in `router.go` to `registerAuthRoutes(r, v1, d, limits)`.

- [ ] **Step 5: Run tests**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/httpapi/ -count=1`
Expected: PASS. If Gin reports a route conflict between `/s/logout` and `/s/:access_token/verify-pin`, it is a Gin version issue: Gin 1.12 supports a static segment next to a wildcard; do not rename the spec routes, fix the registration instead.

- [ ] **Step 6: Commit**

```bash
git add backend/internal/httpapi
git commit -m "feat(http): add student PIN sign-in, student session routes and counselor PIN/token management"
```

---

### Task 8: server wiring, create-counselor command, docs and final verification

**Files:**
- Create: `backend/cmd/server/counselor_cmd.go`
- Create: `backend/cmd/server/counselor_cmd_test.go`
- Modify: `backend/cmd/server/main.go`
- Modify: `README.md`

- [ ] **Step 1: Write the failing command test**

Create `backend/cmd/server/counselor_cmd_test.go`:

```go
package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"konkoor/internal/auth"
	"konkoor/internal/testdb"
)

func TestRunCreateCounselor(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	svc, err := auth.New(pool, auth.Options{BcryptCost: bcrypt.MinCost})
	if err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	err = runCreateCounselor(ctx, svc, []string{"Boss@Example.test", "Mina"}, strings.NewReader("correct horse battery\r\n"), &out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "boss@example.test") || strings.Contains(out.String(), "correct horse") {
		t.Errorf("output = %q (must show the email, never the password)", out.String())
	}
	if _, _, err := svc.LoginCounselor(ctx, "boss@example.test", "correct horse battery"); err != nil {
		t.Errorf("the created account must be able to log in: %v", err)
	}

	for name, tc := range map[string]struct {
		args  []string
		stdin string
	}{
		"missing name":   {[]string{"x@example.test"}, "correct horse battery\n"},
		"empty password": {[]string{"x@example.test", "X"}, "\n"},
		"short password": {[]string{"x@example.test", "X"}, "short\n"},
		"no stdin":       {[]string{"x@example.test", "X"}, ""},
	} {
		if err := runCreateCounselor(ctx, svc, tc.args, strings.NewReader(tc.stdin), &out); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./cmd/server/ -count=1`
Expected: FAIL (`runCreateCounselor` undefined).

- [ ] **Step 3: Implement the command**

Create `backend/cmd/server/counselor_cmd.go`:

```go
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"konkoor/internal/auth"
	"konkoor/internal/config"
	"konkoor/internal/database"
)

// createCounselorCmd is `server create-counselor <email> <name>` with the password on stdin
// (never an argument or environment variable, so it cannot leak through `ps` or the compose file).
// The spec has no public signup (§7-1.3); this is how the single counselor account is created.
func createCounselorCmd(args []string) int {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		logger.Error("load config", slog.String("error", err.Error()))
		return 1
	}
	ctx := context.Background()
	pool, err := database.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("connect", slog.String("error", err.Error()))
		return 1
	}
	defer pool.Close()
	svc, err := auth.New(pool, auth.Options{})
	if err != nil {
		logger.Error("auth service", slog.String("error", err.Error()))
		return 1
	}
	if err := runCreateCounselor(ctx, svc, args, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	return 0
}

func runCreateCounselor(ctx context.Context, svc *auth.Service, args []string, stdin io.Reader, stdout io.Writer) error {
	if len(args) != 2 {
		return errors.New("usage: server create-counselor <email> <name>   (password on stdin)")
	}
	line, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && !(errors.Is(err, io.EOF) && line != "") {
		return errors.New("read the password from stdin")
	}
	password := strings.TrimRight(line, "\r\n")
	c, err := svc.CreateCounselor(ctx, args[0], args[1], password)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "created counselor id=%d email=%s\n", c.ID, c.Email)
	return nil
}
```

- [ ] **Step 4: Wire `main.go`**

In `backend/cmd/server/main.go`: add import `"konkoor/internal/auth"`; add right after the `healthcheck` branch in `main()`:

```go
	if len(os.Args) > 1 && os.Args[1] == "create-counselor" {
		os.Exit(createCounselorCmd(os.Args[2:]))
	}
```

In `run`, after `defer pool.Close()` add:

```go
	authSvc, err := auth.New(pool, auth.Options{})
	if err != nil {
		return err
	}
	// Expired sessions are deleted hourly (indexes: migration 00007).
	go authSvc.RunPurgeLoop(ctx, logger, time.Hour)
```

and replace the `Handler:` line with:

```go
		Handler: httpapi.NewRouter(httpapi.Deps{
			Logger:         logger,
			DB:             pool,
			Auth:           authSvc,
			CookieSecure:   cfg.SessionCookieSecure,
			TrustedProxies: cfg.TrustedProxies,
			AllowedOrigins: cfg.AllowedOrigins,
		}),
```

- [ ] **Step 5: Document in the README**

In `README.md`: change "`backend/db/migrations/00002`..`00006`" to "`00002`..`00007`", and add this section before "## Production-like stack":

```markdown
## Authentication and access security

- **Create the counselor account** (there is no signup form). The password is read from stdin so it never appears in `ps` or a compose file:

  ```bash
  printf '%s\n' 'a-long-password' | docker compose -f docker-compose.dev.yml run --rm -T backend \
    go run ./cmd/server create-counselor you@example.com "Your Name"
  # prod-like stack: ... docker compose exec -T backend /server create-counselor you@example.com "Your Name"
  ```

- **Sessions:** opaque 32-byte tokens in `HttpOnly; SameSite=Lax; Path=/` cookies (`cs_session` counselor, `st_session` student, 30 days; `Secure` follows `SESSION_COOKIE_SECURE`). Only the SHA-256 of a token is stored; logout deletes the row. Expired rows are purged hourly.
- **CSRF:** every request other than GET/HEAD/OPTIONS must carry an `Origin` header that matches the request host or `ALLOWED_ORIGINS`. Browsers do this automatically; scripts using curl must add `-H 'Origin: http://localhost:8080'`.
- **Client IP:** the backend trusts `X-Forwarded-For` only from `TRUSTED_PROXIES` (default: nobody). Set it to the nginx container's network range, or per-IP rate limits can be spoofed.
- **Student PIN:** 5 failed attempts lock a student for 15 minutes (stored in `students.failed_pin_attempts` / `pin_locked_until`); a counselor unlocks by setting a new PIN (`POST /api/v1/students/:id/pin`). `verify-pin` is also limited to 10 requests/minute per access token regardless of IP. Regenerating the link (`.../regenerate-token`) or setting a PIN revokes the student's sessions.
- **Rate limits** (spec §7-5) are in-memory and reset when the backend restarts; the PIN lockout is in PostgreSQL and survives restarts.
```

(When pasting, keep the inner ```bash fence; the section is plain markdown in the README.)

- [ ] **Step 6: Full verification**

Run each and confirm the stated result:

```bash
docker compose -f docker-compose.dev.yml run --rm backend go vet ./...
docker compose -f docker-compose.dev.yml run --rm backend go test ./... -count=1
docker compose -f docker-compose.dev.yml run --rm --no-deps backend go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.27.0 generate
docker compose -f docker-compose.dev.yml config -q
git status --short backend/internal/store
git diff --exit-code -- backend/internal/store
```
Expected: vet clean; all packages PASS; `git diff --exit-code` after regenerating exits 0 (the store output is committed and current; untracked new generated files must already be committed — if `git status` lists any, add them).

Optional manual smoke against the running dev stack (`docker compose -f docker-compose.dev.yml up -d`):

```bash
printf '%s\n' 'correct horse battery' | docker compose -f docker-compose.dev.yml run --rm -T backend go run ./cmd/server create-counselor smoke@example.test Smoke
curl -si -X POST http://localhost:8080/api/v1/auth/login -H 'Content-Type: application/json' \
  -H 'Origin: http://localhost:8080' -d '{"email":"smoke@example.test","password":"correct horse battery"}'
# expect: 200 and Set-Cookie: cs_session=...; HttpOnly; SameSite=Lax. Without the Origin header: 403 origin_not_allowed.
```
(Do not use `down -v`; the smoke counselor stays in the dev volume, which is fine.)

- [ ] **Step 7: Commit**

```bash
git add backend/cmd/server README.md
git commit -m "feat(server): wire auth, start session purge, add create-counselor command and document phase 3"
```

---

## Self-review

**Spec coverage (§3-3, §3-4, §7, §10 auth endpoints):**
- Error envelope + 400/401/403/404/429 codes: Task 1 (`origin_not_allowed`), Task 6 (`validation_failed`, `unauthenticated`, `rate_limited`, `Retry-After`), Task 7 (`pin_locked`, `not_found`).
- §3-4 ownership in the query's `WHERE`, 404 for other people's resources, student id only from the session: Task 5 queries (`SetStudentPinForCounselor`, `RegenerateStudentAccessTokenForCounselor`, `DeleteStudentSessionsForCounselor`, `GetStudentBySession`), Task 7 cross-counselor tests, `StudentFrom` contract.
- §7-1 bcrypt 12, SHA-256 token hash, cookie attributes, DELETE = logout, SameSite+Origin CSRF: Tasks 1, 4, 6.
- §7-2 PIN link flow, `st_session`, regenerate-token revokes sessions: Tasks 5, 7.
- §7-3 three layers: lockout (Task 5, concurrency test), per-token IP-independent limit (Task 7), `Referrer-Policy` already exists in nginx (Phase 1; unchanged).
- §7-5 limits: login 5/min/IP and 10/hour/email (Task 6), verify-pin (Task 7), authenticated 120/min/session (Tasks 6, 7). The `generate-next` limit (10/hour/counselor) belongs to Phase 9 and reuses `ratelimit.Limiter`.
- §10 endpoints: `POST /auth/login`, `POST /auth/logout`, `GET /auth/me`, `POST /s/:access_token/verify-pin`, `POST /s/logout`, `GET /api/v1/s/me`, `POST /students/:id/pin`, `POST /students/:id/regenerate-token`. Not in this phase by design: `GET /s/:access_token` HTML (Phase 8), student/subject/plan CRUD (Phase 4), `/s/me/plan` and reports (Phase 5), PIN-lock visibility in the dashboard (Phases 6/7; the data is in `students.pin_locked_until`).
- §11-4 no PIN/password/access_token in logs: tests in Tasks 6 and 7.
- Carry-overs: table near the top; each has a task and a test.

**Placeholder scan:** no TBD/TODO steps; every code step carries its code. The only deliberate "adapt" instruction is Task 4/5 Step 2, which tells the implementer to match sqlc's generated names to the call sites (names are listed explicitly).

**Type consistency:** `auth.Counselor`, `auth.Student`, `auth.Options`, `auth.Service`, `auth.NormalizeEmail`, `auth.NewToken/HashToken/NewAccessToken`, `auth.ValidPin`, `auth.MaxPinAttempts`, `auth.PinLockedError{Until}`, `auth.ErrInvalidCredentials/ErrNoSession/ErrNotFound/ErrInvalidInput/ErrEmailTaken`, service methods `CreateCounselor/LoginCounselor/CounselorBySession/LogoutCounselor/VerifyStudentPin/StudentBySession/LogoutStudent/SetStudentPin/RegenerateStudentToken/PurgeExpiredSessions/RunPurgeLoop`; httpapi `Deps{Logger, DB, TrustedProxies, AllowedOrigins, Auth, Limits, CookieSecure}`, `NewLimits`, `Limits{LoginIP, LoginEmail, VerifyPin, Session}`, `CounselorCookie/StudentCookie`, `RequireCounselor/RequireStudent`, `CounselorFrom/StudentFrom`, `registerAuthRoutes(r, v1, d, limits)` (Task 6 introduces it as `(v1, d, limits)` and Task 7 replaces it with the `(r, v1, d, limits)` form together with the call in `NewRouter`).
