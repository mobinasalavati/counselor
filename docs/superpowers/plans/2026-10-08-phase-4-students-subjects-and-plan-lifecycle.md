# Phase 4 — Students, Subjects, and Plan Lifecycle Implementation Plan
> phased-delivery: stage=phase-plan phase=4 roadmap=docs/superpowers/plans/2026-10-07-exam-counselor-assistant-roadmap.md planning_baseline=a580b8db925d9187f9d7bd3e84d0b41670c112fd status=complete

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A counselor can create students (with a one-time PIN and a private access link), manage their subjects, build study plans with tasks in batches, and move plans through approve, cancel and delete under the spec's state rules, with every rule enforced by the service layer and backed by the database constraints.

**Architecture:** Two new service packages sit on the sqlc store: `internal/students` (profiles, credentials issuing, subjects) and `internal/plans` (plans, the status state machine, tasks). A small `internal/domain` package gives both the same error vocabulary (not-found, per-field validation, named 409 conflicts), strict date/text helpers and a tri-state `Opt[T]` for PATCH bodies; `internal/numeric` converts `numeric(10,2)` values; `internal/txn` runs a function in one transaction. The `httpapi` layer maps that vocabulary to the spec §3-3 envelope and registers every new route behind `requireCounselor`. Every ownership check is part of the main SQL `WHERE`; cross-counselor access is a 404, never a 403.

**Tech Stack:** Go 1.25, Gin v1.12, pgx v5, goose (new migration `00008`), sqlc v1.27.0, `golang.org/x/crypto/bcrypt` (already a dependency), PostgreSQL 16. No new Go modules. Tests run only through Docker.

---

## Ground truth at the start of Phase 4 (from `git log 21537847ab5eba18e5e3ea9a8e3e8d024ebe0bfa..HEAD --stat`)

Phase 3 is fully landed (HEAD `a580b8d`): the range contains the Phase 3 plan document (`1ec61e5`) followed by 15 implementation, fix and docs commits:

- **Schema:** migrations `00001`–`00007`; `00007` added the lowercase-email CHECK, `counselor_sessions(expires_at)`/`student_sessions(expires_at)` indexes and `students.failed_pin_attempts >= 0`. The latest migration number is therefore **00007**; this phase adds `00008`.
- **sqlc store:** `backend/db/queries/{auth_counselor,auth_student,health}.sql` and the committed generated files `backend/internal/store/*.sql.go` plus `models.go`. `students.sql`, `subjects.sql`, `plans.sql`, `tasks.sql` do not exist yet. Reusable already: `store.Queries.DeleteStudentSessionsForCounselor`.
- **Auth service (`internal/auth`):** `Service` (unexported `pool`, `q`, `cost`, `dummyHash`), `NewToken`, `NewAccessToken` (the only legal way to make a student access token), `PlausibleToken`, unexported `hashSecret`/`secretMatches`/`generatePin`, `ValidPin`, `CreateCounselor`, `LoginCounselor`, `VerifyStudentPin` (reserves the attempt before bcrypt; `ReservePinAttempt` UPDATEs `students`, so the `updated_at` trigger fires on every PIN attempt), `SetStudentPin`, `RegenerateStudentToken`, `PurgeExpiredSessions`/`RunPurgeLoop`. There is **no** exported credential helper yet (Task 1 adds `NewStudentCredentials`).
- **HTTP (`internal/httpapi`):** `Deps{Logger, DB, TrustedProxies, AllowedOrigins, Auth, Limits, CookieSecure}`; `NewRouter` registers auth routes only when `Deps.Auth != nil` (a nil `Auth` silently registers nothing); `registerAuthRoutes` creates `requireCounselor` and the `/students` group (`NoStore()`, `requireCounselor`) that currently holds only `POST /:id/pin` and `POST /:id/regenerate-token`; helpers `studentID(c)`, `ValidationFailed`, `NotFound`, `internalError`, `WriteError`, `CounselorFrom(c)`; `BodyLimit(64 KiB)`; `OriginCheck` on every non-GET request; `Limits.Session` = 120/min per counselor session.
- **Test helpers already in `httpapi_test`:** `newAuthEnv(t)` (real migrated DB, fake limiter clock, log buffer `e.logs`), `e.call(method, target, body, opts...)` (same-host `Origin`, remote `198.51.100.7`), `e.seedCounselor`, `e.loginCounselor`, `e.seedStudent`, `withCookie`, `decodeJSON[T]`, `tok(label)`, `verifyURL`, `pinBody`, `assertNoLeak`, `itoa`. In `auth_test`: `newService`, `seedCounselor`, `insertStudent`, `count`. In `store_test`: the `fx` fixtures (`counselor`, `student`, `subject`, `plan`, `tryPlan`), `requireViolation`.
- **Server wiring:** `cmd/server/main.go` builds `auth.New`, starts the purge loop and passes `Auth`, `CookieSecure`, `TrustedProxies`, `AllowedOrigins` into `httpapi.Deps`; `server create-counselor` exists.
- **Still absent (this phase builds them):** any student/subject/plan/task query, service or route; the `study_plans(student_id, start_date)` index (the table currently has no plain `student_id` index: only the two partial unique indexes and the gist exclusion).
- **Unchanged conventions to follow:** tests run with `docker compose -f docker-compose.dev.yml run --rm backend go test ./... -count=1` from the repo root `<repo root>` (never `down -v`); sqlc output is committed and CI diffs it; constraint names are part of the contract and are asserted by SQLSTATE + constraint name; commits end with the  trailer.
- **Verification of this plan:** every SQL file and Go file in this plan was applied to the working tree (including the edits to existing files), regenerated with sqlc v1.27.0, and passed `gofmt -l`, `go vet ./...` and `go test ./... -race -count=1` before the plan was written down; the working tree was then reset. The one thing not exercised is the live `curl` check in Task 9 Step 4. Where a step edits an existing file, run `gofmt -w` on it afterwards: adding a field to a struct re-aligns its neighbours (`Deps`, test literals).

## Roadmap carry-overs honored by this phase

| Carry-over | Where handled |
|---|---|
| Approve can raise 23505 `uq_one_active_plan`, 23505 `uq_one_draft_plan` or 23P01 `no_plan_overlap` → all three are HTTP 409 | Task 5 (`mapPgError`, unit-tested with synthetic `PgError`s) and Task 6 (real violations); HTTP proof in Task 8 |
| Complete the old active plan and activate the new one as two ordered statements in one transaction | Task 6 `Approve(..., replaceActive=true)`: `CompleteActivePlanForStudent` then `ActivatePlanForCounselor` inside `txn.Run`; an overlap failure rolls both back (tested) |
| Service layer enforces `status`/`activated_at`/`completed_at` coupling, transitions and "no task edits on non-draft plans" | Task 5 (`CanTransition`, lifecycle-columns invariant query used by every lifecycle test), Task 6, Task 7 (`FOR SHARE` lock on the plan row, so an edit cannot slip in after an approval) |
| A plan referenced by another plan's `previous_plan_id` cannot be deleted (23503) → cancel/archive semantics | Task 6 (`DELETE` maps 23503 `study_plans_previous_plan_same_student_fkey` to 409 `plan_referenced`; cancel is always allowed) |
| `study_plans(student_id, start_date)` (+ optional `previous_plan_id`) indexes with the first plan-listing query | Task 1 (migration `00008`, written before the listing query of Task 5) |
| Student creation must set `pin_hash` and `access_token`; `auth.hashSecret` is unexported → export a helper; always use `auth.NewAccessToken` | Task 1 (`auth.Service.NewStudentCredentials`), Task 2 (`students.Service.Create` uses only that helper) |
| Every new protected route behind `requireCounselor`; `Deps.Auth == nil` registers no auth routes | Task 4/8: all routes registered under `requireCounselor` groups; `NewRouter` panics if `Students`/`Plans` are set without `Auth`; a router-walking test fails if any non-allowlisted `/api/v1` route answers anonymous requests with anything but 401 |
| Cross-resource access is 404 with ownership in the SQL `WHERE` | Every query in `students.sql`, `subjects.sql`, `plans.sql`, `plan_lifecycle.sql`, `tasks.sql`; cross-counselor tests in Tasks 2, 3, 5, 6, 7, 4, 8 |
| `students.updated_at` is bumped by every PIN attempt | No view or JSON ever contains `updated_at` for students (asserted in Tasks 2 and 4) |
| (Phase 2/5) decide the sqlc numeric strategy before the first numeric query | Decision 6 below; `tasks.target_value` is the first numeric column queried |

## Design decisions (recorded so reviewers can challenge them)

1. **One PIN, shown once.** `POST /students` generates the access token and a random 4-digit PIN with `NewStudentCredentials`, stores only `bcrypt(pin)` and returns the PIN exactly once (no-store response). The access token is stored in plaintext by spec §7-4 and is returned by `GET /students/:id` as `access_token` and `access_path` (`/s/<token>`) so the counselor can re-copy the link. To choose a specific PIN afterwards the counselor uses the existing `POST /students/:id/pin`. The list endpoint never returns tokens.
2. **No `updated_at` on student JSON.** It is bumped by PIN attempts, so it would look like profile edits. Students expose `created_at` and `pin_locked_until` (only while the lock is active, by the database clock; spec §7-3 wants the lock visible to the counselor).
3. **`approve` and the active plan.** The spec's normal path is: `complete` (Phase 6, produces the analysis) → `generate-next` → `approve`. Phase 4 has no `complete` endpoint, so `POST /plans/:id/approve` takes an optional body `{"replace_active": true}`: when the student still has an active plan, `false`/absent answers 409 `active_plan_exists`; `true` completes the old plan (`completed_at = now()`) and activates the new one atomically. Plans completed this way have no `plan_analyses` row; **Phase 6 must tolerate completed plans without an analysis** (hand-off recorded at the end of this plan). The state machine already contains `active → completed` so Phase 6 only adds the endpoint.
4. **Approve requires at least one task** (409 `plan_empty`): an empty plan has `Σ weight = 0`, which makes spec §6-4 undefined. This is a service rule, not a DB constraint.
5. **Task edits only on draft plans.** `POST /plans/:id/tasks`, `PATCH /tasks/:id` and `DELETE /tasks/:id` answer 409 `plan_not_draft` for active/completed/cancelled plans. The plan row is locked `FOR SHARE` for the whole mutation, and `approve` locks it `FOR UPDATE`, so a batch can never land after an approval. `PATCH /plans/:id` (dates) is allowed for draft and active plans only; for an active plan it refuses to move the range so that any existing daily report falls outside it (409 `reports_outside_range`) and surfaces `no_plan_overlap` as 409 `plan_overlap`.
6. **Numeric strategy:** generated code keeps `pgtype.Numeric` (no sqlc `overrides`, no new dependency). `internal/numeric.FromFloat` accepts finite, non-negative values with at most 2 decimals up to 99,999,999.99 and builds the `pgtype.Numeric`; `ToFloat` reads it back. Phases 5 and 6 reuse it.
7. **Plan length cap:** `plans.MaxPlanDays = 366` (a sanity bound on `end_date - start_date + 1`, not a spec rule; change the constant to relax it). Dates must be `YYYY-MM-DD` in the years 2000–2100.
8. **Batch limits:** at most 50 subjects and 100 tasks per request (the 64 KiB body limit already bounds the payload); batches are all-or-nothing in one transaction and report field errors as `tasks[<index>].<field>`.
9. **Archived students** cannot receive new subjects or plans (409 `student_archived`). There is no unarchive endpoint (not in spec §10).
10. **Task `source`** is always `counselor` when created through the API; the client cannot send `ai`. Phase 9's `generate-next` will use a service-level path that sets `ai`.
11. **List responses are objects** (`{"students": [...]}`, `{"subjects": [...]}`, `{"plans": [...]}`, `{"tasks": [...]}`) and are never `null`. All counselor routes send `Cache-Control: no-store`.
12. **Task progress percentages are not in `GET /plans/:id` yet.** They are derived from `task_progress`, which has no writer until Phase 5; spec §6 calculations are Phase 6. The response carries the tasks with `target_value`, `unit`, `weight`, `subject_name`.

## API added by this phase (all under `/api/v1`, all behind `requireCounselor`)

```
GET    /students?archived=false          POST   /students            (201, one-time pin + access_token)
GET    /students/:id                     PATCH  /students/:id        POST /students/:id/archive
GET    /students/:id/subjects?archived=  POST   /students/:id/subjects   (JSON array, 1..50)
PATCH  /subjects/:id                     POST   /subjects/:id/archive
GET    /students/:id/plans               POST   /students/:id/plans  (creates a draft)
GET    /plans/:id                        PATCH  /plans/:id           DELETE /plans/:id (draft only, 204)
POST   /plans/:id/approve  {replace_active?}    POST /plans/:id/cancel
POST   /plans/:id/tasks    (JSON array, 1..100)  PATCH /tasks/:id    DELETE /tasks/:id (204)
```

## File structure

Create:
- `backend/db/migrations/00008_plan_listing_indexes.sql`
- `backend/db/queries/students.sql`, `subjects.sql`, `plans.sql`, `plan_lifecycle.sql`, `tasks.sql` (+ generated `backend/internal/store/{students,subjects,plans,plan_lifecycle,tasks}.sql.go`)
- `backend/internal/domain/{errors.go,pg.go,opt.go,text.go,dates.go}` (+ `student.go` in Task 2) and `*_test.go`
- `backend/internal/numeric/numeric.go`, `numeric_test.go`
- `backend/internal/txn/txn.go`, `txn_test.go`
- `backend/internal/auth/credentials.go`, `credentials_test.go`
- `backend/internal/students/{service.go,students.go,subjects.go}` + `{helpers_test.go,students_test.go,subjects_test.go}`
- `backend/internal/plans/{service.go,errors.go,state.go,validate.go,plans.go,lifecycle.go,tasks.go}` + `{helpers_test.go,state_test.go,errors_internal_test.go,plans_test.go,lifecycle_test.go,tasks_test.go}`
- `backend/internal/httpapi/{service_errors.go,bind.go,students_api.go,subjects_api.go,plans_api.go,tasks_api.go,workspace_routes.go}`
- `backend/internal/httpapi/{workspace_env_test.go,students_api_test.go,subjects_api_test.go,plans_api_test.go,tasks_api_test.go,route_guard_test.go}`
- `backend/internal/store/plans_index_test.go`

Modify:
- `backend/internal/httpapi/router.go` (`Deps.Students`, `Deps.Plans`, panic guard), `auth_routes.go` (call `registerWorkspaceRoutes`), `student_credentials.go` (`studentID` delegates to `resourceID`), `authenv_test.go` (construct the services)
- `backend/cmd/server/main.go` (construct and pass the services)
- `README.md` (API and rules)

---

### Task 1: migration 00008 + shared primitives (domain, numeric, txn, student credentials helper)

Everything later tasks stand on: the listing indexes the roadmap asked for, the error/validation vocabulary, strict date and decimal helpers, the transaction helper and the exported credential helper. They are small, independent of each other and have no HTTP surface, so they are one unit.

**Files:**
- Create: `backend/db/migrations/00008_plan_listing_indexes.sql`, `backend/internal/store/plans_index_test.go`
- Create: `backend/internal/domain/errors.go`, `pg.go`, `opt.go`, `text.go`, `dates.go` and `errors_test.go`, `opt_test.go`, `text_test.go`, `dates_test.go`
- Create: `backend/internal/numeric/numeric.go`, `numeric_test.go`
- Create: `backend/internal/txn/txn.go`, `txn_test.go`
- Create: `backend/internal/auth/credentials.go`, `credentials_test.go`

- [ ] **Step 1: Write the failing index test**

`backend/internal/store/plans_index_test.go`:

```go
package store_test

import (
	"strings"
	"testing"
)

// Phase 2 review carry-over: the plan-listing query needs (student_id, start_date), and the
// previous_plan_id foreign key needs an index so deleting a plan does not scan the table.
func TestStudyPlans_ListingIndexesExist(t *testing.T) {
	f := newFx(t)
	var def string
	f.scan(&def, `SELECT indexdef FROM pg_indexes
	              WHERE schemaname = 'public' AND indexname = 'study_plans_student_id_start_date_idx'`)
	if !strings.Contains(def, "(student_id, start_date)") {
		t.Fatalf("indexdef = %q", def)
	}
	f.scan(&def, `SELECT indexdef FROM pg_indexes
	              WHERE schemaname = 'public' AND indexname = 'study_plans_previous_plan_id_idx'`)
	if !strings.Contains(def, "(previous_plan_id)") {
		t.Fatalf("indexdef = %q", def)
	}
}
```

- [ ] **Step 2: Run it to verify it fails**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/store/ -run TestStudyPlans_ListingIndexesExist -count=1`
Expected: FAIL with `no rows in result set` (the indexes do not exist yet).

- [ ] **Step 3: Add the migration**

`backend/db/migrations/00008_plan_listing_indexes.sql`:

```sql
-- +goose Up

-- study_plans had no plain student_id index (only the two partial unique indexes and the gist
-- exclusion), so "all plans of a student" scanned the table. This one backs the plan-history
-- listing and the ownership joins of Phase 4.
CREATE INDEX study_plans_student_id_start_date_idx ON study_plans (student_id, start_date);

-- The composite previous_plan_id foreign key is checked on every plan DELETE; without an index on
-- the referencing column that check scans the table. Partial: most plans have no predecessor.
CREATE INDEX study_plans_previous_plan_id_idx ON study_plans (previous_plan_id)
  WHERE previous_plan_id IS NOT NULL;

-- +goose Down
DROP INDEX study_plans_previous_plan_id_idx;
DROP INDEX study_plans_student_id_start_date_idx;
```

- [ ] **Step 4: Run the store and migration tests**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/store/ ./internal/database/ -count=1`
Expected: `ok  	konkoor/internal/store` and `ok  	konkoor/internal/database` (the existing down-then-up round-trip test covers the Down section).

- [ ] **Step 5: Write the failing domain tests**

`backend/internal/domain/errors_test.go`:

```go
package domain_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"konkoor/internal/domain"
)

func TestFieldErrors_ErrIsNilWhenEmptyAndFirstCodeWins(t *testing.T) {
	fe := domain.FieldErrors{}
	if fe.Err() != nil {
		t.Fatal("empty FieldErrors must yield a nil error")
	}
	fe.Add("name", "required")
	fe.Add("name", "too_long")
	var ve *domain.ValidationError
	if !errors.As(fe.Err(), &ve) || ve.Fields["name"] != "required" {
		t.Fatalf("err = %v", fe.Err())
	}
}

func TestConflict_IsMatchesByCodeEvenWhenDetailsAreAttached(t *testing.T) {
	base := domain.Conflict("subject_name_taken", "msg")
	withDetails := base.With(map[string]any{"index": 2})
	if !errors.Is(withDetails, base) {
		t.Fatal("a conflict with details must still match its sentinel")
	}
	if errors.Is(withDetails, domain.Conflict("other", "msg")) {
		t.Fatal("different codes must not match")
	}
	if withDetails.Details["index"] != 2 || base.Details != nil {
		t.Fatalf("With must copy: base=%v with=%v", base.Details, withDetails.Details)
	}
}

func TestPgError_ExtractsCodeAndConstraintThroughWrapping(t *testing.T) {
	err := fmt.Errorf("insert: %w", &pgconn.PgError{Code: "23505", ConstraintName: "uq_one_active_plan"})
	code, constraint, ok := domain.PgError(err)
	if !ok || code != domain.PgUniqueViolation || constraint != "uq_one_active_plan" {
		t.Fatalf("got %q %q %v", code, constraint, ok)
	}
	if _, _, ok := domain.PgError(errors.New("plain")); ok {
		t.Fatal("a non-PostgreSQL error must report ok=false")
	}
}
```

`backend/internal/domain/opt_test.go`:

```go
package domain_test

import (
	"encoding/json"
	"testing"

	"konkoor/internal/domain"
)

type patchBody struct {
	A domain.Opt[int]    `json:"a"`
	B domain.Opt[string] `json:"b"`
}

func TestOpt_DistinguishesAbsentNullAndValue(t *testing.T) {
	var p patchBody
	if err := json.Unmarshal([]byte(`{}`), &p); err != nil || p.A.Set || p.B.Set {
		t.Fatalf("absent keys must stay unset: %+v %v", p, err)
	}
	p = patchBody{}
	if err := json.Unmarshal([]byte(`{"a":null,"b":"x"}`), &p); err != nil {
		t.Fatal(err)
	}
	if !p.A.Set || !p.A.Null || p.A.Value != 0 {
		t.Errorf("A = %+v, want set+null", p.A)
	}
	if !p.B.Set || p.B.Null || p.B.Value != "x" {
		t.Errorf("B = %+v, want set value x", p.B)
	}
}

func TestOpt_WrongTypeIsAnError(t *testing.T) {
	var p patchBody
	if err := json.Unmarshal([]byte(`{"a":"not a number"}`), &p); err == nil {
		t.Fatal("expected a type error")
	}
}
```

`backend/internal/domain/text_test.go`:

```go
package domain_test

import (
	"strings"
	"testing"

	"konkoor/internal/domain"
)

func TestCleanText(t *testing.T) {
	cases := []struct {
		name     string
		in       string
		max      int
		required bool
		want     string
		code     string
	}{
		{"trims", "  سارا  ", 10, true, "سارا", ""},
		{"required blank", "   ", 10, true, "", "required"},
		{"optional blank", "", 10, false, "", ""},
		{"counts runes not bytes", strings.Repeat("ا", 10), 10, true, strings.Repeat("ا", 10), ""},
		{"too long", strings.Repeat("ا", 11), 10, true, strings.Repeat("ا", 11), "too_long"},
		{"nul byte", "a\x00b", 10, true, "a\x00b", "invalid"},
		{"invalid utf8", "a\xffb", 10, true, "a\xffb", "invalid"},
	}
	for _, c := range cases {
		got, code := domain.CleanText(c.in, c.max, c.required)
		if got != c.want || code != c.code {
			t.Errorf("%s: got (%q, %q), want (%q, %q)", c.name, got, code, c.want, c.code)
		}
	}
}

func TestCleanOptional_EmptyBecomesNull(t *testing.T) {
	blank, spaces, text := "", "   ", " book "
	if v, code := domain.CleanOptional(nil, 10); v.Valid || code != "" {
		t.Errorf("nil: %+v %q", v, code)
	}
	for _, s := range []*string{&blank, &spaces} {
		if v, code := domain.CleanOptional(s, 10); v.Valid || code != "" {
			t.Errorf("%q: %+v %q", *s, v, code)
		}
	}
	if v, code := domain.CleanOptional(&text, 10); !v.Valid || v.String != "book" || code != "" {
		t.Errorf("text: %+v %q", v, code)
	}
	long := strings.Repeat("x", 11)
	if _, code := domain.CleanOptional(&long, 10); code != "too_long" {
		t.Errorf("long: %q", code)
	}
}
```

`backend/internal/domain/dates_test.go`:

```go
package domain_test

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"konkoor/internal/domain"
)

func TestParseDate_StrictFormatAndRange(t *testing.T) {
	good := []string{"2026-10-08", "2000-01-01", "2100-12-31", "2028-02-29"}
	for _, s := range good {
		if _, ok := domain.ParseDate(s); !ok {
			t.Errorf("%q should parse", s)
		}
	}
	bad := []string{"", "2026-1-8", "2026-13-01", "2026-02-30", "1999-12-31", "2101-01-01",
		" 2026-10-08", "2026-10-08T00:00:00Z", "08-10-2026", "2026/10/08", "2026-10-08\x00"}
	for _, s := range bad {
		if _, ok := domain.ParseDate(s); ok {
			t.Errorf("%q should be rejected", s)
		}
	}
}

func TestDates_RoundTripAndNull(t *testing.T) {
	d, _ := domain.ParseDate("2026-10-08")
	pg := domain.PgDate(d)
	if !pg.Valid || domain.DateString(pg) != "2026-10-08" {
		t.Fatalf("round trip: %+v", pg)
	}
	if p := domain.DatePtr(pg); p == nil || *p != "2026-10-08" {
		t.Fatalf("DatePtr = %v", p)
	}
	if domain.DatePtr(pgtype.Date{}) != nil {
		t.Fatal("a NULL date must map to nil")
	}
}

func TestDaysInclusive(t *testing.T) {
	a := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	if n := domain.DaysInclusive(a, a); n != 1 {
		t.Errorf("same day = %d", n)
	}
	if n := domain.DaysInclusive(a, a.AddDate(0, 0, 13)); n != 14 {
		t.Errorf("two weeks = %d", n)
	}
}
```

- [ ] **Step 6: Write the failing numeric, txn and credentials tests**

`backend/internal/numeric/numeric_test.go`:

```go
package numeric_test

import (
	"math"
	"testing"

	"konkoor/internal/numeric"
)

func TestFromFloat_AcceptsTwoDecimalsInRange(t *testing.T) {
	for _, v := range []float64{0, 0.07, 1, 12.5, 33.33, 0.1 + 0.2, 99999999.99} {
		n, err := numeric.FromFloat(v)
		if err != nil || !n.Valid {
			t.Errorf("%v: %v", v, err)
			continue
		}
		if got := numeric.ToFloat(n); math.Abs(got-math.Round(v*100)/100) > 1e-9 {
			t.Errorf("%v round-tripped to %v", v, got)
		}
	}
}

func TestFromFloat_RejectsEverythingElse(t *testing.T) {
	for _, v := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), -1, -0.01, 0.001, 1.005, 1e8, 100000000, 1e12} {
		if _, err := numeric.FromFloat(v); err == nil {
			t.Errorf("%v should be rejected", v)
		}
	}
}
```

`backend/internal/txn/txn_test.go`:

```go
package txn_test

import (
	"context"
	"errors"
	"testing"

	"konkoor/internal/store"
	"konkoor/internal/testdb"
	"konkoor/internal/txn"
)

func TestRun_CommitsOnNilAndRollsBackOnError(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	create := func(q *store.Queries, email string) error {
		_, err := q.CreateCounselor(ctx, store.CreateCounselorParams{Email: email, PasswordHash: "h", Name: "n"})
		return err
	}
	count := func() int {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM counselors`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	boom := errors.New("boom")
	err := txn.Run(ctx, pool, func(q *store.Queries) error {
		if err := create(q, "rolled@example.test"); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) || count() != 0 {
		t.Fatalf("rollback: err=%v count=%d", err, count())
	}

	if err := txn.Run(ctx, pool, func(q *store.Queries) error { return create(q, "kept@example.test") }); err != nil {
		t.Fatal(err)
	}
	if count() != 1 {
		t.Fatalf("commit: count=%d", count())
	}
}
```

`backend/internal/auth/credentials_test.go`:

```go
package auth_test

import (
	"testing"

	"golang.org/x/crypto/bcrypt"

	"konkoor/internal/auth"
)

// Phase 3 review carry-over: students.pin_hash and students.access_token are both NOT NULL and
// hashSecret is unexported, so student creation goes through this helper.
func TestNewStudentCredentials_ShapeAndHash(t *testing.T) {
	svc, _ := newService(t)
	a, err := svc.NewStudentCredentials()
	if err != nil {
		t.Fatal(err)
	}
	b, err := svc.NewStudentCredentials()
	if err != nil {
		t.Fatal(err)
	}
	if !auth.PlausibleToken(a.AccessToken) {
		t.Errorf("access token %q must have the NewAccessToken shape", a.AccessToken)
	}
	if !auth.ValidPin(a.Pin) {
		t.Errorf("pin %q must be 4 digits", a.Pin)
	}
	if bcrypt.CompareHashAndPassword([]byte(a.PinHash), []byte(a.Pin)) != nil {
		t.Error("PinHash must be the bcrypt hash of Pin")
	}
	if a.PinHash == a.Pin {
		t.Error("the PIN must not be stored in clear")
	}
	if a.AccessToken == b.AccessToken {
		t.Error("tokens must be random")
	}
}
```

- [ ] **Step 7: Run all of them to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/domain/... ./internal/numeric/... ./internal/txn/... ./internal/auth/ -count=1`
Expected: FAIL, build errors such as `no required module provides package konkoor/internal/domain`/`undefined: domain.FieldErrors`/`svc.NewStudentCredentials undefined`.

- [ ] **Step 8: Implement `internal/domain`**

`backend/internal/domain/errors.go`:

```go
// Package domain is the shared vocabulary of the student/subject and plan/task services: not-found,
// per-field validation errors and named 409 conflicts, plus strict input-cleaning helpers.
// HTTP concerns (status codes, the error envelope) live in package httpapi.
package domain

import "errors"

// ErrNotFound means the resource does not exist or belongs to another counselor (spec §3-3: both are a 404).
var ErrNotFound = errors.New("domain: not found")

// ErrStudentArchived is returned when a new subject or plan is requested for an archived student.
var ErrStudentArchived = Conflict("student_archived", "دانش‌آموز بایگانی شده است")

// FieldErrors collects per-field validation codes (e.g. "name": "required").
type FieldErrors map[string]string

// Add records code for field unless the field already has one (the first problem wins).
func (f FieldErrors) Add(field, code string) {
	if _, taken := f[field]; !taken {
		f[field] = code
	}
}

// Err returns nil when no field failed, otherwise a *ValidationError.
func (f FieldErrors) Err() error {
	if len(f) == 0 {
		return nil
	}
	return &ValidationError{Fields: f}
}

// ValidationError answers HTTP 400 validation_failed with details.fields.
type ValidationError struct{ Fields map[string]string }

// Error never includes the offending values.
func (e *ValidationError) Error() string { return "domain: validation failed" }

// ConflictError answers HTTP 409 with a stable machine-readable code (spec §3-3: state conflicts).
type ConflictError struct {
	Code    string
	Message string
	Details map[string]any
}

func (e *ConflictError) Error() string { return "domain: conflict: " + e.Code }

// Is makes errors.Is(err, sentinel) work for copies produced by With.
func (e *ConflictError) Is(target error) bool {
	t, ok := target.(*ConflictError)
	return ok && t.Code == e.Code
}

// Conflict builds a sentinel conflict. Keep sentinels in package-level vars.
func Conflict(code, message string) *ConflictError {
	return &ConflictError{Code: code, Message: message}
}

// With returns a copy carrying details (for example the batch index that caused it).
func (e *ConflictError) With(details map[string]any) *ConflictError {
	c := *e
	c.Details = details
	return &c
}
```

`backend/internal/domain/pg.go`:

```go
package domain

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

// SQLSTATE codes the services translate into conflicts.
const (
	PgUniqueViolation     = "23505"
	PgForeignKeyViolation = "23503"
	PgExclusionViolation  = "23P01"
)

// PgError extracts the SQLSTATE and constraint name from err (wrapped errors included).
func PgError(err error) (code, constraint string, ok bool) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code, pgErr.ConstraintName, true
	}
	return "", "", false
}
```

`backend/internal/domain/opt.go`:

```go
package domain

import "encoding/json"

// Opt is a tri-state PATCH field: absent (Set=false), JSON null (Set && Null) or a value.
// encoding/json only calls UnmarshalJSON for keys that are present, which is what makes
// "absent" distinguishable from "null".
type Opt[T any] struct {
	Set   bool
	Null  bool
	Value T
}

func (o *Opt[T]) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		o.Null = true
		var zero T
		o.Value = zero
		return nil
	}
	return json.Unmarshal(b, &o.Value)
}
```

`backend/internal/domain/text.go`:

```go
package domain

import (
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"
)

// CleanText trims s and returns a field code ("" when valid). Length is counted in runes. NUL bytes
// and invalid UTF-8 are refused because PostgreSQL would reject them with an error that would
// otherwise surface as a 500.
func CleanText(s string, maxRunes int, required bool) (string, string) {
	s = strings.TrimSpace(s)
	switch {
	case !utf8.ValidString(s) || strings.ContainsRune(s, 0):
		return s, "invalid"
	case s == "":
		if required {
			return s, "required"
		}
		return s, ""
	case utf8.RuneCountInString(s) > maxRunes:
		return s, "too_long"
	}
	return s, ""
}

// CleanOptional is CleanText for nullable columns: nil or blank input becomes SQL NULL.
func CleanOptional(s *string, maxRunes int) (pgtype.Text, string) {
	if s == nil {
		return pgtype.Text{}, ""
	}
	v, code := CleanText(*s, maxRunes, false)
	if code != "" || v == "" {
		return pgtype.Text{}, code
	}
	return pgtype.Text{String: v, Valid: true}, ""
}

// TextPtr maps a nullable text column to a JSON-friendly pointer.
func TextPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	s := t.String
	return &s
}
```

`backend/internal/domain/dates.go`:

```go
package domain

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// DateLayout is the only accepted date format on the API (Gregorian; Jalali is a frontend concern, spec §3-1).
const (
	DateLayout = "2006-01-02"
	MinYear    = 2000
	MaxYear    = 2100
)

// ParseDate accepts exactly YYYY-MM-DD with a year in [MinYear, MaxYear] and returns UTC midnight.
func ParseDate(s string) (time.Time, bool) {
	if len(s) != len(DateLayout) {
		return time.Time{}, false
	}
	t, err := time.Parse(DateLayout, s)
	if err != nil || t.Year() < MinYear || t.Year() > MaxYear {
		return time.Time{}, false
	}
	return t, true
}

func PgDate(t time.Time) pgtype.Date { return pgtype.Date{Time: t, Valid: true} }

func DateString(d pgtype.Date) string { return d.Time.Format(DateLayout) }

// DatePtr maps a nullable date column to a JSON-friendly pointer.
func DatePtr(d pgtype.Date) *string {
	if !d.Valid {
		return nil
	}
	s := DateString(d)
	return &s
}

// DaysInclusive counts the days from start to end including both (both are UTC midnights).
func DaysInclusive(start, end time.Time) int {
	return int(end.Sub(start).Hours()/24) + 1
}
```

- [ ] **Step 9: Implement numeric, txn and the credentials helper**

`backend/internal/numeric/numeric.go`:

```go
// Package numeric converts between Go floats and PostgreSQL numeric(10,2) values (pgtype.Numeric).
// The sqlc output keeps pgtype.Numeric; this package is the single place that builds and reads it.
package numeric

import (
	"errors"
	"math"
	"strconv"

	"github.com/jackc/pgx/v5/pgtype"
)

// ErrInvalid means the value is not a finite, non-negative number with at most two decimals that fits numeric(10,2).
var ErrInvalid = errors.New("numeric: not a finite non-negative number with at most 2 decimals in range")

const maxCents = 9_999_999_999 // numeric(10,2): 99,999,999.99

// FromFloat validates v and returns it as a numeric. NaN, which PostgreSQL's numeric would accept, is rejected here.
func FromFloat(v float64) (pgtype.Numeric, error) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return pgtype.Numeric{}, ErrInvalid
	}
	cents := math.Round(v * 100)
	if cents < 0 || cents > maxCents || math.Abs(v*100-cents) > 1e-9*math.Max(1, math.Abs(cents)) {
		return pgtype.Numeric{}, ErrInvalid
	}
	var n pgtype.Numeric
	if err := n.Scan(strconv.FormatFloat(cents/100, 'f', 2, 64)); err != nil {
		return pgtype.Numeric{}, err
	}
	return n, nil
}

// ToFloat reads a numeric back; NULL or NaN read as 0 (never produced by this codebase).
func ToFloat(n pgtype.Numeric) float64 {
	f, err := n.Float64Value()
	if err != nil || !f.Valid || math.IsNaN(f.Float64) {
		return 0
	}
	return f.Float64
}
```

`backend/internal/txn/txn.go`:

```go
// Package txn runs a function inside one database transaction.
package txn

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"konkoor/internal/store"
)

// Run executes fn with queries bound to a new transaction: commit when fn returns nil, otherwise roll back.
// The rollback after a successful commit is a no-op.
func Run(ctx context.Context, pool *pgxpool.Pool, fn func(q *store.Queries) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(store.New(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
```

`backend/internal/auth/credentials.go`:

```go
package auth

import "fmt"

// StudentCredentials is everything students.access_token and students.pin_hash need at creation,
// plus the plaintext PIN that is shown to the counselor exactly once.
type StudentCredentials struct {
	AccessToken string
	Pin         string
	PinHash     string
}

// NewStudentCredentials generates a student's access token (always via NewAccessToken: the verify-pin
// rate limiter depends on the 43-character shape), a uniform random 4-digit PIN and the PIN's bcrypt hash.
func (s *Service) NewStudentCredentials() (StudentCredentials, error) {
	token, err := NewAccessToken()
	if err != nil {
		return StudentCredentials{}, err
	}
	pin, err := generatePin()
	if err != nil {
		return StudentCredentials{}, err
	}
	hash, err := hashSecret(pin, s.cost)
	if err != nil {
		return StudentCredentials{}, fmt.Errorf("hash pin: %w", err)
	}
	return StudentCredentials{AccessToken: token, Pin: pin, PinHash: hash}, nil
}
```

- [ ] **Step 10: Run the Task 1 tests and the whole suite**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/domain/... ./internal/numeric/... ./internal/txn/... ./internal/auth/ ./internal/store/ ./internal/database/ -count=1`
Expected: every package `ok`.

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps backend gofmt -l . && docker compose -f docker-compose.dev.yml run --rm --no-deps backend go vet ./...`
Expected: `gofmt -l` prints nothing; `go vet` prints nothing.

- [ ] **Step 11: Commit**

```bash
git add backend/db/migrations/00008_plan_listing_indexes.sql backend/internal/store/plans_index_test.go backend/internal/domain backend/internal/numeric backend/internal/txn backend/internal/auth/credentials.go backend/internal/auth/credentials_test.go
git commit -m "feat(core): add plan listing indexes, domain error vocabulary, numeric and txn helpers and student credential issuing"
```

### Task 2: student queries + service (create with credentials, list, get, update, archive)

SQL, generated store, `internal/students` service and its tests. Student creation is the only place that issues credentials, so the credential rules, the view that hides secrets and the ownership-scoped queries belong together.

**Files:**
- Create: `backend/db/queries/students.sql` (+ generated `backend/internal/store/students.sql.go`)
- Create: `backend/internal/domain/student.go`
- Create: `backend/internal/students/service.go`, `students.go`
- Test: `backend/internal/students/helpers_test.go`, `students_test.go`

- [ ] **Step 1: Write the queries**

`backend/db/queries/students.sql`:

```sql
-- Ownership (spec §3-4) is part of every WHERE clause. The student's pin_hash and the
-- failed-attempt counter are never selected by these queries; access_token only by the detail query.

-- name: CreateStudent :one
INSERT INTO students (counselor_id, name, track, grade, target_rank, exam_date, access_token, pin_hash)
VALUES (sqlc.arg(counselor_id), sqlc.arg(name), sqlc.arg(track), sqlc.arg(grade),
        sqlc.narg(target_rank), sqlc.narg(exam_date), sqlc.arg(access_token), sqlc.arg(pin_hash))
RETURNING id;

-- pin_locked is evaluated by the database clock (like the lock itself, spec §7-3).
-- updated_at is deliberately not selected: ReservePinAttempt bumps it on every PIN attempt.
-- name: GetStudentForCounselor :one
SELECT id, name, track, grade, target_rank, exam_date, access_token, is_archived, created_at,
       pin_locked_until,
       (pin_locked_until IS NOT NULL AND pin_locked_until > now())::boolean AS pin_locked
FROM students
WHERE id = sqlc.arg(id) AND counselor_id = sqlc.arg(counselor_id);

-- name: ListStudentsForCounselor :many
SELECT s.id, s.name, s.track, s.grade, s.target_rank, s.exam_date, s.is_archived, s.created_at,
       s.pin_locked_until,
       (s.pin_locked_until IS NOT NULL AND s.pin_locked_until > now())::boolean AS pin_locked,
       p.id AS active_plan_id, p.start_date AS active_plan_start_date,
       p.end_date AS active_plan_end_date, p.activated_at AS active_plan_activated_at
FROM students s
LEFT JOIN study_plans p ON p.student_id = s.id AND p.status = 'active'
WHERE s.counselor_id = sqlc.arg(counselor_id) AND s.is_archived = sqlc.arg(archived)::boolean
ORDER BY s.name, s.id;

-- A NULL argument leaves the column alone, except target_rank / exam_date, which can be cleared:
-- their set_* flag says "the key was present", and a NULL value then clears the column.
-- name: UpdateStudentForCounselor :one
UPDATE students SET
  name        = COALESCE(sqlc.narg(name)::text, name),
  track       = COALESCE(sqlc.narg(track)::text, track),
  grade       = COALESCE(sqlc.narg(grade)::text, grade),
  target_rank = CASE WHEN sqlc.arg(set_target_rank)::boolean THEN sqlc.narg(target_rank)::int ELSE target_rank END,
  exam_date   = CASE WHEN sqlc.arg(set_exam_date)::boolean THEN sqlc.narg(exam_date)::date ELSE exam_date END
WHERE id = sqlc.arg(id) AND counselor_id = sqlc.arg(counselor_id)
RETURNING id;

-- name: ArchiveStudentForCounselor :execrows
UPDATE students SET is_archived = true
WHERE id = sqlc.arg(id) AND counselor_id = sqlc.arg(counselor_id);

-- name: GetActivePlanForStudent :one
SELECT p.id, p.start_date, p.end_date, p.activated_at
FROM study_plans p
JOIN students s ON s.id = p.student_id
WHERE p.student_id = sqlc.arg(student_id) AND s.counselor_id = sqlc.arg(counselor_id) AND p.status = 'active';

-- Used only to explain an empty result of an ownership-scoped INSERT ... SELECT (not found vs archived).
-- name: GetOwnedStudentState :one
SELECT is_archived FROM students
WHERE id = sqlc.arg(id) AND counselor_id = sqlc.arg(counselor_id);
```

- [ ] **Step 2: Generate the store and inspect the names the service will use**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps backend go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.27.0 generate`
Expected: no output, exit code 0, new file `backend/internal/store/students.sql.go`.

Run: `Grep` for `type .*Params struct|type .*Row struct` in `backend/internal/store/students.sql.go`.
Expected (the service below relies on exactly these; if sqlc names a field differently, adapt only the service code, never the generated file):
- `CreateStudentParams{CounselorID, Name, Track, Grade, TargetRank pgtype.Int4, ExamDate pgtype.Date, AccessToken, PinHash}`; `CreateStudent` returns `int64`
- `GetStudentForCounselorParams{ID, CounselorID}`; `GetStudentForCounselorRow{ID, Name, Track, Grade, TargetRank, ExamDate, AccessToken, IsArchived, CreatedAt pgtype.Timestamptz, PinLockedUntil pgtype.Timestamptz, PinLocked bool}`
- `ListStudentsForCounselorParams{CounselorID, Archived bool}`; `ListStudentsForCounselorRow{ID, Name, Track, Grade, TargetRank, ExamDate, IsArchived, CreatedAt, PinLockedUntil, PinLocked, ActivePlanID pgtype.Int8, ActivePlanStartDate pgtype.Date, ActivePlanEndDate pgtype.Date, ActivePlanActivatedAt pgtype.Timestamptz}`
- `UpdateStudentForCounselorParams{Name, Track, Grade pgtype.Text, SetTargetRank bool, TargetRank pgtype.Int4, SetExamDate bool, ExamDate pgtype.Date, ID, CounselorID}`; returns `int64`
- `ArchiveStudentForCounselorParams{ID, CounselorID}` (`int64` rows); `GetActivePlanForStudentParams{StudentID, CounselorID}` / `GetActivePlanForStudentRow{ID, StartDate, EndDate, ActivatedAt}`; `GetOwnedStudentStateParams{ID, CounselorID}` returns `bool`

- [ ] **Step 3: Write the failing service tests**

`backend/internal/students/helpers_test.go`:

```go
package students_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"konkoor/internal/auth"
	"konkoor/internal/students"
	"konkoor/internal/testdb"
)

var ctx = context.Background()

func ptr[T any](v T) *T { return &v }

func day(s string) time.Time {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return d
}

type env struct {
	t    *testing.T
	pool *pgxpool.Pool
	auth *auth.Service
	svc  *students.Service
}

// newEnv returns services on a fresh migrated database; MinCost keeps bcrypt fast.
func newEnv(t *testing.T) *env {
	t.Helper()
	pool := testdb.New(t)
	a, err := auth.New(pool, auth.Options{BcryptCost: bcrypt.MinCost})
	if err != nil {
		t.Fatal(err)
	}
	return &env{t: t, pool: pool, auth: a, svc: students.New(pool, a)}
}

func (e *env) counselor(email string) int64 {
	e.t.Helper()
	c, err := e.auth.CreateCounselor(ctx, email, "Counselor", "correct horse battery")
	if err != nil {
		e.t.Fatal(err)
	}
	return c.ID
}

func (e *env) student(counselorID int64, name string) students.Created {
	e.t.Helper()
	c, err := e.svc.Create(ctx, counselorID, students.CreateInput{Name: name, Track: "math", Grade: "12"})
	if err != nil {
		e.t.Fatal(err)
	}
	return c
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.pool.Exec(ctx, sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

func (e *env) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return n
}
```

`backend/internal/students/students_test.go`:

```go
package students_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"konkoor/internal/auth"
	"konkoor/internal/domain"
	"konkoor/internal/students"
)

func TestCreate_IssuesCredentialsOnceAndHidesSecretsFromTheView(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor("a@example.test")

	got, err := e.svc.Create(ctx, cid, students.CreateInput{
		Name: " Sara ", Track: "math", Grade: "12", TargetRank: ptr(500), ExamDate: ptr("2027-06-20"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Student.Name != "Sara" || *got.Student.TargetRank != 500 || *got.Student.ExamDate != "2027-06-20" {
		t.Fatalf("student = %+v", got.Student)
	}
	if !auth.PlausibleToken(got.AccessToken) || got.AccessPath != "/s/"+got.AccessToken || !auth.ValidPin(got.Pin) {
		t.Fatalf("credentials = %+v", got)
	}
	var hash, token string
	if err := e.pool.QueryRow(ctx, `SELECT pin_hash, access_token FROM students WHERE id = $1`, got.Student.ID).Scan(&hash, &token); err != nil {
		t.Fatal(err)
	}
	if token != got.AccessToken || bcrypt.CompareHashAndPassword([]byte(hash), []byte(got.Pin)) != nil {
		t.Fatal("the stored token and the bcrypt hash of the returned PIN must match the response")
	}
	// The credentials work end to end.
	if _, err := e.auth.VerifyStudentPin(ctx, got.AccessToken, got.Pin); err != nil {
		t.Fatalf("returned pin must sign in: %v", err)
	}
	// The student view is safe to serialise: no secrets, no updated_at (bumped by every PIN attempt).
	b, _ := json.Marshal(got.Student)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	for _, banned := range []string{"pin", "pin_hash", "access_token", "updated_at", "failed_pin_attempts"} {
		if _, present := m[banned]; present {
			t.Errorf("student JSON must not contain %q: %s", banned, b)
		}
	}
}

func TestCreate_ValidationFailuresCreateNothing(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor("a@example.test")
	cases := []struct {
		name        string
		in          students.CreateInput
		field, code string
	}{
		{"blank name", students.CreateInput{Name: "  ", Track: "math", Grade: "12"}, "name", "required"},
		{"long name", students.CreateInput{Name: strings.Repeat("ا", 101), Track: "math", Grade: "12"}, "name", "too_long"},
		{"nul byte", students.CreateInput{Name: "a\x00b", Track: "math", Grade: "12"}, "name", "invalid"},
		{"missing track", students.CreateInput{Name: "A", Grade: "12"}, "track", "required"},
		{"missing grade", students.CreateInput{Name: "A", Track: "math"}, "grade", "required"},
		{"rank zero", students.CreateInput{Name: "A", Track: "math", Grade: "12", TargetRank: ptr(0)}, "target_rank", "out_of_range"},
		{"rank huge", students.CreateInput{Name: "A", Track: "math", Grade: "12", TargetRank: ptr(10_000_001)}, "target_rank", "out_of_range"},
		{"bad exam date", students.CreateInput{Name: "A", Track: "math", Grade: "12", ExamDate: ptr("2027-13-01")}, "exam_date", "invalid_date"},
		{"short exam date", students.CreateInput{Name: "A", Track: "math", Grade: "12", ExamDate: ptr("2027-6-1")}, "exam_date", "invalid_date"},
	}
	for _, c := range cases {
		_, err := e.svc.Create(ctx, cid, c.in)
		var ve *domain.ValidationError
		if !errors.As(err, &ve) || ve.Fields[c.field] != c.code {
			t.Errorf("%s: err = %v", c.name, err)
		}
	}
	if n := e.count(`SELECT count(*) FROM students`); n != 0 {
		t.Fatalf("%d students were created by invalid input", n)
	}
}

func TestList_IsScopedByCounselorAndArchivedFlagAndShowsActivePlan(t *testing.T) {
	e := newEnv(t)
	c1, c2 := e.counselor("a@example.test"), e.counselor("b@example.test")
	zahra, ali, other := e.student(c1, "Zahra"), e.student(c1, "Ali"), e.student(c2, "Other")
	if _, err := e.svc.Archive(ctx, c1, ali.Student.ID); err != nil {
		t.Fatal(err)
	}
	e.exec(`INSERT INTO study_plans (student_id, start_date, end_date, status, activated_at)
	        VALUES ($1, $2, $3, 'active', now())`, zahra.Student.ID, day("2026-10-01"), day("2026-10-14"))

	active, err := e.svc.List(ctx, c1, false)
	if err != nil || len(active) != 1 || active[0].Name != "Zahra" {
		t.Fatalf("active = %+v, %v", active, err)
	}
	if p := active[0].ActivePlan; p == nil || p.StartDate != "2026-10-01" || p.EndDate != "2026-10-14" {
		t.Fatalf("active plan summary = %+v", active[0].ActivePlan)
	}
	archived, err := e.svc.List(ctx, c1, true)
	if err != nil || len(archived) != 1 || archived[0].Name != "Ali" || archived[0].ActivePlan != nil {
		t.Fatalf("archived = %+v, %v", archived, err)
	}
	theirs, err := e.svc.List(ctx, c2, false)
	if err != nil || len(theirs) != 1 || theirs[0].ID != other.Student.ID {
		t.Fatalf("other counselor sees %+v, %v", theirs, err)
	}
	empty, err := e.svc.List(ctx, e.counselor("c@example.test"), false)
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("a counselor with no students must get an empty, non-nil slice: %#v %v", empty, err)
	}
}

func TestGet_ReturnsAccessLinkSubjectsAndPlanAndIsOwnershipScoped(t *testing.T) {
	e := newEnv(t)
	c1, c2 := e.counselor("a@example.test"), e.counselor("b@example.test")
	s := e.student(c1, "Sara")
	e.exec(`INSERT INTO subjects (student_id, name, baseline_level) VALUES ($1, 'Math', 'weak')`, s.Student.ID)

	d, err := e.svc.Get(ctx, c1, s.Student.ID)
	if err != nil {
		t.Fatal(err)
	}
	if d.AccessToken != s.AccessToken || d.AccessPath != "/s/"+s.AccessToken || len(d.Subjects) != 1 || d.ActivePlan != nil {
		t.Fatalf("detail = %+v", d)
	}
	if _, err := e.svc.Get(ctx, c2, s.Student.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another counselor: err = %v, want ErrNotFound", err)
	}
	if _, err := e.svc.Get(ctx, c1, 999999); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing id: err = %v", err)
	}
}

func TestGet_ShowsPinLockWhileActive(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor("a@example.test")
	s := e.student(cid, "Sara")
	if d, _ := e.svc.Get(ctx, cid, s.Student.ID); d.PinLockedUntil != nil {
		t.Fatal("a fresh student is not locked")
	}
	wrong := "0000"
	if s.Pin == wrong {
		wrong = "1111"
	}
	for i := 0; i < auth.MaxPinAttempts; i++ {
		_, _ = e.auth.VerifyStudentPin(ctx, s.AccessToken, wrong)
	}
	d, err := e.svc.Get(ctx, cid, s.Student.ID)
	if err != nil || d.PinLockedUntil == nil {
		t.Fatalf("lock must be visible after %d failures: %+v %v", auth.MaxPinAttempts, d.Student, err)
	}
}

func TestUpdate_PatchesFieldsAndClearsNullableOnes(t *testing.T) {
	e := newEnv(t)
	c1, c2 := e.counselor("a@example.test"), e.counselor("b@example.test")
	s, err := e.svc.Create(ctx, c1, students.CreateInput{Name: "Sara", Track: "math", Grade: "12", TargetRank: ptr(500), ExamDate: ptr("2027-06-20")})
	if err != nil {
		t.Fatal(err)
	}
	id := s.Student.ID

	got, err := e.svc.Update(ctx, c1, id, students.UpdateInput{Name: ptr(" Sara K "), TargetRank: domain.Opt[int]{Set: true, Value: 300}})
	if err != nil || got.Name != "Sara K" || *got.TargetRank != 300 || *got.ExamDate != "2027-06-20" || got.Track != "math" {
		t.Fatalf("partial update = %+v, %v", got, err)
	}
	got, err = e.svc.Update(ctx, c1, id, students.UpdateInput{
		TargetRank: domain.Opt[int]{Set: true, Null: true}, ExamDate: domain.Opt[string]{Set: true, Null: true},
	})
	if err != nil || got.TargetRank != nil || got.ExamDate != nil {
		t.Fatalf("clearing = %+v, %v", got, err)
	}

	var ve *domain.ValidationError
	if _, err := e.svc.Update(ctx, c1, id, students.UpdateInput{}); !errors.As(err, &ve) || ve.Fields["body"] != "no_fields" {
		t.Errorf("empty patch err = %v", err)
	}
	if _, err := e.svc.Update(ctx, c1, id, students.UpdateInput{Name: ptr("  ")}); !errors.As(err, &ve) || ve.Fields["name"] != "required" {
		t.Errorf("blank name err = %v", err)
	}
	if _, err := e.svc.Update(ctx, c1, id, students.UpdateInput{ExamDate: domain.Opt[string]{Set: true, Value: "nope"}}); !errors.As(err, &ve) || ve.Fields["exam_date"] != "invalid_date" {
		t.Errorf("bad date err = %v", err)
	}
	if _, err := e.svc.Update(ctx, c2, id, students.UpdateInput{Name: ptr("Hijack")}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("another counselor: err = %v, want ErrNotFound", err)
	}
	if d, _ := e.svc.Get(ctx, c1, id); d.Name != "Sara K" {
		t.Errorf("the other counselor's update must not apply, name = %q", d.Name)
	}
}

func TestArchive_IsIdempotentRevokesSessionsAndBlocksSignIn(t *testing.T) {
	e := newEnv(t)
	c1, c2 := e.counselor("a@example.test"), e.counselor("b@example.test")
	s := e.student(c1, "Sara")
	session, err := e.auth.VerifyStudentPin(ctx, s.AccessToken, s.Pin)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := e.svc.Archive(ctx, c2, s.Student.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another counselor: err = %v", err)
	}
	if n := e.count(`SELECT count(*) FROM student_sessions`); n != 1 {
		t.Fatalf("a foreign archive attempt must not touch sessions, have %d", n)
	}
	for i := 0; i < 2; i++ { // second call proves idempotence
		got, err := e.svc.Archive(ctx, c1, s.Student.ID)
		if err != nil || !got.IsArchived {
			t.Fatalf("archive #%d = %+v, %v", i+1, got, err)
		}
	}
	if n := e.count(`SELECT count(*) FROM student_sessions`); n != 0 {
		t.Errorf("sessions left after archive: %d", n)
	}
	if _, err := e.auth.StudentBySession(ctx, session); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("old session err = %v", err)
	}
	if _, err := e.auth.VerifyStudentPin(ctx, s.AccessToken, s.Pin); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Errorf("archived student sign-in err = %v", err)
	}
}
```

- [ ] **Step 4: Run to verify it fails**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/students/ -count=1`
Expected: FAIL, build error `no required module provides package konkoor/internal/students` / `undefined: students.New`.

- [ ] **Step 5: Implement `domain/student.go`**

`backend/internal/domain/student.go`:

```go
package domain

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"konkoor/internal/store"
)

// ClassifyMissingStudent explains why an ownership-scoped INSERT ... SELECT FROM students matched no
// row: ErrNotFound when the student does not exist or is another counselor's, ErrStudentArchived
// when it is the counselor's but archived. The lookup is itself scoped by counselor_id, so it
// reveals nothing about other counselors' students.
func ClassifyMissingStudent(ctx context.Context, q *store.Queries, counselorID, studentID int64) error {
	archived, err := q.GetOwnedStudentState(ctx, store.GetOwnedStudentStateParams{ID: studentID, CounselorID: counselorID})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if archived {
		return ErrStudentArchived
	}
	return fmt.Errorf("domain: student %d is owned and active but the guarded statement matched nothing", studentID)
}
```

- [ ] **Step 6: Implement the service**

`backend/internal/students/service.go`:

```go
// Package students implements student profile and subject management (spec §9 step 1, §10).
package students

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"konkoor/internal/auth"
	"konkoor/internal/store"
)

// AccessPathPrefix is the path under which a student opens their private link (spec §3-3).
const AccessPathPrefix = "/s/"

// CredentialIssuer creates a student's access token, PIN and PIN hash. *auth.Service implements it;
// hashing stays inside package auth.
type CredentialIssuer interface {
	NewStudentCredentials() (auth.StudentCredentials, error)
}

type Service struct {
	pool  *pgxpool.Pool
	q     *store.Queries
	creds CredentialIssuer
}

func New(pool *pgxpool.Pool, creds CredentialIssuer) *Service {
	return &Service{pool: pool, q: store.New(pool), creds: creds}
}
```

`backend/internal/students/students.go`:

```go
package students

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"konkoor/internal/domain"
	"konkoor/internal/store"
	"konkoor/internal/txn"
)

const (
	maxNameRunes  = 100
	maxTrackRunes = 50
	maxGradeRunes = 50
	maxTargetRank = 10_000_000
)

// Student is the counselor-facing profile. updated_at is deliberately absent: every PIN attempt
// bumps it (Phase 3 review), so it is not a meaningful "last modified" time.
type Student struct {
	ID             int64      `json:"id"`
	Name           string     `json:"name"`
	Track          string     `json:"track"`
	Grade          string     `json:"grade"`
	TargetRank     *int32     `json:"target_rank"`
	ExamDate       *string    `json:"exam_date"`
	IsArchived     bool       `json:"is_archived"`
	PinLockedUntil *time.Time `json:"pin_locked_until"` // non-nil only while the lock is active
	CreatedAt      time.Time  `json:"created_at"`
}

type PlanBrief struct {
	ID          int64      `json:"id"`
	StartDate   string     `json:"start_date"`
	EndDate     string     `json:"end_date"`
	ActivatedAt *time.Time `json:"activated_at"`
}

// ListItem is a row of GET /students (no tokens).
type ListItem struct {
	Student
	ActivePlan *PlanBrief `json:"active_plan"`
}

// Detail is GET /students/:id: profile + subjects + active plan + the re-copyable access link (spec §7-4).
type Detail struct {
	Student
	AccessToken string     `json:"access_token"`
	AccessPath  string     `json:"access_path"`
	Subjects    []Subject  `json:"subjects"`
	ActivePlan  *PlanBrief `json:"active_plan"`
}

// Created is the POST /students response. Pin is the only time the plaintext PIN is ever available.
type Created struct {
	Student     Student `json:"student"`
	Pin         string  `json:"pin"`
	AccessToken string  `json:"access_token"`
	AccessPath  string  `json:"access_path"`
}

type CreateInput struct {
	Name       string  `json:"name"`
	Track      string  `json:"track"`
	Grade      string  `json:"grade"`
	TargetRank *int    `json:"target_rank"`
	ExamDate   *string `json:"exam_date"`
}

type UpdateInput struct {
	Name       *string            `json:"name"`
	Track      *string            `json:"track"`
	Grade      *string            `json:"grade"`
	TargetRank domain.Opt[int]    `json:"target_rank"`
	ExamDate   domain.Opt[string] `json:"exam_date"`
}

func (in UpdateInput) empty() bool {
	return in.Name == nil && in.Track == nil && in.Grade == nil && !in.TargetRank.Set && !in.ExamDate.Set
}

func newStudent(id int64, name, track, grade string, rank pgtype.Int4, exam pgtype.Date, archived bool,
	created, lockedUntil pgtype.Timestamptz, locked bool) Student {
	st := Student{
		ID: id, Name: name, Track: track, Grade: grade, ExamDate: domain.DatePtr(exam),
		IsArchived: archived, CreatedAt: created.Time,
	}
	if rank.Valid {
		r := rank.Int32
		st.TargetRank = &r
	}
	if locked && lockedUntil.Valid {
		t := lockedUntil.Time
		st.PinLockedUntil = &t
	}
	return st
}

func newPlanBrief(id int64, start, end pgtype.Date, activated pgtype.Timestamptz) *PlanBrief {
	p := &PlanBrief{ID: id, StartDate: domain.DateString(start), EndDate: domain.DateString(end)}
	if activated.Valid {
		t := activated.Time
		p.ActivatedAt = &t
	}
	return p
}

func cleanRequired(field, v string, max int, fe domain.FieldErrors) string {
	s, code := domain.CleanText(v, max, true)
	if code != "" {
		fe.Add(field, code)
	}
	return s
}

func cleanRank(v int, fe domain.FieldErrors) pgtype.Int4 {
	if v < 1 || v > maxTargetRank {
		fe.Add("target_rank", "out_of_range")
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: int32(v), Valid: true}
}

func cleanExamDate(v string, fe domain.FieldErrors) pgtype.Date {
	t, ok := domain.ParseDate(v)
	if !ok {
		fe.Add("exam_date", "invalid_date")
		return pgtype.Date{}
	}
	return domain.PgDate(t)
}

// Create registers a student with a fresh access token and PIN (spec §9 step 1). Both credentials come
// from the auth service's helper; only the bcrypt hash of the PIN is stored.
func (s *Service) Create(ctx context.Context, counselorID int64, in CreateInput) (Created, error) {
	fe := domain.FieldErrors{}
	name := cleanRequired("name", in.Name, maxNameRunes, fe)
	track := cleanRequired("track", in.Track, maxTrackRunes, fe)
	grade := cleanRequired("grade", in.Grade, maxGradeRunes, fe)
	var rank pgtype.Int4
	if in.TargetRank != nil {
		rank = cleanRank(*in.TargetRank, fe)
	}
	var exam pgtype.Date
	if in.ExamDate != nil {
		exam = cleanExamDate(*in.ExamDate, fe)
	}
	if err := fe.Err(); err != nil {
		return Created{}, err
	}

	cred, err := s.creds.NewStudentCredentials()
	if err != nil {
		return Created{}, fmt.Errorf("issue student credentials: %w", err)
	}
	id, err := s.q.CreateStudent(ctx, store.CreateStudentParams{
		CounselorID: counselorID, Name: name, Track: track, Grade: grade, TargetRank: rank, ExamDate: exam,
		AccessToken: cred.AccessToken, PinHash: cred.PinHash,
	})
	if err != nil {
		return Created{}, fmt.Errorf("create student: %w", err)
	}
	d, err := s.Get(ctx, counselorID, id)
	if err != nil {
		return Created{}, err
	}
	return Created{Student: d.Student, Pin: cred.Pin, AccessToken: cred.AccessToken, AccessPath: AccessPathPrefix + cred.AccessToken}, nil
}

// List returns the counselor's students (archived or not) with their active plan summary.
func (s *Service) List(ctx context.Context, counselorID int64, archived bool) ([]ListItem, error) {
	rows, err := s.q.ListStudentsForCounselor(ctx, store.ListStudentsForCounselorParams{CounselorID: counselorID, Archived: archived})
	if err != nil {
		return nil, fmt.Errorf("list students: %w", err)
	}
	out := make([]ListItem, 0, len(rows))
	for _, r := range rows {
		item := ListItem{Student: newStudent(r.ID, r.Name, r.Track, r.Grade, r.TargetRank, r.ExamDate, r.IsArchived, r.CreatedAt, r.PinLockedUntil, r.PinLocked)}
		if r.ActivePlanID.Valid {
			item.ActivePlan = newPlanBrief(r.ActivePlanID.Int64, r.ActivePlanStartDate, r.ActivePlanEndDate, r.ActivePlanActivatedAt)
		}
		out = append(out, item)
	}
	return out, nil
}

// Get returns one student the counselor owns; anyone else's is domain.ErrNotFound.
func (s *Service) Get(ctx context.Context, counselorID, id int64) (Detail, error) {
	r, err := s.q.GetStudentForCounselor(ctx, store.GetStudentForCounselorParams{ID: id, CounselorID: counselorID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Detail{}, domain.ErrNotFound
	}
	if err != nil {
		return Detail{}, fmt.Errorf("get student: %w", err)
	}
	subjects, err := s.listSubjects(ctx, counselorID, id, false)
	if err != nil {
		return Detail{}, err
	}
	d := Detail{
		Student:     newStudent(r.ID, r.Name, r.Track, r.Grade, r.TargetRank, r.ExamDate, r.IsArchived, r.CreatedAt, r.PinLockedUntil, r.PinLocked),
		AccessToken: r.AccessToken,
		AccessPath:  AccessPathPrefix + r.AccessToken,
		Subjects:    subjects,
	}
	plan, err := s.q.GetActivePlanForStudent(ctx, store.GetActivePlanForStudentParams{StudentID: id, CounselorID: counselorID})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return Detail{}, fmt.Errorf("get active plan: %w", err)
	default:
		d.ActivePlan = newPlanBrief(plan.ID, plan.StartDate, plan.EndDate, plan.ActivatedAt)
	}
	return d, nil
}

// Update applies a partial change. Absent keys are untouched; null clears target_rank / exam_date.
func (s *Service) Update(ctx context.Context, counselorID, id int64, in UpdateInput) (Student, error) {
	if in.empty() {
		return Student{}, &domain.ValidationError{Fields: map[string]string{"body": "no_fields"}}
	}
	fe := domain.FieldErrors{}
	p := store.UpdateStudentForCounselorParams{ID: id, CounselorID: counselorID}
	if in.Name != nil {
		p.Name = pgtype.Text{String: cleanRequired("name", *in.Name, maxNameRunes, fe), Valid: true}
	}
	if in.Track != nil {
		p.Track = pgtype.Text{String: cleanRequired("track", *in.Track, maxTrackRunes, fe), Valid: true}
	}
	if in.Grade != nil {
		p.Grade = pgtype.Text{String: cleanRequired("grade", *in.Grade, maxGradeRunes, fe), Valid: true}
	}
	if in.TargetRank.Set {
		p.SetTargetRank = true
		if !in.TargetRank.Null {
			p.TargetRank = cleanRank(in.TargetRank.Value, fe)
		}
	}
	if in.ExamDate.Set {
		p.SetExamDate = true
		if !in.ExamDate.Null {
			p.ExamDate = cleanExamDate(in.ExamDate.Value, fe)
		}
	}
	if err := fe.Err(); err != nil {
		return Student{}, err
	}
	if _, err := s.q.UpdateStudentForCounselor(ctx, p); errors.Is(err, pgx.ErrNoRows) {
		return Student{}, domain.ErrNotFound
	} else if err != nil {
		return Student{}, fmt.Errorf("update student: %w", err)
	}
	d, err := s.Get(ctx, counselorID, id)
	return d.Student, err
}

// Archive hides a student and revokes their sessions in one transaction. Archived students cannot sign in
// (VerifyStudentPin and StudentBySession already refuse them). Idempotent.
func (s *Service) Archive(ctx context.Context, counselorID, id int64) (Student, error) {
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		n, err := q.ArchiveStudentForCounselor(ctx, store.ArchiveStudentForCounselorParams{ID: id, CounselorID: counselorID})
		if err != nil {
			return err
		}
		if n == 0 {
			return domain.ErrNotFound
		}
		_, err = q.DeleteStudentSessionsForCounselor(ctx, store.DeleteStudentSessionsForCounselorParams{StudentID: id, CounselorID: counselorID})
		return err
	})
	if err != nil {
		return Student{}, err
	}
	d, err := s.Get(ctx, counselorID, id)
	return d.Student, err
}
```

`Get` calls `listSubjects`, which Task 3 defines. To keep this task compilable on its own, create a temporary stub now and replace it in Task 3:

Temporary stub (`backend/internal/students/subjects.go`, replaced in Task 3 Step 5):

`backend/internal/students/subjects.go (stub)`:

```go
package students

import "context"

// Subject is defined fully in Task 3.
type Subject struct {
	ID int64 `json:"id"`
}

func (s *Service) listSubjects(ctx context.Context, counselorID, studentID int64, archived bool) ([]Subject, error) {
	return []Subject{}, nil
}
```

Because the stub always returns no subjects, `TestGet_ReturnsAccessLinkSubjectsAndPlanAndIsOwnershipScoped` (it expects one subject) cannot pass until Task 3. Keep the test as written; Step 7 selects the other tests with `-run`, and Task 3 Step 6 runs the whole package.

- [ ] **Step 7: Run the tests**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/students/ -count=1 -run 'TestCreate|TestList|TestGet_ShowsPinLock|TestUpdate|TestArchive'`
Expected: `ok  	konkoor/internal/students`.

- [ ] **Step 8: Commit**

```bash
git add backend/db/queries/students.sql backend/internal/store backend/internal/domain/student.go backend/internal/students
git commit -m "feat(students): add student queries and service with one-time credentials, partial update and archive"
```

---

### Task 3: subject queries + service (batch create, list, update, archive)

Subjects belong to a student, are created in batches in one transaction, are never deleted (spec §5-2), and share the students package, queries conventions and fixtures.

**Files:**
- Create: `backend/db/queries/subjects.sql` (+ generated `backend/internal/store/subjects.sql.go`)
- Modify (replace the temporary stub): `backend/internal/students/subjects.go`
- Test: `backend/internal/students/subjects_test.go`

- [ ] **Step 1: Write the queries**

`backend/db/queries/subjects.sql`:

```sql
-- Subjects live at student level and are archived, never deleted (spec §5-2).
-- Ownership is part of each statement; there are no UPDATE aliases because sqlc needs plain table names there.

-- name: CreateSubjectForCounselor :one
INSERT INTO subjects (student_id, name, baseline_level, resource, note)
SELECT s.id, sqlc.arg(name)::text, sqlc.arg(baseline_level)::text, sqlc.narg(resource)::text, sqlc.narg(note)::text
FROM students s
WHERE s.id = sqlc.arg(student_id) AND s.counselor_id = sqlc.arg(counselor_id) AND s.is_archived = false
RETURNING *;

-- name: ListSubjectsForStudent :many
SELECT sb.* FROM subjects sb
JOIN students s ON s.id = sb.student_id
WHERE sb.student_id = sqlc.arg(student_id) AND s.counselor_id = sqlc.arg(counselor_id)
  AND sb.is_archived = sqlc.arg(archived)::boolean
ORDER BY sb.name, sb.id;

-- name: UpdateSubjectForCounselor :one
UPDATE subjects SET
  name           = COALESCE(sqlc.narg(name)::text, name),
  baseline_level = COALESCE(sqlc.narg(baseline_level)::text, baseline_level),
  resource       = CASE WHEN sqlc.arg(set_resource)::boolean THEN sqlc.narg(resource)::text ELSE resource END,
  note           = CASE WHEN sqlc.arg(set_note)::boolean THEN sqlc.narg(note)::text ELSE note END
WHERE subjects.id = sqlc.arg(id)
  AND subjects.student_id IN (SELECT s.id FROM students s WHERE s.counselor_id = sqlc.arg(counselor_id))
RETURNING *;

-- name: ArchiveSubjectForCounselor :one
UPDATE subjects SET is_archived = true
WHERE subjects.id = sqlc.arg(id)
  AND subjects.student_id IN (SELECT s.id FROM students s WHERE s.counselor_id = sqlc.arg(counselor_id))
RETURNING *;
```

- [ ] **Step 2: Generate the store**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps backend go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.27.0 generate`
Expected: no output; new `backend/internal/store/subjects.sql.go`. Expected names used below: `CreateSubjectForCounselorParams{Name, BaselineLevel string, Resource, Note pgtype.Text, StudentID, CounselorID int64}` returning `Subject`; `ListSubjectsForStudentParams{StudentID, CounselorID, Archived}` returning `[]Subject`; `UpdateSubjectForCounselorParams{Name, BaselineLevel pgtype.Text, SetResource bool, Resource pgtype.Text, SetNote bool, Note pgtype.Text, ID, CounselorID}` returning `Subject`; `ArchiveSubjectForCounselorParams{ID, CounselorID}` returning `Subject`.

- [ ] **Step 3: Write the failing tests**

`backend/internal/students/subjects_test.go`:

```go
package students_test

import (
	"errors"
	"strings"
	"testing"

	"konkoor/internal/domain"
	"konkoor/internal/students"
)

func math() students.SubjectInput {
	return students.SubjectInput{Name: "Math", BaselineLevel: "weak"}
}

func physics() students.SubjectInput {
	return students.SubjectInput{Name: "Physics", BaselineLevel: "good", Resource: ptr(" Halliday "), Note: ptr("")}
}

func TestCreateSubjects_BatchInsertsInOrderAndTrimsOptionalText(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor("a@example.test")
	s := e.student(cid, "Sara")

	got, err := e.svc.CreateSubjects(ctx, cid, s.Student.ID, []students.SubjectInput{math(), physics()})
	if err != nil || len(got) != 2 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if got[0].Name != "Math" || got[0].Resource != nil || got[1].Name != "Physics" {
		t.Fatalf("subjects = %+v", got)
	}
	if got[1].Resource == nil || *got[1].Resource != "Halliday" || got[1].Note != nil {
		t.Fatalf("physics optional text = %+v", got[1])
	}
	if got[0].StudentID != s.Student.ID || got[0].IsArchived {
		t.Fatalf("subject = %+v", got[0])
	}
}

func TestCreateSubjects_IsAtomic(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor("a@example.test")
	s := e.student(cid, "Sara")
	if _, err := e.svc.CreateSubjects(ctx, cid, s.Student.ID, []students.SubjectInput{math()}); err != nil {
		t.Fatal(err)
	}

	// Physics is new but the batch also repeats Math, which exists: nothing may be inserted.
	_, err := e.svc.CreateSubjects(ctx, cid, s.Student.ID, []students.SubjectInput{physics(), math()})
	if !errors.Is(err, students.ErrSubjectNameTaken) {
		t.Fatalf("err = %v, want ErrSubjectNameTaken", err)
	}
	var ce *domain.ConflictError
	if !errors.As(err, &ce) || ce.Details["index"] != 1 {
		t.Fatalf("details = %+v, want the offending batch index", ce)
	}
	if n := e.count(`SELECT count(*) FROM subjects WHERE student_id = $1`, s.Student.ID); n != 1 {
		t.Fatalf("subjects = %d, want 1 (rolled back)", n)
	}
}

func TestCreateSubjects_ValidationReportsIndexedFields(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor("a@example.test")
	s := e.student(cid, "Sara")
	cases := []struct {
		name  string
		in    []students.SubjectInput
		field string
		code  string
	}{
		{"empty batch", nil, "body", "empty"},
		{"too many", make([]students.SubjectInput, 51), "body", "too_many"},
		{"blank name", []students.SubjectInput{math(), {Name: " ", BaselineLevel: "weak"}}, "subjects[1].name", "required"},
		{"bad level", []students.SubjectInput{{Name: "A", BaselineLevel: "expert"}}, "subjects[0].baseline_level", "invalid_choice"},
		{"duplicate in batch", []students.SubjectInput{math(), math()}, "subjects[1].name", "duplicate"},
		{"long resource", []students.SubjectInput{{Name: "A", BaselineLevel: "weak", Resource: ptr(strings.Repeat("x", 201))}}, "subjects[0].resource", "too_long"},
	}
	for _, c := range cases {
		_, err := e.svc.CreateSubjects(ctx, cid, s.Student.ID, c.in)
		var ve *domain.ValidationError
		if !errors.As(err, &ve) || ve.Fields[c.field] != c.code {
			t.Errorf("%s: err = %v (fields %+v)", c.name, err, ve)
		}
	}
	if n := e.count(`SELECT count(*) FROM subjects`); n != 0 {
		t.Fatalf("%d subjects created by invalid input", n)
	}
}

func TestCreateSubjects_OwnershipAndArchivedStudent(t *testing.T) {
	e := newEnv(t)
	c1, c2 := e.counselor("a@example.test"), e.counselor("b@example.test")
	s := e.student(c1, "Sara")
	if _, err := e.svc.CreateSubjects(ctx, c2, s.Student.ID, []students.SubjectInput{math()}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another counselor: err = %v, want ErrNotFound", err)
	}
	if _, err := e.svc.CreateSubjects(ctx, c1, 999999, []students.SubjectInput{math()}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing student: err = %v", err)
	}
	if _, err := e.svc.Archive(ctx, c1, s.Student.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CreateSubjects(ctx, c1, s.Student.ID, []students.SubjectInput{math()}); !errors.Is(err, domain.ErrStudentArchived) {
		t.Fatalf("archived student: err = %v, want ErrStudentArchived", err)
	}
}

func TestListSubjects_ArchivedFilterAndOwnership(t *testing.T) {
	e := newEnv(t)
	c1, c2 := e.counselor("a@example.test"), e.counselor("b@example.test")
	s := e.student(c1, "Sara")
	made, err := e.svc.CreateSubjects(ctx, c1, s.Student.ID, []students.SubjectInput{math(), physics()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.ArchiveSubject(ctx, c1, made[0].ID); err != nil {
		t.Fatal(err)
	}

	live, err := e.svc.ListSubjects(ctx, c1, s.Student.ID, false)
	if err != nil || len(live) != 1 || live[0].Name != "Physics" {
		t.Fatalf("live = %+v, %v", live, err)
	}
	old, err := e.svc.ListSubjects(ctx, c1, s.Student.ID, true)
	if err != nil || len(old) != 1 || old[0].Name != "Math" || !old[0].IsArchived {
		t.Fatalf("archived = %+v, %v", old, err)
	}
	if _, err := e.svc.ListSubjects(ctx, c2, s.Student.ID, false); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another counselor: err = %v, want ErrNotFound (not an empty list)", err)
	}
	d, _ := e.svc.Get(ctx, c1, s.Student.ID)
	if len(d.Subjects) != 1 || d.Subjects[0].Name != "Physics" {
		t.Fatalf("student detail lists only live subjects: %+v", d.Subjects)
	}
}

func TestUpdateSubject_PatchClearsAndDetectsNameCollision(t *testing.T) {
	e := newEnv(t)
	c1, c2 := e.counselor("a@example.test"), e.counselor("b@example.test")
	s := e.student(c1, "Sara")
	made, _ := e.svc.CreateSubjects(ctx, c1, s.Student.ID, []students.SubjectInput{math(), physics()})
	mathID, physID := made[0].ID, made[1].ID

	got, err := e.svc.UpdateSubject(ctx, c1, physID, students.SubjectUpdate{
		BaselineLevel: ptr("medium"), Resource: domain.Opt[string]{Set: true, Null: true}, Note: domain.Opt[string]{Set: true, Value: " hard "},
	})
	if err != nil || got.BaselineLevel != "medium" || got.Resource != nil || got.Note == nil || *got.Note != "hard" || got.Name != "Physics" {
		t.Fatalf("update = %+v, %v", got, err)
	}
	if _, err := e.svc.UpdateSubject(ctx, c1, physID, students.SubjectUpdate{Name: ptr("Math")}); !errors.Is(err, students.ErrSubjectNameTaken) {
		t.Errorf("rename collision err = %v", err)
	}
	var ve *domain.ValidationError
	if _, err := e.svc.UpdateSubject(ctx, c1, physID, students.SubjectUpdate{}); !errors.As(err, &ve) || ve.Fields["body"] != "no_fields" {
		t.Errorf("empty patch err = %v", err)
	}
	if _, err := e.svc.UpdateSubject(ctx, c1, physID, students.SubjectUpdate{BaselineLevel: ptr("x")}); !errors.As(err, &ve) || ve.Fields["baseline_level"] != "invalid_choice" {
		t.Errorf("bad level err = %v", err)
	}
	if _, err := e.svc.UpdateSubject(ctx, c2, mathID, students.SubjectUpdate{Name: ptr("Hijack")}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("another counselor: err = %v, want ErrNotFound", err)
	}
	if n := e.count(`SELECT count(*) FROM subjects WHERE name = 'Hijack'`); n != 0 {
		t.Error("the foreign update must not apply")
	}
}

func TestArchiveSubject_IsIdempotentAndOwnershipScoped(t *testing.T) {
	e := newEnv(t)
	c1, c2 := e.counselor("a@example.test"), e.counselor("b@example.test")
	s := e.student(c1, "Sara")
	made, _ := e.svc.CreateSubjects(ctx, c1, s.Student.ID, []students.SubjectInput{math()})

	if _, err := e.svc.ArchiveSubject(ctx, c2, made[0].ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another counselor: err = %v", err)
	}
	for i := 0; i < 2; i++ {
		got, err := e.svc.ArchiveSubject(ctx, c1, made[0].ID)
		if err != nil || !got.IsArchived {
			t.Fatalf("archive #%d = %+v, %v", i+1, got, err)
		}
	}
}
```

- [ ] **Step 4: Run to verify it fails**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/students/ -run 'Subject' -count=1`
Expected: FAIL, build errors `undefined: students.SubjectInput` / `e.svc.CreateSubjects undefined`.

- [ ] **Step 5: Implement the subjects service**

Replace the contents of `backend/internal/students/subjects.go` entirely with:

`backend/internal/students/subjects.go`:

```go
package students

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"konkoor/internal/domain"
	"konkoor/internal/store"
	"konkoor/internal/txn"
)

const (
	maxSubjectNameRunes = 100
	maxResourceRunes    = 200
	maxNoteRunes        = 1000
	maxSubjectBatch     = 50
)

// ErrSubjectNameTaken: subjects.UNIQUE (student_id, name). Details.index names the offending batch item.
var ErrSubjectNameTaken = domain.Conflict("subject_name_taken", "درسی با این نام برای این دانش‌آموز وجود دارد")

type Subject struct {
	ID            int64     `json:"id"`
	StudentID     int64     `json:"student_id"`
	Name          string    `json:"name"`
	BaselineLevel string    `json:"baseline_level"`
	Resource      *string   `json:"resource"`
	Note          *string   `json:"note"`
	IsArchived    bool      `json:"is_archived"`
	CreatedAt     time.Time `json:"created_at"`
}

type SubjectInput struct {
	Name          string  `json:"name"`
	BaselineLevel string  `json:"baseline_level"`
	Resource      *string `json:"resource"`
	Note          *string `json:"note"`
}

type SubjectUpdate struct {
	Name          *string            `json:"name"`
	BaselineLevel *string            `json:"baseline_level"`
	Resource      domain.Opt[string] `json:"resource"`
	Note          domain.Opt[string] `json:"note"`
}

func (u SubjectUpdate) empty() bool {
	return u.Name == nil && u.BaselineLevel == nil && !u.Resource.Set && !u.Note.Set
}

func subjectView(sb store.Subject) Subject {
	return Subject{
		ID: sb.ID, StudentID: sb.StudentID, Name: sb.Name, BaselineLevel: sb.BaselineLevel,
		Resource: domain.TextPtr(sb.Resource), Note: domain.TextPtr(sb.Note),
		IsArchived: sb.IsArchived, CreatedAt: sb.CreatedAt.Time,
	}
}

func validLevel(l string) bool { return l == "weak" || l == "medium" || l == "good" }

func isNameTaken(err error) bool {
	code, constraint, ok := domain.PgError(err)
	return ok && code == domain.PgUniqueViolation && constraint == "subjects_student_id_name_key"
}

type cleanedSubject struct {
	name, level    string
	resource, note pgtype.Text
}

func cleanSubject(prefix string, in SubjectInput, fe domain.FieldErrors) cleanedSubject {
	var out cleanedSubject
	var code string
	if out.name, code = domain.CleanText(in.Name, maxSubjectNameRunes, true); code != "" {
		fe.Add(prefix+"name", code)
	}
	if validLevel(in.BaselineLevel) {
		out.level = in.BaselineLevel
	} else {
		fe.Add(prefix+"baseline_level", "invalid_choice")
	}
	if out.resource, code = domain.CleanOptional(in.Resource, maxResourceRunes); code != "" {
		fe.Add(prefix+"resource", code)
	}
	if out.note, code = domain.CleanOptional(in.Note, maxNoteRunes); code != "" {
		fe.Add(prefix+"note", code)
	}
	return out
}

// CreateSubjects inserts the whole batch in one transaction (all or nothing).
func (s *Service) CreateSubjects(ctx context.Context, counselorID, studentID int64, in []SubjectInput) ([]Subject, error) {
	if len(in) == 0 {
		return nil, &domain.ValidationError{Fields: map[string]string{"body": "empty"}}
	}
	if len(in) > maxSubjectBatch {
		return nil, &domain.ValidationError{Fields: map[string]string{"body": "too_many"}}
	}
	fe := domain.FieldErrors{}
	cleaned := make([]cleanedSubject, len(in))
	seen := map[string]bool{}
	for i, sj := range in {
		prefix := fmt.Sprintf("subjects[%d].", i)
		cleaned[i] = cleanSubject(prefix, sj, fe)
		if fe[prefix+"name"] == "" {
			if seen[cleaned[i].name] {
				fe.Add(prefix+"name", "duplicate")
			}
			seen[cleaned[i].name] = true
		}
	}
	if err := fe.Err(); err != nil {
		return nil, err
	}

	out := make([]Subject, 0, len(cleaned))
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		for i, c := range cleaned {
			row, err := q.CreateSubjectForCounselor(ctx, store.CreateSubjectForCounselorParams{
				Name: c.name, BaselineLevel: c.level, Resource: c.resource, Note: c.note,
				StudentID: studentID, CounselorID: counselorID,
			})
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.ClassifyMissingStudent(ctx, q, counselorID, studentID)
			}
			if isNameTaken(err) {
				return ErrSubjectNameTaken.With(map[string]any{"index": i})
			}
			if err != nil {
				return fmt.Errorf("create subject: %w", err)
			}
			out = append(out, subjectView(row))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ListSubjects returns the live (or archived) subjects of a student the counselor owns.
func (s *Service) ListSubjects(ctx context.Context, counselorID, studentID int64, archived bool) ([]Subject, error) {
	if _, err := s.q.GetOwnedStudentState(ctx, store.GetOwnedStudentStateParams{ID: studentID, CounselorID: counselorID}); errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	} else if err != nil {
		return nil, fmt.Errorf("check student: %w", err)
	}
	return s.listSubjects(ctx, counselorID, studentID, archived)
}

func (s *Service) listSubjects(ctx context.Context, counselorID, studentID int64, archived bool) ([]Subject, error) {
	rows, err := s.q.ListSubjectsForStudent(ctx, store.ListSubjectsForStudentParams{StudentID: studentID, CounselorID: counselorID, Archived: archived})
	if err != nil {
		return nil, fmt.Errorf("list subjects: %w", err)
	}
	out := make([]Subject, 0, len(rows))
	for _, r := range rows {
		out = append(out, subjectView(r))
	}
	return out, nil
}

// UpdateSubject applies a partial change; null clears resource / note.
func (s *Service) UpdateSubject(ctx context.Context, counselorID, id int64, in SubjectUpdate) (Subject, error) {
	if in.empty() {
		return Subject{}, &domain.ValidationError{Fields: map[string]string{"body": "no_fields"}}
	}
	fe := domain.FieldErrors{}
	p := store.UpdateSubjectForCounselorParams{ID: id, CounselorID: counselorID}
	if in.Name != nil {
		name, code := domain.CleanText(*in.Name, maxSubjectNameRunes, true)
		if code != "" {
			fe.Add("name", code)
		}
		p.Name = pgtype.Text{String: name, Valid: true}
	}
	if in.BaselineLevel != nil {
		if !validLevel(*in.BaselineLevel) {
			fe.Add("baseline_level", "invalid_choice")
		}
		p.BaselineLevel = pgtype.Text{String: *in.BaselineLevel, Valid: true}
	}
	if in.Resource.Set {
		p.SetResource = true
		if !in.Resource.Null {
			var code string
			if p.Resource, code = domain.CleanOptional(&in.Resource.Value, maxResourceRunes); code != "" {
				fe.Add("resource", code)
			}
		}
	}
	if in.Note.Set {
		p.SetNote = true
		if !in.Note.Null {
			var code string
			if p.Note, code = domain.CleanOptional(&in.Note.Value, maxNoteRunes); code != "" {
				fe.Add("note", code)
			}
		}
	}
	if err := fe.Err(); err != nil {
		return Subject{}, err
	}
	row, err := s.q.UpdateSubjectForCounselor(ctx, p)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Subject{}, domain.ErrNotFound
	case isNameTaken(err):
		return Subject{}, ErrSubjectNameTaken
	case err != nil:
		return Subject{}, fmt.Errorf("update subject: %w", err)
	}
	return subjectView(row), nil
}

// ArchiveSubject hides a subject without deleting it (history and trend need it). Idempotent.
func (s *Service) ArchiveSubject(ctx context.Context, counselorID, id int64) (Subject, error) {
	row, err := s.q.ArchiveSubjectForCounselor(ctx, store.ArchiveSubjectForCounselorParams{ID: id, CounselorID: counselorID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Subject{}, domain.ErrNotFound
	}
	if err != nil {
		return Subject{}, fmt.Errorf("archive subject: %w", err)
	}
	return subjectView(row), nil
}
```

- [ ] **Step 6: Run the students tests, vet and format**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/students/ -count=1`
Expected: `ok  	konkoor/internal/students` (including `TestGet_ReturnsAccessLinkSubjectsAndPlanAndIsOwnershipScoped`, which the temporary stub could not satisfy).

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps backend sh -c "gofmt -l . ; go vet ./..."`
Expected: no output.

- [ ] **Step 7: Commit**

```bash
git add backend/db/queries/subjects.sql backend/internal/store backend/internal/students
git commit -m "feat(students): add subject batch create, list, update and archive"
```

### Task 4: HTTP layer for students and subjects — error mapping, handlers, protected routes, route guard

Maps the domain vocabulary to the spec §3-3 envelope, registers every student/subject route behind `requireCounselor`, and adds the router-walking guard that makes "a new route forgot authentication" (or "`Deps.Auth == nil` silently registered nothing") a failing test.

**Files:**
- Create: `backend/internal/httpapi/service_errors.go`, `bind.go`, `students_api.go`, `subjects_api.go`, `workspace_routes.go`
- Modify: `backend/internal/httpapi/router.go`, `auth_routes.go`, `student_credentials.go`, `authenv_test.go`
- Test: `backend/internal/httpapi/workspace_env_test.go`, `students_api_test.go`, `subjects_api_test.go`, `route_guard_test.go`

- [ ] **Step 1: Extend the test environment and write the failing tests**

Modify `backend/internal/httpapi/authenv_test.go`: add the import `"konkoor/internal/students"` and, in `newAuthEnvWith`, add `Students: students.New(pool, svc),` to the `httpapi.Deps` literal (right after `Auth: svc,`).

`backend/internal/httpapi/workspace_env_test.go`:

```go
package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// counselorClient sends requests with one counselor's session cookie.
type counselorClient struct {
	e      *authEnv
	id     int64
	cookie string
}

// newCounselor seeds a counselor and logs in (login is limited to 5/minute per IP, so a test
// creates at most a few clients).
func (e *authEnv) newCounselor(email string) *counselorClient {
	e.t.Helper()
	c := e.seedCounselor(email)
	return &counselorClient{e: e, id: c.ID, cookie: e.loginCounselor(email)}
}

func (c *counselorClient) do(method, target string, body any) *httptest.ResponseRecorder {
	c.e.t.Helper()
	return c.e.call(method, target, body, withCookie("cs_session", c.cookie))
}

type createdStudent struct {
	Student struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	} `json:"student"`
	Pin         string `json:"pin"`
	AccessToken string `json:"access_token"`
	AccessPath  string `json:"access_path"`
}

func (c *counselorClient) createStudent(name string) createdStudent {
	c.e.t.Helper()
	rec := c.do(http.MethodPost, "/api/v1/students", map[string]any{"name": name, "track": "math", "grade": "12"})
	if rec.Code != http.StatusCreated {
		c.e.t.Fatalf("create student: %d %s", rec.Code, rec.Body.String())
	}
	return decodeJSON[createdStudent](c.e.t, rec)
}

type subjectsBody struct {
	Subjects []struct {
		ID         int64  `json:"id"`
		Name       string `json:"name"`
		IsArchived bool   `json:"is_archived"`
	} `json:"subjects"`
}

func (c *counselorClient) createSubject(studentID int64, name string) int64 {
	c.e.t.Helper()
	rec := c.do(http.MethodPost, "/api/v1/students/"+itoa(studentID)+"/subjects",
		[]map[string]any{{"name": name, "baseline_level": "medium"}})
	if rec.Code != http.StatusCreated {
		c.e.t.Fatalf("create subject: %d %s", rec.Code, rec.Body.String())
	}
	return decodeJSON[subjectsBody](c.e.t, rec).Subjects[0].ID
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	return decodeJSON[errEnvelope](t, rec).Error.Code
}
```

`backend/internal/httpapi/students_api_test.go`:

```go
package httpapi_test

import (
	"net/http"
	"strings"
	"testing"

	"konkoor/internal/auth"
)

func TestCreateStudent_ReturnsCredentialsOnceAndTheyWork(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")

	rec := cn.do(http.MethodPost, "/api/v1/students", map[string]any{
		"name": "Sara", "track": "math", "grade": "12", "target_rank": 500, "exam_date": "2027-06-20",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
	}
	out := decodeJSON[createdStudent](t, rec)
	if !auth.PlausibleToken(out.AccessToken) || out.AccessPath != "/s/"+out.AccessToken || !auth.ValidPin(out.Pin) {
		t.Fatalf("credentials = %+v", out)
	}
	// The PIN and link open the student's session.
	v := e.call(http.MethodPost, verifyURL(out.AccessToken), pinBody(out.Pin))
	if v.Code != http.StatusNoContent {
		t.Fatalf("verify-pin = %d %s", v.Code, v.Body.String())
	}
	me := e.call(http.MethodGet, "/api/v1/s/me", nil, withCookie("st_session", cookieFrom(v, "st_session").Value))
	if me.Code != http.StatusOK {
		t.Fatalf("/s/me = %d", me.Code)
	}
	// Neither secret is ever logged.
	assertNoLeak(t, e.logs.String(), out.Pin, out.AccessToken)

	// The detail endpoint re-shows the link but never the PIN, and neither list nor detail has updated_at.
	detail := decodeJSON[map[string]any](t, cn.do(http.MethodGet, "/api/v1/students/"+itoa(out.Student.ID), nil))
	if detail["access_token"] != out.AccessToken || detail["access_path"] != out.AccessPath {
		t.Errorf("detail must re-show the access link: %v", detail)
	}
	for _, banned := range []string{"pin", "pin_hash", "updated_at", "failed_pin_attempts"} {
		if _, present := detail[banned]; present {
			t.Errorf("detail must not contain %q", banned)
		}
	}
	list := cn.do(http.MethodGet, "/api/v1/students", nil)
	if body := list.Body.String(); strings.Contains(body, out.AccessToken) || strings.Contains(body, "updated_at") {
		t.Errorf("list must not expose tokens or updated_at: %s", body)
	}
}

func TestCreateStudent_Validation(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")

	rec := cn.do(http.MethodPost, "/api/v1/students", map[string]any{"name": " ", "track": "math", "grade": "12", "exam_date": "x"})
	if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "validation_failed" {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	fields := decodeJSON[errEnvelope](t, rec).Error.Details["fields"].(map[string]any)
	if fields["name"] != "required" || fields["exam_date"] != "invalid_date" {
		t.Errorf("fields = %v", fields)
	}
	// A body that is not an object is invalid JSON for this endpoint.
	rec = cn.do(http.MethodPost, "/api/v1/students", "just a string")
	if rec.Code != http.StatusBadRequest || decodeJSON[errEnvelope](t, rec).Error.Details["fields"].(map[string]any)["body"] != "invalid_json" {
		t.Errorf("bad body: %d %s", rec.Code, rec.Body.String())
	}
}

func TestStudents_ListPatchArchiveRoundTrip(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	a, b := cn.createStudent("Zahra"), cn.createStudent("Ali")
	base := "/api/v1/students/"

	patch := cn.do(http.MethodPatch, base+itoa(a.Student.ID), map[string]any{"name": "Zahra K", "exam_date": "2027-06-20"})
	if patch.Code != http.StatusOK || decodeJSON[map[string]any](t, patch)["name"] != "Zahra K" {
		t.Fatalf("patch = %d %s", patch.Code, patch.Body.String())
	}
	cleared := cn.do(http.MethodPatch, base+itoa(a.Student.ID), map[string]any{"exam_date": nil})
	if cleared.Code != http.StatusOK || decodeJSON[map[string]any](t, cleared)["exam_date"] != nil {
		t.Fatalf("null must clear exam_date: %d %s", cleared.Code, cleared.Body.String())
	}
	if rec := cn.do(http.MethodPatch, base+itoa(a.Student.ID), "x"); rec.Code != http.StatusBadRequest {
		t.Errorf("string body = %d", rec.Code)
	}
	if rec := cn.do(http.MethodPatch, base+itoa(a.Student.ID), map[string]any{}); rec.Code != http.StatusBadRequest {
		t.Errorf("empty patch = %d", rec.Code)
	}

	if rec := cn.do(http.MethodPost, base+itoa(b.Student.ID)+"/archive", nil); rec.Code != http.StatusOK ||
		decodeJSON[map[string]any](t, rec)["is_archived"] != true {
		t.Fatalf("archive = %d %s", rec.Code, rec.Body.String())
	}
	type listBody struct {
		Students []struct {
			ID int64 `json:"id"`
		} `json:"students"`
	}
	live := decodeJSON[listBody](t, cn.do(http.MethodGet, "/api/v1/students", nil))
	if len(live.Students) != 1 || live.Students[0].ID != a.Student.ID {
		t.Fatalf("live list = %+v", live)
	}
	arch := decodeJSON[listBody](t, cn.do(http.MethodGet, "/api/v1/students?archived=true", nil))
	if len(arch.Students) != 1 || arch.Students[0].ID != b.Student.ID {
		t.Fatalf("archived list = %+v", arch)
	}
	if rec := cn.do(http.MethodGet, "/api/v1/students?archived=maybe", nil); rec.Code != http.StatusBadRequest {
		t.Errorf("bad archived flag = %d", rec.Code)
	}
}

func TestStudents_AnotherCounselorsStudentIsA404EverywhereAndUnchanged(t *testing.T) {
	e := newAuthEnv(t)
	owner, intruder := e.newCounselor("a@example.test"), e.newCounselor("b@example.test")
	s := owner.createStudent("Sara")
	subj := owner.createSubject(s.Student.ID, "Math")
	id := itoa(s.Student.ID)

	for _, r := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/api/v1/students/" + id, nil},
		{http.MethodPatch, "/api/v1/students/" + id, map[string]any{"name": "Hijack"}},
		{http.MethodPost, "/api/v1/students/" + id + "/archive", nil},
		{http.MethodGet, "/api/v1/students/" + id + "/subjects", nil},
		{http.MethodPost, "/api/v1/students/" + id + "/subjects", []map[string]any{{"name": "X", "baseline_level": "weak"}}},
		{http.MethodPatch, "/api/v1/subjects/" + itoa(subj), map[string]any{"name": "Hijack"}},
		{http.MethodPost, "/api/v1/subjects/" + itoa(subj) + "/archive", nil},
		{http.MethodPost, "/api/v1/students/" + id + "/pin", map[string]any{}},
	} {
		rec := intruder.do(r.method, r.path, r.body)
		if rec.Code != http.StatusNotFound || errorCode(t, rec) != "not_found" {
			t.Errorf("%s %s = %d %s, want 404 not_found", r.method, r.path, rec.Code, rec.Body.String())
		}
	}
	detail := decodeJSON[map[string]any](t, owner.do(http.MethodGet, "/api/v1/students/"+id, nil))
	if detail["name"] != "Sara" || detail["is_archived"] != false {
		t.Fatalf("the intruder changed something: %v", detail)
	}
	if rec := owner.do(http.MethodGet, "/api/v1/students/abc", nil); rec.Code != http.StatusNotFound {
		t.Errorf("malformed id = %d, want 404", rec.Code)
	}
}

func TestStudentDetail_ShowsPinLockToTheCounselor(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	s := cn.createStudent("Sara")
	wrong := "0000"
	if s.Pin == wrong {
		wrong = "1111"
	}
	for i := 0; i < auth.MaxPinAttempts; i++ {
		e.call(http.MethodPost, verifyURL(s.AccessToken), pinBody(wrong))
	}
	detail := decodeJSON[map[string]any](t, cn.do(http.MethodGet, "/api/v1/students/"+itoa(s.Student.ID), nil))
	if detail["pin_locked_until"] == nil {
		t.Fatalf("lock must be visible to the counselor: %v", detail)
	}
}
```

`backend/internal/httpapi/subjects_api_test.go`:

```go
package httpapi_test

import (
	"net/http"
	"testing"
)

func TestSubjects_BatchCreateListPatchArchive(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	s := cn.createStudent("Sara")
	base := "/api/v1/students/" + itoa(s.Student.ID) + "/subjects"

	rec := cn.do(http.MethodPost, base, []map[string]any{
		{"name": "Math", "baseline_level": "weak", "resource": "Gaj"},
		{"name": "Physics", "baseline_level": "good"},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", rec.Code, rec.Body.String())
	}
	made := decodeJSON[subjectsBody](t, rec)
	if len(made.Subjects) != 2 || made.Subjects[0].Name != "Math" {
		t.Fatalf("made = %+v", made)
	}
	mathID := itoa(made.Subjects[0].ID)

	patch := cn.do(http.MethodPatch, "/api/v1/subjects/"+mathID, map[string]any{"baseline_level": "medium", "resource": nil})
	if patch.Code != http.StatusOK {
		t.Fatalf("patch = %d %s", patch.Code, patch.Body.String())
	}
	body := decodeJSON[map[string]any](t, patch)
	if body["baseline_level"] != "medium" || body["resource"] != nil {
		t.Errorf("patched = %v", body)
	}
	if rec := cn.do(http.MethodPost, "/api/v1/subjects/"+mathID+"/archive", nil); rec.Code != http.StatusOK {
		t.Fatalf("archive = %d", rec.Code)
	}
	live := decodeJSON[subjectsBody](t, cn.do(http.MethodGet, base, nil))
	if len(live.Subjects) != 1 || live.Subjects[0].Name != "Physics" {
		t.Errorf("live = %+v", live)
	}
	old := decodeJSON[subjectsBody](t, cn.do(http.MethodGet, base+"?archived=true", nil))
	if len(old.Subjects) != 1 || !old.Subjects[0].IsArchived {
		t.Errorf("archived = %+v", old)
	}
}

func TestSubjects_ErrorsMapToTheEnvelope(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	s := cn.createStudent("Sara")
	base := "/api/v1/students/" + itoa(s.Student.ID) + "/subjects"
	cn.createSubject(s.Student.ID, "Math")

	dup := cn.do(http.MethodPost, base, []map[string]any{{"name": "Chem", "baseline_level": "weak"}, {"name": "Math", "baseline_level": "weak"}})
	if dup.Code != http.StatusConflict || errorCode(t, dup) != "subject_name_taken" {
		t.Fatalf("duplicate = %d %s", dup.Code, dup.Body.String())
	}
	if idx := decodeJSON[errEnvelope](t, dup).Error.Details["index"]; idx != float64(1) {
		t.Errorf("details.index = %v, want 1", idx)
	}
	if left := decodeJSON[subjectsBody](t, cn.do(http.MethodGet, base, nil)); len(left.Subjects) != 1 {
		t.Errorf("the failed batch must not leave Chem behind: %+v", left)
	}

	bad := cn.do(http.MethodPost, base, []map[string]any{{"name": "", "baseline_level": "expert"}})
	fields := decodeJSON[errEnvelope](t, bad).Error.Details["fields"].(map[string]any)
	if bad.Code != http.StatusBadRequest || fields["subjects[0].name"] != "required" || fields["subjects[0].baseline_level"] != "invalid_choice" {
		t.Errorf("validation = %d %v", bad.Code, fields)
	}
	if rec := cn.do(http.MethodPost, base, []map[string]any{}); rec.Code != http.StatusBadRequest {
		t.Errorf("empty batch = %d", rec.Code)
	}
	if rec := cn.do(http.MethodPost, base, map[string]any{"name": "Not an array"}); rec.Code != http.StatusBadRequest {
		t.Errorf("object instead of array = %d", rec.Code)
	}

	cn.do(http.MethodPost, "/api/v1/students/"+itoa(s.Student.ID)+"/archive", nil)
	arch := cn.do(http.MethodPost, base, []map[string]any{{"name": "Bio", "baseline_level": "weak"}})
	if arch.Code != http.StatusConflict || errorCode(t, arch) != "student_archived" {
		t.Errorf("archived student = %d %s", arch.Code, arch.Body.String())
	}
}
```

`backend/internal/httpapi/route_guard_test.go`:

```go
package httpapi_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"konkoor/internal/httpapi"
	"konkoor/internal/students"
)

// publicRoutes are the only routes that may answer an anonymous request with something other than 401.
var publicRoutes = map[string]bool{
	"GET /api/v1/healthz":              true,
	"POST /api/v1/auth/login":          true,
	"POST /api/v1/auth/logout":         true,
	"POST /s/logout":                   true,
	"POST /s/:access_token/verify-pin": true,
}

// requiredRoutes is the spec §10 surface this codebase must have registered. It guards against the
// failure mode "Deps.Auth or a service was nil, so a whole group silently disappeared".
var requiredRoutes = []string{
	"GET /api/v1/auth/me",
	"POST /api/v1/students/:id/pin", "POST /api/v1/students/:id/regenerate-token",
	"GET /api/v1/students", "POST /api/v1/students",
	"GET /api/v1/students/:id", "PATCH /api/v1/students/:id", "POST /api/v1/students/:id/archive",
	"GET /api/v1/students/:id/subjects", "POST /api/v1/students/:id/subjects",
	"PATCH /api/v1/subjects/:id", "POST /api/v1/subjects/:id/archive",
}

func TestEveryNonPublicRouteRejectsAnonymousRequests(t *testing.T) {
	e := newAuthEnv(t)
	engine, ok := e.router.(*gin.Engine)
	if !ok {
		t.Fatal("router is not a *gin.Engine")
	}
	registered := map[string]bool{}
	for _, r := range engine.Routes() {
		key := r.Method + " " + r.Path
		registered[key] = true
		if publicRoutes[key] {
			continue
		}
		target := strings.NewReplacer(":id", "1", ":access_token", tok("x")).Replace(r.Path)
		if rec := e.call(r.Method, target, nil); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s answered an anonymous request with %d, want 401", key, rec.Code)
		}
	}
	for _, key := range requiredRoutes {
		if !registered[key] {
			t.Errorf("route %q is not registered", key)
		}
	}
}

func TestNewRouter_PanicsWhenWorkspaceServicesComeWithoutAuth(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("NewRouter must refuse to start routes that would be registered without authentication")
		}
	}()
	logger, _ := newLogger()
	httpapi.NewRouter(httpapi.Deps{Logger: logger, DB: fakePinger{}, Students: &students.Service{}})
}
```

- [ ] **Step 2: Run to verify it fails**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/httpapi/ -count=1`
Expected: FAIL, build error `unknown field Students in struct literal of type httpapi.Deps`.

- [ ] **Step 3: Implement error mapping and binding helpers**

`backend/internal/httpapi/service_errors.go`:

```go
package httpapi

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"konkoor/internal/domain"
)

// writeServiceError maps the shared service vocabulary to the spec §3-3 envelope:
// not found (also for another counselor's resource) -> 404, field errors -> 400, state conflicts -> 409.
// Anything else is logged with the request id and answered as a generic 500.
func writeServiceError(c *gin.Context, logger *slog.Logger, err error) {
	var ve *domain.ValidationError
	var ce *domain.ConflictError
	switch {
	case errors.Is(err, domain.ErrNotFound):
		NotFound(c)
	case errors.As(err, &ve):
		ValidationFailed(c, ve.Fields)
	case errors.As(err, &ce):
		WriteError(c, http.StatusConflict, ce.Code, ce.Message, ce.Details)
	default:
		internalError(c, logger, err)
	}
}
```

`backend/internal/httpapi/bind.go`:

```go
package httpapi

import (
	"errors"
	"io"
	"strconv"

	"github.com/gin-gonic/gin"
)

// bindJSON decodes the request body into dst; a malformed or wrongly typed body is a 400.
func bindJSON(c *gin.Context, dst any) bool {
	if err := c.ShouldBindJSON(dst); err != nil {
		ValidationFailed(c, map[string]string{"body": "invalid_json"})
		return false
	}
	return true
}

// bindOptionalJSON is bindJSON for endpoints whose body may be absent.
func bindOptionalJSON(c *gin.Context, dst any) bool {
	if err := c.ShouldBindJSON(dst); err != nil && !errors.Is(err, io.EOF) {
		ValidationFailed(c, map[string]string{"body": "invalid_json"})
		return false
	}
	return true
}

// resourceID parses :id; a malformed or non-positive id is simply a resource that does not exist.
func resourceID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		NotFound(c)
		return 0, false
	}
	return id, true
}

// archivedParam reads ?archived=true|false (default false).
func archivedParam(c *gin.Context) (archived bool, ok bool) {
	switch c.Query("archived") {
	case "", "false":
		return false, true
	case "true":
		return true, true
	}
	ValidationFailed(c, map[string]string{"archived": "must_be_true_or_false"})
	return false, false
}
```

Modify `backend/internal/httpapi/student_credentials.go`: replace the body of `studentID` so it delegates, and remove the now-unused `strconv` import:

```go
// studentID parses :id; a malformed or non-positive id is simply a resource that does not exist.
func studentID(c *gin.Context) (int64, bool) { return resourceID(c) }
```

- [ ] **Step 4: Implement the handlers**

`backend/internal/httpapi/students_api.go`:

```go
package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"konkoor/internal/students"
)

// studentsAPI serves the counselor's student and subject routes (spec §10). Every handler passes
// CounselorFrom(c).ID to the service, which scopes each query by it.
type studentsAPI struct {
	logger *slog.Logger
	svc    *students.Service
}

// create implements POST /api/v1/students. The response carries the one-time PIN and the access
// token, so the whole /students group is no-store.
func (a *studentsAPI) create(c *gin.Context) {
	var in students.CreateInput
	if !bindJSON(c, &in) {
		return
	}
	out, err := a.svc.Create(c.Request.Context(), CounselorFrom(c).ID, in)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusCreated, out)
}

func (a *studentsAPI) list(c *gin.Context) {
	archived, ok := archivedParam(c)
	if !ok {
		return
	}
	items, err := a.svc.List(c.Request.Context(), CounselorFrom(c).ID, archived)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"students": items})
}

func (a *studentsAPI) get(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	d, err := a.svc.Get(c.Request.Context(), CounselorFrom(c).ID, id)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, d)
}

func (a *studentsAPI) patch(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	var in students.UpdateInput
	if !bindJSON(c, &in) {
		return
	}
	st, err := a.svc.Update(c.Request.Context(), CounselorFrom(c).ID, id, in)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, st)
}

func (a *studentsAPI) archive(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	st, err := a.svc.Archive(c.Request.Context(), CounselorFrom(c).ID, id)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, st)
}
```

`backend/internal/httpapi/subjects_api.go`:

```go
package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"konkoor/internal/students"
)

// listSubjects implements GET /api/v1/students/:id/subjects?archived=.
func (a *studentsAPI) listSubjects(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	archived, ok := archivedParam(c)
	if !ok {
		return
	}
	out, err := a.svc.ListSubjects(c.Request.Context(), CounselorFrom(c).ID, id, archived)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"subjects": out})
}

// createSubjects implements POST /api/v1/students/:id/subjects; the body is a JSON array (spec §10).
func (a *studentsAPI) createSubjects(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	var in []students.SubjectInput
	if !bindJSON(c, &in) {
		return
	}
	out, err := a.svc.CreateSubjects(c.Request.Context(), CounselorFrom(c).ID, id, in)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"subjects": out})
}

func (a *studentsAPI) patchSubject(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	var in students.SubjectUpdate
	if !bindJSON(c, &in) {
		return
	}
	out, err := a.svc.UpdateSubject(c.Request.Context(), CounselorFrom(c).ID, id, in)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (a *studentsAPI) archiveSubject(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	out, err := a.svc.ArchiveSubject(c.Request.Context(), CounselorFrom(c).ID, id)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, out)
}
```

- [ ] **Step 5: Register the routes and add the guard**

`backend/internal/httpapi/workspace_routes.go`:

```go
package httpapi

import "github.com/gin-gonic/gin"

// registerWorkspaceRoutes wires the Phase 4 counselor routes (spec §10: students, subjects, plans, tasks).
// It is only reached from registerAuthRoutes, so requireCounselor is always the group middleware, and
// NewRouter refuses to build when these services are set without Deps.Auth. Nothing here may be
// registered outside a group that carries requireCounselor.
func registerWorkspaceRoutes(v1 *gin.RouterGroup, studentsGroup *gin.RouterGroup, d Deps, requireCounselor gin.HandlerFunc) {
	if d.Students != nil {
		sa := &studentsAPI{logger: d.Logger, svc: d.Students}
		studentsGroup.GET("", sa.list)
		studentsGroup.POST("", sa.create)
		studentsGroup.GET("/:id", sa.get)
		studentsGroup.PATCH("/:id", sa.patch)
		studentsGroup.POST("/:id/archive", sa.archive)
		studentsGroup.GET("/:id/subjects", sa.listSubjects)
		studentsGroup.POST("/:id/subjects", sa.createSubjects)

		subjects := v1.Group("/subjects", NoStore(), requireCounselor)
		subjects.PATCH("/:id", sa.patchSubject)
		subjects.POST("/:id/archive", sa.archiveSubject)
	}
}
```

Modify `backend/internal/httpapi/auth_routes.go`: directly after the two `students.POST(...)` lines add

```go
	registerWorkspaceRoutes(v1, students, d, requireCounselor)
```

and update the comment above the `students` group to say the Phase 4 routes are added to it.

Modify `backend/internal/httpapi/router.go`: add the import `"konkoor/internal/students"`, add the field to `Deps` (after `Auth`)

```go
	Students       *students.Service // nil disables the student and subject routes
```

and, at the top of `NewRouter` (before `gin.New()`), add the guard:

```go
	if d.Auth == nil && d.Students != nil {
		// Without Auth, no counselor route is registered at all; fail loudly instead of silently serving nothing.
		panic("httpapi: workspace services require Deps.Auth")
	}
```

Then run `docker compose -f docker-compose.dev.yml run --rm --no-deps backend gofmt -w internal/httpapi/router.go internal/httpapi/authenv_test.go` (adding the field re-aligns the trailing comments of `Deps` and the `Deps` literal in the test environment).

- [ ] **Step 6: Run the HTTP tests**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/httpapi/ -count=1`
Expected: `ok  	konkoor/internal/httpapi` (all pre-existing Phase 3 tests still pass with the extra routes registered).

- [ ] **Step 7: Commit**

```bash
git add backend/internal/httpapi
git commit -m "feat(http): add student and subject routes behind requireCounselor with error mapping and an anonymous-access route guard"
```

### Task 5: plan queries + service — create draft, get, list, date edits, status state machine, constraint-to-conflict mapping

The plan row itself: ownership-scoped queries, the `internal/plans` package skeleton, the pure transition table, the 409 mapping for the three roadmap-listed database errors (plus the FK), and the first plan-listing query (whose supporting index shipped in Task 1).

**Files:**
- Create: `backend/db/queries/plans.sql` (+ generated `backend/internal/store/plans.sql.go`)
- Create: `backend/internal/plans/service.go`, `errors.go`, `state.go`, `validate.go`, `plans.go`
- Test: `backend/internal/plans/helpers_test.go`, `state_test.go`, `errors_internal_test.go`, `plans_test.go`

- [ ] **Step 1: Write the queries**

`backend/db/queries/plans.sql`:

```sql
-- Every statement carries the ownership predicate (spec §3-4): a plan is reachable only through a
-- student whose counselor_id matches. study_plans.student_id has the (student_id, start_date) index from
-- migration 00008.

-- Creates a draft only for an owned, non-archived student; zero rows is classified by the service.
-- name: CreateDraftPlanForCounselor :one
INSERT INTO study_plans (student_id, start_date, end_date, status)
SELECT s.id, sqlc.arg(start_date)::date, sqlc.arg(end_date)::date, 'draft'
FROM students s
WHERE s.id = sqlc.arg(student_id) AND s.counselor_id = sqlc.arg(counselor_id) AND s.is_archived = false
RETURNING *;

-- name: GetPlanForCounselor :one
SELECT p.* FROM study_plans p
JOIN students s ON s.id = p.student_id
WHERE p.id = sqlc.arg(id) AND s.counselor_id = sqlc.arg(counselor_id);

-- Row lock for status changes and date edits. Task edits take FOR SHARE on the same row (tasks.sql), so
-- an approval and a task batch can never interleave.
-- name: LockPlanForCounselor :one
SELECT p.* FROM study_plans p
JOIN students s ON s.id = p.student_id
WHERE p.id = sqlc.arg(id) AND s.counselor_id = sqlc.arg(counselor_id)
FOR UPDATE OF p;

-- Plan history, newest first (spec §10).
-- name: ListPlansForStudent :many
SELECT p.* FROM study_plans p
JOIN students s ON s.id = p.student_id
WHERE p.student_id = sqlc.arg(student_id) AND s.counselor_id = sqlc.arg(counselor_id)
ORDER BY p.end_date DESC, p.start_date DESC, p.id DESC;

-- Zero rows after a successful lock + status check means an existing daily report would fall outside
-- the new range (spec §3-2: reports must lie inside [start_date, end_date]).
-- name: UpdatePlanDates :one
UPDATE study_plans SET start_date = sqlc.arg(start_date)::date, end_date = sqlc.arg(end_date)::date
WHERE study_plans.id = sqlc.arg(id)
  AND study_plans.status IN ('draft', 'active')
  AND study_plans.student_id IN (SELECT s.id FROM students s WHERE s.counselor_id = sqlc.arg(counselor_id))
  AND NOT EXISTS (
    SELECT 1 FROM daily_reports r
    WHERE r.plan_id = study_plans.id
      AND (r.report_date < sqlc.arg(start_date)::date OR r.report_date > sqlc.arg(end_date)::date))
RETURNING *;
```

- [ ] **Step 2: Generate the store**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps backend go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.27.0 generate`
Expected: no output; new `backend/internal/store/plans.sql.go`. Names used below: `CreateDraftPlanForCounselorParams{StartDate, EndDate pgtype.Date, StudentID, CounselorID}` (a `::date` cast argument is generated as `pgtype.Date`), all other queries return `StudyPlan` (or `[]StudyPlan`) and take `{ID, CounselorID}` / `{StudentID, CounselorID}` / `UpdatePlanDatesParams{StartDate, EndDate, ID, CounselorID}`.

- [ ] **Step 3: Write the failing tests**

`backend/internal/plans/helpers_test.go`:

```go
package plans_test

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"konkoor/internal/plans"
	"konkoor/internal/testdb"
)

var (
	ctx = context.Background()
	seq atomic.Int64 // keeps emails and access tokens unique inside one test
)

func ptr[T any](v T) *T { return &v }

func day(s string) time.Time {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return d
}

type env struct {
	t    *testing.T
	pool *pgxpool.Pool
	svc  *plans.Service
}

func newEnv(t *testing.T) *env {
	t.Helper()
	pool := testdb.New(t)
	return &env{t: t, pool: pool, svc: plans.New(pool)}
}

func (e *env) insertID(sql string, args ...any) int64 {
	e.t.Helper()
	var id int64
	if err := e.pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return id
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.pool.Exec(ctx, sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

func (e *env) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func (e *env) counselor() int64 {
	return e.insertID(`INSERT INTO counselors (email, password_hash, name) VALUES ($1, 'hash', 'C') RETURNING id`,
		fmt.Sprintf("c%d@example.test", seq.Add(1)))
}

func (e *env) student(counselorID int64) int64 {
	return e.insertID(`INSERT INTO students (counselor_id, name, track, grade, access_token, pin_hash)
	                   VALUES ($1, 'Student', 'math', '12', $2, 'pinhash') RETURNING id`,
		counselorID, fmt.Sprintf("token-%d", seq.Add(1)))
}

func (e *env) subject(studentID int64, name string) int64 {
	return e.insertID(`INSERT INTO subjects (student_id, name, baseline_level) VALUES ($1, $2, 'medium') RETURNING id`, studentID, name)
}

// plan inserts a plan whose activated_at/completed_at agree with its status, like the service would.
func (e *env) plan(studentID int64, status, start, end string) int64 {
	return e.insertID(`INSERT INTO study_plans (student_id, start_date, end_date, status, activated_at, completed_at)
	                   VALUES ($1, $2, $3, $4::text,
	                           CASE WHEN $4::text IN ('active', 'completed') THEN now() END,
	                           CASE WHEN $4::text = 'completed' THEN now() END) RETURNING id`,
		studentID, day(start), day(end), status)
}

func (e *env) task(planID, studentID, subjectID int64) int64 {
	return e.insertID(`INSERT INTO tasks (plan_id, student_id, subject_id, title, task_type, target_value, unit)
	                   VALUES ($1, $2, $3, 'Tests', 'test', 10, 'question') RETURNING id`, planID, studentID, subjectID)
}

func (e *env) report(planID, studentID int64, date string) {
	e.exec(`INSERT INTO daily_reports (plan_id, student_id, report_date) VALUES ($1, $2, $3)`, planID, studentID, day(date))
}

func (e *env) status(planID int64) string {
	e.t.Helper()
	var s string
	if err := e.pool.QueryRow(ctx, `SELECT status FROM study_plans WHERE id = $1`, planID).Scan(&s); err != nil {
		e.t.Fatal(err)
	}
	return s
}

// assertLifecycleColumns fails if any plan has status/activated_at/completed_at that disagree: nothing in
// the database ties them together (Phase 2 review), so this is the service layer's invariant.
func (e *env) assertLifecycleColumns() {
	e.t.Helper()
	n := e.count(`SELECT count(*) FROM study_plans WHERE NOT (
	    (status = 'draft'     AND activated_at IS NULL     AND completed_at IS NULL) OR
	    (status = 'active'    AND activated_at IS NOT NULL AND completed_at IS NULL) OR
	    (status = 'completed' AND activated_at IS NOT NULL AND completed_at IS NOT NULL) OR
	    (status = 'cancelled' AND completed_at IS NULL))`)
	if n != 0 {
		e.t.Fatalf("%d plans have status/activated_at/completed_at that disagree", n)
	}
}
```

`backend/internal/plans/state_test.go`:

```go
package plans_test

import (
	"testing"

	"konkoor/internal/plans"
)

func TestCanTransition_FollowsTheSpecDiagram(t *testing.T) {
	allowed := map[[2]string]bool{
		{plans.StatusDraft, plans.StatusActive}:     true, // approve
		{plans.StatusDraft, plans.StatusCancelled}:  true, // cancel
		{plans.StatusActive, plans.StatusCompleted}: true, // complete (endpoint arrives in Phase 6)
		{plans.StatusActive, plans.StatusCancelled}: true, // cancel
	}
	all := []string{plans.StatusDraft, plans.StatusActive, plans.StatusCompleted, plans.StatusCancelled}
	for _, from := range all {
		for _, to := range all {
			if got := plans.CanTransition(from, to); got != allowed[[2]string{from, to}] {
				t.Errorf("CanTransition(%s, %s) = %v", from, to, got)
			}
		}
	}
	if plans.CanTransition("bogus", plans.StatusActive) {
		t.Error("an unknown status has no transitions")
	}
}
```

`backend/internal/plans/errors_internal_test.go`:

```go
package plans

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

// The roadmap's Phase 2 carry-over: approving can raise exactly these errors and all of them are 409s.
func TestMapPgError(t *testing.T) {
	cases := []struct {
		code, constraint string
		want             error
	}{
		{"23505", "uq_one_active_plan", ErrActivePlanExists},
		{"23505", "uq_one_draft_plan", ErrDraftPlanExists},
		{"23P01", "no_plan_overlap", ErrPlanOverlap},
		{"23503", "study_plans_previous_plan_same_student_fkey", ErrPlanReferenced},
	}
	for _, c := range cases {
		got := mapPgError(&pgconn.PgError{Code: c.code, ConstraintName: c.constraint})
		if !errors.Is(got, c.want) {
			t.Errorf("%s/%s -> %v, want %v", c.code, c.constraint, got, c.want)
		}
	}
	for _, other := range []error{
		&pgconn.PgError{Code: "23505", ConstraintName: "something_else"},
		&pgconn.PgError{Code: "23514", ConstraintName: "chk_plan_dates"},
		errors.New("plain"),
	} {
		if got := mapPgError(other); got != nil {
			t.Errorf("%v must stay unmapped, got %v", other, got)
		}
	}
}
```

`backend/internal/plans/plans_test.go`:

```go
package plans_test

import (
	"errors"
	"testing"

	"konkoor/internal/domain"
	"konkoor/internal/plans"
)

func TestCreate_MakesADraftAndEnforcesOneDraftPerStudent(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)

	p, err := e.svc.Create(ctx, cid, sid, plans.CreateInput{StartDate: "2026-10-10", EndDate: "2026-10-23"})
	if err != nil {
		t.Fatal(err)
	}
	if p.Status != plans.StatusDraft || p.StartDate != "2026-10-10" || p.EndDate != "2026-10-23" ||
		p.ActivatedAt != nil || p.CompletedAt != nil || p.PreviousPlanID != nil || p.StudentID != sid {
		t.Fatalf("plan = %+v", p)
	}
	e.assertLifecycleColumns()

	_, err = e.svc.Create(ctx, cid, sid, plans.CreateInput{StartDate: "2026-11-01", EndDate: "2026-11-14"})
	if !errors.Is(err, plans.ErrDraftPlanExists) {
		t.Fatalf("second draft err = %v, want ErrDraftPlanExists", err)
	}
}

func TestCreate_ValidatesDates(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	cases := []struct {
		name, start, end, field, code string
	}{
		{"bad start", "10/10/2026", "2026-10-23", "start_date", "invalid_date"},
		{"bad end", "2026-10-10", "", "end_date", "invalid_date"},
		{"end before start", "2026-10-10", "2026-10-09", "end_date", "before_start"},
		{"too long", "2026-01-01", "2027-01-02", "end_date", "too_long"}, // 367 days
	}
	for _, c := range cases {
		_, err := e.svc.Create(ctx, cid, sid, plans.CreateInput{StartDate: c.start, EndDate: c.end})
		var ve *domain.ValidationError
		if !errors.As(err, &ve) || ve.Fields[c.field] != c.code {
			t.Errorf("%s: err = %v", c.name, err)
		}
	}
	if _, err := e.svc.Create(ctx, cid, sid, plans.CreateInput{StartDate: "2026-01-01", EndDate: "2026-12-31"}); err != nil {
		t.Errorf("a 365-day plan is valid: %v", err)
	}
	if _, err := e.svc.Create(ctx, cid, e.student(cid), plans.CreateInput{StartDate: "2026-10-10", EndDate: "2026-10-10"}); err != nil {
		t.Errorf("a one-day plan is valid: %v", err)
	}
}

func TestCreate_OwnershipAndArchivedStudent(t *testing.T) {
	e := newEnv(t)
	c1, c2 := e.counselor(), e.counselor()
	sid := e.student(c1)
	in := plans.CreateInput{StartDate: "2026-10-10", EndDate: "2026-10-23"}

	if _, err := e.svc.Create(ctx, c2, sid, in); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another counselor: err = %v, want ErrNotFound", err)
	}
	if _, err := e.svc.Create(ctx, c1, 999999, in); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing student: err = %v", err)
	}
	e.exec(`UPDATE students SET is_archived = true WHERE id = $1`, sid)
	if _, err := e.svc.Create(ctx, c1, sid, in); !errors.Is(err, domain.ErrStudentArchived) {
		t.Fatalf("archived student: err = %v, want ErrStudentArchived", err)
	}
	if n := e.count(`SELECT count(*) FROM study_plans`); n != 0 {
		t.Fatalf("%d plans were created", n)
	}
}

func TestGetAndList_AreOwnershipScopedAndNewestFirst(t *testing.T) {
	e := newEnv(t)
	c1, c2 := e.counselor(), e.counselor()
	sid := e.student(c1)
	old := e.plan(sid, "completed", "2026-08-01", "2026-08-14")
	mid := e.plan(sid, "cancelled", "2026-09-01", "2026-09-14")
	cur := e.plan(sid, "active", "2026-10-01", "2026-10-14")
	other := e.plan(e.student(c2), "draft", "2026-10-01", "2026-10-14")

	list, err := e.svc.List(ctx, c1, sid)
	if err != nil || len(list) != 3 || list[0].ID != cur || list[1].ID != mid || list[2].ID != old {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if _, err := e.svc.List(ctx, c2, sid); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("list of another counselor's student: err = %v, want ErrNotFound (not an empty list)", err)
	}
	if empty, err := e.svc.List(ctx, c2, e.student(c2)); err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("empty list must be a non-nil empty slice: %#v %v", empty, err)
	}
	if p, err := e.svc.Get(ctx, c1, cur); err != nil || p.Status != plans.StatusActive || p.ActivatedAt == nil {
		t.Fatalf("get = %+v, %v", p, err)
	}
	for _, id := range []int64{other, 999999} {
		if _, err := e.svc.Get(ctx, c1, id); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("get %d: err = %v, want ErrNotFound", id, err)
		}
	}
}

func TestUpdate_ChangesDatesOfDraftAndActivePlansOnly(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	draft := e.plan(sid, "draft", "2026-10-10", "2026-10-23")

	p, err := e.svc.Update(ctx, cid, draft, plans.UpdateInput{EndDate: ptr("2026-10-30")})
	if err != nil || p.StartDate != "2026-10-10" || p.EndDate != "2026-10-30" {
		t.Fatalf("draft update = %+v, %v", p, err)
	}
	var ve *domain.ValidationError
	if _, err := e.svc.Update(ctx, cid, draft, plans.UpdateInput{StartDate: ptr("2026-11-05")}); !errors.As(err, &ve) || ve.Fields["end_date"] != "before_start" {
		t.Errorf("merged range must be validated: %v", err)
	}
	if _, err := e.svc.Update(ctx, cid, draft, plans.UpdateInput{}); !errors.As(err, &ve) || ve.Fields["body"] != "no_fields" {
		t.Errorf("empty patch: %v", err)
	}
	for _, status := range []string{"completed", "cancelled"} {
		id := e.plan(e.student(cid), status, "2026-01-01", "2026-01-14")
		if _, err := e.svc.Update(ctx, cid, id, plans.UpdateInput{EndDate: ptr("2026-01-20")}); !errors.Is(err, plans.ErrPlanNotEditable) {
			t.Errorf("%s plan: err = %v, want ErrPlanNotEditable", status, err)
		}
	}
	if _, err := e.svc.Update(ctx, e.counselor(), draft, plans.UpdateInput{EndDate: ptr("2026-11-30")}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("another counselor: err = %v, want ErrNotFound", err)
	}
	e.assertLifecycleColumns()
}

func TestUpdate_ActivePlanCannotOverlapOrOrphanReports(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	e.plan(sid, "completed", "2026-10-15", "2026-10-28")
	active := e.plan(sid, "active", "2026-10-01", "2026-10-14")
	e.report(active, sid, "2026-10-03")

	if _, err := e.svc.Update(ctx, cid, active, plans.UpdateInput{EndDate: ptr("2026-10-20")}); !errors.Is(err, plans.ErrPlanOverlap) {
		t.Errorf("overlap with a completed plan: err = %v, want ErrPlanOverlap", err)
	}
	if _, err := e.svc.Update(ctx, cid, active, plans.UpdateInput{StartDate: ptr("2026-10-05")}); !errors.Is(err, plans.ErrReportsOutsideRange) {
		t.Errorf("report on 10-03 would fall outside: err = %v, want ErrReportsOutsideRange", err)
	}
	p, err := e.svc.Update(ctx, cid, active, plans.UpdateInput{StartDate: ptr("2026-09-28"), EndDate: ptr("2026-10-10")})
	if err != nil || p.StartDate != "2026-09-28" || p.EndDate != "2026-10-10" {
		t.Errorf("a range that keeps the report inside is fine: %+v, %v", p, err)
	}
}
```

- [ ] **Step 4: Run to verify it fails**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/plans/ -count=1`
Expected: FAIL, build error `no required module provides package konkoor/internal/plans` / `undefined: plans.New`.

- [ ] **Step 5: Implement the plans package skeleton**

`backend/internal/plans/service.go`:

```go
// Package plans implements study plans, their status lifecycle and their tasks (spec §5, §9, §10).
// The database guarantees one active and one draft plan per student and no overlap of real plans;
// this package adds what no constraint can: status/activated_at/completed_at coupling, allowed
// transitions and "tasks are only edited while the plan is a draft".
package plans

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"konkoor/internal/store"
)

// MaxPlanDays bounds end_date - start_date + 1. It is a sanity limit, not a spec rule.
const MaxPlanDays = 366

type Service struct {
	pool *pgxpool.Pool
	q    *store.Queries
}

func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, q: store.New(pool)}
}
```

`backend/internal/plans/state.go`:

```go
package plans

const (
	StatusDraft     = "draft"
	StatusActive    = "active"
	StatusCompleted = "completed"
	StatusCancelled = "cancelled"
)

// transitions is the spec §9 state diagram. Deleting a draft is not a transition (the row disappears).
var transitions = map[string]map[string]bool{
	StatusDraft:  {StatusActive: true, StatusCancelled: true},
	StatusActive: {StatusCompleted: true, StatusCancelled: true},
}

// CanTransition reports whether a plan may move from one status to another. completed and cancelled are terminal.
func CanTransition(from, to string) bool { return transitions[from][to] }
```

`backend/internal/plans/errors.go`:

```go
package plans

import (
	"fmt"

	"konkoor/internal/domain"
)

// The 409 conflicts of the plan lifecycle (spec §3-3: state conflicts).
var (
	ErrPlanNotDraft        = domain.Conflict("plan_not_draft", "این عملیات فقط روی برنامهٔ پیش‌نویس مجاز است")
	ErrPlanNotCancellable  = domain.Conflict("plan_not_cancellable", "فقط برنامهٔ پیش‌نویس یا فعال قابل لغو است")
	ErrPlanNotEditable     = domain.Conflict("plan_not_editable", "فقط تاریخ برنامهٔ پیش‌نویس یا فعال قابل ویرایش است")
	ErrPlanEmpty           = domain.Conflict("plan_empty", "برنامهٔ بدون تسک قابل تأیید نیست")
	ErrActivePlanExists    = domain.Conflict("active_plan_exists", "این دانش‌آموز هم‌اکنون یک برنامهٔ فعال دارد")
	ErrDraftPlanExists     = domain.Conflict("draft_plan_exists", "این دانش‌آموز هم‌اکنون یک برنامهٔ پیش‌نویس دارد")
	ErrPlanOverlap         = domain.Conflict("plan_overlap", "بازهٔ برنامه با برنامهٔ فعال یا تمام‌شدهٔ دیگری همپوشانی دارد")
	ErrPlanReferenced      = domain.Conflict("plan_referenced", "این برنامه مبنای برنامهٔ دیگری است و حذف نمی‌شود؛ آن را لغو کنید")
	ErrReportsOutsideRange = domain.Conflict("reports_outside_range", "گزارش‌های ثبت‌شده خارج از بازهٔ جدید قرار می‌گیرند")
)

// mapPgError translates the database constraints that guard plan state into conflicts, or returns nil
// when err is not one of them:
//   - 23505 uq_one_active_plan   -> active_plan_exists
//   - 23505 uq_one_draft_plan    -> draft_plan_exists
//   - 23P01 no_plan_overlap      -> plan_overlap
//   - 23503 study_plans_previous_plan_same_student_fkey (deleting a referenced plan) -> plan_referenced
func mapPgError(err error) error {
	code, constraint, ok := domain.PgError(err)
	if !ok {
		return nil
	}
	switch {
	case code == domain.PgUniqueViolation && constraint == "uq_one_active_plan":
		return ErrActivePlanExists
	case code == domain.PgUniqueViolation && constraint == "uq_one_draft_plan":
		return ErrDraftPlanExists
	case code == domain.PgExclusionViolation && constraint == "no_plan_overlap":
		return ErrPlanOverlap
	case code == domain.PgForeignKeyViolation && constraint == "study_plans_previous_plan_same_student_fkey":
		return ErrPlanReferenced
	}
	return nil
}

// wrap returns the mapped conflict when there is one, otherwise err annotated with the operation.
func wrap(op string, err error) error {
	if conflict := mapPgError(err); conflict != nil {
		return conflict
	}
	return fmt.Errorf("%s: %w", op, err)
}
```

`backend/internal/plans/validate.go`:

```go
package plans

import (
	"time"

	"konkoor/internal/domain"
)

// parseRange validates a plan's date range (spec: any length from 1 day; MaxPlanDays is a sanity cap).
// Problems are recorded in fe; ok is false when the range is unusable.
func parseRange(start, end string, fe domain.FieldErrors) (s, e time.Time, ok bool) {
	s, okStart := domain.ParseDate(start)
	if !okStart {
		fe.Add("start_date", "invalid_date")
	}
	e, okEnd := domain.ParseDate(end)
	if !okEnd {
		fe.Add("end_date", "invalid_date")
	}
	if !okStart || !okEnd {
		return s, e, false
	}
	if e.Before(s) {
		fe.Add("end_date", "before_start")
		return s, e, false
	}
	if domain.DaysInclusive(s, e) > MaxPlanDays {
		fe.Add("end_date", "too_long")
		return s, e, false
	}
	return s, e, true
}
```

`backend/internal/plans/plans.go`:

```go
package plans

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"konkoor/internal/domain"
	"konkoor/internal/store"
	"konkoor/internal/txn"
)

// Plan is the API view of a study_plans row.
type Plan struct {
	ID             int64      `json:"id"`
	StudentID      int64      `json:"student_id"`
	StartDate      string     `json:"start_date"`
	EndDate        string     `json:"end_date"`
	Status         string     `json:"status"`
	PreviousPlanID *int64     `json:"previous_plan_id"`
	ActivatedAt    *time.Time `json:"activated_at"`
	CompletedAt    *time.Time `json:"completed_at"`
	CreatedAt      time.Time  `json:"created_at"`
}

func planView(p store.StudyPlan) Plan {
	v := Plan{
		ID: p.ID, StudentID: p.StudentID, StartDate: domain.DateString(p.StartDate), EndDate: domain.DateString(p.EndDate),
		Status: p.Status, CreatedAt: p.CreatedAt.Time,
	}
	if p.PreviousPlanID.Valid {
		id := p.PreviousPlanID.Int64
		v.PreviousPlanID = &id
	}
	if p.ActivatedAt.Valid {
		t := p.ActivatedAt.Time
		v.ActivatedAt = &t
	}
	if p.CompletedAt.Valid {
		t := p.CompletedAt.Time
		v.CompletedAt = &t
	}
	return v
}

// lockPlan row-locks an owned plan for a status or date change.
func lockPlan(ctx context.Context, q *store.Queries, counselorID, id int64) (store.StudyPlan, error) {
	p, err := q.LockPlanForCounselor(ctx, store.LockPlanForCounselorParams{ID: id, CounselorID: counselorID})
	if errors.Is(err, pgx.ErrNoRows) {
		return store.StudyPlan{}, domain.ErrNotFound
	}
	if err != nil {
		return store.StudyPlan{}, fmt.Errorf("lock plan: %w", err)
	}
	return p, nil
}

type CreateInput struct {
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
}

// Create makes a draft plan for an owned, non-archived student (spec §10). A second draft is
// ErrDraftPlanExists (uq_one_draft_plan).
func (s *Service) Create(ctx context.Context, counselorID, studentID int64, in CreateInput) (Plan, error) {
	fe := domain.FieldErrors{}
	start, end, _ := parseRange(in.StartDate, in.EndDate, fe)
	if err := fe.Err(); err != nil {
		return Plan{}, err
	}
	row, err := s.q.CreateDraftPlanForCounselor(ctx, store.CreateDraftPlanForCounselorParams{
		StartDate: domain.PgDate(start), EndDate: domain.PgDate(end), StudentID: studentID, CounselorID: counselorID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Plan{}, domain.ClassifyMissingStudent(ctx, s.q, counselorID, studentID)
	}
	if err != nil {
		return Plan{}, wrap("create plan", err)
	}
	return planView(row), nil
}

// Get returns one owned plan.
func (s *Service) Get(ctx context.Context, counselorID, id int64) (Plan, error) {
	row, err := s.q.GetPlanForCounselor(ctx, store.GetPlanForCounselorParams{ID: id, CounselorID: counselorID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Plan{}, domain.ErrNotFound
	}
	if err != nil {
		return Plan{}, fmt.Errorf("get plan: %w", err)
	}
	return planView(row), nil
}

// List returns a student's plans, newest first. An unowned student is ErrNotFound, not an empty list.
func (s *Service) List(ctx context.Context, counselorID, studentID int64) ([]Plan, error) {
	if _, err := s.q.GetOwnedStudentState(ctx, store.GetOwnedStudentStateParams{ID: studentID, CounselorID: counselorID}); errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	} else if err != nil {
		return nil, fmt.Errorf("check student: %w", err)
	}
	rows, err := s.q.ListPlansForStudent(ctx, store.ListPlansForStudentParams{StudentID: studentID, CounselorID: counselorID})
	if err != nil {
		return nil, fmt.Errorf("list plans: %w", err)
	}
	out := make([]Plan, 0, len(rows))
	for _, r := range rows {
		out = append(out, planView(r))
	}
	return out, nil
}

type UpdateInput struct {
	StartDate *string `json:"start_date"`
	EndDate   *string `json:"end_date"`
}

// Update changes the date range of a draft or active plan (spec §10). For an active plan the new range
// must keep every existing daily report inside it, and no_plan_overlap may refuse it.
func (s *Service) Update(ctx context.Context, counselorID, id int64, in UpdateInput) (Plan, error) {
	if in.StartDate == nil && in.EndDate == nil {
		return Plan{}, &domain.ValidationError{Fields: map[string]string{"body": "no_fields"}}
	}
	var out Plan
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		p, err := lockPlan(ctx, q, counselorID, id)
		if err != nil {
			return err
		}
		if p.Status != StatusDraft && p.Status != StatusActive {
			return ErrPlanNotEditable
		}
		start, end := domain.DateString(p.StartDate), domain.DateString(p.EndDate)
		if in.StartDate != nil {
			start = *in.StartDate
		}
		if in.EndDate != nil {
			end = *in.EndDate
		}
		fe := domain.FieldErrors{}
		s0, e0, _ := parseRange(start, end, fe)
		if err := fe.Err(); err != nil {
			return err
		}
		row, err := q.UpdatePlanDates(ctx, store.UpdatePlanDatesParams{
			StartDate: domain.PgDate(s0), EndDate: domain.PgDate(e0), ID: id, CounselorID: counselorID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrReportsOutsideRange // the plan is locked and editable, so only the reports guard can match nothing
		}
		if err != nil {
			return wrap("update plan dates", err)
		}
		out = planView(row)
		return nil
	})
	if err != nil {
		return Plan{}, err
	}
	return out, nil
}
```

- [ ] **Step 6: Run the plan tests**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/plans/ -count=1`
Expected: `ok  	konkoor/internal/plans`.

- [ ] **Step 7: Commit**

```bash
git add backend/db/queries/plans.sql backend/internal/store backend/internal/plans
git commit -m "feat(plans): add plan queries, state machine, conflict mapping and draft create/get/list/date update"
```

---

### Task 6: plan lifecycle — approve (with atomic replace of the active plan), cancel, delete

The three status-changing operations share one locking pattern, the same invariant assertion and the same conflict vocabulary, so they are one unit. Every test calls `assertLifecycleColumns`.

**Files:**
- Create: `backend/db/queries/plan_lifecycle.sql` (+ generated `backend/internal/store/plan_lifecycle.sql.go`)
- Create: `backend/internal/plans/lifecycle.go`
- Test: `backend/internal/plans/lifecycle_test.go`

- [ ] **Step 1: Write the queries**

`backend/db/queries/plan_lifecycle.sql`:

```sql
-- Status changes. The service locks the plan row first (LockPlanForCounselor) and checks the
-- transition; the WHERE clauses repeat the status guard and the ownership predicate as defence in depth.
-- activated_at / completed_at are set here, in the same statement as status, because no constraint ties them together.

-- name: CountTasksForPlan :one
SELECT count(*) FROM tasks
WHERE plan_id = sqlc.arg(plan_id)
  AND student_id IN (SELECT s.id FROM students s WHERE s.counselor_id = sqlc.arg(counselor_id));

-- Step 1 of a replacing approval: complete the student's current active plan. Must run BEFORE the
-- activation, because uq_one_active_plan is checked per statement.
-- name: CompleteActivePlanForStudent :execrows
UPDATE study_plans SET status = 'completed', completed_at = now()
WHERE study_plans.student_id = sqlc.arg(student_id)
  AND study_plans.status = 'active'
  AND study_plans.student_id IN (SELECT s.id FROM students s WHERE s.counselor_id = sqlc.arg(counselor_id));

-- Step 2: activate the draft. May raise uq_one_active_plan (23505) or no_plan_overlap (23P01).
-- name: ActivatePlanForCounselor :one
UPDATE study_plans SET status = 'active', activated_at = now()
WHERE study_plans.id = sqlc.arg(id)
  AND study_plans.status = 'draft'
  AND study_plans.student_id IN (SELECT s.id FROM students s WHERE s.counselor_id = sqlc.arg(counselor_id))
RETURNING *;

-- name: CancelPlanForCounselor :one
UPDATE study_plans SET status = 'cancelled'
WHERE study_plans.id = sqlc.arg(id)
  AND study_plans.status IN ('draft', 'active')
  AND study_plans.student_id IN (SELECT s.id FROM students s WHERE s.counselor_id = sqlc.arg(counselor_id))
RETURNING *;

-- Tasks, reports and analyses cascade; a plan that is another plan's previous_plan_id raises 23503.
-- name: DeleteDraftPlanForCounselor :execrows
DELETE FROM study_plans
WHERE study_plans.id = sqlc.arg(id)
  AND study_plans.status = 'draft'
  AND study_plans.student_id IN (SELECT s.id FROM students s WHERE s.counselor_id = sqlc.arg(counselor_id));
```

- [ ] **Step 2: Generate the store**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps backend go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.27.0 generate`
Expected: no output; new `backend/internal/store/plan_lifecycle.sql.go`. Names used below: `CountTasksForPlanParams{PlanID, CounselorID}` (returns `int64`), `CompleteActivePlanForStudentParams{StudentID, CounselorID}` (`int64` rows), `ActivatePlanForCounselorParams{ID, CounselorID}` / `CancelPlanForCounselorParams{ID, CounselorID}` (return `StudyPlan`), `DeleteDraftPlanForCounselorParams{ID, CounselorID}` (`int64` rows).

- [ ] **Step 3: Write the failing tests**

`backend/internal/plans/lifecycle_test.go`:

```go
package plans_test

import (
	"errors"
	"sync"
	"testing"

	"konkoor/internal/domain"
	"konkoor/internal/plans"
)

// draftWithTask is a draft plan that may be approved (it has one task).
func (e *env) draftWithTask(studentID int64, start, end string) int64 {
	id := e.plan(studentID, "draft", start, end)
	e.task(id, studentID, e.subject(studentID, "S"+start+end))
	return id
}

func TestApprove_ActivatesADraftAndStampsActivatedAt(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	draft := e.draftWithTask(sid, "2026-10-10", "2026-10-23")

	p, err := e.svc.Approve(ctx, cid, draft, false)
	if err != nil {
		t.Fatal(err)
	}
	if p.Status != plans.StatusActive || p.ActivatedAt == nil || p.CompletedAt != nil {
		t.Fatalf("plan = %+v", p)
	}
	e.assertLifecycleColumns()
}

func TestApprove_RefusesNonDraftEmptyAndForeignPlans(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	for _, status := range []string{"active", "completed", "cancelled"} {
		id := e.plan(e.student(cid), status, "2026-01-01", "2026-01-14")
		if _, err := e.svc.Approve(ctx, cid, id, false); !errors.Is(err, plans.ErrPlanNotDraft) {
			t.Errorf("%s: err = %v, want ErrPlanNotDraft", status, err)
		}
	}
	empty := e.plan(e.student(cid), "draft", "2026-10-10", "2026-10-23")
	if _, err := e.svc.Approve(ctx, cid, empty, false); !errors.Is(err, plans.ErrPlanEmpty) {
		t.Errorf("empty plan: err = %v, want ErrPlanEmpty", err)
	}
	if e.status(empty) != "draft" {
		t.Error("a refused approval must not change the plan")
	}
	mine := e.draftWithTask(e.student(cid), "2026-10-10", "2026-10-23")
	if _, err := e.svc.Approve(ctx, e.counselor(), mine, false); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("another counselor: err = %v, want ErrNotFound", err)
	}
	if _, err := e.svc.Approve(ctx, cid, 999999, false); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("missing plan: err = %v", err)
	}
	e.assertLifecycleColumns()
}

func TestApprove_ConflictsWithExistingActivePlanUnlessReplacing(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	old := e.plan(sid, "active", "2026-10-01", "2026-10-14")
	draft := e.draftWithTask(sid, "2026-10-15", "2026-10-28")

	if _, err := e.svc.Approve(ctx, cid, draft, false); !errors.Is(err, plans.ErrActivePlanExists) {
		t.Fatalf("err = %v, want ErrActivePlanExists (23505 uq_one_active_plan)", err)
	}
	if e.status(old) != "active" || e.status(draft) != "draft" {
		t.Fatal("a refused approval must change nothing")
	}

	p, err := e.svc.Approve(ctx, cid, draft, true)
	if err != nil || p.Status != plans.StatusActive {
		t.Fatalf("replacing approval = %+v, %v", p, err)
	}
	if e.status(old) != "completed" {
		t.Errorf("the old plan must be completed, is %s", e.status(old))
	}
	e.assertLifecycleColumns() // completed_at was stamped on the old plan, activated_at on the new one
}

func TestApprove_ReplaceIsAtomicWhenTheNewRangeOverlaps(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	old := e.plan(sid, "active", "2026-10-01", "2026-10-14")
	draft := e.draftWithTask(sid, "2026-10-10", "2026-10-28") // overlaps the plan it would replace

	_, err := e.svc.Approve(ctx, cid, draft, true)
	if !errors.Is(err, plans.ErrPlanOverlap) {
		t.Fatalf("err = %v, want ErrPlanOverlap (23P01 no_plan_overlap)", err)
	}
	if e.status(old) != "active" || e.status(draft) != "draft" {
		t.Fatalf("the failed activation must roll the completion back: old=%s draft=%s", e.status(old), e.status(draft))
	}
	e.assertLifecycleColumns()
}

func TestApprove_OverlapWithACompletedPlanIsAConflict(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	e.plan(sid, "completed", "2026-10-01", "2026-10-14")
	draft := e.draftWithTask(sid, "2026-10-14", "2026-10-28") // shares the inclusive end day

	if _, err := e.svc.Approve(ctx, cid, draft, false); !errors.Is(err, plans.ErrPlanOverlap) {
		t.Fatalf("err = %v, want ErrPlanOverlap", err)
	}
	// A draft or cancelled plan never blocks (spec §5-1): same dates are fine for another student's draft.
	other := e.draftWithTask(e.student(cid), "2026-10-14", "2026-10-28")
	if _, err := e.svc.Approve(ctx, cid, other, false); err != nil {
		t.Fatalf("a different student is unaffected: %v", err)
	}
}

func TestApprove_ConcurrentApprovalsOfTheSameDraftActivateItOnce(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	draft := e.draftWithTask(e.student(cid), "2026-10-10", "2026-10-23")

	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = e.svc.Approve(ctx, cid, draft, false)
		}()
	}
	wg.Wait()
	ok, notDraft := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, plans.ErrPlanNotDraft):
			notDraft++
		default:
			t.Errorf("unexpected error: %v", err)
		}
	}
	if ok != 1 || notDraft != 3 {
		t.Fatalf("successes=%d notDraft=%d, want 1 and 3", ok, notDraft)
	}
	e.assertLifecycleColumns()
}

func TestCancel_DraftAndActivePlansOnly(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)

	draft := e.plan(sid, "draft", "2026-10-10", "2026-10-23")
	p, err := e.svc.Cancel(ctx, cid, draft)
	if err != nil || p.Status != plans.StatusCancelled || p.ActivatedAt != nil || p.CompletedAt != nil {
		t.Fatalf("cancel draft = %+v, %v", p, err)
	}
	active := e.plan(sid, "active", "2026-10-01", "2026-10-14")
	p, err = e.svc.Cancel(ctx, cid, active)
	if err != nil || p.Status != plans.StatusCancelled || p.ActivatedAt == nil || p.CompletedAt != nil {
		t.Fatalf("cancel active = %+v, %v (activated_at stays, completed_at stays empty)", p, err)
	}
	e.assertLifecycleColumns()

	for _, status := range []string{"completed", "cancelled"} {
		id := e.plan(e.student(cid), status, "2026-01-01", "2026-01-14")
		if _, err := e.svc.Cancel(ctx, cid, id); !errors.Is(err, plans.ErrPlanNotCancellable) {
			t.Errorf("%s: err = %v, want ErrPlanNotCancellable", status, err)
		}
	}
	if _, err := e.svc.Cancel(ctx, e.counselor(), e.plan(e.student(cid), "draft", "2026-02-01", "2026-02-14")); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("another counselor: err = %v, want ErrNotFound", err)
	}
}

func TestCancel_FreesTheActiveSlotAndKeepsReferencedPlans(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	active := e.plan(sid, "active", "2026-10-01", "2026-10-14")
	draft := e.draftWithTask(sid, "2026-10-15", "2026-10-28")
	if _, err := e.svc.Approve(ctx, cid, draft, false); !errors.Is(err, plans.ErrActivePlanExists) {
		t.Fatal("precondition: the active plan blocks the approval")
	}
	if _, err := e.svc.Cancel(ctx, cid, active); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Approve(ctx, cid, draft, false); err != nil {
		t.Fatalf("after cancelling the active plan the draft can be approved: %v", err)
	}
	e.assertLifecycleColumns()
}

func TestDelete_DraftOnlyAndCascadesTasks(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	draft := e.draftWithTask(sid, "2026-10-10", "2026-10-23")

	if err := e.svc.Delete(ctx, e.counselor(), draft); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another counselor: err = %v, want ErrNotFound", err)
	}
	if err := e.svc.Delete(ctx, cid, draft); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT count(*) FROM study_plans WHERE id = $1`, draft) + e.count(`SELECT count(*) FROM tasks WHERE plan_id = $1`, draft); n != 0 {
		t.Fatalf("plan and tasks must be gone, %d rows remain", n)
	}
	if err := e.svc.Delete(ctx, cid, draft); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("second delete: err = %v, want ErrNotFound", err)
	}
	for _, status := range []string{"active", "completed", "cancelled"} {
		id := e.plan(e.student(cid), status, "2026-01-01", "2026-01-14")
		if err := e.svc.Delete(ctx, cid, id); !errors.Is(err, plans.ErrPlanNotDraft) {
			t.Errorf("%s: err = %v, want ErrPlanNotDraft", status, err)
		}
		if e.status(id) != status {
			t.Errorf("a refused delete must keep the %s plan", status)
		}
	}
}

// A plan that another plan points at through previous_plan_id cannot be deleted (23503); the counselor
// cancels it instead. (Phase 9's generate-next only points at completed plans; this simulates a chain.)
func TestDelete_ReferencedPlanIsAConflictAndCancelStillWorks(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	draft := e.plan(sid, "draft", "2026-10-10", "2026-10-23")
	e.exec(`INSERT INTO study_plans (student_id, start_date, end_date, status, previous_plan_id)
	        VALUES ($1, $2, $3, 'cancelled', $4)`, sid, day("2026-11-01"), day("2026-11-14"), draft)

	if err := e.svc.Delete(ctx, cid, draft); !errors.Is(err, plans.ErrPlanReferenced) {
		t.Fatalf("err = %v, want ErrPlanReferenced (23503)", err)
	}
	if e.status(draft) != "draft" {
		t.Fatal("the plan must survive the refused delete")
	}
	if _, err := e.svc.Cancel(ctx, cid, draft); err != nil {
		t.Fatalf("cancel is the supported way out: %v", err)
	}
	e.assertLifecycleColumns()
}
```

- [ ] **Step 4: Run to verify it fails**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/plans/ -run 'Approve|Cancel|Delete' -count=1`
Expected: FAIL, build error `e.svc.Approve undefined` (and `Cancel`, `Delete`).

- [ ] **Step 5: Implement the lifecycle**

`backend/internal/plans/lifecycle.go`:

```go
package plans

import (
	"context"
	"fmt"

	"konkoor/internal/store"
	"konkoor/internal/txn"
)

// Approve moves a draft to active (spec §9 step 3) and stamps activated_at.
//
// The plan row is locked first, so concurrent approvals serialise and the loser sees a non-draft plan.
// A plan without tasks is refused (spec §6-4: Σ weight would be 0). If the student already has an active
// plan: replaceActive=false answers ErrActivePlanExists; replaceActive=true completes it first and then
// activates the draft, as two ordered statements in one transaction (uq_one_active_plan is checked per
// statement, so the order matters; any failure, including no_plan_overlap, rolls both back).
// The database can still object at the activation (uq_one_active_plan from a concurrent writer,
// no_plan_overlap); both surface as 409 conflicts.
func (s *Service) Approve(ctx context.Context, counselorID, id int64, replaceActive bool) (Plan, error) {
	var out Plan
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		p, err := lockPlan(ctx, q, counselorID, id)
		if err != nil {
			return err
		}
		if !CanTransition(p.Status, StatusActive) {
			return ErrPlanNotDraft
		}
		n, err := q.CountTasksForPlan(ctx, store.CountTasksForPlanParams{PlanID: p.ID, CounselorID: counselorID})
		if err != nil {
			return fmt.Errorf("count tasks: %w", err)
		}
		if n == 0 {
			return ErrPlanEmpty
		}
		if replaceActive {
			if _, err := q.CompleteActivePlanForStudent(ctx, store.CompleteActivePlanForStudentParams{StudentID: p.StudentID, CounselorID: counselorID}); err != nil {
				return wrap("complete active plan", err)
			}
		}
		row, err := q.ActivatePlanForCounselor(ctx, store.ActivatePlanForCounselorParams{ID: p.ID, CounselorID: counselorID})
		if err != nil {
			return wrap("activate plan", err)
		}
		out = planView(row)
		return nil
	})
	if err != nil {
		return Plan{}, err
	}
	return out, nil
}

// Cancel moves a draft or active plan to cancelled (spec §10). Cancelled plans keep their history.
func (s *Service) Cancel(ctx context.Context, counselorID, id int64) (Plan, error) {
	var out Plan
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		p, err := lockPlan(ctx, q, counselorID, id)
		if err != nil {
			return err
		}
		if !CanTransition(p.Status, StatusCancelled) {
			return ErrPlanNotCancellable
		}
		row, err := q.CancelPlanForCounselor(ctx, store.CancelPlanForCounselorParams{ID: p.ID, CounselorID: counselorID})
		if err != nil {
			return wrap("cancel plan", err)
		}
		out = planView(row)
		return nil
	})
	if err != nil {
		return Plan{}, err
	}
	return out, nil
}

// Delete removes a draft plan and, by cascade, its tasks (spec §10: drafts only). A plan that another
// plan references through previous_plan_id is ErrPlanReferenced; cancel it instead.
func (s *Service) Delete(ctx context.Context, counselorID, id int64) error {
	return txn.Run(ctx, s.pool, func(q *store.Queries) error {
		p, err := lockPlan(ctx, q, counselorID, id)
		if err != nil {
			return err
		}
		if p.Status != StatusDraft {
			return ErrPlanNotDraft
		}
		n, err := q.DeleteDraftPlanForCounselor(ctx, store.DeleteDraftPlanForCounselorParams{ID: p.ID, CounselorID: counselorID})
		if err != nil {
			return wrap("delete plan", err)
		}
		if n == 0 {
			return fmt.Errorf("plan %d was locked as a draft but not deleted", p.ID)
		}
		return nil
	})
}
```

- [ ] **Step 6: Run the plans tests (with the race detector)**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/plans/ -race -count=1`
Expected: `ok  	konkoor/internal/plans`.

- [ ] **Step 7: Commit**

```bash
git add backend/db/queries/plan_lifecycle.sql backend/internal/store backend/internal/plans
git commit -m "feat(plans): add approve with atomic active-plan replacement, cancel and delete under the state rules"
```

---

### Task 7: tasks — queries, validation and service (batch create, patch, delete, plan detail)

Tasks are validated in Go before any database work (the DB CHECKs stay as the backstop), created in one transaction under a `FOR SHARE` lock on the plan row, and refused unless the plan is a draft.

**Files:**
- Create: `backend/db/queries/tasks.sql` (+ generated `backend/internal/store/tasks.sql.go`)
- Create: `backend/internal/plans/tasks.go`
- Test: `backend/internal/plans/tasks_test.go`

- [ ] **Step 1: Write the queries**

`backend/db/queries/tasks.sql`:

```sql
-- Task mutations lock the owning plan row FOR SHARE, so they run concurrently with each other but never
-- interleave with an approval (which locks the same row FOR UPDATE). The service then checks status = 'draft'.

-- name: LockPlanShareForCounselor :one
SELECT p.* FROM study_plans p
JOIN students s ON s.id = p.student_id
WHERE p.id = sqlc.arg(id) AND s.counselor_id = sqlc.arg(counselor_id)
FOR SHARE OF p;

-- name: LockTaskPlanShareForCounselor :one
SELECT p.* FROM tasks t
JOIN study_plans p ON p.id = t.plan_id
JOIN students s ON s.id = p.student_id
WHERE t.id = sqlc.arg(task_id) AND s.counselor_id = sqlc.arg(counselor_id)
FOR SHARE OF p;

-- name: ListSubjectsByIDsForStudent :many
SELECT sb.id, sb.is_archived FROM subjects sb
JOIN students s ON s.id = sb.student_id
WHERE sb.id = ANY(sqlc.arg(ids)::bigint[]) AND sb.student_id = sqlc.arg(student_id) AND s.counselor_id = sqlc.arg(counselor_id);

-- source keeps its column default ('counselor'): clients can never create 'ai' tasks (spec §5-2).
-- name: InsertTask :one
INSERT INTO tasks (plan_id, student_id, subject_id, title, task_type, target_value, unit, weight)
VALUES (sqlc.arg(plan_id), sqlc.arg(student_id), sqlc.arg(subject_id), sqlc.arg(title), sqlc.arg(task_type),
        sqlc.arg(target_value), sqlc.arg(unit), sqlc.arg(weight))
RETURNING id;

-- name: GetTaskInPlan :one
SELECT * FROM tasks
WHERE tasks.id = sqlc.arg(id) AND tasks.plan_id = sqlc.arg(plan_id)
  AND tasks.student_id IN (SELECT s.id FROM students s WHERE s.counselor_id = sqlc.arg(counselor_id));

-- name: UpdateTaskFields :execrows
UPDATE tasks SET
  subject_id   = sqlc.arg(subject_id),
  title        = sqlc.arg(title),
  task_type    = sqlc.arg(task_type),
  target_value = sqlc.arg(target_value),
  unit         = sqlc.arg(unit),
  weight       = sqlc.arg(weight)
WHERE tasks.id = sqlc.arg(id) AND tasks.plan_id = sqlc.arg(plan_id)
  AND tasks.student_id IN (SELECT s.id FROM students s WHERE s.counselor_id = sqlc.arg(counselor_id));

-- name: DeleteTaskInPlan :execrows
DELETE FROM tasks
WHERE tasks.id = sqlc.arg(id) AND tasks.plan_id = sqlc.arg(plan_id)
  AND tasks.student_id IN (SELECT s.id FROM students s WHERE s.counselor_id = sqlc.arg(counselor_id));

-- name: ListTasksForPlan :many
SELECT t.id, t.plan_id, t.subject_id, sb.name AS subject_name, t.title, t.task_type, t.target_value,
       t.unit, t.weight, t.source
FROM tasks t
JOIN subjects sb ON sb.id = t.subject_id AND sb.student_id = t.student_id
JOIN students s ON s.id = t.student_id
WHERE t.plan_id = sqlc.arg(plan_id) AND s.counselor_id = sqlc.arg(counselor_id)
ORDER BY t.id;
```

- [ ] **Step 2: Generate the store**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps backend go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.27.0 generate`
Expected: no output; new `backend/internal/store/tasks.sql.go`. Names used below: `LockPlanShareForCounselorParams{ID, CounselorID}`, `LockTaskPlanShareForCounselorParams{TaskID, CounselorID}` (both return `StudyPlan`); `ListSubjectsByIDsForStudentParams{Ids []int64, StudentID, CounselorID}` returning `[]ListSubjectsByIDsForStudentRow{ID int64, IsArchived bool}`; `InsertTaskParams{PlanID, StudentID, SubjectID int64, Title, TaskType string, TargetValue pgtype.Numeric, Unit string, Weight int32}` returning `int64`; `GetTaskInPlanParams{ID, PlanID, CounselorID}` returning `Task`; `UpdateTaskFieldsParams{SubjectID, Title, TaskType, TargetValue, Unit, Weight, ID, PlanID, CounselorID}`; `DeleteTaskInPlanParams{ID, PlanID, CounselorID}`; `ListTasksForPlanParams{PlanID, CounselorID}` returning `[]ListTasksForPlanRow{ID, PlanID, SubjectID, SubjectName, Title, TaskType, TargetValue pgtype.Numeric, Unit, Weight int32, Source}`.

- [ ] **Step 3: Write the failing tests**

`backend/internal/plans/tasks_test.go`:

```go
package plans_test

import (
	"errors"
	"math"
	"strings"
	"sync"
	"testing"

	"konkoor/internal/domain"
	"konkoor/internal/plans"
)

func testTask(subjectID int64) plans.TaskInput {
	return plans.TaskInput{SubjectID: subjectID, Title: "100 tests", TaskType: "test", TargetValue: 100, Unit: "question"}
}

func studyTask(subjectID int64) plans.TaskInput {
	return plans.TaskInput{SubjectID: subjectID, Title: "Chapters 3-7", TaskType: "study", TargetValue: 5, Unit: "chapter", Weight: ptr(2)}
}

func TestCreateTasks_BatchReturnsTasksInOrderWithDefaults(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math")
	draft := e.plan(sid, "draft", "2026-10-10", "2026-10-23")

	got, err := e.svc.CreateTasks(ctx, cid, draft, []plans.TaskInput{testTask(subj), studyTask(subj)})
	if err != nil || len(got) != 2 {
		t.Fatalf("got %+v, %v", got, err)
	}
	a, b := got[0], got[1]
	if a.Title != "100 tests" || a.TargetValue != 100 || a.Weight != 1 || a.Source != "counselor" || a.SubjectName != "Math" || a.PlanID != draft {
		t.Errorf("first = %+v", a)
	}
	if b.Unit != "chapter" || b.Weight != 2 || b.TargetValue != 5 {
		t.Errorf("second = %+v", b)
	}
	d, err := e.svc.Detail(ctx, cid, draft)
	if err != nil || len(d.Tasks) != 2 || d.Tasks[0].ID != a.ID || d.Plan.ID != draft {
		t.Fatalf("detail = %+v, %v", d, err)
	}

	odd := testTask(subj)
	odd.TargetValue = 12.5
	one, err := e.svc.CreateTasks(ctx, cid, draft, []plans.TaskInput{odd})
	if err != nil || one[0].TargetValue != 12.5 {
		t.Fatalf("decimal target = %+v, %v", one, err)
	}
}

func TestCreateTasks_FieldValidation(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math")
	draft := e.plan(sid, "draft", "2026-10-10", "2026-10-23")

	mutate := func(f func(*plans.TaskInput)) []plans.TaskInput {
		in := testTask(subj)
		f(&in)
		return []plans.TaskInput{testTask(subj), in} // index 1 is the bad one
	}
	cases := []struct {
		name, field, code string
		in                []plans.TaskInput
	}{
		{"blank title", "tasks[1].title", "required", mutate(func(t *plans.TaskInput) { t.Title = " " })},
		{"long title", "tasks[1].title", "too_long", mutate(func(t *plans.TaskInput) { t.Title = strings.Repeat("x", 201) })},
		{"bad type", "tasks[1].task_type", "invalid_choice", mutate(func(t *plans.TaskInput) { t.TaskType = "quiz" })},
		{"bad unit", "tasks[1].unit", "invalid_choice", mutate(func(t *plans.TaskInput) { t.Unit = "hour" })},
		{"test with page unit", "tasks[1].unit", "invalid_for_task_type", mutate(func(t *plans.TaskInput) { t.Unit = "page" })},
		{"study with question unit", "tasks[1].unit", "invalid_for_task_type", mutate(func(t *plans.TaskInput) { t.TaskType = "study" })},
		{"zero target", "tasks[1].target_value", "must_be_positive", mutate(func(t *plans.TaskInput) { t.TargetValue = 0 })},
		{"negative target", "tasks[1].target_value", "invalid", mutate(func(t *plans.TaskInput) { t.TargetValue = -1 })},
		{"three decimals", "tasks[1].target_value", "invalid", mutate(func(t *plans.TaskInput) { t.TargetValue = 0.001 })},
		{"NaN target", "tasks[1].target_value", "invalid", mutate(func(t *plans.TaskInput) { t.TargetValue = math.NaN() })},
		{"huge target", "tasks[1].target_value", "invalid", mutate(func(t *plans.TaskInput) { t.TargetValue = 1e12 })},
		{"zero weight", "tasks[1].weight", "out_of_range", mutate(func(t *plans.TaskInput) { t.Weight = ptr(0) })},
		{"huge weight", "tasks[1].weight", "out_of_range", mutate(func(t *plans.TaskInput) { t.Weight = ptr(101) })},
		{"missing subject", "tasks[1].subject_id", "required", mutate(func(t *plans.TaskInput) { t.SubjectID = 0 })},
		{"empty batch", "body", "empty", nil},
		{"too many", "body", "too_many", make([]plans.TaskInput, 101)},
	}
	for _, c := range cases {
		_, err := e.svc.CreateTasks(ctx, cid, draft, c.in)
		var ve *domain.ValidationError
		if !errors.As(err, &ve) || ve.Fields[c.field] != c.code {
			t.Errorf("%s: err = %v (fields %+v)", c.name, err, ve)
		}
	}
	if n := e.count(`SELECT count(*) FROM tasks`); n != 0 {
		t.Fatalf("%d tasks were created by invalid batches (they must be all-or-nothing)", n)
	}
}

func TestCreateTasks_SubjectMustBelongToTheStudentAndBeLive(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	mine := e.subject(sid, "Math")
	archived := e.subject(sid, "Old")
	e.exec(`UPDATE subjects SET is_archived = true WHERE id = $1`, archived)
	theirs := e.subject(e.student(cid), "Math") // another student's subject, same counselor
	draft := e.plan(sid, "draft", "2026-10-10", "2026-10-23")

	_, err := e.svc.CreateTasks(ctx, cid, draft, []plans.TaskInput{testTask(mine), testTask(theirs), testTask(archived), testTask(999999)})
	var ve *domain.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("err = %v", err)
	}
	if ve.Fields["tasks[1].subject_id"] != "unknown_subject" || ve.Fields["tasks[3].subject_id"] != "unknown_subject" ||
		ve.Fields["tasks[2].subject_id"] != "subject_archived" || ve.Fields["tasks[0].subject_id"] != "" {
		t.Fatalf("fields = %+v (another student's subject must look exactly like a missing one)", ve.Fields)
	}
	if n := e.count(`SELECT count(*) FROM tasks`); n != 0 {
		t.Fatalf("%d tasks inserted by a failed batch", n)
	}
}

func TestTaskEdits_AreOnlyAllowedOnDraftPlans(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	for _, status := range []string{"active", "completed", "cancelled"} {
		sid := e.student(cid)
		subj := e.subject(sid, "Math")
		planID := e.plan(sid, status, "2026-01-01", "2026-01-14")
		taskID := e.task(planID, sid, subj)

		if _, err := e.svc.CreateTasks(ctx, cid, planID, []plans.TaskInput{testTask(subj)}); !errors.Is(err, plans.ErrPlanNotDraft) {
			t.Errorf("%s create: err = %v, want ErrPlanNotDraft", status, err)
		}
		if _, err := e.svc.UpdateTask(ctx, cid, taskID, plans.TaskUpdate{Title: ptr("renamed")}); !errors.Is(err, plans.ErrPlanNotDraft) {
			t.Errorf("%s update: err = %v, want ErrPlanNotDraft", status, err)
		}
		if err := e.svc.DeleteTask(ctx, cid, taskID); !errors.Is(err, plans.ErrPlanNotDraft) {
			t.Errorf("%s delete: err = %v, want ErrPlanNotDraft", status, err)
		}
		if n := e.count(`SELECT count(*) FROM tasks WHERE plan_id = $1 AND title = 'Tests'`, planID); n != 1 {
			t.Errorf("%s: the task must be untouched", status)
		}
	}
}

func TestTaskEdits_AnotherCounselorGetsNotFound(t *testing.T) {
	e := newEnv(t)
	c1, c2 := e.counselor(), e.counselor()
	sid := e.student(c1)
	subj := e.subject(sid, "Math")
	draft := e.plan(sid, "draft", "2026-10-10", "2026-10-23")
	taskID := e.task(draft, sid, subj)

	if _, err := e.svc.CreateTasks(ctx, c2, draft, []plans.TaskInput{testTask(subj)}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("create: %v", err)
	}
	if _, err := e.svc.UpdateTask(ctx, c2, taskID, plans.TaskUpdate{Title: ptr("Hijack")}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("update: %v", err)
	}
	if err := e.svc.DeleteTask(ctx, c2, taskID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("delete: %v", err)
	}
	if _, err := e.svc.Detail(ctx, c2, draft); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("detail: %v", err)
	}
	if n := e.count(`SELECT count(*) FROM tasks WHERE plan_id = $1 AND title = 'Tests'`, draft); n != 1 {
		t.Error("the intruder changed or deleted the task")
	}
}

func TestUpdateTask_MergesWithCurrentValuesAndRevalidates(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	algebra, physics := e.subject(sid, "Math"), e.subject(sid, "Physics")
	draft := e.plan(sid, "draft", "2026-10-10", "2026-10-23")
	made, err := e.svc.CreateTasks(ctx, cid, draft, []plans.TaskInput{testTask(algebra)})
	if err != nil {
		t.Fatal(err)
	}
	id := made[0].ID

	got, err := e.svc.UpdateTask(ctx, cid, id, plans.TaskUpdate{TargetValue: ptr(150.5), Weight: ptr(3), SubjectID: ptr(physics)})
	if err != nil || got.TargetValue != 150.5 || got.Weight != 3 || got.SubjectName != "Physics" || got.Title != "100 tests" {
		t.Fatalf("update = %+v, %v", got, err)
	}
	var ve *domain.ValidationError
	// Switching to study while the unit is still 'question' is invalid on the merged result.
	if _, err := e.svc.UpdateTask(ctx, cid, id, plans.TaskUpdate{TaskType: ptr("study")}); !errors.As(err, &ve) || ve.Fields["unit"] != "invalid_for_task_type" {
		t.Errorf("merged validation: %v", err)
	}
	// Changing type and unit together is fine.
	if got, err := e.svc.UpdateTask(ctx, cid, id, plans.TaskUpdate{TaskType: ptr("study"), Unit: ptr("page")}); err != nil || got.TaskType != "study" || got.Unit != "page" {
		t.Errorf("type+unit = %+v, %v", got, err)
	}
	if _, err := e.svc.UpdateTask(ctx, cid, id, plans.TaskUpdate{}); !errors.As(err, &ve) || ve.Fields["body"] != "no_fields" {
		t.Errorf("empty patch: %v", err)
	}
	e.exec(`UPDATE subjects SET is_archived = true WHERE id = $1`, algebra)
	if _, err := e.svc.UpdateTask(ctx, cid, id, plans.TaskUpdate{SubjectID: ptr(algebra)}); !errors.As(err, &ve) || ve.Fields["subject_id"] != "subject_archived" {
		t.Errorf("archived subject: %v", err)
	}
	if _, err := e.svc.UpdateTask(ctx, cid, 999999, plans.TaskUpdate{Title: ptr("x")}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("missing task: %v", err)
	}
}

func TestDeleteTask_RemovesOnlyThatTask(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math")
	draft := e.plan(sid, "draft", "2026-10-10", "2026-10-23")
	made, _ := e.svc.CreateTasks(ctx, cid, draft, []plans.TaskInput{testTask(subj), studyTask(subj)})

	if err := e.svc.DeleteTask(ctx, cid, made[0].ID); err != nil {
		t.Fatal(err)
	}
	d, _ := e.svc.Detail(ctx, cid, draft)
	if len(d.Tasks) != 1 || d.Tasks[0].ID != made[1].ID {
		t.Fatalf("remaining = %+v", d.Tasks)
	}
	if err := e.svc.DeleteTask(ctx, cid, made[0].ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("second delete: %v", err)
	}
}

// A task batch racing an approval must either land before it or be refused after it: the plan row is
// locked FOR SHARE by the batch and FOR UPDATE by the approval.
func TestCreateTasks_RacingAnApprovalNeverLeavesALateTask(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math")
	draft := e.plan(sid, "draft", "2026-10-10", "2026-10-23")
	e.task(draft, sid, subj)

	var wg sync.WaitGroup
	var approveErr, createErr error
	wg.Add(2)
	go func() { defer wg.Done(); _, approveErr = e.svc.Approve(ctx, cid, draft, false) }()
	go func() {
		defer wg.Done()
		_, createErr = e.svc.CreateTasks(ctx, cid, draft, []plans.TaskInput{testTask(subj)})
	}()
	wg.Wait()

	if approveErr != nil {
		t.Fatalf("approve: %v", approveErr)
	}
	if createErr != nil && !errors.Is(createErr, plans.ErrPlanNotDraft) {
		t.Fatalf("create: %v", createErr)
	}
	want := 1
	if createErr == nil {
		want = 2
	}
	if n := e.count(`SELECT count(*) FROM tasks WHERE plan_id = $1`, draft); n != want {
		t.Fatalf("tasks = %d, want %d (create err: %v)", n, want, createErr)
	}
	e.assertLifecycleColumns()
}
```

- [ ] **Step 4: Run to verify it fails**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/plans/ -run 'Task' -count=1`
Expected: FAIL, build error `undefined: plans.TaskInput` / `e.svc.CreateTasks undefined`.

- [ ] **Step 5: Implement the tasks service**

`backend/internal/plans/tasks.go`:

```go
package plans

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"konkoor/internal/domain"
	"konkoor/internal/numeric"
	"konkoor/internal/store"
	"konkoor/internal/txn"
)

const (
	maxTaskTitleRunes = 200
	maxTaskBatch      = 100
	maxTaskWeight     = 100
)

// Task is the API view of a task with its subject's name and the plan-relative target.
type Task struct {
	ID          int64   `json:"id"`
	PlanID      int64   `json:"plan_id"`
	SubjectID   int64   `json:"subject_id"`
	SubjectName string  `json:"subject_name"`
	Title       string  `json:"title"`
	TaskType    string  `json:"task_type"`
	TargetValue float64 `json:"target_value"`
	Unit        string  `json:"unit"`
	Weight      int32   `json:"weight"`
	Source      string  `json:"source"`
}

// PlanDetail is GET /plans/:id. Progress percentages are not part of it yet: they derive from
// task_progress, which has no writer until Phase 5 (spec §6 calculations are Phase 6).
type PlanDetail struct {
	Plan
	Tasks []Task `json:"tasks"`
}

type TaskInput struct {
	SubjectID   int64   `json:"subject_id"`
	Title       string  `json:"title"`
	TaskType    string  `json:"task_type"`
	TargetValue float64 `json:"target_value"`
	Unit        string  `json:"unit"`
	Weight      *int    `json:"weight"` // default 1
}

// TaskUpdate carries only the fields to change; the rest keep their current values.
type TaskUpdate struct {
	SubjectID   *int64   `json:"subject_id"`
	Title       *string  `json:"title"`
	TaskType    *string  `json:"task_type"`
	TargetValue *float64 `json:"target_value"`
	Unit        *string  `json:"unit"`
	Weight      *int     `json:"weight"`
}

func (u TaskUpdate) empty() bool {
	return u.SubjectID == nil && u.Title == nil && u.TaskType == nil && u.TargetValue == nil && u.Unit == nil && u.Weight == nil
}

func taskView(r store.ListTasksForPlanRow) Task {
	return Task{
		ID: r.ID, PlanID: r.PlanID, SubjectID: r.SubjectID, SubjectName: r.SubjectName, Title: r.Title,
		TaskType: r.TaskType, TargetValue: numeric.ToFloat(r.TargetValue), Unit: r.Unit, Weight: r.Weight, Source: r.Source,
	}
}

type cleanedTask struct {
	subjectID int64
	title     string
	taskType  string
	unit      string
	target    pgtype.Numeric
	weight    int32
}

func validUnit(u string) bool {
	switch u {
	case "question", "page", "session", "chapter", "item":
		return true
	}
	return false
}

// cleanTask mirrors the table CHECKs (chk_unit_matches_type, target_value > 0, weight > 0) so the
// counselor gets a per-field 400 instead of a database error. Problems are recorded in fe under prefix.
func cleanTask(prefix string, subjectID int64, title, taskType string, target float64, unit string, weight int, fe domain.FieldErrors) cleanedTask {
	c := cleanedTask{subjectID: subjectID}
	if subjectID <= 0 {
		fe.Add(prefix+"subject_id", "required")
	}
	t, code := domain.CleanText(title, maxTaskTitleRunes, true)
	if code != "" {
		fe.Add(prefix+"title", code)
	}
	c.title = t
	typeOK := taskType == "study" || taskType == "test"
	if typeOK {
		c.taskType = taskType
	} else {
		fe.Add(prefix+"task_type", "invalid_choice")
	}
	unitOK := validUnit(unit)
	if unitOK {
		c.unit = unit
	} else {
		fe.Add(prefix+"unit", "invalid_choice")
	}
	if typeOK && unitOK && (taskType == "test") != (unit == "question") {
		fe.Add(prefix+"unit", "invalid_for_task_type")
	}
	n, err := numeric.FromFloat(target)
	switch {
	case err != nil:
		fe.Add(prefix+"target_value", "invalid")
	case target <= 0:
		fe.Add(prefix+"target_value", "must_be_positive")
	default:
		c.target = n
	}
	if weight < 1 || weight > maxTaskWeight {
		fe.Add(prefix+"weight", "out_of_range")
	} else {
		c.weight = int32(weight)
	}
	return c
}

// subjectProblem explains why subjectID cannot be used by a plan of this student: "unknown_subject"
// covers both a missing subject and another student's (indistinguishable on purpose), "subject_archived"
// a retired one. "" means usable.
func subjectProblem(known map[int64]bool, subjectID int64) string {
	archived, found := known[subjectID]
	switch {
	case !found:
		return "unknown_subject"
	case archived:
		return "subject_archived"
	}
	return ""
}

func loadSubjects(ctx context.Context, q *store.Queries, counselorID, studentID int64, ids []int64) (map[int64]bool, error) {
	rows, err := q.ListSubjectsByIDsForStudent(ctx, store.ListSubjectsByIDsForStudentParams{Ids: ids, StudentID: studentID, CounselorID: counselorID})
	if err != nil {
		return nil, fmt.Errorf("load subjects: %w", err)
	}
	known := make(map[int64]bool, len(rows))
	for _, r := range rows {
		known[r.ID] = r.IsArchived
	}
	return known, nil
}

// lockDraftPlan locks the plan FOR SHARE and requires it to be a draft.
func lockDraftPlan(ctx context.Context, q *store.Queries, counselorID, planID int64) (store.StudyPlan, error) {
	p, err := q.LockPlanShareForCounselor(ctx, store.LockPlanShareForCounselorParams{ID: planID, CounselorID: counselorID})
	if errors.Is(err, pgx.ErrNoRows) {
		return store.StudyPlan{}, domain.ErrNotFound
	}
	if err != nil {
		return store.StudyPlan{}, fmt.Errorf("lock plan: %w", err)
	}
	if p.Status != StatusDraft {
		return store.StudyPlan{}, ErrPlanNotDraft
	}
	return p, nil
}

// CreateTasks inserts the whole batch into a draft plan in one transaction (spec §9 step 2).
func (s *Service) CreateTasks(ctx context.Context, counselorID, planID int64, in []TaskInput) ([]Task, error) {
	if len(in) == 0 {
		return nil, &domain.ValidationError{Fields: map[string]string{"body": "empty"}}
	}
	if len(in) > maxTaskBatch {
		return nil, &domain.ValidationError{Fields: map[string]string{"body": "too_many"}}
	}
	fe := domain.FieldErrors{}
	cleaned := make([]cleanedTask, len(in))
	subjectIDs := make([]int64, 0, len(in))
	for i, t := range in {
		weight := 1
		if t.Weight != nil {
			weight = *t.Weight
		}
		cleaned[i] = cleanTask(fmt.Sprintf("tasks[%d].", i), t.SubjectID, t.Title, t.TaskType, t.TargetValue, t.Unit, weight, fe)
		subjectIDs = append(subjectIDs, t.SubjectID)
	}
	if err := fe.Err(); err != nil {
		return nil, err
	}

	out := make([]Task, 0, len(in))
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		p, err := lockDraftPlan(ctx, q, counselorID, planID)
		if err != nil {
			return err
		}
		known, err := loadSubjects(ctx, q, counselorID, p.StudentID, subjectIDs)
		if err != nil {
			return err
		}
		sfe := domain.FieldErrors{}
		for i, c := range cleaned {
			if problem := subjectProblem(known, c.subjectID); problem != "" {
				sfe.Add(fmt.Sprintf("tasks[%d].subject_id", i), problem)
			}
		}
		if err := sfe.Err(); err != nil {
			return err
		}
		created := make(map[int64]bool, len(cleaned))
		for _, c := range cleaned {
			id, err := q.InsertTask(ctx, store.InsertTaskParams{
				PlanID: p.ID, StudentID: p.StudentID, SubjectID: c.subjectID, Title: c.title, TaskType: c.taskType,
				TargetValue: c.target, Unit: c.unit, Weight: c.weight,
			})
			if err != nil {
				return fmt.Errorf("insert task: %w", err)
			}
			created[id] = true
		}
		rows, err := q.ListTasksForPlan(ctx, store.ListTasksForPlanParams{PlanID: p.ID, CounselorID: counselorID})
		if err != nil {
			return fmt.Errorf("list tasks: %w", err)
		}
		for _, r := range rows { // ordered by id, which is insertion order
			if created[r.ID] {
				out = append(out, taskView(r))
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// UpdateTask changes some fields of a task of a draft plan; the merged result is validated as a whole.
func (s *Service) UpdateTask(ctx context.Context, counselorID, taskID int64, in TaskUpdate) (Task, error) {
	if in.empty() {
		return Task{}, &domain.ValidationError{Fields: map[string]string{"body": "no_fields"}}
	}
	var out Task
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		p, err := q.LockTaskPlanShareForCounselor(ctx, store.LockTaskPlanShareForCounselorParams{TaskID: taskID, CounselorID: counselorID})
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock plan: %w", err)
		}
		if p.Status != StatusDraft {
			return ErrPlanNotDraft
		}
		cur, err := q.GetTaskInPlan(ctx, store.GetTaskInPlanParams{ID: taskID, PlanID: p.ID, CounselorID: counselorID})
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("get task: %w", err)
		}

		subjectID, title, taskType, unit := cur.SubjectID, cur.Title, cur.TaskType, cur.Unit
		target, weight := numeric.ToFloat(cur.TargetValue), int(cur.Weight)
		if in.SubjectID != nil {
			subjectID = *in.SubjectID
		}
		if in.Title != nil {
			title = *in.Title
		}
		if in.TaskType != nil {
			taskType = *in.TaskType
		}
		if in.Unit != nil {
			unit = *in.Unit
		}
		if in.TargetValue != nil {
			target = *in.TargetValue
		}
		if in.Weight != nil {
			weight = *in.Weight
		}
		fe := domain.FieldErrors{}
		c := cleanTask("", subjectID, title, taskType, target, unit, weight, fe)
		if subjectID != cur.SubjectID && subjectID > 0 {
			known, err := loadSubjects(ctx, q, counselorID, p.StudentID, []int64{subjectID})
			if err != nil {
				return err
			}
			if problem := subjectProblem(known, subjectID); problem != "" {
				fe.Add("subject_id", problem)
			}
		}
		if err := fe.Err(); err != nil {
			return err
		}
		n, err := q.UpdateTaskFields(ctx, store.UpdateTaskFieldsParams{
			SubjectID: c.subjectID, Title: c.title, TaskType: c.taskType, TargetValue: c.target, Unit: c.unit, Weight: c.weight,
			ID: taskID, PlanID: p.ID, CounselorID: counselorID,
		})
		if err != nil {
			return fmt.Errorf("update task: %w", err)
		}
		if n == 0 {
			return fmt.Errorf("task %d was locked and loaded but not updated", taskID)
		}
		rows, err := q.ListTasksForPlan(ctx, store.ListTasksForPlanParams{PlanID: p.ID, CounselorID: counselorID})
		if err != nil {
			return fmt.Errorf("list tasks: %w", err)
		}
		for _, r := range rows {
			if r.ID == taskID {
				out = taskView(r)
			}
		}
		return nil
	})
	if err != nil {
		return Task{}, err
	}
	return out, nil
}

// DeleteTask removes a task of a draft plan.
func (s *Service) DeleteTask(ctx context.Context, counselorID, taskID int64) error {
	return txn.Run(ctx, s.pool, func(q *store.Queries) error {
		p, err := q.LockTaskPlanShareForCounselor(ctx, store.LockTaskPlanShareForCounselorParams{TaskID: taskID, CounselorID: counselorID})
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock plan: %w", err)
		}
		if p.Status != StatusDraft {
			return ErrPlanNotDraft
		}
		n, err := q.DeleteTaskInPlan(ctx, store.DeleteTaskInPlanParams{ID: taskID, PlanID: p.ID, CounselorID: counselorID})
		if err != nil {
			return fmt.Errorf("delete task: %w", err)
		}
		if n == 0 {
			return domain.ErrNotFound // removed by a concurrent request after the lock query
		}
		return nil
	})
}

// Detail is the plan with its tasks (spec §10 GET /plans/:id).
func (s *Service) Detail(ctx context.Context, counselorID, id int64) (PlanDetail, error) {
	p, err := s.Get(ctx, counselorID, id)
	if err != nil {
		return PlanDetail{}, err
	}
	rows, err := s.q.ListTasksForPlan(ctx, store.ListTasksForPlanParams{PlanID: id, CounselorID: counselorID})
	if err != nil {
		return PlanDetail{}, fmt.Errorf("list tasks: %w", err)
	}
	tasks := make([]Task, 0, len(rows))
	for _, r := range rows {
		tasks = append(tasks, taskView(r))
	}
	return PlanDetail{Plan: p, Tasks: tasks}, nil
}
```

- [ ] **Step 6: Run the whole plans package with the race detector**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/plans/ -race -count=1`
Expected: `ok  	konkoor/internal/plans`.

- [ ] **Step 7: Commit**

```bash
git add backend/db/queries/tasks.sql backend/internal/store backend/internal/plans
git commit -m "feat(plans): add task batch create, patch, delete and plan detail enforcing draft-only edits"
```

### Task 8: HTTP layer for plans and tasks — handlers, routes, 409 mapping proven end to end

Handlers for the plan lifecycle and task batches, their registration behind `requireCounselor`, and HTTP-level proof of every state rule and of the three database conflicts. The route guard from Task 4 is extended so the new routes are both required and verified anonymous-safe.

**Files:**
- Create: `backend/internal/httpapi/plans_api.go`, `tasks_api.go`
- Modify: `backend/internal/httpapi/workspace_routes.go`, `router.go`, `authenv_test.go`, `route_guard_test.go`
- Test: `backend/internal/httpapi/plans_api_test.go`, `tasks_api_test.go`

- [ ] **Step 1: Extend the test environment and the route guard**

Modify `backend/internal/httpapi/authenv_test.go`: import `"konkoor/internal/plans"` and add `Plans: plans.New(pool),` to the `httpapi.Deps` literal right after `Students: ...`.

Modify `backend/internal/httpapi/route_guard_test.go`: append these entries to `requiredRoutes`

```go
	"GET /api/v1/students/:id/plans", "POST /api/v1/students/:id/plans",
	"GET /api/v1/plans/:id", "PATCH /api/v1/plans/:id", "DELETE /api/v1/plans/:id",
	"POST /api/v1/plans/:id/approve", "POST /api/v1/plans/:id/cancel", "POST /api/v1/plans/:id/tasks",
	"PATCH /api/v1/tasks/:id", "DELETE /api/v1/tasks/:id",
```

and add a second panic test (import `"konkoor/internal/plans"`):

```go
func TestNewRouter_PanicsWhenPlansComeWithoutAuth(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("NewRouter must refuse plan routes without Deps.Auth")
		}
	}()
	logger, _ := newLogger()
	httpapi.NewRouter(httpapi.Deps{Logger: logger, DB: fakePinger{}, Plans: &plans.Service{}})
}
```

- [ ] **Step 2: Write the failing HTTP tests**

`backend/internal/httpapi/plans_api_test.go`:

```go
package httpapi_test

import (
	"context"
	"net/http"
	"testing"
	"time"
)

type planBody struct {
	ID          int64   `json:"id"`
	StudentID   int64   `json:"student_id"`
	Status      string  `json:"status"`
	StartDate   string  `json:"start_date"`
	EndDate     string  `json:"end_date"`
	ActivatedAt *string `json:"activated_at"`
	CompletedAt *string `json:"completed_at"`
	Tasks       []struct {
		ID          int64   `json:"id"`
		SubjectName string  `json:"subject_name"`
		Weight      int     `json:"weight"`
		TargetValue float64 `json:"target_value"`
		Source      string  `json:"source"`
	} `json:"tasks"`
}

type tasksBody struct {
	Tasks []struct {
		ID     int64 `json:"id"`
		Weight int   `json:"weight"`
	} `json:"tasks"`
}

func (c *counselorClient) createPlan(studentID int64, start, end string) planBody {
	c.e.t.Helper()
	rec := c.do(http.MethodPost, "/api/v1/students/"+itoa(studentID)+"/plans", map[string]any{"start_date": start, "end_date": end})
	if rec.Code != http.StatusCreated {
		c.e.t.Fatalf("create plan: %d %s", rec.Code, rec.Body.String())
	}
	return decodeJSON[planBody](c.e.t, rec)
}

func taskPayload(subjectID int64) []map[string]any {
	return []map[string]any{
		{"subject_id": subjectID, "title": "100 tests", "task_type": "test", "target_value": 100, "unit": "question"},
		{"subject_id": subjectID, "title": "Chapters 3-7", "task_type": "study", "target_value": 5, "unit": "chapter", "weight": 2},
	}
}

func (c *counselorClient) planStatus(id int64) string {
	c.e.t.Helper()
	return decodeJSON[planBody](c.e.t, c.do(http.MethodGet, "/api/v1/plans/"+itoa(id), nil)).Status
}

// insertPlan seeds a plan directly (statuses the API cannot reach yet, such as completed).
func (e *authEnv) insertPlan(studentID int64, status, start, end string) int64 {
	e.t.Helper()
	s, _ := time.Parse("2006-01-02", start)
	en, _ := time.Parse("2006-01-02", end)
	var id int64
	err := e.pool.QueryRow(context.Background(),
		`INSERT INTO study_plans (student_id, start_date, end_date, status, activated_at, completed_at)
		 VALUES ($1, $2, $3, $4::text,
		         CASE WHEN $4::text IN ('active', 'completed') THEN now() END,
		         CASE WHEN $4::text = 'completed' THEN now() END) RETURNING id`, studentID, s, en, status).Scan(&id)
	if err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *authEnv) insertTask(planID, studentID, subjectID int64) {
	e.t.Helper()
	_, err := e.pool.Exec(context.Background(),
		`INSERT INTO tasks (plan_id, student_id, subject_id, title, task_type, target_value, unit)
		 VALUES ($1, $2, $3, 'Tests', 'test', 10, 'question')`, planID, studentID, subjectID)
	if err != nil {
		e.t.Fatal(err)
	}
}

func TestPlanLifecycle_EndToEnd(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	st := cn.createStudent("Sara")
	sid := st.Student.ID
	subj := cn.createSubject(sid, "Math")

	plan := cn.createPlan(sid, "2026-10-10", "2026-10-23")
	if plan.Status != "draft" || plan.ActivatedAt != nil || plan.StudentID != sid {
		t.Fatalf("created plan = %+v", plan)
	}
	pid := itoa(plan.ID)

	if rec := cn.do(http.MethodPost, "/api/v1/plans/"+pid+"/approve", nil); rec.Code != http.StatusConflict || errorCode(t, rec) != "plan_empty" {
		t.Fatalf("approving an empty plan = %d %s", rec.Code, rec.Body.String())
	}

	rec := cn.do(http.MethodPost, "/api/v1/plans/"+pid+"/tasks", taskPayload(subj))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create tasks = %d %s", rec.Code, rec.Body.String())
	}
	made := decodeJSON[tasksBody](t, rec)
	if len(made.Tasks) != 2 || made.Tasks[0].Weight != 1 || made.Tasks[1].Weight != 2 {
		t.Fatalf("tasks = %+v", made)
	}
	if rec := cn.do(http.MethodPatch, "/api/v1/tasks/"+itoa(made.Tasks[0].ID), map[string]any{"weight": 3}); rec.Code != http.StatusOK {
		t.Fatalf("patch task = %d %s", rec.Code, rec.Body.String())
	}
	got := decodeJSON[planBody](t, cn.do(http.MethodGet, "/api/v1/plans/"+pid, nil))
	if len(got.Tasks) != 2 || got.Tasks[0].Weight != 3 || got.Tasks[0].SubjectName != "Math" || got.Tasks[0].Source != "counselor" {
		t.Fatalf("detail = %+v", got)
	}

	approve := cn.do(http.MethodPost, "/api/v1/plans/"+pid+"/approve", nil) // no body at all is fine
	if approve.Code != http.StatusOK {
		t.Fatalf("approve = %d %s", approve.Code, approve.Body.String())
	}
	if a := decodeJSON[planBody](t, approve); a.Status != "active" || a.ActivatedAt == nil || a.CompletedAt != nil {
		t.Fatalf("approved plan = %+v", a)
	}

	// Spec §9: a non-draft plan's tasks are frozen.
	for _, r := range []struct {
		method, path string
		body         any
	}{
		{http.MethodPost, "/api/v1/plans/" + pid + "/tasks", taskPayload(subj)},
		{http.MethodPatch, "/api/v1/tasks/" + itoa(made.Tasks[0].ID), map[string]any{"weight": 5}},
		{http.MethodDelete, "/api/v1/tasks/" + itoa(made.Tasks[0].ID), nil},
		{http.MethodDelete, "/api/v1/plans/" + pid, nil},
		{http.MethodPost, "/api/v1/plans/" + pid + "/approve", nil},
	} {
		rec := cn.do(r.method, r.path, r.body)
		if rec.Code != http.StatusConflict || errorCode(t, rec) != "plan_not_draft" {
			t.Errorf("%s %s = %d %s, want 409 plan_not_draft", r.method, r.path, rec.Code, rec.Body.String())
		}
	}

	detail := decodeJSON[map[string]any](t, cn.do(http.MethodGet, "/api/v1/students/"+itoa(sid), nil))
	if ap, _ := detail["active_plan"].(map[string]any); ap == nil || ap["id"] != float64(plan.ID) {
		t.Errorf("student detail must show the active plan: %v", detail["active_plan"])
	}
	if p := cn.do(http.MethodPatch, "/api/v1/plans/"+pid, map[string]any{"end_date": "2026-10-30"}); p.Code != http.StatusOK ||
		decodeJSON[planBody](t, p).EndDate != "2026-10-30" {
		t.Errorf("an active plan's end date can move: %d %s", p.Code, p.Body.String())
	}

	cancel := cn.do(http.MethodPost, "/api/v1/plans/"+pid+"/cancel", nil)
	if cancel.Code != http.StatusOK || decodeJSON[planBody](t, cancel).Status != "cancelled" {
		t.Fatalf("cancel = %d %s", cancel.Code, cancel.Body.String())
	}
	if rec := cn.do(http.MethodPost, "/api/v1/plans/"+pid+"/cancel", nil); rec.Code != http.StatusConflict || errorCode(t, rec) != "plan_not_cancellable" {
		t.Errorf("second cancel = %d %s", rec.Code, rec.Body.String())
	}
	if rec := cn.do(http.MethodPatch, "/api/v1/plans/"+pid, map[string]any{"end_date": "2026-11-30"}); rec.Code != http.StatusConflict || errorCode(t, rec) != "plan_not_editable" {
		t.Errorf("patch of a cancelled plan = %d %s", rec.Code, rec.Body.String())
	}

	type history struct {
		Plans []planBody `json:"plans"`
	}
	list := decodeJSON[history](t, cn.do(http.MethodGet, "/api/v1/students/"+itoa(sid)+"/plans", nil))
	if len(list.Plans) != 1 || list.Plans[0].Status != "cancelled" {
		t.Errorf("history = %+v", list)
	}
}

func TestPlanDraft_CreateValidationDuplicateDeleteAndFreeSlot(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	sid := cn.createStudent("Sara").Student.ID
	base := "/api/v1/students/" + itoa(sid) + "/plans"

	bad := cn.do(http.MethodPost, base, map[string]any{"start_date": "2026-10-10", "end_date": "2026-10-09"})
	fields := decodeJSON[errEnvelope](t, bad).Error.Details["fields"].(map[string]any)
	if bad.Code != http.StatusBadRequest || fields["end_date"] != "before_start" {
		t.Fatalf("validation = %d %v", bad.Code, fields)
	}
	plan := cn.createPlan(sid, "2026-10-10", "2026-10-23")
	dup := cn.do(http.MethodPost, base, map[string]any{"start_date": "2026-11-01", "end_date": "2026-11-14"})
	if dup.Code != http.StatusConflict || errorCode(t, dup) != "draft_plan_exists" {
		t.Fatalf("second draft = %d %s", dup.Code, dup.Body.String())
	}
	if rec := cn.do(http.MethodDelete, "/api/v1/plans/"+itoa(plan.ID), nil); rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Fatalf("delete = %d %q", rec.Code, rec.Body.String())
	}
	if rec := cn.do(http.MethodGet, "/api/v1/plans/"+itoa(plan.ID), nil); rec.Code != http.StatusNotFound {
		t.Errorf("deleted plan = %d", rec.Code)
	}
	cn.createPlan(sid, "2026-11-01", "2026-11-14") // the draft slot is free again

	cn.do(http.MethodPost, "/api/v1/students/"+itoa(sid)+"/archive", nil)
	arch := cn.do(http.MethodPost, base, map[string]any{"start_date": "2026-12-01", "end_date": "2026-12-14"})
	if arch.Code != http.StatusConflict || errorCode(t, arch) != "student_archived" {
		t.Errorf("archived student = %d %s", arch.Code, arch.Body.String())
	}
}

// The roadmap's Phase 2 carry-over: all three database errors raised while approving are HTTP 409.
func TestApprove_DatabaseConflictsAreAll409(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")

	// 23505 uq_one_active_plan, then resolved by replace_active (complete + activate in one transaction).
	s1 := cn.createStudent("One").Student.ID
	subj1 := cn.createSubject(s1, "Math")
	old := e.insertPlan(s1, "active", "2026-10-01", "2026-10-14")
	draft := cn.createPlan(s1, "2026-10-15", "2026-10-28").ID
	e.insertTask(draft, s1, subj1)
	rec := cn.do(http.MethodPost, "/api/v1/plans/"+itoa(draft)+"/approve", nil)
	if rec.Code != http.StatusConflict || errorCode(t, rec) != "active_plan_exists" {
		t.Fatalf("active exists = %d %s", rec.Code, rec.Body.String())
	}
	rec = cn.do(http.MethodPost, "/api/v1/plans/"+itoa(draft)+"/approve", map[string]any{"replace_active": true})
	if rec.Code != http.StatusOK || cn.planStatus(old) != "completed" || cn.planStatus(draft) != "active" {
		t.Fatalf("replace = %d %s (old=%s)", rec.Code, rec.Body.String(), cn.planStatus(old))
	}

	// 23P01 no_plan_overlap: overlapping a completed plan; the failed replace leaves the active plan active.
	s2 := cn.createStudent("Two").Student.ID
	subj2 := cn.createSubject(s2, "Math")
	e.insertPlan(s2, "completed", "2026-09-01", "2026-09-14")
	draft2 := cn.createPlan(s2, "2026-09-14", "2026-09-28").ID
	e.insertTask(draft2, s2, subj2)
	rec = cn.do(http.MethodPost, "/api/v1/plans/"+itoa(draft2)+"/approve", nil)
	if rec.Code != http.StatusConflict || errorCode(t, rec) != "plan_overlap" {
		t.Fatalf("overlap = %d %s", rec.Code, rec.Body.String())
	}
	s3 := cn.createStudent("Three").Student.ID
	subj3 := cn.createSubject(s3, "Math")
	active3 := e.insertPlan(s3, "active", "2026-10-01", "2026-10-14")
	draft3 := cn.createPlan(s3, "2026-10-10", "2026-10-28").ID
	e.insertTask(draft3, s3, subj3)
	rec = cn.do(http.MethodPost, "/api/v1/plans/"+itoa(draft3)+"/approve", map[string]any{"replace_active": true})
	if rec.Code != http.StatusConflict || errorCode(t, rec) != "plan_overlap" || cn.planStatus(active3) != "active" || cn.planStatus(draft3) != "draft" {
		t.Fatalf("overlapping replace = %d %s (old=%s)", rec.Code, rec.Body.String(), cn.planStatus(active3))
	}

	// 23503 plan_referenced on delete.
	s4 := cn.createStudent("Four").Student.ID
	draft4 := cn.createPlan(s4, "2026-10-10", "2026-10-23").ID
	if _, err := e.pool.Exec(context.Background(),
		`INSERT INTO study_plans (student_id, start_date, end_date, status, previous_plan_id) VALUES ($1, '2026-11-01', '2026-11-14', 'cancelled', $2)`,
		s4, draft4); err != nil {
		t.Fatal(err)
	}
	rec = cn.do(http.MethodDelete, "/api/v1/plans/"+itoa(draft4), nil)
	if rec.Code != http.StatusConflict || errorCode(t, rec) != "plan_referenced" {
		t.Fatalf("referenced delete = %d %s", rec.Code, rec.Body.String())
	}
	if rec := cn.do(http.MethodPost, "/api/v1/plans/"+itoa(draft4)+"/cancel", nil); rec.Code != http.StatusOK {
		t.Errorf("cancel is the way out: %d", rec.Code)
	}
}

func TestPlansAndTasks_AnotherCounselorsResourcesAre404(t *testing.T) {
	e := newAuthEnv(t)
	owner, intruder := e.newCounselor("a@example.test"), e.newCounselor("b@example.test")
	sid := owner.createStudent("Sara").Student.ID
	subj := owner.createSubject(sid, "Math")
	plan := owner.createPlan(sid, "2026-10-10", "2026-10-23")
	pid := itoa(plan.ID)
	made := decodeJSON[tasksBody](t, owner.do(http.MethodPost, "/api/v1/plans/"+pid+"/tasks", taskPayload(subj)))
	tid := itoa(made.Tasks[0].ID)

	for _, r := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/api/v1/students/" + itoa(sid) + "/plans", nil},
		{http.MethodPost, "/api/v1/students/" + itoa(sid) + "/plans", map[string]any{"start_date": "2026-12-01", "end_date": "2026-12-14"}},
		{http.MethodGet, "/api/v1/plans/" + pid, nil},
		{http.MethodPatch, "/api/v1/plans/" + pid, map[string]any{"end_date": "2026-10-30"}},
		{http.MethodPost, "/api/v1/plans/" + pid + "/approve", nil},
		{http.MethodPost, "/api/v1/plans/" + pid + "/cancel", nil},
		{http.MethodDelete, "/api/v1/plans/" + pid, nil},
		{http.MethodPost, "/api/v1/plans/" + pid + "/tasks", taskPayload(subj)},
		{http.MethodPatch, "/api/v1/tasks/" + tid, map[string]any{"title": "Hijack"}},
		{http.MethodDelete, "/api/v1/tasks/" + tid, nil},
	} {
		rec := intruder.do(r.method, r.path, r.body)
		if rec.Code != http.StatusNotFound || errorCode(t, rec) != "not_found" {
			t.Errorf("%s %s = %d %s, want 404 not_found", r.method, r.path, rec.Code, rec.Body.String())
		}
	}
	got := decodeJSON[planBody](t, owner.do(http.MethodGet, "/api/v1/plans/"+pid, nil))
	if got.Status != "draft" || got.EndDate != "2026-10-23" || len(got.Tasks) != 2 || got.Tasks[0].Weight != 1 {
		t.Fatalf("the intruder changed something: %+v", got)
	}
	if rec := owner.do(http.MethodGet, "/api/v1/plans/abc", nil); rec.Code != http.StatusNotFound {
		t.Errorf("malformed plan id = %d", rec.Code)
	}
}
```

`backend/internal/httpapi/tasks_api_test.go`:

```go
package httpapi_test

import (
	"net/http"
	"testing"
)

func TestTasks_ValidationAndSubjectChecksOverHTTP(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	sid := cn.createStudent("Sara").Student.ID
	other := cn.createStudent("Other").Student.ID
	mine := cn.createSubject(sid, "Math")
	theirs := cn.createSubject(other, "Math")
	pid := itoa(cn.createPlan(sid, "2026-10-10", "2026-10-23").ID)
	url := "/api/v1/plans/" + pid + "/tasks"

	bad := cn.do(http.MethodPost, url, []map[string]any{
		{"subject_id": mine, "title": "ok", "task_type": "test", "target_value": 10, "unit": "question"},
		{"subject_id": mine, "title": "", "task_type": "test", "target_value": 0, "unit": "page"},
	})
	fields := decodeJSON[errEnvelope](t, bad).Error.Details["fields"].(map[string]any)
	if bad.Code != http.StatusBadRequest || fields["tasks[1].title"] != "required" || fields["tasks[1].target_value"] != "must_be_positive" ||
		fields["tasks[1].unit"] != "invalid_for_task_type" || fields["tasks[0].title"] != nil {
		t.Fatalf("validation = %d %v", bad.Code, fields)
	}
	if got := decodeJSON[planBody](t, cn.do(http.MethodGet, "/api/v1/plans/"+pid, nil)); len(got.Tasks) != 0 {
		t.Errorf("a rejected batch must insert nothing, found %d tasks", len(got.Tasks))
	}
	// Field validation runs first; the subject check (which needs the plan's student) follows. Another student's
	// subject is reported exactly like a missing one.
	foreign := cn.do(http.MethodPost, url, []map[string]any{
		{"subject_id": theirs, "title": "x", "task_type": "study", "target_value": 1, "unit": "item"},
	})
	fields = decodeJSON[errEnvelope](t, foreign).Error.Details["fields"].(map[string]any)
	if foreign.Code != http.StatusBadRequest || fields["tasks[0].subject_id"] != "unknown_subject" {
		t.Fatalf("foreign subject = %d %v", foreign.Code, fields)
	}
	for name, body := range map[string]any{"object": map[string]any{"title": "x"}, "empty": []any{}, "string": "x"} {
		if rec := cn.do(http.MethodPost, url, body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s body = %d", name, rec.Code)
		}
	}
}

func TestTasks_PatchAndDeleteOverHTTP(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	sid := cn.createStudent("Sara").Student.ID
	subj := cn.createSubject(sid, "Math")
	pid := itoa(cn.createPlan(sid, "2026-10-10", "2026-10-23").ID)
	made := decodeJSON[tasksBody](t, cn.do(http.MethodPost, "/api/v1/plans/"+pid+"/tasks", taskPayload(subj)))
	first, second := itoa(made.Tasks[0].ID), itoa(made.Tasks[1].ID)

	patch := cn.do(http.MethodPatch, "/api/v1/tasks/"+first, map[string]any{"target_value": 150.5, "title": " 150 tests "})
	body := decodeJSON[map[string]any](t, patch)
	if patch.Code != http.StatusOK || body["target_value"] != 150.5 || body["title"] != "150 tests" {
		t.Fatalf("patch = %d %v", patch.Code, patch.Body.String())
	}
	if rec := cn.do(http.MethodPatch, "/api/v1/tasks/"+first, map[string]any{"task_type": "study"}); rec.Code != http.StatusBadRequest {
		t.Errorf("study with the question unit = %d", rec.Code)
	}
	if rec := cn.do(http.MethodPatch, "/api/v1/tasks/"+first, map[string]any{}); rec.Code != http.StatusBadRequest {
		t.Errorf("empty patch = %d", rec.Code)
	}
	if rec := cn.do(http.MethodDelete, "/api/v1/tasks/"+first, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d", rec.Code)
	}
	if rec := cn.do(http.MethodDelete, "/api/v1/tasks/"+first, nil); rec.Code != http.StatusNotFound {
		t.Errorf("second delete = %d", rec.Code)
	}
	got := decodeJSON[planBody](t, cn.do(http.MethodGet, "/api/v1/plans/"+pid, nil))
	if len(got.Tasks) != 1 || itoa(got.Tasks[0].ID) != second {
		t.Errorf("remaining tasks = %+v", got.Tasks)
	}
}
```

- [ ] **Step 3: Run to verify it fails**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/httpapi/ -count=1`
Expected: FAIL, build error `unknown field Plans in struct literal of type httpapi.Deps`.

- [ ] **Step 4: Implement the handlers and routes**

`backend/internal/httpapi/plans_api.go`:

```go
package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"konkoor/internal/plans"
)

// plansAPI serves the plan lifecycle routes (spec §10).
type plansAPI struct {
	logger *slog.Logger
	svc    *plans.Service
}

// listForStudent implements GET /api/v1/students/:id/plans (history, newest first).
func (a *plansAPI) listForStudent(c *gin.Context) {
	sid, ok := resourceID(c)
	if !ok {
		return
	}
	out, err := a.svc.List(c.Request.Context(), CounselorFrom(c).ID, sid)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"plans": out})
}

// create implements POST /api/v1/students/:id/plans: a new draft.
func (a *plansAPI) create(c *gin.Context) {
	sid, ok := resourceID(c)
	if !ok {
		return
	}
	var in plans.CreateInput
	if !bindJSON(c, &in) {
		return
	}
	p, err := a.svc.Create(c.Request.Context(), CounselorFrom(c).ID, sid, in)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusCreated, p)
}

func (a *plansAPI) get(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	d, err := a.svc.Detail(c.Request.Context(), CounselorFrom(c).ID, id)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, d)
}

func (a *plansAPI) patch(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	var in plans.UpdateInput
	if !bindJSON(c, &in) {
		return
	}
	p, err := a.svc.Update(c.Request.Context(), CounselorFrom(c).ID, id, in)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, p)
}

type approveRequest struct {
	// ReplaceActive completes the student's current active plan and activates this draft in one
	// transaction; without it an existing active plan is a 409 active_plan_exists.
	ReplaceActive bool `json:"replace_active"`
}

// approve implements POST /api/v1/plans/:id/approve. The body is optional.
func (a *plansAPI) approve(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	var req approveRequest
	if !bindOptionalJSON(c, &req) {
		return
	}
	p, err := a.svc.Approve(c.Request.Context(), CounselorFrom(c).ID, id, req.ReplaceActive)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, p)
}

func (a *plansAPI) cancel(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	p, err := a.svc.Cancel(c.Request.Context(), CounselorFrom(c).ID, id)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, p)
}

// remove implements DELETE /api/v1/plans/:id (drafts only).
func (a *plansAPI) remove(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	if err := a.svc.Delete(c.Request.Context(), CounselorFrom(c).ID, id); err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.Status(http.StatusNoContent)
}
```

`backend/internal/httpapi/tasks_api.go`:

```go
package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"konkoor/internal/plans"
)

// createTasks implements POST /api/v1/plans/:id/tasks; the body is a JSON array, inserted in one transaction.
func (a *plansAPI) createTasks(c *gin.Context) {
	pid, ok := resourceID(c)
	if !ok {
		return
	}
	var in []plans.TaskInput
	if !bindJSON(c, &in) {
		return
	}
	out, err := a.svc.CreateTasks(c.Request.Context(), CounselorFrom(c).ID, pid, in)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"tasks": out})
}

func (a *plansAPI) patchTask(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	var in plans.TaskUpdate
	if !bindJSON(c, &in) {
		return
	}
	out, err := a.svc.UpdateTask(c.Request.Context(), CounselorFrom(c).ID, id, in)
	if err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (a *plansAPI) deleteTask(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	if err := a.svc.DeleteTask(c.Request.Context(), CounselorFrom(c).ID, id); err != nil {
		writeServiceError(c, a.logger, err)
		return
	}
	c.Status(http.StatusNoContent)
}
```

Modify `backend/internal/httpapi/workspace_routes.go`: inside `registerWorkspaceRoutes`, after the `if d.Students != nil { ... }` block, add

```go
	if d.Plans != nil {
		pa := &plansAPI{logger: d.Logger, svc: d.Plans}
		studentsGroup.GET("/:id/plans", pa.listForStudent)
		studentsGroup.POST("/:id/plans", pa.create)

		plansGroup := v1.Group("/plans", NoStore(), requireCounselor)
		plansGroup.GET("/:id", pa.get)
		plansGroup.PATCH("/:id", pa.patch)
		plansGroup.DELETE("/:id", pa.remove)
		plansGroup.POST("/:id/approve", pa.approve)
		plansGroup.POST("/:id/cancel", pa.cancel)
		plansGroup.POST("/:id/tasks", pa.createTasks)

		tasksGroup := v1.Group("/tasks", NoStore(), requireCounselor)
		tasksGroup.PATCH("/:id", pa.patchTask)
		tasksGroup.DELETE("/:id", pa.deleteTask)
	}
```

Modify `backend/internal/httpapi/router.go`: import `"konkoor/internal/plans"`, add the field `Plans *plans.Service // nil disables the plan and task routes` after `Students`, and widen the guard to `if d.Auth == nil && (d.Students != nil || d.Plans != nil) {`.

Then run `docker compose -f docker-compose.dev.yml run --rm --no-deps backend gofmt -w internal/httpapi/router.go internal/httpapi/authenv_test.go internal/httpapi/route_guard_test.go`.

- [ ] **Step 5: Run the HTTP tests (with the race detector)**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/httpapi/ -race -count=1`
Expected: `ok  	konkoor/internal/httpapi` (including the extended `TestEveryNonPublicRouteRejectsAnonymousRequests`).

- [ ] **Step 6: Commit**

```bash
git add backend/internal/httpapi
git commit -m "feat(http): add plan lifecycle and task routes with 409 mapping behind requireCounselor"
```

---

### Task 9: server wiring, docs and full verification

Constructs the services in `main`, documents the API and its rules, and runs the complete verification (format, vet, sqlc drift, full suite with the race detector, a live end-to-end check against the dev stack).

**Files:**
- Modify: `backend/cmd/server/main.go`, `README.md`

- [ ] **Step 1: Wire the services**

Modify `backend/cmd/server/main.go`: add the imports `"konkoor/internal/plans"` and `"konkoor/internal/students"`; after `authSvc` is created (and its error checked) add

```go
	studentsSvc := students.New(pool, authSvc)
	plansSvc := plans.New(pool)
```

and add the two fields to the `httpapi.Deps` literal, next to `Auth: authSvc,`:

```go
			Students:       studentsSvc,
			Plans:          plansSvc,
```

- [ ] **Step 2: Document the API**

Modify `README.md`:
1. In "Schema and integrity tests" change `00002`..`00007` to `00002`..`00008`.
2. Insert this section directly before "## Production-like stack":

```markdown
## Students, subjects and plans (counselor API)

All routes are under `/api/v1`, need the `cs_session` cookie (401 otherwise) and send `Cache-Control: no-store`. A resource owned by another counselor is a `404`, never a `403`. Dates are `YYYY-MM-DD` (Gregorian).

| Area | Routes |
|---|---|
| Students | `GET/POST /students` (`?archived=true`), `GET/PATCH /students/:id`, `POST /students/:id/archive`, `POST /students/:id/pin`, `POST /students/:id/regenerate-token` |
| Subjects | `GET/POST /students/:id/subjects` (POST takes a JSON array, 1-50), `PATCH /subjects/:id`, `POST /subjects/:id/archive` (subjects are archived, never deleted) |
| Plans | `GET/POST /students/:id/plans` (POST creates a draft), `GET/PATCH/DELETE /plans/:id`, `POST /plans/:id/approve`, `POST /plans/:id/cancel` |
| Tasks | `POST /plans/:id/tasks` (JSON array, 1-100, one transaction), `PATCH/DELETE /tasks/:id` |

- `POST /students` returns the PIN **once** (and the access token); `GET /students/:id` re-shows `access_token`/`access_path` so the link can be re-copied. Students never expose `updated_at` (every PIN attempt changes it).
- Plan states: `draft -> active` (approve), `draft|active -> cancelled` (cancel), `active -> completed` (the complete endpoint arrives with the analysis in Phase 6). Only drafts can be deleted or have tasks edited. `approve` needs at least one task. If the student already has an active plan it answers `409 active_plan_exists`; send `{"replace_active": true}` to complete that plan and activate the draft in one transaction.
- Conflict codes (all HTTP 409): `plan_not_draft`, `plan_not_cancellable`, `plan_not_editable`, `plan_empty`, `active_plan_exists`, `draft_plan_exists`, `plan_overlap`, `plan_referenced` (a plan that another plan builds on cannot be deleted: cancel it), `reports_outside_range`, `subject_name_taken`, `student_archived`.
```

- [ ] **Step 3: Run the full verification**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps backend sh -c "gofmt -l . ; go vet ./..."`
Expected: no output. If `gofmt -l` lists files (for example after the struct-field edits), run `docker compose -f docker-compose.dev.yml run --rm --no-deps backend gofmt -w <those files>` and repeat.

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps backend go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.27.0 generate` and then `git status --porcelain backend/internal/store`
Expected: the second command prints nothing (the committed generated code is up to date; this is the CI drift check).

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./... -race -count=1`
Expected: every package `ok`, including `konkoor/internal/{auth,database,domain,httpapi,numeric,plans,ratelimit,store,students,txn}` and `konkoor/cmd/server`.

- [ ] **Step 4: Live end-to-end check against the dev stack**

Run (repo root; the dev compose file builds and starts postgres and the backend with air hot reload):

```bash
docker compose -f docker-compose.dev.yml up -d --build backend
printf '%s\n' 'a-long-password' | docker compose -f docker-compose.dev.yml run --rm -T backend go run ./cmd/server create-counselor phase4@example.test "Phase Four"
curl -s -c /tmp/p4.jar -H 'Origin: http://localhost:8080' -H 'Content-Type: application/json' \
  -d '{"email":"phase4@example.test","password":"a-long-password"}' http://localhost:8080/api/v1/auth/login
curl -s -b /tmp/p4.jar -H 'Origin: http://localhost:8080' -H 'Content-Type: application/json' \
  -d '{"name":"Sara","track":"math","grade":"12"}' http://localhost:8080/api/v1/students
curl -s -b /tmp/p4.jar http://localhost:8080/api/v1/students
curl -s -o /dev/null -w '%{http_code}\n' http://localhost:8080/api/v1/students   # anonymous
```

Expected: the login prints the counselor JSON; the student POST prints `{"student":{...},"pin":"<4 digits>","access_token":"<43 chars>","access_path":"/s/<token>"}`; the list prints `{"students":[{...,"active_plan":null}]}` without any token; the anonymous request prints `401`. (On Windows run the curl lines in Git Bash; a throwaway database in the dev stack is fine, never use `down -v`.)

- [ ] **Step 5: Commit**

```bash
git add backend/cmd/server/main.go README.md
git commit -m "feat(server): wire student and plan services and document the counselor API"
```

---

## Self-review against the spec and the roadmap

**Spec coverage (§9 steps 1–3, 9; §10 students/subjects/plans/tasks; §3-3; §3-4; §5):**

| Requirement | Task |
|---|---|
| §9.1 create profile (name, track, grade, target rank, exam date) + subjects; system generates `access_token` and PIN and shows the link | 2, 3, 4 |
| §9.2 plan of any length 1..n days; tasks created in batches (one request, one transaction) | 5 (dates), 7 (batch), 8 |
| §9.3 approve = `status=active`, `activated_at`; DB checks overlap and "one active plan" at that moment | 6, 8 |
| §9.9 counselor can add/edit/delete tasks and change weight, target and date range, then approve | 5 (dates), 7, 8 |
| §10 `GET/POST /students`, `GET/PATCH /students/:id`, `archive`; `pin`/`regenerate-token` (Phase 3, now behind the same group) | 2, 4 |
| §10 `GET/POST /students/:id/subjects` (array), `PATCH /subjects/:id`, `archive` | 3, 4 |
| §10 `GET/POST /students/:id/plans`, `GET/PATCH/DELETE /plans/:id`, `approve`, `cancel`, task routes | 5, 6, 7, 8 |
| §10 `PATCH /plans/:id` only for draft or active; `DELETE` only draft; `cancel` from draft or active | 5, 6 |
| §3-3 error envelope, 400 `validation_failed` with `details.fields`, 404 for foreign resources, 409 for state conflicts | 4, 8 |
| §3-4 ownership inside the main query; never 403 | every `.sql` file; cross-counselor tests in 2, 3, 5, 6, 7, 4, 8 |
| §5-2 subjects archived not deleted; `tasks.source` | 3, 7 |
| §5-1 `tasks` CHECKs mirrored as per-field 400s | 7 |
| Out of scope on purpose: `complete`, analysis, `generate-next`, dashboard, copy-message, student plan view, reports | Phases 5, 6, 9 |

**Placeholder scan:** every step carries its code, command and expected output. The generated-name lists in Step 2 of Tasks 2, 3, 5, 6 and 7 were verified against real sqlc v1.27.0 output, so a mismatch there means the SQL was changed.

**Type consistency (names defined once and reused identically):**
`auth.StudentCredentials{AccessToken, Pin, PinHash}` and `(*auth.Service).NewStudentCredentials()` (Task 1) → `students.CredentialIssuer` (Task 2). `domain.{ErrNotFound, ErrStudentArchived, FieldErrors, ValidationError, ConflictError, Conflict, With, Opt, CleanText, CleanOptional, TextPtr, ParseDate, PgDate, DateString, DatePtr, DaysInclusive, PgError, PgUniqueViolation, PgForeignKeyViolation, PgExclusionViolation, ClassifyMissingStudent}` (Tasks 1–2) → used by Tasks 3, 5, 6, 7, 4, 8. `students.{Service, New, Student, ListItem, Detail, Created, PlanBrief, CreateInput, UpdateInput, Subject, SubjectInput, SubjectUpdate, ErrSubjectNameTaken}` and methods `Create/List/Get/Update/Archive/CreateSubjects/ListSubjects/UpdateSubject/ArchiveSubject` (Tasks 2–3) → handlers in Task 4. `plans.{Service, New, Plan, PlanDetail, Task, CreateInput, UpdateInput, TaskInput, TaskUpdate, Status*, CanTransition, MaxPlanDays, Err*}` and methods `Create/Get/List/Update/Approve/Cancel/Delete/CreateTasks/UpdateTask/DeleteTask/Detail` (Tasks 5–7) → handlers in Task 8. `numeric.{FromFloat, ToFloat}`, `txn.Run`. HTTP: `writeServiceError`, `bindJSON`, `bindOptionalJSON`, `resourceID`, `archivedParam`, `studentsAPI`, `plansAPI`, `registerWorkspaceRoutes`, `Deps.Students`, `Deps.Plans`. Test helpers: `newAuthEnv`/`counselorClient` (`do`, `createStudent`, `createSubject`, `createPlan`, `planStatus`), `e.insertPlan`, `e.insertTask`, `errorCode`, `planBody`, `tasksBody`, `subjectsBody`, `createdStudent`.

## Hand-offs to later phases (record these when Phase 4 is marked complete)

- **Phase 5 (reports):** `daily_reports` rows must lie in `[start_date, end_date]`; `plans.Update` already refuses to shrink an active plan around existing reports (`reports_outside_range`). Use `internal/numeric` for `numeric(10,2)` amounts (strategy decided here). Draft plans cannot receive reports; only `active` plans can.
- **Phase 6 (analytics):** add `POST /plans/:id/complete` using `CanTransition(active, completed)` and `completed_at = now()`; **tolerate completed plans that have no `plan_analyses` row** (created by `approve` with `replace_active`); add per-task progress to `GET /plans/:id` (`plans.PlanDetail`/`Task`); dashboard data can reuse `students.List`'s active-plan summary.
- **Phase 9 (LLM):** `generate-next` must create the draft through a service path that sets `previous_plan_id` to a completed plan and `tasks.source = 'ai'` (the public `TaskInput` path always writes `counselor`); a draft that already exists makes `plans.Create` return `ErrDraftPlanExists`, which is the hook for the idempotent "already_existed" answer (spec §8-6).
- **Phase 10 (hardening):** all counselor routes already sit under the 120/min per-session limiter; creating a student runs one bcrypt (cost 12), so the planned global bcrypt concurrency cap should cover `POST /students` as well.
