# Phase 1 — Project Foundation Implementation Plan

> phased-delivery: stage=phase-plan phase=1 roadmap=docs/superpowers/plans/2026-10-07-exam-counselor-assistant-roadmap.md planning_baseline=2d8915ed93666bfa77200644cf63ab89800d1c7b status=complete

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A containerized development environment runs the Go backend, PostgreSQL, and a Vite/React frontend shell end to end, with a `/api/v1/healthz` check, versioned-migration plumbing, and automated test tooling (backend, frontend, CI) in place.

**Architecture:** Monorepo with `backend/` (Go + Gin, pgx, sqlc, goose-with-embedded-migrations run at startup), `frontend/` (Vite + React + TypeScript SPA, RTL/Persian shell), and `nginx/` (production image that serves the built SPA and reverse-proxies `/api/v1/*` and `/s/*`). Two compose files: `docker-compose.dev.yml` (air hot-reload + `vite dev`, no Go/Node needed on the host) and `docker-compose.yml` (postgres + distroless backend + nginx). Phase 1 deliberately creates **no domain schema** (Phase 2), no auth (Phase 3), no TLS/backups (Phase 10).

**Tech Stack:** Go 1.25, Gin, pgx v5, pressly/goose v3 (`goose.NewProvider` + `embed`), sqlc (pgx/v5), PostgreSQL 16 + `btree_gist`, Vite, React, TypeScript, Vitest + Testing Library, `@fontsource/vazirmatn`, nginx:alpine, Docker Compose, GitHub Actions.

**Spec sections used:** §3-1 (timezone, RTL, Vazirmatn self-hosted), §3-3 (error envelope, `/api/v1`), §4 (stack, Vite decision, Docker), §10 (`GET /healthz`), §11-1 (env vars), §11-2 (migrations), §11-4 (logging rules), §11-5 (testing levels).

## Conventions for every task

- The host needs **only Docker** (Compose v2) and git. Never run `go` or `npm` on the host; run them through compose as shown.
- Shorthand used below: `DC` means `docker compose -f docker-compose.dev.yml`. Commands are written out in full so tasks can be read independently.
- Commands work in Git Bash or PowerShell. In Git Bash, if a command contains an absolute container path, prefix it with `MSYS_NO_PATHCONV=1`.
- The repo has no commits yet; Task 1 makes the first one (branch `master` is fine, do not rename it).
- If `go get` raises the `go` directive in `go.mod` above `1.25`, pin that dependency to an earlier version instead (`go get pkg@vX.Y.Z`); the spec fixes the toolchain at Go 1.25.

## File Structure

```text
.gitattributes                    LF line endings (shell scripts run in Linux containers)
.gitignore
.env.example                      all env vars from spec §11-1 plus compose/test vars (fake values)
README.md                         how to run, test, migrate
docker-compose.dev.yml            postgres + backend (air) + frontend (vite dev)
docker-compose.yml                postgres + backend (distroless) + nginx (prod-like)
.dockerignore                     root-context ignore (nginx image build)
.github/workflows/ci.yml          backend tests, frontend tests, compose smoke
scripts/smoke.sh                  curl smoke test against nginx
nginx/Dockerfile                  node build stage -> nginx:alpine
nginx/nginx.conf                  routing, 120s plan timeout, Referrer-Policy on /s/
nginx/proxy.conf                  shared proxy_set_header snippet
backend/
  Dockerfile                      golang:1.25 build -> distroless/static
  Dockerfile.dev                  golang:1.25 + air
  .air.toml  .dockerignore  sqlc.yaml  go.mod  go.sum
  cmd/server/main.go              wiring, graceful shutdown, `healthcheck` subcommand
  db/embed.go                     //go:embed migrations
  db/migrations/00001_enable_extensions.sql
  db/queries/health.sql           sqlc query: Ping
  internal/config/config.go (+_test)       env parsing/validation (§11-1)
  internal/database/database.go (+_test)   NewPool, Migrate
  internal/testdb/testdb.go                per-test throwaway Postgres database
  internal/store/                          sqlc-generated (committed)
  internal/httpapi/errors.go middleware.go health.go router.go (+tests)
frontend/
  package.json tsconfig.json vite.config.ts index.html Dockerfile.dev .dockerignore
  src/main.tsx App.tsx styles.css setupTests.ts vite-env.d.ts
  src/api/health.ts  src/components/HealthStatus.tsx
  src/App.test.tsx  src/index-html.test.ts
```

---

### Task 1: repo scaffold + dev compose environment (postgres, backend container, Go module)

**Files:**
- Create: `.gitattributes`, `.gitignore`, `.env.example`, `docker-compose.dev.yml`
- Create: `backend/Dockerfile.dev`, `backend/.air.toml`, `backend/.dockerignore`
- Create (generated): `backend/go.mod`

- [ ] **Step 1: Write repo-level files**

`.gitattributes`:
```text
* text=auto eol=lf
```

`.gitignore`:
```text
.env
backend/tmp/
frontend/node_modules/
frontend/dist/
*.log
```

`.env.example` (fake values only; spec §11-1 plus compose variables):
```dotenv
# --- Postgres container ---
POSTGRES_USER=app
POSTGRES_PASSWORD=dev_only_change_me
POSTGRES_DB=konkoor

# --- Backend (spec §11-1) ---
HTTP_ADDR=:8080
DATABASE_URL=postgres://app:dev_only_change_me@postgres:5432/konkoor?sslmode=disable
SESSION_COOKIE_SECURE=false
AI_BASE_URL=https://api.openai.com/v1
AI_API_KEY=
AI_MODEL=gpt-4.1-mini
AI_TIMEOUT_SECONDS=90
APP_TIMEZONE=Asia/Tehran
REPORT_BACKFILL_DAYS=7
TREND_MIN_ATTEMPTED=20
TREND_DELTA_THRESHOLD=10

# --- Tests only (dev/CI; remove from production .env) ---
# Admin connection used by internal/testdb to CREATE/DROP throwaway databases.
TEST_DATABASE_URL=postgres://app:dev_only_change_me@postgres:5432/konkoor?sslmode=disable
```

`backend/.dockerignore`:
```text
tmp
*.test
```

`backend/.air.toml` (polling because bind mounts on Windows do not emit inotify events; `sql` included because migrations are embedded):
```toml
root = "."
tmp_dir = "tmp"

[build]
  cmd = "go build -o ./tmp/server ./cmd/server"
  bin = "./tmp/server"
  include_ext = ["go", "sql"]
  exclude_dir = ["tmp"]
  poll = true
  poll_interval = 500
  delay = 500
```

`backend/Dockerfile.dev`:
```dockerfile
FROM golang:1.25
RUN go install github.com/air-verse/air@latest
WORKDIR /app
CMD ["air", "-c", ".air.toml"]
```

`docker-compose.dev.yml` (frontend service is added in Task 5):
```yaml
services:
  postgres:
    image: postgres:16-alpine
    environment:
      POSTGRES_USER: ${POSTGRES_USER}
      POSTGRES_PASSWORD: ${POSTGRES_PASSWORD}
      POSTGRES_DB: ${POSTGRES_DB}
    ports:
      - "127.0.0.1:5432:5432"
    volumes:
      - pgdata_dev:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U $${POSTGRES_USER} -d $${POSTGRES_DB}"]
      interval: 3s
      timeout: 3s
      retries: 20

  backend:
    build:
      context: ./backend
      dockerfile: Dockerfile.dev
    env_file: .env
    ports:
      - "127.0.0.1:8080:8080"
    volumes:
      - ./backend:/app
      - gomod_cache:/go/pkg/mod
      - gobuild_cache:/root/.cache/go-build
    depends_on:
      postgres:
        condition: service_healthy

volumes:
  pgdata_dev:
  gomod_cache:
  gobuild_cache:
```

- [ ] **Step 2: Create `.env` and validate compose**

Run:
```bash
cp .env.example .env
docker compose -f docker-compose.dev.yml config -q
```
Expected: no output, exit code 0.

- [ ] **Step 3: Build the backend dev image and create the Go module**

Run:
```bash
docker compose -f docker-compose.dev.yml build backend
docker compose -f docker-compose.dev.yml run --rm --no-deps backend go mod init konkoor
docker compose -f docker-compose.dev.yml run --rm --no-deps backend go version
```
Expected: `go: creating new go.mod: module konkoor`, then `go version go1.25.x linux/amd64`. `backend/go.mod` exists on the host.

- [ ] **Step 4: Verify Postgres comes up healthy with `btree_gist` available**

Run:
```bash
docker compose -f docker-compose.dev.yml up -d postgres
docker compose -f docker-compose.dev.yml ps postgres
docker compose -f docker-compose.dev.yml exec postgres psql -U app -d konkoor -c "SELECT name FROM pg_available_extensions WHERE name='btree_gist'"
```
Expected: `ps` shows `healthy`; query returns one row `btree_gist`.

- [ ] **Step 5: Commit (first commit; includes the existing `docs/`)**

```bash
git add .gitattributes .gitignore .env.example docker-compose.dev.yml backend docs
git status --short   # .env must NOT be listed
git commit -m "chore: scaffold repo and dev compose environment"
```

---

### Task 2: configuration loader for spec §11-1 environment variables

**Files:**
- Create: `backend/internal/config/config.go`
- Test: `backend/internal/config/config_test.go`

- [ ] **Step 1: Write the failing tests**

`backend/internal/config/config_test.go`:
```go
package config_test

import (
	"strings"
	"testing"
	"time"

	"konkoor/internal/config"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoad_Defaults(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{"DATABASE_URL": "postgres://x"}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.HTTPAddr != ":8080" {
		t.Errorf("HTTPAddr = %q", cfg.HTTPAddr)
	}
	if !cfg.SessionCookieSecure {
		t.Error("SessionCookieSecure must default to true (secure by default)")
	}
	if cfg.AIBaseURL != "https://api.openai.com/v1" || cfg.AIModel != "gpt-4.1-mini" {
		t.Errorf("AI defaults wrong: %q %q", cfg.AIBaseURL, cfg.AIModel)
	}
	if cfg.AITimeout != 90*time.Second {
		t.Errorf("AITimeout = %v", cfg.AITimeout)
	}
	if cfg.AppTimezone != "Asia/Tehran" || cfg.Location.String() != "Asia/Tehran" {
		t.Errorf("timezone = %q / %v", cfg.AppTimezone, cfg.Location)
	}
	if cfg.ReportBackfillDays != 7 || cfg.TrendMinAttempted != 20 || cfg.TrendDeltaThreshold != 10 {
		t.Errorf("numeric defaults wrong: %+v", cfg)
	}
}

func TestLoad_Overrides(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{
		"DATABASE_URL":          "postgres://x",
		"HTTP_ADDR":             ":9999",
		"SESSION_COOKIE_SECURE": "false",
		"AI_TIMEOUT_SECONDS":    "30",
		"REPORT_BACKFILL_DAYS":  "3",
		"TREND_MIN_ATTEMPTED":   "5",
		"TREND_DELTA_THRESHOLD": "15",
		"AI_API_KEY":            "k",
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.HTTPAddr != ":9999" || cfg.SessionCookieSecure || cfg.AITimeout != 30*time.Second ||
		cfg.ReportBackfillDays != 3 || cfg.TrendMinAttempted != 5 || cfg.TrendDeltaThreshold != 15 ||
		cfg.AIAPIKey != "k" {
		t.Errorf("overrides not applied: %+v", cfg)
	}
}

func TestLoad_DatabaseURLRequired(t *testing.T) {
	_, err := config.Load(env(map[string]string{}))
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("want DATABASE_URL error, got %v", err)
	}
}

func TestLoad_RejectsNonTehranTimezone(t *testing.T) {
	_, err := config.Load(env(map[string]string{"DATABASE_URL": "x", "APP_TIMEZONE": "UTC"}))
	if err == nil || !strings.Contains(err.Error(), "APP_TIMEZONE") {
		t.Fatalf("want APP_TIMEZONE error, got %v", err)
	}
}

func TestLoad_ReportsEveryInvalidValue(t *testing.T) {
	_, err := config.Load(env(map[string]string{
		"DATABASE_URL":          "x",
		"REPORT_BACKFILL_DAYS":  "abc",
		"SESSION_COOKIE_SECURE": "maybe",
		"AI_TIMEOUT_SECONDS":    "0",
	}))
	if err == nil {
		t.Fatal("expected error")
	}
	for _, key := range []string{"REPORT_BACKFILL_DAYS", "SESSION_COOKIE_SECURE", "AI_TIMEOUT_SECONDS"} {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("error should mention %s: %v", key, err)
		}
	}
}

// Spec §3-1: a report filed at 00:30 Tehran time is still the previous day in UTC.
func TestLoad_TehranLocationOffset(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{"DATABASE_URL": "x"}))
	if err != nil {
		t.Fatal(err)
	}
	utc := time.Date(2026, 1, 1, 21, 0, 0, 0, time.UTC)
	local := utc.In(cfg.Location)
	if local.Day() != 2 || local.Hour() != 0 || local.Minute() != 30 {
		t.Errorf("got %v, want 2026-01-02 00:30 in Tehran", local)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps backend go test ./internal/config/... -count=1`
Expected: FAIL, `no non-test Go files` or `undefined: config.Load`.

- [ ] **Step 3: Write the implementation**

`backend/internal/config/config.go`:
```go
// Package config loads and validates the environment variables of spec §11-1.
package config

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // distroless/static ships no zoneinfo; embed it so LoadLocation works there.
)

// domainTimezone is fixed and non-configurable in V2 (spec §3-1).
const domainTimezone = "Asia/Tehran"

type Config struct {
	HTTPAddr            string
	DatabaseURL         string
	SessionCookieSecure bool
	AIBaseURL           string
	AIAPIKey            string
	AIModel             string
	AITimeout           time.Duration
	AppTimezone         string
	Location            *time.Location
	ReportBackfillDays  int
	TrendMinAttempted   int
	TrendDeltaThreshold int
}

// Load reads configuration through getenv (os.Getenv in production) and
// reports every invalid value at once, not just the first.
func Load(getenv func(string) string) (Config, error) {
	var errs []error

	str := func(key, def string) string {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			return v
		}
		return def
	}
	boolean := func(key string, def bool) bool {
		v := str(key, "")
		if v == "" {
			return def
		}
		b, err := strconv.ParseBool(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %q is not a boolean", key, v))
			return def
		}
		return b
	}
	positiveInt := func(key string, def int) int {
		v := str(key, "")
		if v == "" {
			return def
		}
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			errs = append(errs, fmt.Errorf("%s: %q is not a positive integer", key, v))
			return def
		}
		return n
	}

	cfg := Config{
		HTTPAddr:            str("HTTP_ADDR", ":8080"),
		DatabaseURL:         str("DATABASE_URL", ""),
		SessionCookieSecure: boolean("SESSION_COOKIE_SECURE", true),
		AIBaseURL:           str("AI_BASE_URL", "https://api.openai.com/v1"),
		AIAPIKey:            str("AI_API_KEY", ""),
		AIModel:             str("AI_MODEL", "gpt-4.1-mini"),
		AITimeout:           time.Duration(positiveInt("AI_TIMEOUT_SECONDS", 90)) * time.Second,
		AppTimezone:         str("APP_TIMEZONE", domainTimezone),
		ReportBackfillDays:  positiveInt("REPORT_BACKFILL_DAYS", 7),
		TrendMinAttempted:   positiveInt("TREND_MIN_ATTEMPTED", 20),
		TrendDeltaThreshold: positiveInt("TREND_DELTA_THRESHOLD", 10),
	}

	if cfg.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	if cfg.AppTimezone != domainTimezone {
		errs = append(errs, fmt.Errorf("APP_TIMEZONE must be %s in V2, got %q", domainTimezone, cfg.AppTimezone))
	} else if loc, err := time.LoadLocation(cfg.AppTimezone); err != nil {
		errs = append(errs, fmt.Errorf("APP_TIMEZONE: %w", err))
	} else {
		cfg.Location = loc
	}

	return cfg, errors.Join(errs...)
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps backend go test ./internal/config/... -count=1 -v`
Expected: all 6 tests `PASS`.

- [ ] **Step 5: Commit**

```bash
git add backend/internal/config
git commit -m "feat(backend): add env configuration loader with validation"
```

---

### Task 3: database layer — goose migrations, pgx pool, throwaway test databases, sqlc wiring

**Files:**
- Create: `backend/db/embed.go`, `backend/db/migrations/00001_enable_extensions.sql`, `backend/db/queries/health.sql`, `backend/sqlc.yaml`
- Create: `backend/internal/database/database.go`, `backend/internal/testdb/testdb.go`
- Create (generated, committed): `backend/internal/store/*.go`
- Test: `backend/internal/database/database_test.go`, `backend/internal/store/store_test.go`

- [ ] **Step 1: Add the baseline migration and embed it**

`backend/db/migrations/00001_enable_extensions.sql` (the domain tables belong to Phase 2; this proves the migration pipeline and installs `btree_gist`, needed later for the plan-overlap constraint, spec §4):
```sql
-- +goose Up
CREATE EXTENSION IF NOT EXISTS btree_gist;

-- +goose Down
DROP EXTENSION IF EXISTS btree_gist;
```

`backend/db/embed.go`:
```go
// Package db holds the versioned SQL migrations (spec §11-2) embedded into the binary.
package db

import "embed"

//go:embed migrations/*.sql
var Migrations embed.FS
```

- [ ] **Step 2: Write the test-database helper**

`backend/internal/testdb/testdb.go`. Each test gets its own freshly created database on the server named by `TEST_DATABASE_URL` (spec §11-5: real Postgres, temporary DB), dropped on cleanup. Phase 2 constraint-violation tests will reuse it.
```go
// Package testdb provisions throwaway Postgres databases for integration tests.
package testdb

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"konkoor/internal/database"
)

// NewEmpty creates an empty database and returns its connection URL.
// The database is dropped when the test finishes.
func NewEmpty(t testing.TB) string {
	t.Helper()
	adminURL := os.Getenv("TEST_DATABASE_URL")
	if adminURL == "" {
		t.Fatal("TEST_DATABASE_URL is not set; run tests through docker compose (see README)")
	}
	ctx := context.Background()

	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatalf("connect to TEST_DATABASE_URL: %v", err)
	}
	defer admin.Close(ctx)

	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("random name: %v", err)
	}
	name := "test_" + hex.EncodeToString(b)
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create database: %v", err)
	}
	t.Cleanup(func() {
		c, err := pgx.Connect(context.Background(), adminURL)
		if err != nil {
			t.Logf("cleanup connect: %v", err)
			return
		}
		defer c.Close(context.Background())
		if _, err := c.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Logf("cleanup drop %s: %v", name, err)
		}
	})

	u, err := url.Parse(adminURL)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}
	u.Path = "/" + name
	return u.String()
}

// New creates a fully migrated database and returns a pool connected to it.
func New(t testing.TB) *pgxpool.Pool {
	t.Helper()
	dbURL := NewEmpty(t)
	ctx := context.Background()
	if err := database.Migrate(ctx, dbURL); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := database.NewPool(ctx, dbURL)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(pool.Close) // runs before the DROP registered in NewEmpty (LIFO)
	return pool
}
```

- [ ] **Step 3: Write the failing database tests**

`backend/internal/database/database_test.go`:
```go
package database_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"konkoor/internal/database"
	"konkoor/internal/testdb"
)

func TestMigrate_AppliesBaselineAndIsIdempotent(t *testing.T) {
	ctx := context.Background()
	dbURL := testdb.NewEmpty(t)

	if err := database.Migrate(ctx, dbURL); err != nil {
		t.Fatalf("first migrate: %v", err)
	}
	if err := database.Migrate(ctx, dbURL); err != nil {
		t.Fatalf("second migrate must be a no-op: %v", err)
	}

	pool, err := database.NewPool(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	assertCount(t, pool, "SELECT count(*) FROM pg_extension WHERE extname = 'btree_gist'", 1)
	assertCount(t, pool, "SELECT count(*) FROM goose_db_version WHERE version_id = 1", 1)
}

func TestNewPool_FailsOnUnreachableDatabase(t *testing.T) {
	_, err := database.NewPool(context.Background(), "postgres://nobody:x@127.0.0.1:1/none?sslmode=disable&connect_timeout=1")
	if err == nil {
		t.Fatal("expected error")
	}
}

func assertCount(t *testing.T, pool *pgxpool.Pool, query string, want int) {
	t.Helper()
	var got int
	if err := pool.QueryRow(context.Background(), query).Scan(&got); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	if got != want {
		t.Errorf("%s = %d, want %d", query, got, want)
	}
}
```

- [ ] **Step 4: Run to verify it fails**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/database/... -count=1`
Expected: FAIL (build error: no non-test Go files / `undefined: database.Migrate`).

- [ ] **Step 5: Implement the database package and fetch dependencies**

`backend/internal/database/database.go`:
```go
// Package database owns the connection pool and migration runner.
package database

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" database/sql driver for goose
	"github.com/pressly/goose/v3"

	dbassets "konkoor/db"
)

// NewPool opens a pgx pool and verifies connectivity.
func NewPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("create pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}

// Migrate applies all pending embedded migrations (goose up). Safe to call on every start.
func Migrate(ctx context.Context, databaseURL string) error {
	sqlDB, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return fmt.Errorf("open for migration: %w", err)
	}
	defer sqlDB.Close()

	migrations, err := fs.Sub(dbassets.Migrations, "migrations")
	if err != nil {
		return fmt.Errorf("locate migrations: %w", err)
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations)
	if err != nil {
		return fmt.Errorf("create goose provider: %w", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("goose up: %w", err)
	}
	return nil
}
```

Run:
```bash
docker compose -f docker-compose.dev.yml run --rm backend sh -c "go get github.com/jackc/pgx/v5 github.com/pressly/goose/v3 && go mod tidy"
```

- [ ] **Step 6: Run to verify it passes**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/database/... -count=1 -v`
Expected: `TestMigrate_AppliesBaselineAndIsIdempotent` and `TestNewPool_FailsOnUnreachableDatabase` PASS. (The compose `run` auto-starts the healthy postgres.)

- [ ] **Step 7: Wire sqlc with a trivial query (failing test first)**

`backend/internal/store/store_test.go`:
```go
package store_test

import (
	"context"
	"testing"

	"konkoor/internal/store"
	"konkoor/internal/testdb"
)

func TestQueries_Ping(t *testing.T) {
	pool := testdb.New(t)
	got, err := store.New(pool).Ping(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got != 1 {
		t.Errorf("Ping = %d, want 1", got)
	}
}
```
Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/store/... -count=1`
Expected: FAIL (no non-test Go files / `undefined: store.New`).

`backend/sqlc.yaml` (schema is read straight from the goose migrations, which sqlc understands; Down sections are ignored):
```yaml
version: "2"
sql:
  - engine: postgresql
    schema: db/migrations
    queries: db/queries
    gen:
      go:
        package: store
        out: internal/store
        sql_package: pgx/v5
```

`backend/db/queries/health.sql`:
```sql
-- name: Ping :one
SELECT 1::int4 AS ok;
```

Generate, then run:
```bash
docker compose -f docker-compose.dev.yml run --rm backend go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.27.0 generate
docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/store/... -count=1 -v
```
Expected: generate prints nothing and creates `internal/store/{db.go,models.go,health.sql.go}` (`Ping` returns `int32`); the test PASSES. If the `go test` build fails on a missing module, run `go mod tidy` via the same `run` pattern as Step 5.

- [ ] **Step 8: Tidy and commit**

```bash
docker compose -f docker-compose.dev.yml run --rm backend go mod tidy
git add backend
git commit -m "feat(backend): add goose migrations, pgx pool, sqlc wiring and test DB helper"
```

---

### Task 4: HTTP layer — error envelope, request-id/logging/recovery middleware, `/api/v1/healthz`, server entrypoint

**Files:**
- Create: `backend/internal/httpapi/errors.go`, `middleware.go`, `health.go`, `router.go`
- Create: `backend/cmd/server/main.go`
- Test: `backend/internal/httpapi/httpapi_test.go`

- [ ] **Step 1: Write the failing tests**

`backend/internal/httpapi/httpapi_test.go`:
```go
package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"konkoor/internal/httpapi"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	os.Exit(m.Run())
}

type fakePinger struct{ err error }

func (f fakePinger) Ping(context.Context) error { return f.err }

func newLogger() (*slog.Logger, *bytes.Buffer) {
	buf := &bytes.Buffer{}
	return slog.New(slog.NewJSONHandler(buf, nil)), buf
}

func do(h http.Handler, method, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func TestHealthz_OK(t *testing.T) {
	logger, _ := newLogger()
	r := httpapi.NewRouter(httpapi.Deps{Logger: logger, DB: fakePinger{}})

	rec := do(r, http.MethodGet, "/api/v1/healthz")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "ok" || body["database"] != "ok" {
		t.Errorf("body = %v", body)
	}
	if rec.Header().Get("X-Request-ID") == "" {
		t.Error("missing X-Request-ID header")
	}
}

func TestHealthz_DatabaseDown_UsesErrorEnvelope(t *testing.T) {
	logger, _ := newLogger()
	r := httpapi.NewRouter(httpapi.Deps{Logger: logger, DB: fakePinger{err: errors.New("boom")}})

	rec := do(r, http.MethodGet, "/api/v1/healthz")

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", rec.Code)
	}
	var body struct {
		Error struct {
			Code    string         `json:"code"`
			Message string         `json:"message"`
			Details map[string]any `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Error.Code != "database_unavailable" || body.Error.Message == "" || body.Error.Details == nil {
		t.Errorf("envelope = %+v", body)
	}
}

func TestUnknownRoute_Returns404Envelope(t *testing.T) {
	logger, _ := newLogger()
	r := httpapi.NewRouter(httpapi.Deps{Logger: logger, DB: fakePinger{}})

	rec := do(r, http.MethodGet, "/api/v1/nope")

	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"code":"not_found"`) {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
}

// Spec §11-4: never log bodies, PINs, passwords or access tokens.
func TestAccessLog_UsesRouteTemplateAndOmitsQuery(t *testing.T) {
	logger, buf := newLogger()
	r := gin.New()
	r.Use(httpapi.RequestID(), httpapi.AccessLog(logger))
	r.GET("/s/:token", func(c *gin.Context) { c.Status(http.StatusNoContent) })

	do(r, http.MethodGet, "/s/SECRET-ACCESS-TOKEN?pin=987654")

	out := buf.String()
	if strings.Contains(out, "SECRET-ACCESS-TOKEN") || strings.Contains(out, "987654") {
		t.Fatalf("log leaked sensitive data: %s", out)
	}
	for _, want := range []string{`"route":"/s/:token"`, `"request_id"`, `"status":204`, `"method":"GET"`, `"duration_ms"`} {
		if !strings.Contains(out, want) {
			t.Errorf("log missing %s: %s", want, out)
		}
	}
}

func TestRecovery_ReturnsEnvelopeWithoutLeakingPanic(t *testing.T) {
	logger, buf := newLogger()
	r := gin.New()
	r.Use(httpapi.RequestID(), httpapi.AccessLog(logger), httpapi.Recovery(logger))
	r.GET("/boom", func(c *gin.Context) { panic("secret-internal-detail") })

	rec := do(r, http.MethodGet, "/boom")

	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), `"code":"internal_error"`) {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "secret-internal-detail") {
		t.Error("panic value leaked to client")
	}
	if !strings.Contains(buf.String(), `"status":500`) {
		t.Errorf("access log should record 500: %s", buf.String())
	}
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps backend go test ./internal/httpapi/... -count=1`
Expected: FAIL (no non-test Go files / `undefined: httpapi.NewRouter`).

- [ ] **Step 3: Implement the HTTP package**

`backend/internal/httpapi/errors.go` (spec §3-3 envelope):
```go
// Package httpapi contains the HTTP layer: router, middleware and handlers.
package httpapi

import "github.com/gin-gonic/gin"

type ErrorBody struct {
	Error ErrorDetail `json:"error"`
}

type ErrorDetail struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details"`
}

// WriteError aborts the request with the standard error envelope.
func WriteError(c *gin.Context, status int, code, message string, details map[string]any) {
	if details == nil {
		details = map[string]any{}
	}
	c.AbortWithStatusJSON(status, ErrorBody{Error: ErrorDetail{Code: code, Message: message, Details: details}})
}
```

`backend/internal/httpapi/middleware.go`:
```go
package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/gin-gonic/gin"
)

const requestIDKey = "request_id"

// RequestID assigns a server-generated id (client-supplied ids are ignored to avoid log injection).
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		b := make([]byte, 8)
		_, _ = rand.Read(b)
		id := hex.EncodeToString(b)
		c.Set(requestIDKey, id)
		c.Header("X-Request-ID", id)
		c.Next()
	}
}

func RequestIDFrom(c *gin.Context) string { return c.GetString(requestIDKey) }

// AccessLog logs one structured line per request. It records the route
// *template* (e.g. /s/:token), never the raw path, query string or body,
// so access tokens and PINs cannot reach the logs (spec §11-4).
func AccessLog(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}
		logger.LogAttrs(c.Request.Context(), slog.LevelInfo, "request",
			slog.String("request_id", RequestIDFrom(c)),
			slog.String("method", c.Request.Method),
			slog.String("route", route),
			slog.Int("status", c.Writer.Status()),
			slog.Float64("duration_ms", float64(time.Since(start).Microseconds())/1000),
		)
	}
}

// Recovery converts panics into a 500 envelope without echoing the panic to the client.
func Recovery(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if rec := recover(); rec != nil {
				logger.Error("panic recovered",
					slog.String("request_id", RequestIDFrom(c)),
					slog.Any("panic", rec),
					slog.String("stack", string(debug.Stack())),
				)
				WriteError(c, http.StatusInternalServerError, "internal_error", "خطای داخلی سرور", nil)
			}
		}()
		c.Next()
	}
}
```

`backend/internal/httpapi/health.go`:
```go
package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// Pinger is satisfied by *pgxpool.Pool.
type Pinger interface {
	Ping(ctx context.Context) error
}

// HealthHandler implements GET /api/v1/healthz: liveness plus database connectivity (spec §10).
func HealthHandler(logger *slog.Logger, db Pinger) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			logger.Error("health check: database ping failed",
				slog.String("request_id", RequestIDFrom(c)), slog.String("error", err.Error()))
			WriteError(c, http.StatusServiceUnavailable, "database_unavailable", "اتصال به پایگاه داده برقرار نیست", nil)
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok", "database": "ok"})
	}
}
```

`backend/internal/httpapi/router.go`:
```go
package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
)

type Deps struct {
	Logger *slog.Logger
	DB     Pinger
}

// NewRouter builds the engine. All API routes live under /api/v1 (spec §3-3).
func NewRouter(d Deps) *gin.Engine {
	r := gin.New()
	// Order matters: Recovery sits inside AccessLog so panics are logged as 500.
	r.Use(RequestID(), AccessLog(d.Logger), Recovery(d.Logger))
	r.NoRoute(func(c *gin.Context) {
		WriteError(c, http.StatusNotFound, "not_found", "منبع یافت نشد", nil)
	})

	v1 := r.Group("/api/v1")
	v1.GET("/healthz", HealthHandler(d.Logger, d.DB))
	return r
}
```

`backend/cmd/server/main.go`:
```go
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"konkoor/internal/config"
	"konkoor/internal/database"
	"konkoor/internal/httpapi"
)

func main() {
	// `server healthcheck` is used by the Docker HEALTHCHECK: the distroless image has no curl/shell.
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)
	if err := run(logger); err != nil {
		logger.Error("fatal", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	gin.SetMode(gin.ReleaseMode)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Spec §11-2: goose up runs before the server starts listening.
	if err := database.Migrate(ctx, cfg.DatabaseURL); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	pool, err := database.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           httpapi.NewRouter(httpapi.Deps{Logger: logger, DB: pool}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      130 * time.Second, // above nginx's 120s proxy_read_timeout for LLM calls (spec §8-5)
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("listening", slog.String("addr", cfg.HTTPAddr), slog.String("timezone", cfg.AppTimezone))
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

func healthcheck() int {
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return 1
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + port + "/api/v1/healthz")
	if err != nil {
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
```

Run:
```bash
docker compose -f docker-compose.dev.yml run --rm --no-deps backend sh -c "go get github.com/gin-gonic/gin && go mod tidy"
```

- [ ] **Step 4: Run to verify the unit tests pass**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps backend go test ./internal/httpapi/... -count=1 -v`
Expected: 5 tests PASS.

- [ ] **Step 5: Run the whole backend suite and vet**

Run:
```bash
docker compose -f docker-compose.dev.yml run --rm backend go vet ./...
docker compose -f docker-compose.dev.yml run --rm backend go test ./... -count=1
```
Expected: vet silent; every package `ok` (config, database, httpapi, store; `cmd/server` and `testdb` show `no test files`).

- [ ] **Step 6: Start the backend under air and verify the live health check**

Run:
```bash
docker compose -f docker-compose.dev.yml up -d backend
curl -s -i http://localhost:8080/api/v1/healthz
docker compose -f docker-compose.dev.yml logs backend --tail 20
```
Expected: `HTTP/1.1 200 OK`, an `X-Request-ID` header, body `{"database":"ok","status":"ok"}`; logs show JSON lines `listening` and `request` with `"route":"/api/v1/healthz"`.

Then verify the database-down behavior:
```bash
docker compose -f docker-compose.dev.yml stop postgres
curl -s -i http://localhost:8080/api/v1/healthz
docker compose -f docker-compose.dev.yml start postgres
```
Expected: `503` with `{"error":{"code":"database_unavailable",...}}`.

- [ ] **Step 7: Commit**

```bash
git add backend
git commit -m "feat(backend): add HTTP layer, error envelope, structured logging and /api/v1/healthz"
```

---

### Task 5: frontend shell — Vite + React + TypeScript, RTL/Vazirmatn, health status, Vitest tooling, dev compose service

**Files:**
- Create: `frontend/package.json`, `frontend/tsconfig.json`, `frontend/vite.config.ts`, `frontend/index.html`, `frontend/Dockerfile.dev`, `frontend/.dockerignore`
- Create: `frontend/src/main.tsx`, `App.tsx`, `styles.css`, `setupTests.ts`, `vite-env.d.ts`, `api/health.ts`, `components/HealthStatus.tsx`
- Modify: `docker-compose.dev.yml` (add `frontend` service and volume)
- Test: `frontend/src/App.test.tsx`, `frontend/src/index-html.test.ts`

- [ ] **Step 1: Add the container and compose service (so `npm` runs without host Node)**

`frontend/Dockerfile.dev`:
```dockerfile
FROM node:22-alpine
WORKDIR /app
CMD ["sh", "-c", "npm install && npm run dev"]
```

`frontend/.dockerignore`:
```text
node_modules
dist
```

Modify `docker-compose.dev.yml`: add under `services:` (after `backend`):
```yaml
  frontend:
    build:
      context: ./frontend
      dockerfile: Dockerfile.dev
    environment:
      VITE_PROXY_TARGET: http://backend:8080
    ports:
      - "127.0.0.1:5173:5173"
    volumes:
      - ./frontend:/app
      - frontend_node_modules:/app/node_modules
    depends_on:
      - backend
```
and add under the top-level `volumes:`:
```yaml
  frontend_node_modules:
```

- [ ] **Step 2: Create `package.json` and install dependencies (versions resolved by npm, lockfile committed)**

`frontend/package.json`:
```json
{
  "name": "konkoor-frontend",
  "private": true,
  "version": "0.0.0",
  "type": "module",
  "scripts": {
    "dev": "vite",
    "build": "tsc --noEmit && vite build",
    "typecheck": "tsc --noEmit",
    "test": "vitest run",
    "test:watch": "vitest"
  }
}
```

Run:
```bash
docker compose -f docker-compose.dev.yml build frontend
docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm install react react-dom @fontsource/vazirmatn
docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm install -D vite @vitejs/plugin-react typescript vitest jsdom @testing-library/react @testing-library/jest-dom @types/react @types/react-dom @types/node
```
Expected: `frontend/package.json` gains dependencies; `frontend/package-lock.json` is created.

- [ ] **Step 3: Write config files**

`frontend/tsconfig.json`:
```json
{
  "compilerOptions": {
    "target": "ES2022",
    "lib": ["ES2022", "DOM", "DOM.Iterable"],
    "module": "ESNext",
    "moduleResolution": "bundler",
    "jsx": "react-jsx",
    "strict": true,
    "noUnusedLocals": true,
    "noUnusedParameters": true,
    "skipLibCheck": true,
    "isolatedModules": true,
    "noEmit": true,
    "types": ["vitest/globals", "node"]
  },
  "include": ["src", "vite.config.ts"]
}
```

`frontend/vite.config.ts` (polling is required for HMR on Windows bind mounts):
```ts
import { defineConfig } from 'vitest/config';
import react from '@vitejs/plugin-react';

export default defineConfig({
  plugins: [react()],
  server: {
    host: true,
    port: 5173,
    watch: { usePolling: true },
    proxy: {
      '/api/v1': {
        target: process.env.VITE_PROXY_TARGET ?? 'http://localhost:8080',
        changeOrigin: true,
      },
    },
  },
  test: {
    environment: 'jsdom',
    globals: true,
    setupFiles: ['./src/setupTests.ts'],
    css: false,
  },
});
```

`frontend/index.html` (spec §3-1: `dir="rtl"` on `<html>`):
```html
<!doctype html>
<html lang="fa" dir="rtl">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <title>دستیار مشاور کنکور</title>
  </head>
  <body>
    <div id="root"></div>
    <script type="module" src="/src/main.tsx"></script>
  </body>
</html>
```

`frontend/src/vite-env.d.ts`:
```ts
/// <reference types="vite/client" />
```

`frontend/src/setupTests.ts`:
```ts
import '@testing-library/jest-dom/vitest';
```

- [ ] **Step 4: Write the failing tests**

`frontend/src/App.test.tsx`:
```tsx
import { render, screen } from '@testing-library/react';
import { App } from './App';

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('App health status', () => {
  it('shows the checking state while the request is pending', () => {
    vi.stubGlobal('fetch', vi.fn(() => new Promise(() => {})));
    render(<App />);
    expect(screen.getByText('در حال بررسی…')).toBeInTheDocument();
  });

  it('shows ready when /api/v1/healthz returns 200', async () => {
    const fetchMock = vi.fn().mockResolvedValue({ ok: true } as Response);
    vi.stubGlobal('fetch', fetchMock);
    render(<App />);
    expect(await screen.findByText('سرور آماده است')).toBeInTheDocument();
    expect(fetchMock).toHaveBeenCalledWith('/api/v1/healthz', expect.anything());
  });

  it('shows unavailable when the server answers 503', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: false } as Response));
    render(<App />);
    expect(await screen.findByText('سرور در دسترس نیست')).toBeInTheDocument();
  });

  it('shows unavailable on a network error', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('network')));
    render(<App />);
    expect(await screen.findByText('سرور در دسترس نیست')).toBeInTheDocument();
  });
});
```

`frontend/src/index-html.test.ts` (guards spec §3-1; vitest runs with `frontend/` as cwd):
```ts
import { readFileSync } from 'node:fs';

describe('index.html', () => {
  const html = readFileSync('index.html', 'utf8');

  it('is Persian and right-to-left at the document root', () => {
    expect(html).toMatch(/<html[^>]*\blang="fa"/);
    expect(html).toMatch(/<html[^>]*\bdir="rtl"/);
  });

  it('does not load fonts from a CDN', () => {
    expect(html).not.toMatch(/fonts\.googleapis|cdn\./);
  });
});
```

- [ ] **Step 5: Run to verify it fails**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm test`
Expected: `App.test.tsx` FAILS (cannot resolve `./App`); `index-html.test.ts` PASSES.

- [ ] **Step 6: Implement the shell**

`frontend/src/api/health.ts`:
```ts
export type HealthResult = 'ok' | 'down';

export async function fetchHealth(signal?: AbortSignal): Promise<HealthResult> {
  try {
    const res = await fetch('/api/v1/healthz', { signal });
    return res.ok ? 'ok' : 'down';
  } catch {
    return 'down';
  }
}
```

`frontend/src/components/HealthStatus.tsx`:
```tsx
import { useEffect, useState } from 'react';
import { fetchHealth } from '../api/health';

type State = 'checking' | 'ok' | 'down';

const LABELS: Record<State, string> = {
  checking: 'در حال بررسی…',
  ok: 'سرور آماده است',
  down: 'سرور در دسترس نیست',
};

export function HealthStatus() {
  const [state, setState] = useState<State>('checking');

  useEffect(() => {
    const controller = new AbortController();
    fetchHealth(controller.signal).then((result) => {
      if (!controller.signal.aborted) setState(result);
    });
    return () => controller.abort();
  }, []);

  return (
    <p role="status" data-state={state}>
      {LABELS[state]}
    </p>
  );
}
```

`frontend/src/App.tsx`:
```tsx
import { HealthStatus } from './components/HealthStatus';

export function App() {
  return (
    <main className="shell">
      <h1>دستیار مشاور کنکور</h1>
      <HealthStatus />
    </main>
  );
}
```

`frontend/src/styles.css`:
```css
:root {
  font-family: 'Vazirmatn', system-ui, sans-serif;
}

body {
  margin: 0;
  line-height: 1.7;
}

.shell {
  max-width: 40rem;
  margin: 0 auto;
  padding: 2rem 1rem;
}

[data-state='ok'] {
  color: #0a7a3d;
}

[data-state='down'] {
  color: #b42318;
}
```

`frontend/src/main.tsx` (fonts are bundled from the npm package, self-hosted, never a CDN):
```tsx
import '@fontsource/vazirmatn/400.css';
import '@fontsource/vazirmatn/700.css';
import './styles.css';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { App } from './App';

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
```

- [ ] **Step 7: Run tests, typecheck and production build**

Run:
```bash
docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm test
docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm run build
```
Expected: 6 tests PASS; build emits `dist/index.html` and hashed assets including `.woff2` Vazirmatn files with no TypeScript errors.

- [ ] **Step 8: Verify the live shell through the Vite proxy**

Run:
```bash
docker compose -f docker-compose.dev.yml up -d frontend
curl -s http://localhost:5173/api/v1/healthz
curl -s http://localhost:5173/ | head -5
```
Expected: `{"database":"ok","status":"ok"}` via the proxy; HTML head shows `<html lang="fa" dir="rtl">`. (First start takes longer while `npm install` runs; check `docker compose -f docker-compose.dev.yml logs frontend`.) Optionally open http://localhost:5173 and confirm "سرور آماده است" renders right-to-left.

- [ ] **Step 9: Commit**

```bash
git add frontend docker-compose.dev.yml
git status --short   # node_modules and dist must NOT be listed
git commit -m "feat(frontend): add Vite React RTL shell with health status and Vitest tooling"
```

---

### Task 6: production-like images and compose — distroless backend, nginx + built SPA, smoke script

**Files:**
- Create: `backend/Dockerfile`, `nginx/Dockerfile`, `nginx/nginx.conf`, `nginx/proxy.conf`, `.dockerignore`, `docker-compose.yml`, `scripts/smoke.sh`

- [ ] **Step 1: Write the backend production image**

`backend/Dockerfile` (spec §4: `golang:1.25` build, `distroless/static` run, binary only):
```dockerfile
FROM golang:1.25 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

FROM gcr.io/distroless/static:nonroot
COPY --from=build /out/server /server
EXPOSE 8080
ENTRYPOINT ["/server"]
```

- [ ] **Step 2: Write the nginx image and config**

`.dockerignore` (root context, used by the nginx image build):
```text
.git
.env
backend
frontend/node_modules
frontend/dist
docs
```

`nginx/Dockerfile` (spec §4: node build stage, `dist` copied onto `nginx:alpine`; the build context is the repo root):
```dockerfile
FROM node:22-alpine AS web
WORKDIR /web
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

FROM nginx:alpine
COPY nginx/proxy.conf /etc/nginx/snippets/proxy.conf
COPY nginx/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=web /web/dist /usr/share/nginx/html
```

`nginx/proxy.conf`:
```nginx
proxy_http_version 1.1;
proxy_set_header Host $host;
proxy_set_header X-Real-IP $remote_addr;
proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
proxy_set_header X-Forwarded-Proto $scheme;
```

`nginx/nginx.conf` (TLS is Phase 10; this listens on 80):
```nginx
upstream backend {
    server backend:8080;
}

server {
    listen 80;
    server_name _;
    server_tokens off;

    root /usr/share/nginx/html;
    index index.html;
    gzip on;
    gzip_types text/css application/javascript application/json image/svg+xml;

    # LLM calls are slow (spec §8-5).
    location /api/v1/plans/ {
        proxy_pass http://backend;
        proxy_read_timeout 120s;
        include /etc/nginx/snippets/proxy.conf;
    }

    location /api/v1/ {
        proxy_pass http://backend;
        include /etc/nginx/snippets/proxy.conf;
    }

    # Student pages carry the access_token in the URL: keep it out of Referer headers (spec §4).
    location /s/ {
        add_header Referrer-Policy "no-referrer" always;
        proxy_pass http://backend;
        include /etc/nginx/snippets/proxy.conf;
    }

    # SPA fallback.
    location / {
        try_files $uri /index.html;
    }
}
```

- [ ] **Step 3: Write the production compose file (no secrets hard-coded; all from `.env`)**

`docker-compose.yml`:
```yaml
services:
  postgres:
    image: postgres:16-alpine
    restart: unless-stopped
    environment:
      POSTGRES_USER: ${POSTGRES_USER}
      POSTGRES_PASSWORD: ${POSTGRES_PASSWORD}
      POSTGRES_DB: ${POSTGRES_DB}
    volumes:
      - pgdata:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U $${POSTGRES_USER} -d $${POSTGRES_DB}"]
      interval: 5s
      timeout: 3s
      retries: 20

  backend:
    build: ./backend
    restart: unless-stopped
    env_file: .env
    depends_on:
      postgres:
        condition: service_healthy
    healthcheck:
      test: ["CMD", "/server", "healthcheck"]
      interval: 5s
      timeout: 5s
      retries: 10
      start_period: 10s

  nginx:
    build:
      context: .
      dockerfile: nginx/Dockerfile
    restart: unless-stopped
    ports:
      - "80:80"
    depends_on:
      backend:
        condition: service_healthy

volumes:
  pgdata:
```

- [ ] **Step 4: Write the smoke script**

`scripts/smoke.sh`:
```bash
#!/usr/bin/env bash
# Smoke test against the nginx entrypoint. Usage: scripts/smoke.sh [base_url]
set -euo pipefail
base="${1:-http://localhost}"

echo "1) GET /api/v1/healthz through nginx"
body=$(curl -fsS "$base/api/v1/healthz")
echo "$body"
grep -q '"status":"ok"' <<<"$body"

echo "2) GET / serves the RTL SPA shell"
curl -fsS "$base/" | grep -q 'dir="rtl"'

echo "3) /s/ responses carry Referrer-Policy: no-referrer"
curl -sI "$base/s/some-token/anything" | tr -d '\r' | grep -iq '^referrer-policy: no-referrer'

echo "4) unknown API route returns the JSON error envelope"
curl -sS "$base/api/v1/nope" | grep -q '"code":"not_found"'

echo "SMOKE OK"
```

Run: `chmod +x scripts/smoke.sh` (and `git update-index --chmod=+x scripts/smoke.sh` after `git add`).

- [ ] **Step 5: Build and run the production-like stack, then smoke test**

Stop the dev stack first to free resources: `docker compose -f docker-compose.dev.yml down`.

Run:
```bash
docker compose config -q
docker compose up -d --build --wait
docker compose ps
bash scripts/smoke.sh
```
Expected: `config -q` silent; all three services `healthy`/`running`; the script prints four numbered checks and `SMOKE OK`. If port 80 is busy on the host, temporarily change the mapping to `"8081:80"` and run `bash scripts/smoke.sh http://localhost:8081`, then revert the mapping before committing.

- [ ] **Step 6: Verify the migration ran from the distroless binary and tzdata works**

Run:
```bash
docker compose logs backend --tail 20
docker compose exec postgres psql -U app -d konkoor -c "SELECT version_id FROM goose_db_version ORDER BY id"
```
Expected: backend logs show `listening` with `"timezone":"Asia/Tehran"` (proves embedded tzdata in the zoneinfo-less image); the query lists versions `0` and `1`.

- [ ] **Step 7: Tear down and commit**

```bash
docker compose down -v
git add backend/Dockerfile nginx .dockerignore docker-compose.yml scripts
git commit -m "feat: add production-like images, nginx routing and compose smoke test"
```

---

### Task 7: CI pipeline, README, and Phase 1 exit verification

**Files:**
- Create: `.github/workflows/ci.yml`, `README.md`

- [ ] **Step 1: Write the CI workflow (spec §11-5: integration tests on a temporary real Postgres)**

`.github/workflows/ci.yml`:
```yaml
name: ci

on:
  push:
  pull_request:

jobs:
  backend:
    runs-on: ubuntu-latest
    services:
      postgres:
        image: postgres:16-alpine
        env:
          POSTGRES_USER: app
          POSTGRES_PASSWORD: ci_password
          POSTGRES_DB: konkoor
        ports:
          - 5432:5432
        options: >-
          --health-cmd "pg_isready -U app -d konkoor"
          --health-interval 5s
          --health-timeout 5s
          --health-retries 10
    env:
      TEST_DATABASE_URL: postgres://app:ci_password@localhost:5432/konkoor?sslmode=disable
    defaults:
      run:
        working-directory: backend
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: "1.25"
          cache-dependency-path: backend/go.sum
      - run: go vet ./...
      - name: sqlc output is up to date
        run: |
          go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.27.0 generate
          git diff --exit-code -- internal/store
      - run: go test ./... -race -count=1

  frontend:
    runs-on: ubuntu-latest
    defaults:
      run:
        working-directory: frontend
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-node@v4
        with:
          node-version: "22"
          cache: npm
          cache-dependency-path: frontend/package-lock.json
      - run: npm ci
      - run: npm run typecheck
      - run: npm test
      - run: npm run build

  compose-smoke:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - run: cp .env.example .env
      - run: docker compose -f docker-compose.dev.yml config -q
      - run: docker compose up -d --build --wait
      - run: bash scripts/smoke.sh
      - if: failure()
        run: docker compose logs
      - if: always()
        run: docker compose down -v
```

- [ ] **Step 2: Write the README**

`README.md`:
````markdown
# Konkoor Exam Counselor Assistant

Design: `docs/superpowers/specs/2026-10-07-exam-counselor-assistant-design-v2.md`.
Delivery roadmap: `docs/superpowers/plans/2026-10-07-exam-counselor-assistant-roadmap.md`.

## Prerequisites

Docker with Compose v2 and git. No Go or Node installation is needed on the host.

## First run (development)

```bash
cp .env.example .env
docker compose -f docker-compose.dev.yml up --build
```

- Frontend (Vite HMR): http://localhost:5173
- Backend (air hot-reload): http://localhost:8080/api/v1/healthz
- Postgres: `localhost:5432` (credentials in `.env`)

Migrations in `backend/db/migrations/` run automatically when the backend starts.

## Tests

```bash
# backend: unit + integration (needs the compose postgres; creates throwaway databases)
docker compose -f docker-compose.dev.yml run --rm backend go test ./... -count=1
# frontend
docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm test
```

Integration tests read `TEST_DATABASE_URL` and create/drop a fresh database per test (`internal/testdb`).

## Database workflow

```bash
# new migration
docker compose -f docker-compose.dev.yml run --rm --no-deps backend \
  go run github.com/pressly/goose/v3/cmd/goose@latest -dir db/migrations create <name> sql
# regenerate sqlc code after changing migrations or db/queries
docker compose -f docker-compose.dev.yml run --rm backend \
  go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.27.0 generate
```

Commit the regenerated `backend/internal/store/`; CI fails if it is stale.

## Production-like stack

```bash
cp .env.example .env   # set real secrets; remove TEST_DATABASE_URL
docker compose up -d --build --wait
bash scripts/smoke.sh
```

TLS, backups, and the VPS deployment are covered in Phase 10.
````

- [ ] **Step 3: Phase 1 exit verification from a clean slate**

Run (destroys only this project's dev volumes):
```bash
docker compose -f docker-compose.dev.yml down -v
docker compose -f docker-compose.dev.yml up -d --build
# wait until the backend answers (the frontend may still be installing)
until curl -fs http://localhost:8080/api/v1/healthz; do sleep 2; done
docker compose -f docker-compose.dev.yml run --rm backend go vet ./...
docker compose -f docker-compose.dev.yml run --rm backend go test ./... -count=1
docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm test
docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm run build
curl -s http://localhost:5173/api/v1/healthz
docker compose -f docker-compose.dev.yml down
```
Expected: health returns `{"database":"ok","status":"ok"}` both directly and through the Vite proxy; vet silent; all Go and Vitest tests pass; the frontend build succeeds. This satisfies the Phase 1 milestone: a containerized environment runs backend, database and frontend shell end to end, with a health check and automated test tooling.

- [ ] **Step 4: Commit and (if a remote exists) confirm CI**

```bash
git add .github README.md
git commit -m "ci: add CI pipeline and README for Phase 1 foundation"
git status --short   # expected: clean
```
If the repo has a GitHub remote, push and confirm the three CI jobs (`backend`, `frontend`, `compose-smoke`) pass; otherwise note that CI is unexercised until a remote is added.

---

## Self-Review

**Spec coverage (stack / Docker / env / migrations / testing):**
- Go + Gin, sqlc, goose, Postgres 16 + `btree_gist`, Vite + React + TS: Tasks 1, 3, 4, 5.
- Dev compose with `air` + `vite dev`, no host Go/Node: Tasks 1, 5. Prod compose (`backend`, `postgres`, `nginx`, no `frontend` service), multi-stage Dockerfiles with `golang:1.25` / `distroless/static` / `node:22-alpine` / `nginx:alpine`: Task 6.
- nginx `proxy_read_timeout 120s` on `/api/v1/plans/`, `Referrer-Policy: no-referrer` on `/s/`: Task 6 (verified by smoke check 3).
- Env vars of §11-1, `.env` ignored, `.env.example` with fake values, no secrets in compose: Tasks 1, 2, 6.
- Timezone fixed to `Asia/Tehran` (with embedded tzdata for distroless), `dir="rtl"`, self-hosted Vazirmatn: Tasks 2, 5 (tests for each).
- Migrations: goose with SQL in `db/migrations/`, `goose up` before the server listens, sqlc generated from the same schema: Tasks 3, 4.
- Error envelope + `/api/v1` + `GET /healthz` including DB connectivity: Task 4. Logging rules (JSON slog, request_id, route/status/duration, no bodies/tokens) with a leak test: Task 4.
- Testing levels: unit (config, handlers, frontend), integration on a real temporary Postgres (`testdb`), compose-level smoke; CI wiring: Tasks 3, 5, 6, 7. The spec's full end-to-end flow test is intentionally deferred (it needs later phases).
- Deliberately out of scope for Phase 1: domain DDL (Phase 2), sessions/rate limits (Phase 3), TLS/backups/cron (Phase 10), AI client (Phase 9).

**Placeholder scan:** none; every code step carries full content and exact commands.

**Type/name consistency:** module `konkoor`; `config.Load/Config` (Task 2) used in `main.go` (Task 4); `database.Migrate/NewPool` and `dbassets.Migrations` (Task 3) used by `testdb` and `main.go`; `httpapi.Deps{Logger, DB}`, `Pinger`, `RequestID`, `AccessLog`, `Recovery`, `WriteError` are consistent between implementation and tests; `store.New(pool).Ping` returns `int32`, compared with an untyped constant `1`; frontend `fetchHealth`/`HealthStatus` labels match the test strings; `HTTP_ADDR` is used by config and the `healthcheck` subcommand.
