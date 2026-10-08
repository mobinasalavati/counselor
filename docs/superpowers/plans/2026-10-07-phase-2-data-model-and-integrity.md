# Phase 2 — Data Model and Integrity Implementation Plan

> phased-delivery: stage=phase-plan phase=2 roadmap=docs/superpowers/plans/2026-10-07-exam-counselor-assistant-roadmap.md planning_baseline=d6d8db87dbcf295760b312100cea38a4fc91d1e8 status=complete

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The full spec §5-1 schema exists as versioned goose migrations, every integrity rule (CHECK, UNIQUE, partial unique index, composite FK, `EXCLUDE` constraint, trigger) is enforced by PostgreSQL itself, and Go integration tests deliberately violate each rule and assert the exact SQLSTATE and constraint name.

**Architecture:** Five new sequential migrations (`00002`..`00006`) are embedded by the existing `backend/db/embed.go` and applied by the existing `database.Migrate`. Each migration is developed test-first: violation tests in `backend/internal/store/*_schema_test.go` (package `store_test`, raw SQL through a per-test throwaway database from `internal/testdb`) fail first, then the migration makes them pass, then `sqlc generate` refreshes the committed `internal/store/models.go`. No application queries, HTTP routes or auth are added (those belong to Phases 3-6).

**Tech Stack:** PostgreSQL 16 + `btree_gist`, goose v3.27.0 (embedded SQL, `-- +goose StatementBegin` for PL/pgSQL), sqlc v1.27.0 (pgx/v5), pgx v5.11.0 (`pgconn.PgError` for SQLSTATE assertions), Go 1.25, Docker Compose.

**Spec sections used:** §3-1 (Asia/Tehran `report_date` is a plain `date`), §3-4 (ownership composite keys), §5-1 (DDL), §5-2 (design decisions, `is_archived`, `ON DELETE` choices), §9 (plan state cycle, for which rules belong to the DB), §11-2 (migrations), §11-5 (integration tests must violate every §5-1 constraint), Appendix B (data-model rows).

## What Phase 1 left us (from `git log 2d8915e..HEAD --stat`)

- `backend/db/migrations/00001_enable_extensions.sql` creates `btree_gist`; `backend/db/embed.go` embeds `migrations/*.sql`; `database.Migrate` runs goose Up under a Postgres advisory lock at backend start-up and in `testdb.New`.
- `backend/sqlc.yaml` reads `db/migrations` as the schema and writes `internal/store`; `models.go` is currently an empty generated shell. CI (`.github/workflows/ci.yml`) runs `sqlc generate` and fails on `git diff` in `internal/store`, so generated output must be committed with every migration.
- `backend/internal/testdb` gives `testdb.NewEmpty(t)` (empty throwaway DB URL) and `testdb.New(t)` (migrated DB + pool); it needs `TEST_DATABASE_URL`, which `.env.example` already sets for the dev compose stack.
- Roadmap carry-overs recorded so far target Phases 3 (Gin trusted proxies), 8 (`/s/` routing), 9 (JSON 502/504 `error_page`) and 10 (TLS/headers/compose hardening). None of them concern the data model, so nothing from them is planned here.

## Decisions made in this plan (read before executing)

1. **Explicit constraint names.** Every CHECK/UNIQUE/FK in the migrations is written as a named table-level `CONSTRAINT`. Tests assert `(SQLSTATE, constraint name)`, so the name is part of the contract. Names the spec already gives (`chk_plan_dates`, `uq_one_active_plan`, `uq_one_draft_plan`, `no_plan_overlap`, `chk_unit_matches_type`, `chk_progress_shape`, `chk_progress_nonneg`) are kept; the rest follow Postgres' default naming (`<table>_<col>_check`, `<table>_<cols>_fkey`, `<table>_<cols>_key`).
2. **Additions beyond the §5-1 DDL** (small, in the spirit of the spec's "declarative, not hoped-for-in-code" rule):
   - `study_plans.previous_plan_id` is a *composite* FK `(previous_plan_id, student_id) -> study_plans(id, student_id)` so a plan chain can never cross students (a cross-student chain would silently corrupt the §6-5 trend). Nullable `previous_plan_id` is unchecked (MATCH SIMPLE).
   - `set_updated_at()` BEFORE UPDATE triggers on every table that has `updated_at` (spec Appendix B: "`created_at`/`updated_at` in all tables"); without it nothing keeps `updated_at` honest.
   - Trigger `task_progress_matches_task_type`: a `study` task only accepts amount-shaped progress, a `test` task only accepts correct/wrong/blank-shaped progress (the §5-1 `chk_progress_shape` CHECK cannot see `tasks.task_type`). Trigger `tasks_task_type_locked`: `task_type` cannot change once the task has progress rows (otherwise the first trigger could be bypassed afterwards).
   - Plain indexes on FK columns that no unique constraint already covers (`counselor_sessions.counselor_id`, `student_sessions.student_id`, `students.counselor_id`, `tasks.plan_id`, `tasks.subject_id`, `task_progress.daily_report_id`, `plan_subject_analyses.subject_id`). Performance only; no behavior.
3. **Deliberately not in this phase** (so later plans do not assume they exist):
   - "`report_date` inside the plan's `[start_date, end_date]`" stays enforced in the Phase 5 upsert query, exactly as §5-1 says.
   - Plan state-transition rules (draft -> active ...), "tasks editable only on draft plans", and the 7-day backfill window belong to Phase 4/5 services and queries.
   - The counselor seed account needs bcrypt hashing, so it is created in Phase 3 (§7-1 item 3).
   - `plan_subject_analyses.subject_id` is only FK'd to `subjects(id)` (as in §5-1); checking that the subject belongs to the plan's student is left to the Phase 6 writer.
   - No sqlc queries are written here; each later phase adds the queries it needs next to its feature.

## Conventions for every task

- The host has **only Docker (Compose v2) and git**. Never run `go`, `sqlc` or `goose` on the host; use the compose commands written out below. Run them from the repo root `<repo root>` in Git Bash or PowerShell.
- Prerequisite once per checkout: `cp .env.example .env` (it already contains `TEST_DATABASE_URL`). The `postgres` service starts automatically as a dependency of `backend`.
- Shorthand: `DC` = `docker compose -f docker-compose.dev.yml`. Commands are always written out in full.
- Run Go tests: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/store/... -count=1 -run '<regex>' -v`
- Regenerate sqlc: `docker compose -f docker-compose.dev.yml run --rm --no-deps backend go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.27.0 generate`
- Migration files are named `0000N_<snake_case>.sql` (goose `-s` sequential style, the repo's convention). Create them by hand in `backend/db/migrations/`; do not invoke `goose create` (it would pick a number for you).
- In PL/pgSQL migrations every `CREATE FUNCTION` is wrapped in `-- +goose StatementBegin` / `-- +goose StatementEnd`.
- A "violation" test always contains a valid control row first (proves the rule is the cause of the failure, not a bad fixture) and then asserts SQLSTATE **and** constraint name.
- If sqlc fails to parse a construct in a migration, stop and report BLOCKED with the sqlc error; do not weaken the schema to appease the generator.

## File Structure

```text
backend/db/migrations/
  00002_create_counselors_students_subjects.sql   set_updated_at(); counselors, counselor_sessions, students, student_sessions, subjects
  00003_create_study_plans.sql                    study_plans + partial unique indexes + no_plan_overlap EXCLUDE
  00004_create_tasks_reports_progress.sql         tasks, daily_reports, task_progress
  00005_create_analyses_and_ai_generations.sql    plan_analyses, plan_subject_analyses, ai_generations
  00006_add_cross_table_integrity_triggers.sql    task_progress_matches_task_type, tasks_task_type_locked
backend/internal/store/
  models.go                                       regenerated by sqlc (committed) after every migration task
  fixtures_test.go                                fx helper: per-test DB, row builders, requireViolation/requireNotNull/requireUpdatedAtTouched
  identity_schema_test.go                         counselors, sessions, students, subjects
  plans_schema_test.go                            study_plans rules
  work_schema_test.go                             tasks, daily_reports, task_progress rules
  analysis_schema_test.go                         plan_analyses, plan_subject_analyses, ai_generations
  integrity_triggers_test.go                      the two cross-table triggers
backend/internal/database/migrations_test.go      schema inventory + full Down/Up round trip
README.md                                         short "Schema and integrity tests" note
```

---

### Task 1: test harness + identity schema (counselors, sessions, students, subjects) migration with violation tests

**Files:**
- Create: `backend/internal/store/fixtures_test.go`
- Create: `backend/internal/store/identity_schema_test.go`
- Create: `backend/db/migrations/00002_create_counselors_students_subjects.sql`
- Modify (regenerated): `backend/internal/store/models.go` (+ possibly new generated files)

- [ ] **Step 1: Write the shared test harness**

`backend/internal/store/fixtures_test.go`:

```go
package store_test

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"konkoor/internal/testdb"
)

// PostgreSQL SQLSTATE codes the integrity tests assert on.
const (
	notNullViolation   = "23502"
	fkViolation        = "23503"
	uniqueViolation    = "23505"
	checkViolation     = "23514"
	exclusionViolation = "23P01"
)

var seq atomic.Int64 // makes emails and access tokens unique inside one test

// fx is one test's migrated database plus helpers to build valid rows.
type fx struct {
	t    *testing.T
	pool *pgxpool.Pool
}

func newFx(t *testing.T) *fx {
	t.Helper()
	return &fx{t: t, pool: testdb.New(t)}
}

// exec runs a statement and returns its error (for tests that expect a violation).
func (f *fx) exec(sql string, args ...any) error {
	_, err := f.pool.Exec(context.Background(), sql, args...)
	return err
}

// must runs a statement that is expected to succeed.
func (f *fx) must(sql string, args ...any) {
	f.t.Helper()
	if err := f.exec(sql, args...); err != nil {
		f.t.Fatalf("%s: %v", sql, err)
	}
}

func (f *fx) scan(dest any, sql string, args ...any) {
	f.t.Helper()
	if err := f.pool.QueryRow(context.Background(), sql, args...).Scan(dest); err != nil {
		f.t.Fatalf("%s: %v", sql, err)
	}
}

func (f *fx) insertID(sql string, args ...any) int64 {
	f.t.Helper()
	var id int64
	f.scan(&id, sql, args...)
	return id
}

func (f *fx) count(sql string, args ...any) int {
	f.t.Helper()
	var n int
	f.scan(&n, sql, args...)
	return n
}

// day parses YYYY-MM-DD into a UTC-midnight time.Time (pgx encodes it as a date).
func day(s string) time.Time {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return d
}

func (f *fx) counselor() int64 {
	f.t.Helper()
	return f.insertID(
		`INSERT INTO counselors (email, password_hash, name) VALUES ($1, 'hash', 'Counselor') RETURNING id`,
		fmt.Sprintf("c%d@example.test", seq.Add(1)))
}

func (f *fx) student(counselorID int64) int64 {
	f.t.Helper()
	return f.insertID(
		`INSERT INTO students (counselor_id, name, track, grade, access_token, pin_hash)
		 VALUES ($1, 'Student', 'math', '12', $2, 'pinhash') RETURNING id`,
		counselorID, fmt.Sprintf("token-%d", seq.Add(1)))
}

func (f *fx) subject(studentID int64, name string) int64 {
	f.t.Helper()
	return f.insertID(
		`INSERT INTO subjects (student_id, name, baseline_level) VALUES ($1, $2, 'medium') RETURNING id`,
		studentID, name)
}

// requireViolation asserts err is a PostgreSQL error with the given SQLSTATE and constraint name.
func requireViolation(t *testing.T, err error, code, constraint string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected SQLSTATE %s on constraint %q, but the statement succeeded", code, constraint)
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("expected *pgconn.PgError (%s / %s), got %T: %v", code, constraint, err, err)
	}
	if pgErr.Code != code || pgErr.ConstraintName != constraint {
		t.Fatalf("got SQLSTATE %s constraint %q (%s), want SQLSTATE %s constraint %q",
			pgErr.Code, pgErr.ConstraintName, pgErr.Message, code, constraint)
	}
}

// requireCode asserts only the SQLSTATE (for rules where several constraints overlap).
func requireCode(t *testing.T, err error, code string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != code {
		t.Fatalf("want SQLSTATE %s, got: %v", code, err)
	}
}

// requireNotNull asserts a NOT NULL violation on the named column.
func requireNotNull(t *testing.T, err error, column string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != notNullViolation || pgErr.ColumnName != column {
		t.Fatalf("want NOT NULL violation on column %q, got: %v", column, err)
	}
}

// requireUpdatedAtTouched runs an UPDATE (that also tries to backdate updated_at)
// and asserts the set_updated_at trigger moved updated_at forward anyway.
func (f *fx) requireUpdatedAtTouched(table string, id int64, setClause string) {
	f.t.Helper()
	var before, after time.Time
	f.scan(&before, "SELECT updated_at FROM "+table+" WHERE id = $1", id)
	f.must("SELECT pg_sleep(0.05)")
	f.must("UPDATE "+table+" SET "+setClause+", updated_at = '2000-01-01T00:00:00Z' WHERE id = $1", id)
	f.scan(&after, "SELECT updated_at FROM "+table+" WHERE id = $1", id)
	if !after.After(before) {
		f.t.Fatalf("%s.updated_at did not advance: before=%s after=%s", table, before, after)
	}
}
```

- [ ] **Step 2: Write the failing identity-schema tests**

`backend/internal/store/identity_schema_test.go`:

```go
package store_test

import "testing"

func TestCounselors_EmailMustBeUnique(t *testing.T) {
	f := newFx(t)
	f.must(`INSERT INTO counselors (email, password_hash, name) VALUES ('a@example.test', 'h', 'A')`)
	err := f.exec(`INSERT INTO counselors (email, password_hash, name) VALUES ('a@example.test', 'h', 'B')`)
	requireViolation(t, err, uniqueViolation, "counselors_email_key")
}

func TestCounselors_NameIsRequired(t *testing.T) {
	f := newFx(t)
	err := f.exec(`INSERT INTO counselors (email, password_hash, name) VALUES ('a@example.test', 'h', NULL)`)
	requireNotNull(t, err, "name")
}

func TestCounselorSessions_RequireCounselorAndCascadeOnDelete(t *testing.T) {
	f := newFx(t)
	err := f.exec(`INSERT INTO counselor_sessions (token_hash, counselor_id, expires_at)
	               VALUES (decode('aa01','hex'), 999999, now() + interval '1 day')`)
	requireViolation(t, err, fkViolation, "counselor_sessions_counselor_id_fkey")

	c := f.counselor()
	f.must(`INSERT INTO counselor_sessions (token_hash, counselor_id, expires_at)
	        VALUES (decode('aa01','hex'), $1, now() + interval '1 day')`, c)
	err = f.exec(`INSERT INTO counselor_sessions (token_hash, counselor_id, expires_at)
	              VALUES (decode('aa01','hex'), $1, now() + interval '1 day')`, c)
	requireViolation(t, err, uniqueViolation, "counselor_sessions_pkey")

	f.must(`DELETE FROM counselors WHERE id = $1`, c)
	if n := f.count(`SELECT count(*) FROM counselor_sessions`); n != 0 {
		t.Fatalf("sessions after counselor delete = %d, want 0 (ON DELETE CASCADE)", n)
	}
}

func TestStudents_AccessTokenMustBeUnique(t *testing.T) {
	f := newFx(t)
	c := f.counselor()
	f.must(`INSERT INTO students (counselor_id, name, track, grade, access_token, pin_hash)
	        VALUES ($1, 'S1', 'math', '12', 'same-token', 'p')`, c)
	err := f.exec(`INSERT INTO students (counselor_id, name, track, grade, access_token, pin_hash)
	               VALUES ($1, 'S2', 'math', '12', 'same-token', 'p')`, c)
	requireViolation(t, err, uniqueViolation, "students_access_token_key")
}

func TestStudents_RequireCounselorAndBlockCounselorDelete(t *testing.T) {
	f := newFx(t)
	err := f.exec(`INSERT INTO students (counselor_id, name, track, grade, access_token, pin_hash)
	               VALUES (999999, 'S', 'math', '12', 'tok', 'p')`)
	requireViolation(t, err, fkViolation, "students_counselor_id_fkey")

	c := f.counselor()
	f.student(c)
	err = f.exec(`DELETE FROM counselors WHERE id = $1`, c)
	requireViolation(t, err, fkViolation, "students_counselor_id_fkey") // no cascade: students are never silently lost
}

func TestStudents_DefaultsAreSafe(t *testing.T) {
	f := newFx(t)
	s := f.student(f.counselor())
	if n := f.count(`SELECT count(*) FROM students WHERE id = $1 AND failed_pin_attempts = 0
	                 AND pin_locked_until IS NULL AND is_archived = false`, s); n != 1 {
		t.Fatalf("new student must start with 0 failed attempts, no lock, not archived")
	}
}

func TestStudentSessions_RequireStudentAndCascadeOnDelete(t *testing.T) {
	f := newFx(t)
	err := f.exec(`INSERT INTO student_sessions (token_hash, student_id, expires_at)
	               VALUES (decode('bb01','hex'), 999999, now() + interval '1 day')`)
	requireViolation(t, err, fkViolation, "student_sessions_student_id_fkey")

	s := f.student(f.counselor())
	f.must(`INSERT INTO student_sessions (token_hash, student_id, expires_at)
	        VALUES (decode('bb01','hex'), $1, now() + interval '1 day')`, s)
	f.must(`DELETE FROM students WHERE id = $1`, s)
	if n := f.count(`SELECT count(*) FROM student_sessions`); n != 0 {
		t.Fatalf("sessions after student delete = %d, want 0 (ON DELETE CASCADE)", n)
	}
}

func TestSubjects_NameUniquePerStudent(t *testing.T) {
	f := newFx(t)
	c := f.counselor()
	a, b := f.student(c), f.student(c)
	f.subject(a, "math")
	f.subject(b, "math") // control: same name for another student is fine
	err := f.exec(`INSERT INTO subjects (student_id, name, baseline_level) VALUES ($1, 'math', 'good')`, a)
	requireViolation(t, err, uniqueViolation, "subjects_student_id_name_key")
}

func TestSubjects_BaselineLevelMustBeKnown(t *testing.T) {
	f := newFx(t)
	s := f.student(f.counselor())
	for _, ok := range []string{"weak", "medium", "good"} {
		f.must(`INSERT INTO subjects (student_id, name, baseline_level) VALUES ($1, $2, $2)`, s, ok)
	}
	err := f.exec(`INSERT INTO subjects (student_id, name, baseline_level) VALUES ($1, 'x', 'expert')`, s)
	requireViolation(t, err, checkViolation, "subjects_baseline_level_check")
}

func TestSubjects_AreArchivedNotCascadeDeletedWithStudent(t *testing.T) {
	f := newFx(t)
	s := f.student(f.counselor())
	f.subject(s, "math")
	err := f.exec(`DELETE FROM students WHERE id = $1`, s)
	requireViolation(t, err, fkViolation, "subjects_student_id_fkey")
}

func TestUpdatedAt_IdentityTables(t *testing.T) {
	f := newFx(t)
	c := f.counselor()
	s := f.student(c)
	sub := f.subject(s, "math")
	f.requireUpdatedAtTouched("counselors", c, "name = 'Renamed'")
	f.requireUpdatedAtTouched("students", s, "name = 'Renamed'")
	f.requireUpdatedAtTouched("subjects", sub, "note = 'edited'")
}
```

- [ ] **Step 3: Run the tests to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/store/... -count=1 -run 'TestCounselors|TestCounselorSessions|TestStudents|TestStudentSessions|TestSubjects|TestUpdatedAt_Identity' -v`
Expected: every test FAILs with `relation "counselors" does not exist` (SQLSTATE 42P01); the package compiles.

- [ ] **Step 4: Write the migration**

`backend/db/migrations/00002_create_counselors_students_subjects.sql`:

```sql
-- +goose Up

-- Keeps updated_at honest on every UPDATE regardless of what the client sends.
-- +goose StatementBegin
CREATE FUNCTION set_updated_at() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  NEW.updated_at := now();
  RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TABLE counselors (
  id            bigserial   PRIMARY KEY,
  email         text        NOT NULL,
  password_hash text        NOT NULL,
  name          text        NOT NULL,
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT counselors_email_key UNIQUE (email)
);
CREATE TRIGGER counselors_set_updated_at BEFORE UPDATE ON counselors
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE counselor_sessions (
  token_hash   bytea       PRIMARY KEY,
  counselor_id bigint      NOT NULL,
  expires_at   timestamptz NOT NULL,
  created_at   timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT counselor_sessions_counselor_id_fkey
    FOREIGN KEY (counselor_id) REFERENCES counselors (id) ON DELETE CASCADE
);
CREATE INDEX counselor_sessions_counselor_id_idx ON counselor_sessions (counselor_id);

CREATE TABLE students (
  id                  bigserial   PRIMARY KEY,
  counselor_id        bigint      NOT NULL,
  name                text        NOT NULL,
  track               text        NOT NULL,
  grade               text        NOT NULL,
  target_rank         int,
  exam_date           date,
  access_token        text        NOT NULL,
  pin_hash            text        NOT NULL,
  failed_pin_attempts int         NOT NULL DEFAULT 0,
  pin_locked_until    timestamptz,
  is_archived         boolean     NOT NULL DEFAULT false,
  created_at          timestamptz NOT NULL DEFAULT now(),
  updated_at          timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT students_counselor_id_fkey FOREIGN KEY (counselor_id) REFERENCES counselors (id),
  CONSTRAINT students_access_token_key UNIQUE (access_token),
  CONSTRAINT students_id_counselor_id_key UNIQUE (id, counselor_id)
);
CREATE INDEX students_counselor_id_idx ON students (counselor_id);
CREATE TRIGGER students_set_updated_at BEFORE UPDATE ON students
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE student_sessions (
  token_hash bytea       PRIMARY KEY,
  student_id bigint      NOT NULL,
  expires_at timestamptz NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT student_sessions_student_id_fkey
    FOREIGN KEY (student_id) REFERENCES students (id) ON DELETE CASCADE
);
CREATE INDEX student_sessions_student_id_idx ON student_sessions (student_id);

-- Subjects live at student level and are archived, never deleted (spec §5-2).
CREATE TABLE subjects (
  id             bigserial   PRIMARY KEY,
  student_id     bigint      NOT NULL,
  name           text        NOT NULL,
  baseline_level text        NOT NULL,
  resource       text,
  note           text,
  is_archived    boolean     NOT NULL DEFAULT false,
  created_at     timestamptz NOT NULL DEFAULT now(),
  updated_at     timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT subjects_student_id_fkey FOREIGN KEY (student_id) REFERENCES students (id),
  CONSTRAINT subjects_baseline_level_check CHECK (baseline_level IN ('weak', 'medium', 'good')),
  CONSTRAINT subjects_student_id_name_key UNIQUE (student_id, name),
  CONSTRAINT subjects_id_student_id_key UNIQUE (id, student_id)
);
CREATE TRIGGER subjects_set_updated_at BEFORE UPDATE ON subjects
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE subjects;
DROP TABLE student_sessions;
DROP TABLE students;
DROP TABLE counselor_sessions;
DROP TABLE counselors;
DROP FUNCTION set_updated_at();
```

- [ ] **Step 5: Run the tests to verify they pass**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/store/... -count=1 -v`
Expected: all identity tests and the Phase 1 `TestQueries_Ping` PASS.

- [ ] **Step 6: Regenerate sqlc output and check it**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps backend go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.27.0 generate`
Then: `git status --short backend/internal/store`
Expected: `models.go` modified; it now declares `Counselor`, `CounselorSession`, `Student`, `StudentSession`, `Subject` structs (use `grep -n "^type" backend/internal/store/models.go` to confirm). Re-run the generate command once more and confirm `git diff --stat` does not change (idempotent).

- [ ] **Step 7: Commit**

```bash
git add backend/db/migrations/00002_create_counselors_students_subjects.sql backend/internal/store
git commit -m "feat(db): add counselor, student and subject schema with violation tests"
```

---

### Task 2: study_plans migration with state, uniqueness and overlap-exclusion tests

**Files:**
- Modify: `backend/internal/store/fixtures_test.go` (append plan helpers)
- Create: `backend/internal/store/plans_schema_test.go`
- Create: `backend/db/migrations/00003_create_study_plans.sql`
- Modify (regenerated): `backend/internal/store/models.go`

- [ ] **Step 1: Append plan helpers to the harness**

Append to the end of `backend/internal/store/fixtures_test.go`:

```go
// tryPlan inserts a plan and returns the error (for violation tests).
func (f *fx) tryPlan(studentID int64, start, end, status string) error {
	return f.exec(
		`INSERT INTO study_plans (student_id, start_date, end_date, status) VALUES ($1, $2, $3, $4)`,
		studentID, day(start), day(end), status)
}

// plan inserts a plan that must be valid and returns its id.
func (f *fx) plan(studentID int64, start, end, status string) int64 {
	f.t.Helper()
	return f.insertID(
		`INSERT INTO study_plans (student_id, start_date, end_date, status) VALUES ($1, $2, $3, $4) RETURNING id`,
		studentID, day(start), day(end), status)
}
```

- [ ] **Step 2: Write the failing plan tests**

`backend/internal/store/plans_schema_test.go`:

```go
package store_test

import "testing"

func TestStudyPlans_EndDateMustNotPrecedeStart(t *testing.T) {
	f := newFx(t)
	s := f.student(f.counselor())
	f.plan(s, "2026-01-05", "2026-01-05", "draft") // control: a one-day plan is valid
	err := f.tryPlan(s, "2026-01-10", "2026-01-09", "cancelled")
	requireViolation(t, err, checkViolation, "chk_plan_dates")
}

func TestStudyPlans_StatusMustBeKnown(t *testing.T) {
	f := newFx(t)
	s := f.student(f.counselor())
	err := f.tryPlan(s, "2026-01-01", "2026-01-14", "paused")
	requireViolation(t, err, checkViolation, "study_plans_status_check")
}

func TestStudyPlans_AtMostOneActivePerStudent(t *testing.T) {
	f := newFx(t)
	c := f.counselor()
	a, b := f.student(c), f.student(c)
	f.plan(a, "2026-01-01", "2026-01-14", "active")
	f.plan(b, "2026-01-01", "2026-01-14", "active") // control: another student may have one
	f.plan(a, "2025-11-01", "2025-11-14", "completed")
	err := f.tryPlan(a, "2026-02-01", "2026-02-14", "active") // not overlapping, so only the index can object
	requireViolation(t, err, uniqueViolation, "uq_one_active_plan")
}

func TestStudyPlans_AtMostOneDraftPerStudent(t *testing.T) {
	f := newFx(t)
	s := f.student(f.counselor())
	f.plan(s, "2026-01-01", "2026-01-14", "draft")
	f.plan(s, "2026-02-01", "2026-02-14", "cancelled") // control: cancelled plans are not limited
	f.plan(s, "2026-03-01", "2026-03-14", "cancelled")
	err := f.tryPlan(s, "2026-04-01", "2026-04-14", "draft")
	requireViolation(t, err, uniqueViolation, "uq_one_draft_plan")
}

func TestStudyPlans_NoOverlapForRealPlans(t *testing.T) {
	cases := []struct {
		name       string
		existing   string // status of the existing 2026-01-01..2026-01-14 plan
		newStatus  string
		start, end string
		wantReject bool
	}{
		{"active vs completed overlap", "active", "completed", "2026-01-10", "2026-01-20", true},
		{"completed vs completed overlap", "completed", "completed", "2026-01-10", "2026-01-20", true},
		{"completed vs active overlap", "completed", "active", "2026-01-10", "2026-01-20", true},
		{"shared boundary day (range is inclusive)", "completed", "active", "2026-01-14", "2026-01-20", true},
		{"fully contained", "completed", "completed", "2026-01-03", "2026-01-04", true},
		{"adjacent day is fine", "completed", "active", "2026-01-15", "2026-01-20", false},
		{"overlapping draft is fine", "active", "draft", "2026-01-10", "2026-01-20", false},
		{"overlapping cancelled is fine", "completed", "cancelled", "2026-01-10", "2026-01-20", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFx(t)
			s := f.student(f.counselor())
			f.plan(s, "2026-01-01", "2026-01-14", tc.existing)
			err := f.tryPlan(s, tc.start, tc.end, tc.newStatus)
			if tc.wantReject {
				requireViolation(t, err, exclusionViolation, "no_plan_overlap")
			} else if err != nil {
				t.Fatalf("expected insert to succeed, got %v", err)
			}
		})
	}
}

func TestStudyPlans_OverlapIsPerStudent(t *testing.T) {
	f := newFx(t)
	c := f.counselor()
	f.plan(f.student(c), "2026-01-01", "2026-01-14", "active")
	f.plan(f.student(c), "2026-01-01", "2026-01-14", "active") // same dates, different student: fine
}

func TestStudyPlans_ApprovingAnOverlappingDraftIsRejected(t *testing.T) {
	f := newFx(t)
	s := f.student(f.counselor())
	f.plan(s, "2026-01-01", "2026-01-14", "completed")
	draft := f.plan(s, "2026-01-10", "2026-01-20", "draft") // a draft may overlap...
	err := f.exec(`UPDATE study_plans SET status = 'active', activated_at = now() WHERE id = $1`, draft)
	requireViolation(t, err, exclusionViolation, "no_plan_overlap") // ...but approve (spec §9 step 3) may not
}

func TestStudyPlans_PreviousPlanMustBelongToSameStudent(t *testing.T) {
	f := newFx(t)
	c := f.counselor()
	a, b := f.student(c), f.student(c)
	prev := f.plan(a, "2026-01-01", "2026-01-14", "completed")

	f.must(`INSERT INTO study_plans (student_id, start_date, end_date, status, previous_plan_id)
	        VALUES ($1, $2, $3, 'draft', $4)`, a, day("2026-01-15"), day("2026-01-28"), prev) // control: same student

	err := f.exec(`INSERT INTO study_plans (student_id, start_date, end_date, status, previous_plan_id)
	               VALUES ($1, $2, $3, 'cancelled', $4)`, b, day("2026-01-15"), day("2026-01-28"), prev)
	requireViolation(t, err, fkViolation, "study_plans_previous_plan_same_student_fkey")

	err = f.exec(`INSERT INTO study_plans (student_id, start_date, end_date, status, previous_plan_id)
	              VALUES ($1, $2, $3, 'cancelled', 999999)`, a, day("2026-01-15"), day("2026-01-28"))
	requireViolation(t, err, fkViolation, "study_plans_previous_plan_same_student_fkey")

	err = f.exec(`DELETE FROM study_plans WHERE id = $1`, prev) // history is never silently cut
	requireViolation(t, err, fkViolation, "study_plans_previous_plan_same_student_fkey")
}

func TestStudyPlans_RequireStudentAndBlockStudentDelete(t *testing.T) {
	f := newFx(t)
	err := f.tryPlan(999999, "2026-01-01", "2026-01-14", "draft")
	requireViolation(t, err, fkViolation, "study_plans_student_id_fkey")

	s := f.student(f.counselor())
	f.plan(s, "2026-01-01", "2026-01-14", "draft")
	err = f.exec(`DELETE FROM students WHERE id = $1`, s)
	requireViolation(t, err, fkViolation, "study_plans_student_id_fkey")
}

func TestUpdatedAt_StudyPlans(t *testing.T) {
	f := newFx(t)
	p := f.plan(f.student(f.counselor()), "2026-01-01", "2026-01-14", "draft")
	f.requireUpdatedAtTouched("study_plans", p, "status = status")
}
```

- [ ] **Step 3: Run the tests to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/store/... -count=1 -run 'TestStudyPlans|TestUpdatedAt_StudyPlans' -v`
Expected: FAIL with `relation "study_plans" does not exist`.

- [ ] **Step 4: Write the migration**

`backend/db/migrations/00003_create_study_plans.sql`:

```sql
-- +goose Up
CREATE TABLE study_plans (
  id               bigserial   PRIMARY KEY,
  student_id       bigint      NOT NULL,
  start_date       date        NOT NULL,
  end_date         date        NOT NULL,
  status           text        NOT NULL,
  previous_plan_id bigint,
  activated_at     timestamptz,
  completed_at     timestamptz,
  created_at       timestamptz NOT NULL DEFAULT now(),
  updated_at       timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT study_plans_student_id_fkey FOREIGN KEY (student_id) REFERENCES students (id),
  CONSTRAINT study_plans_status_check CHECK (status IN ('draft', 'active', 'completed', 'cancelled')),
  CONSTRAINT chk_plan_dates CHECK (end_date >= start_date),
  CONSTRAINT study_plans_id_student_id_key UNIQUE (id, student_id),
  -- Composite on purpose: a plan chain can never cross students. A NULL previous_plan_id is not checked.
  CONSTRAINT study_plans_previous_plan_same_student_fkey
    FOREIGN KEY (previous_plan_id, student_id) REFERENCES study_plans (id, student_id)
);

-- At most one active and one draft plan per student (spec §5-1).
CREATE UNIQUE INDEX uq_one_active_plan ON study_plans (student_id) WHERE status = 'active';
CREATE UNIQUE INDEX uq_one_draft_plan  ON study_plans (student_id) WHERE status = 'draft';

-- Real plans (not draft/cancelled) must not overlap; the range is inclusive on both ends.
ALTER TABLE study_plans ADD CONSTRAINT no_plan_overlap
  EXCLUDE USING gist (
    student_id WITH =,
    daterange(start_date, end_date, '[]') WITH &&
  ) WHERE (status IN ('active', 'completed'));

CREATE TRIGGER study_plans_set_updated_at BEFORE UPDATE ON study_plans
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE study_plans;
```

- [ ] **Step 5: Run the tests to verify they pass**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/store/... -count=1 -v`
Expected: all Task 1 and Task 2 tests PASS.

- [ ] **Step 6: Regenerate sqlc output**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps backend go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.27.0 generate`
Expected: `models.go` gains `StudyPlan` (dates as `pgtype.Date`, timestamps as `pgtype.Timestamptz`); a second run changes nothing.

- [ ] **Step 7: Commit**

```bash
git add backend/db/migrations/00003_create_study_plans.sql backend/internal/store
git commit -m "feat(db): add study_plans with one-active/one-draft indexes and overlap exclusion"
```

---

### Task 3: tasks + daily_reports + task_progress migration with composite-FK and shape tests

**Files:**
- Modify: `backend/internal/store/fixtures_test.go` (append task/report/progress helpers and `world`)
- Create: `backend/internal/store/work_schema_test.go`
- Create: `backend/db/migrations/00004_create_tasks_reports_progress.sql`
- Modify (regenerated): `backend/internal/store/models.go`

- [ ] **Step 1: Append work-table helpers to the harness**

Append to the end of `backend/internal/store/fixtures_test.go`:

```go
// world is the smallest valid ownership chain: counselor -> student -> subject, plus an active plan.
type world struct{ counselor, student, subject, plan int64 }

func (f *fx) world() world {
	f.t.Helper()
	c := f.counselor()
	s := f.student(c)
	return world{
		counselor: c,
		student:   s,
		subject:   f.subject(s, "math"),
		plan:      f.plan(s, "2026-01-01", "2026-01-14", "active"),
	}
}

// task inserts a valid task. taskType 'study' needs a non-question unit; 'test' needs 'question'.
func (f *fx) task(planID, studentID, subjectID int64, taskType, unit string) int64 {
	f.t.Helper()
	return f.insertID(
		`INSERT INTO tasks (plan_id, student_id, subject_id, title, task_type, target_value, unit)
		 VALUES ($1, $2, $3, 'task', $4, 10, $5) RETURNING id`,
		planID, studentID, subjectID, taskType, unit)
}

func (f *fx) report(planID, studentID int64, date string) int64 {
	f.t.Helper()
	return f.insertID(
		`INSERT INTO daily_reports (plan_id, student_id, report_date) VALUES ($1, $2, $3) RETURNING id`,
		planID, studentID, day(date))
}

func (f *fx) studyProgress(taskID, planID, reportID int64) int64 {
	f.t.Helper()
	return f.insertID(
		`INSERT INTO task_progress (plan_id, task_id, daily_report_id, amount) VALUES ($1, $2, $3, 2) RETURNING id`,
		planID, taskID, reportID)
}

func (f *fx) testProgress(taskID, planID, reportID int64) int64 {
	f.t.Helper()
	return f.insertID(
		`INSERT INTO task_progress (plan_id, task_id, daily_report_id, correct_count, wrong_count, blank_count)
		 VALUES ($1, $2, $3, 5, 2, 1) RETURNING id`,
		planID, taskID, reportID)
}
```

- [ ] **Step 2: Write the failing work-table tests**

`backend/internal/store/work_schema_test.go`:

```go
package store_test

import "testing"

func TestTasks_ValidRowsAndDefaults(t *testing.T) {
	f := newFx(t)
	w := f.world()
	study := f.task(w.plan, w.student, w.subject, "study", "chapter")
	f.task(w.plan, w.student, w.subject, "test", "question")
	if n := f.count(`SELECT count(*) FROM tasks WHERE id = $1 AND weight = 1 AND source = 'counselor'`, study); n != 1 {
		t.Fatalf("task defaults must be weight=1, source='counselor'")
	}
}

func TestTasks_FieldRules(t *testing.T) {
	f := newFx(t)
	w := f.world()
	cases := []struct {
		name       string
		taskType   string
		unit       string
		source     string
		target     float64
		weight     int
		constraint string
	}{
		{"zero target", "study", "page", "counselor", 0, 1, "tasks_target_value_check"},
		{"negative target", "study", "page", "counselor", -5, 1, "tasks_target_value_check"},
		{"zero weight", "study", "page", "counselor", 10, 0, "tasks_weight_check"},
		{"negative weight", "study", "page", "counselor", 10, -1, "tasks_weight_check"},
		{"unknown unit", "study", "hour", "counselor", 10, 1, "tasks_unit_check"},
		{"unknown source", "study", "page", "bot", 10, 1, "tasks_source_check"},
		{"test task with a non-question unit", "test", "page", "counselor", 10, 1, "chk_unit_matches_type"},
		{"study task with the question unit", "study", "question", "counselor", 10, 1, "chk_unit_matches_type"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := f.exec(`INSERT INTO tasks (plan_id, student_id, subject_id, title, task_type, target_value, unit, weight, source)
			               VALUES ($1, $2, $3, 't', $4, $5::float8, $6, $7, $8)`,
				w.plan, w.student, w.subject, tc.taskType, tc.target, tc.unit, tc.weight, tc.source)
			requireViolation(t, err, checkViolation, tc.constraint)
		})
	}
}

func TestTasks_UnknownTypeIsRejected(t *testing.T) {
	f := newFx(t)
	w := f.world()
	// tasks_task_type_check and chk_unit_matches_type both reject an unknown type; Postgres
	// reports whichever sorts first, so only the SQLSTATE is asserted here.
	err := f.exec(`INSERT INTO tasks (plan_id, student_id, subject_id, title, task_type, target_value, unit)
	               VALUES ($1, $2, $3, 't', 'quiz', 10, 'page')`, w.plan, w.student, w.subject)
	requireCode(t, err, checkViolation)
}

func TestTasks_TargetValueIsRequired(t *testing.T) {
	f := newFx(t)
	w := f.world()
	err := f.exec(`INSERT INTO tasks (plan_id, student_id, subject_id, title, task_type, target_value, unit)
	               VALUES ($1, $2, $3, 't', 'study', NULL, 'page')`, w.plan, w.student, w.subject)
	requireNotNull(t, err, "target_value")
}

func TestTasks_SubjectMustBelongToThePlansStudent(t *testing.T) {
	f := newFx(t)
	w := f.world()
	other := f.student(w.counselor)
	foreignSubject := f.subject(other, "physics")
	err := f.exec(`INSERT INTO tasks (plan_id, student_id, subject_id, title, task_type, target_value, unit)
	               VALUES ($1, $2, $3, 't', 'study', 10, 'page')`, w.plan, w.student, foreignSubject)
	requireViolation(t, err, fkViolation, "tasks_subject_id_student_id_fkey")
}

func TestTasks_PlanMustBelongToTheStatedStudent(t *testing.T) {
	f := newFx(t)
	w := f.world()
	other := f.student(w.counselor)
	otherSubject := f.subject(other, "physics")
	// plan belongs to w.student but the row claims it belongs to `other`
	err := f.exec(`INSERT INTO tasks (plan_id, student_id, subject_id, title, task_type, target_value, unit)
	               VALUES ($1, $2, $3, 't', 'study', 10, 'page')`, w.plan, other, otherSubject)
	requireViolation(t, err, fkViolation, "tasks_plan_id_student_id_fkey")
}

func TestTasks_UsedSubjectCannotBeDeleted(t *testing.T) {
	f := newFx(t)
	w := f.world()
	f.task(w.plan, w.student, w.subject, "study", "page")
	err := f.exec(`DELETE FROM subjects WHERE id = $1`, w.subject)
	requireViolation(t, err, fkViolation, "tasks_subject_id_student_id_fkey")
}

func TestDailyReports_OnePerPlanPerDate(t *testing.T) {
	f := newFx(t)
	w := f.world()
	f.report(w.plan, w.student, "2026-01-02")
	f.report(w.plan, w.student, "2026-01-03") // control: another date is fine

	other := f.student(w.counselor)
	otherPlan := f.plan(other, "2026-01-01", "2026-01-14", "active")
	f.report(otherPlan, other, "2026-01-02") // control: same date in another plan is fine

	err := f.exec(`INSERT INTO daily_reports (plan_id, student_id, report_date) VALUES ($1, $2, $3)`,
		w.plan, w.student, day("2026-01-02"))
	requireViolation(t, err, uniqueViolation, "daily_reports_plan_id_report_date_key")
}

func TestDailyReports_PlanMustBelongToTheStatedStudent(t *testing.T) {
	f := newFx(t)
	w := f.world()
	other := f.student(w.counselor)
	err := f.exec(`INSERT INTO daily_reports (plan_id, student_id, report_date) VALUES ($1, $2, $3)`,
		w.plan, other, day("2026-01-02"))
	requireViolation(t, err, fkViolation, "daily_reports_plan_id_student_id_fkey")
}

func TestTaskProgress_OneRowPerTaskPerReport(t *testing.T) {
	f := newFx(t)
	w := f.world()
	task := f.task(w.plan, w.student, w.subject, "test", "question")
	r1 := f.report(w.plan, w.student, "2026-01-02")
	r2 := f.report(w.plan, w.student, "2026-01-03")
	f.testProgress(task, w.plan, r1)
	f.testProgress(task, w.plan, r2) // control: same task on another day is fine

	// Re-submitting the same day must not be able to double-count the tests (spec §5-1).
	err := f.exec(`INSERT INTO task_progress (plan_id, task_id, daily_report_id, correct_count, wrong_count, blank_count)
	               VALUES ($1, $2, $3, 1, 1, 1)`, w.plan, task, r1)
	requireViolation(t, err, uniqueViolation, "task_progress_task_id_daily_report_id_key")
}

func TestTaskProgress_ShapeRules(t *testing.T) {
	f := newFx(t)
	w := f.world()
	study := f.task(w.plan, w.student, w.subject, "study", "page")
	test := f.task(w.plan, w.student, w.subject, "test", "question")
	r := f.report(w.plan, w.student, "2026-01-02")
	insert := `INSERT INTO task_progress (plan_id, task_id, daily_report_id, amount, correct_count, wrong_count, blank_count)
	           VALUES ($1, $2, $3, $4, $5, $6, $7)`

	cases := []struct {
		name       string
		task       int64
		args       []any // amount, correct, wrong, blank
		constraint string
	}{
		{"study progress with test counters too", study, []any{1, 1, 1, 1}, "chk_progress_shape"},
		{"study progress with no amount at all", study, []any{nil, nil, nil, nil}, "chk_progress_shape"},
		{"test progress with only some counters", test, []any{nil, 5, nil, nil}, "chk_progress_shape"},
		{"negative amount", study, []any{-1, nil, nil, nil}, "chk_progress_nonneg"},
		{"negative wrong_count", test, []any{nil, 1, -1, 0}, "chk_progress_nonneg"},
		{"negative blank_count", test, []any{nil, 1, 0, -1}, "chk_progress_nonneg"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]any{w.plan, tc.task, r}, tc.args...)
			requireViolation(t, f.exec(insert, args...), checkViolation, tc.constraint)
		})
	}

	// controls: both valid shapes are accepted, zero is a legal amount
	f.must(insert, w.plan, study, r, 0, nil, nil, nil)
	f.must(insert, w.plan, test, r, nil, 0, 0, 0)
}

func TestTaskProgress_TaskAndReportMustBelongToTheSamePlan(t *testing.T) {
	f := newFx(t)
	w := f.world()
	planB := f.plan(w.student, "2025-12-01", "2025-12-14", "completed")
	taskA := f.task(w.plan, w.student, w.subject, "study", "page")
	reportB := f.report(planB, w.student, "2025-12-02")

	// progress claims plan A, but the report is plan B's
	err := f.exec(`INSERT INTO task_progress (plan_id, task_id, daily_report_id, amount) VALUES ($1, $2, $3, 1)`,
		w.plan, taskA, reportB)
	requireViolation(t, err, fkViolation, "task_progress_daily_report_id_plan_id_fkey")

	// progress claims plan B, but the task is plan A's
	err = f.exec(`INSERT INTO task_progress (plan_id, task_id, daily_report_id, amount) VALUES ($1, $2, $3, 1)`,
		planB, taskA, reportB)
	requireViolation(t, err, fkViolation, "task_progress_task_id_plan_id_fkey")
}

func TestCascades_DeletingAPlanRemovesItsWorkRows(t *testing.T) {
	f := newFx(t)
	w := f.world()
	task := f.task(w.plan, w.student, w.subject, "study", "page")
	r := f.report(w.plan, w.student, "2026-01-02")
	f.studyProgress(task, w.plan, r)

	f.must(`DELETE FROM study_plans WHERE id = $1`, w.plan)
	for _, table := range []string{"tasks", "daily_reports", "task_progress"} {
		if n := f.count("SELECT count(*) FROM " + table); n != 0 {
			t.Fatalf("%s rows after plan delete = %d, want 0 (ON DELETE CASCADE)", table, n)
		}
	}
}

func TestCascades_DeletingATaskOrReportRemovesItsProgress(t *testing.T) {
	f := newFx(t)
	w := f.world()
	t1 := f.task(w.plan, w.student, w.subject, "study", "page")
	t2 := f.task(w.plan, w.student, w.subject, "study", "chapter")
	r1 := f.report(w.plan, w.student, "2026-01-02")
	r2 := f.report(w.plan, w.student, "2026-01-03")
	f.studyProgress(t1, w.plan, r1)
	f.studyProgress(t2, w.plan, r2)

	f.must(`DELETE FROM tasks WHERE id = $1`, t1)
	f.must(`DELETE FROM daily_reports WHERE id = $1`, r2)
	if n := f.count(`SELECT count(*) FROM task_progress`); n != 0 {
		t.Fatalf("progress rows left = %d, want 0", n)
	}
}

func TestUpdatedAt_WorkTables(t *testing.T) {
	f := newFx(t)
	w := f.world()
	task := f.task(w.plan, w.student, w.subject, "study", "page")
	r := f.report(w.plan, w.student, "2026-01-02")
	p := f.studyProgress(task, w.plan, r)
	f.requireUpdatedAtTouched("tasks", task, "title = title || '!'")
	f.requireUpdatedAtTouched("daily_reports", r, "note = 'edited'")
	f.requireUpdatedAtTouched("task_progress", p, "amount = amount + 1")
}
```

- [ ] **Step 3: Run the tests to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/store/... -count=1 -run 'TestTasks|TestDailyReports|TestTaskProgress|TestCascades|TestUpdatedAt_WorkTables' -v`
Expected: FAIL with `relation "tasks" does not exist` (or `daily_reports`).

- [ ] **Step 4: Write the migration**

`backend/db/migrations/00004_create_tasks_reports_progress.sql`:

```sql
-- +goose Up
CREATE TABLE tasks (
  id           bigserial     PRIMARY KEY,
  plan_id      bigint        NOT NULL,
  student_id   bigint        NOT NULL,  -- denormalised on purpose (spec §5-2): lets composite FKs tie plan and subject to one student
  subject_id   bigint        NOT NULL,
  title        text          NOT NULL,
  task_type    text          NOT NULL,
  target_value numeric(10,2) NOT NULL,
  unit         text          NOT NULL,
  weight       int           NOT NULL DEFAULT 1,
  source       text          NOT NULL DEFAULT 'counselor',
  created_at   timestamptz   NOT NULL DEFAULT now(),
  updated_at   timestamptz   NOT NULL DEFAULT now(),
  CONSTRAINT tasks_plan_id_student_id_fkey
    FOREIGN KEY (plan_id, student_id) REFERENCES study_plans (id, student_id) ON DELETE CASCADE,
  CONSTRAINT tasks_subject_id_student_id_fkey
    FOREIGN KEY (subject_id, student_id) REFERENCES subjects (id, student_id),
  CONSTRAINT tasks_task_type_check CHECK (task_type IN ('study', 'test')),
  CONSTRAINT tasks_target_value_check CHECK (target_value > 0),
  CONSTRAINT tasks_unit_check CHECK (unit IN ('question', 'page', 'session', 'chapter', 'item')),
  CONSTRAINT tasks_weight_check CHECK (weight > 0),
  CONSTRAINT tasks_source_check CHECK (source IN ('counselor', 'ai')),
  CONSTRAINT chk_unit_matches_type CHECK (
    (task_type = 'test'  AND unit  = 'question') OR
    (task_type = 'study' AND unit <> 'question')
  ),
  CONSTRAINT tasks_id_plan_id_key UNIQUE (id, plan_id)
);
CREATE INDEX tasks_plan_id_idx ON tasks (plan_id);
CREATE INDEX tasks_subject_id_idx ON tasks (subject_id);
CREATE TRIGGER tasks_set_updated_at BEFORE UPDATE ON tasks
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE daily_reports (
  id          bigserial   PRIMARY KEY,
  plan_id     bigint      NOT NULL,
  student_id  bigint      NOT NULL,
  report_date date        NOT NULL,  -- Asia/Tehran calendar day, computed by the server (spec §3-1)
  note        text,
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT daily_reports_plan_id_student_id_fkey
    FOREIGN KEY (plan_id, student_id) REFERENCES study_plans (id, student_id) ON DELETE CASCADE,
  CONSTRAINT daily_reports_plan_id_report_date_key UNIQUE (plan_id, report_date),
  CONSTRAINT daily_reports_id_plan_id_key UNIQUE (id, plan_id)
);
-- "report_date lies inside the plan's range" cannot be a CHECK (it reads another table);
-- it is enforced by the Phase 5 upsert query, as spec §5-1 states.
CREATE TRIGGER daily_reports_set_updated_at BEFORE UPDATE ON daily_reports
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE task_progress (
  id              bigserial     PRIMARY KEY,
  plan_id         bigint        NOT NULL,
  task_id         bigint        NOT NULL,
  daily_report_id bigint        NOT NULL,
  amount          numeric(10,2),  -- study tasks only: that day's amount
  correct_count   int,            -- test tasks only
  wrong_count     int,
  blank_count     int,
  created_at      timestamptz   NOT NULL DEFAULT now(),
  updated_at      timestamptz   NOT NULL DEFAULT now(),
  -- Both FKs go through plan_id, so task and report always belong to the same plan.
  CONSTRAINT task_progress_task_id_plan_id_fkey
    FOREIGN KEY (task_id, plan_id) REFERENCES tasks (id, plan_id) ON DELETE CASCADE,
  CONSTRAINT task_progress_daily_report_id_plan_id_fkey
    FOREIGN KEY (daily_report_id, plan_id) REFERENCES daily_reports (id, plan_id) ON DELETE CASCADE,
  -- Without this, re-submitting a day would count that day's tests twice.
  CONSTRAINT task_progress_task_id_daily_report_id_key UNIQUE (task_id, daily_report_id),
  CONSTRAINT chk_progress_shape CHECK (
    (amount IS NOT NULL AND correct_count IS NULL AND wrong_count IS NULL AND blank_count IS NULL)
    OR
    (amount IS NULL AND correct_count IS NOT NULL AND wrong_count IS NOT NULL AND blank_count IS NOT NULL)
  ),
  CONSTRAINT chk_progress_nonneg CHECK (
    coalesce(amount, 0)      >= 0 AND coalesce(correct_count, 0) >= 0 AND
    coalesce(wrong_count, 0) >= 0 AND coalesce(blank_count, 0)   >= 0
  )
);
CREATE INDEX task_progress_daily_report_id_idx ON task_progress (daily_report_id);
CREATE TRIGGER task_progress_set_updated_at BEFORE UPDATE ON task_progress
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE task_progress;
DROP TABLE daily_reports;
DROP TABLE tasks;
```

- [ ] **Step 5: Run the tests to verify they pass**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/store/... -count=1 -v`
Expected: all tests from Tasks 1-3 PASS. If `TestTaskProgress_ShapeRules` reports a different constraint than expected for a case, do not change the schema: Postgres checks CHECK constraints in name order, so first confirm the case only violates the intended rule.

- [ ] **Step 6: Regenerate sqlc output**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps backend go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.27.0 generate`
Expected: `models.go` gains `Task`, `DailyReport`, `TaskProgress` (numeric columns as `pgtype.Numeric`, nullable ints as `pgtype.Int4`); a second run changes nothing.

- [ ] **Step 7: Commit**

```bash
git add backend/db/migrations/00004_create_tasks_reports_progress.sql backend/internal/store
git commit -m "feat(db): add tasks, daily_reports and task_progress with composite-key integrity"
```

---

### Task 4: plan_analyses + plan_subject_analyses + ai_generations migration with tests

**Files:**
- Create: `backend/internal/store/analysis_schema_test.go`
- Create: `backend/db/migrations/00005_create_analyses_and_ai_generations.sql`
- Modify (regenerated): `backend/internal/store/models.go`

- [ ] **Step 1: Write the failing tests**

`backend/internal/store/analysis_schema_test.go`:

```go
package store_test

import "testing"

func (f *fx) analysis(planID int64) {
	f.t.Helper()
	f.must(`INSERT INTO plan_analyses (plan_id, overall_completion_pct, adherence_pct, reported_days, plan_days)
	        VALUES ($1, 86.67, 100.00, 3, 3)`, planID)
}

func TestPlanAnalyses_OnePerPlanWithSafeDefaults(t *testing.T) {
	f := newFx(t)
	w := f.world()
	f.analysis(w.plan)
	if n := f.count(`SELECT count(*) FROM plan_analyses
	                 WHERE plan_id = $1 AND ai_status = 'pending' AND regenerated_count = 0`, w.plan); n != 1 {
		t.Fatalf("plan_analyses defaults must be ai_status='pending', regenerated_count=0")
	}
	err := f.exec(`INSERT INTO plan_analyses (plan_id, overall_completion_pct, adherence_pct, reported_days, plan_days)
	               VALUES ($1, 50, 50, 1, 2)`, w.plan)
	requireViolation(t, err, uniqueViolation, "plan_analyses_pkey")
}

func TestPlanAnalyses_RequirePlanAndStatusMustBeKnown(t *testing.T) {
	f := newFx(t)
	w := f.world()
	err := f.exec(`INSERT INTO plan_analyses (plan_id, overall_completion_pct, adherence_pct, reported_days, plan_days)
	               VALUES (999999, 50, 50, 1, 2)`)
	requireViolation(t, err, fkViolation, "plan_analyses_plan_id_fkey")

	err = f.exec(`INSERT INTO plan_analyses (plan_id, overall_completion_pct, adherence_pct, reported_days, plan_days, ai_status)
	              VALUES ($1, 50, 50, 1, 2, 'weird')`, w.plan)
	requireViolation(t, err, checkViolation, "plan_analyses_ai_status_check")
}

func TestPlanAnalyses_NumbersAreRequired(t *testing.T) {
	f := newFx(t)
	w := f.world()
	err := f.exec(`INSERT INTO plan_analyses (plan_id, overall_completion_pct, adherence_pct, reported_days, plan_days)
	               VALUES ($1, NULL, 50, 1, 2)`, w.plan)
	requireNotNull(t, err, "overall_completion_pct")
}

func TestPlanSubjectAnalyses_RulesAndNullVersusZero(t *testing.T) {
	f := newFx(t)
	w := f.world()
	other := f.subject(w.student, "physics")
	f.analysis(w.plan)

	insert := `INSERT INTO plan_subject_analyses (plan_id, subject_id, completion_pct, score_pct, attempted_total, trend, priority)
	           VALUES ($1, $2, 80, $3::numeric, 0, $4, $5)`

	// controls: NULL score (no tests taken) and a negative score are both legal and are preserved as-is (spec §6-2)
	f.must(insert, w.plan, w.subject, nil, "baseline", "medium")
	f.must(insert, w.plan, other, "-33.33", "insufficient_data", "high")
	if n := f.count(`SELECT count(*) FROM plan_subject_analyses WHERE score_pct IS NULL`); n != 1 {
		t.Fatalf("NULL score_pct must stay NULL, not 0")
	}
	if n := f.count(`SELECT count(*) FROM plan_subject_analyses WHERE score_pct < 0`); n != 1 {
		t.Fatalf("negative score_pct must be stored unclamped")
	}

	err := f.exec(insert, w.plan, w.subject, "10", "stable", "low")
	requireViolation(t, err, uniqueViolation, "plan_subject_analyses_pkey")

	third := f.subject(w.student, "chemistry")
	err = f.exec(insert, w.plan, third, "10", "rising", "low")
	requireViolation(t, err, checkViolation, "plan_subject_analyses_trend_check")
	err = f.exec(insert, w.plan, third, "10", "stable", "urgent")
	requireViolation(t, err, checkViolation, "plan_subject_analyses_priority_check")
}

func TestPlanSubjectAnalyses_RequireAnalysisAndSubject(t *testing.T) {
	f := newFx(t)
	w := f.world()
	insert := `INSERT INTO plan_subject_analyses (plan_id, subject_id, completion_pct, attempted_total, trend, priority)
	           VALUES ($1, $2, 80, 0, 'stable', 'low')`
	err := f.exec(insert, w.plan, w.subject) // no plan_analyses row yet
	requireViolation(t, err, fkViolation, "plan_subject_analyses_plan_id_fkey")

	f.analysis(w.plan)
	err = f.exec(insert, w.plan, 999999)
	requireViolation(t, err, fkViolation, "plan_subject_analyses_subject_id_fkey")

	f.must(insert, w.plan, w.subject)
	err = f.exec(`DELETE FROM subjects WHERE id = $1`, w.subject) // history must not lose its subject
	requireViolation(t, err, fkViolation, "plan_subject_analyses_subject_id_fkey")
}

func TestCascades_DeletingAPlanRemovesItsAnalyses(t *testing.T) {
	f := newFx(t)
	w := f.world()
	f.analysis(w.plan)
	f.must(`INSERT INTO plan_subject_analyses (plan_id, subject_id, completion_pct, attempted_total, trend, priority)
	        VALUES ($1, $2, 80, 0, 'stable', 'low')`, w.plan, w.subject)
	f.must(`DELETE FROM study_plans WHERE id = $1`, w.plan)
	for _, table := range []string{"plan_analyses", "plan_subject_analyses"} {
		if n := f.count("SELECT count(*) FROM " + table); n != 0 {
			t.Fatalf("%s rows after plan delete = %d, want 0", table, n)
		}
	}
}

func TestAIGenerations_Rules(t *testing.T) {
	f := newFx(t)
	w := f.world()
	insert := `INSERT INTO ai_generations (plan_id, purpose, model, status) VALUES ($1, $2, $3, $4)`

	f.must(insert, w.plan, "analysis_notes", "gpt-4.1-mini", "ok")
	f.must(insert, nil, "copy_message", "gpt-4.1-mini", "timeout") // plan_id is optional

	err := f.exec(insert, w.plan, "poem", "gpt-4.1-mini", "ok")
	requireViolation(t, err, checkViolation, "ai_generations_purpose_check")
	err = f.exec(insert, w.plan, "next_plan", "gpt-4.1-mini", "maybe")
	requireViolation(t, err, checkViolation, "ai_generations_status_check")
	err = f.exec(insert, w.plan, "next_plan", nil, "ok")
	requireNotNull(t, err, "model")
	err = f.exec(insert, 999999, "next_plan", "gpt-4.1-mini", "ok")
	requireViolation(t, err, fkViolation, "ai_generations_plan_id_fkey")
}

func TestAIGenerations_SurvivePlanDeletionWithNullPlan(t *testing.T) {
	f := newFx(t)
	w := f.world()
	f.must(`INSERT INTO ai_generations (plan_id, purpose, model, status) VALUES ($1, 'next_plan', 'm', 'ok')`, w.plan)
	f.must(`DELETE FROM study_plans WHERE id = $1`, w.plan)
	if n := f.count(`SELECT count(*) FROM ai_generations WHERE plan_id IS NULL`); n != 1 {
		t.Fatalf("cost-tracking rows must survive plan deletion with plan_id = NULL (ON DELETE SET NULL)")
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/store/... -count=1 -run 'TestPlanAnalyses|TestPlanSubjectAnalyses|TestCascades_DeletingAPlanRemovesItsAnalyses|TestAIGenerations' -v`
Expected: FAIL with `relation "plan_analyses" does not exist` (or `ai_generations`).

- [ ] **Step 3: Write the migration**

`backend/db/migrations/00005_create_analyses_and_ai_generations.sql`:

```sql
-- +goose Up
CREATE TABLE plan_analyses (
  plan_id                bigint       NOT NULL,
  overall_completion_pct numeric(5,2) NOT NULL,
  adherence_pct          numeric(5,2) NOT NULL,
  reported_days          int          NOT NULL,
  plan_days              int          NOT NULL,
  ai_summary             text,
  ai_status              text         NOT NULL DEFAULT 'pending',
  ai_error               text,
  generated_at           timestamptz  NOT NULL DEFAULT now(),
  regenerated_count      int          NOT NULL DEFAULT 0,
  CONSTRAINT plan_analyses_pkey PRIMARY KEY (plan_id),
  CONSTRAINT plan_analyses_plan_id_fkey FOREIGN KEY (plan_id) REFERENCES study_plans (id) ON DELETE CASCADE,
  CONSTRAINT plan_analyses_ai_status_check CHECK (ai_status IN ('pending', 'ok', 'failed', 'skipped'))
);

-- Real table (not JSON) so cross-plan trend comparison is a plain JOIN (spec §5-2).
CREATE TABLE plan_subject_analyses (
  plan_id         bigint       NOT NULL,
  subject_id      bigint       NOT NULL,
  completion_pct  numeric(5,2) NOT NULL,
  score_pct       numeric(6,2),  -- NULL = no test taken; may be negative (never clamped)
  attempted_total int          NOT NULL DEFAULT 0,
  trend           text         NOT NULL,
  priority        text         NOT NULL,
  ai_notes        text,
  CONSTRAINT plan_subject_analyses_pkey PRIMARY KEY (plan_id, subject_id),
  CONSTRAINT plan_subject_analyses_plan_id_fkey
    FOREIGN KEY (plan_id) REFERENCES plan_analyses (plan_id) ON DELETE CASCADE,
  CONSTRAINT plan_subject_analyses_subject_id_fkey FOREIGN KEY (subject_id) REFERENCES subjects (id),
  CONSTRAINT plan_subject_analyses_trend_check
    CHECK (trend IN ('improving', 'declining', 'stable', 'baseline', 'insufficient_data')),
  CONSTRAINT plan_subject_analyses_priority_check CHECK (priority IN ('high', 'medium', 'low'))
);
CREATE INDEX plan_subject_analyses_subject_id_idx ON plan_subject_analyses (subject_id);

-- LLM usage tracking (cost + debugging); rows outlive their plan.
CREATE TABLE ai_generations (
  id                bigserial   PRIMARY KEY,
  plan_id           bigint,
  purpose           text        NOT NULL,
  model             text        NOT NULL,
  prompt_tokens     int,
  completion_tokens int,
  status            text        NOT NULL,
  error             text,
  created_at        timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT ai_generations_plan_id_fkey FOREIGN KEY (plan_id) REFERENCES study_plans (id) ON DELETE SET NULL,
  CONSTRAINT ai_generations_purpose_check CHECK (purpose IN ('analysis_notes', 'next_plan', 'copy_message')),
  CONSTRAINT ai_generations_status_check CHECK (status IN ('ok', 'failed', 'timeout'))
);
CREATE INDEX ai_generations_plan_id_idx ON ai_generations (plan_id);

-- +goose Down
DROP TABLE ai_generations;
DROP TABLE plan_subject_analyses;
DROP TABLE plan_analyses;
```

- [ ] **Step 4: Run the tests to verify they pass**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/store/... -count=1 -v`
Expected: all tests from Tasks 1-4 PASS.

- [ ] **Step 5: Regenerate sqlc output**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps backend go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.27.0 generate`
Expected: `models.go` gains `PlanAnalysis`, `PlanSubjectAnalysis`, `AiGeneration`; a second run changes nothing.

- [ ] **Step 6: Commit**

```bash
git add backend/db/migrations/00005_create_analyses_and_ai_generations.sql backend/internal/store
git commit -m "feat(db): add plan analysis and ai_generations tables with integrity tests"
```

---

### Task 5: cross-table integrity triggers (progress shape vs task type, task_type lock) with tests

**Files:**
- Create: `backend/internal/store/integrity_triggers_test.go`
- Create: `backend/db/migrations/00006_add_cross_table_integrity_triggers.sql`
- Modify (regenerated, expected no change): `backend/internal/store/models.go`

- [ ] **Step 1: Write the failing trigger tests**

`backend/internal/store/integrity_triggers_test.go`:

```go
package store_test

import "testing"

func TestTaskProgress_ShapeMustMatchTaskType(t *testing.T) {
	f := newFx(t)
	w := f.world()
	study := f.task(w.plan, w.student, w.subject, "study", "chapter")
	test := f.task(w.plan, w.student, w.subject, "test", "question")
	r1 := f.report(w.plan, w.student, "2026-01-02")
	r2 := f.report(w.plan, w.student, "2026-01-03")

	// controls: matching shapes are accepted
	f.studyProgress(study, w.plan, r1)
	f.testProgress(test, w.plan, r1)

	// a test-shaped row on a study task
	err := f.exec(`INSERT INTO task_progress (plan_id, task_id, daily_report_id, correct_count, wrong_count, blank_count)
	               VALUES ($1, $2, $3, 5, 2, 1)`, w.plan, study, r2)
	requireViolation(t, err, checkViolation, "task_progress_matches_task_type")

	// a study-shaped row on a test task
	err = f.exec(`INSERT INTO task_progress (plan_id, task_id, daily_report_id, amount)
	              VALUES ($1, $2, $3, 3)`, w.plan, test, r2)
	requireViolation(t, err, checkViolation, "task_progress_matches_task_type")

	// the UPDATE path is guarded too: flip an existing study row into a test-shaped one
	err = f.exec(`UPDATE task_progress SET amount = NULL, correct_count = 1, wrong_count = 0, blank_count = 0
	              WHERE task_id = $1`, study)
	requireViolation(t, err, checkViolation, "task_progress_matches_task_type")
}

func TestTasks_TypeCannotChangeOnceProgressExists(t *testing.T) {
	f := newFx(t)
	w := f.world()
	withProgress := f.task(w.plan, w.student, w.subject, "test", "question")
	f.testProgress(withProgress, w.plan, f.report(w.plan, w.student, "2026-01-02"))

	err := f.exec(`UPDATE tasks SET task_type = 'study', unit = 'page' WHERE id = $1`, withProgress)
	requireViolation(t, err, checkViolation, "tasks_task_type_locked")

	// control: before any progress exists the type may still be corrected
	free := f.task(w.plan, w.student, w.subject, "test", "question")
	f.must(`UPDATE tasks SET task_type = 'study', unit = 'page' WHERE id = $1`, free)

	// control: other edits on a task with progress are allowed
	f.must(`UPDATE tasks SET title = 'renamed', weight = 3 WHERE id = $1`, withProgress)
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/store/... -count=1 -run 'TestTaskProgress_ShapeMustMatchTaskType|TestTasks_TypeCannotChange' -v`
Expected: FAIL with `expected SQLSTATE 23514 on constraint "task_progress_matches_task_type", but the statement succeeded` (and the same for `tasks_task_type_locked`).

- [ ] **Step 3: Write the migration**

`backend/db/migrations/00006_add_cross_table_integrity_triggers.sql`:

```sql
-- +goose Up

-- chk_progress_shape cannot see tasks.task_type, so a study task could receive test-shaped
-- progress (or vice versa). Rows with an invalid shape are left to chk_progress_shape.
-- FOR SHARE keeps a concurrent task_type change from slipping between this check and the insert.
-- +goose StatementBegin
CREATE FUNCTION enforce_progress_matches_task_type() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
  t_type         text;
  is_study_shape boolean := NEW.amount IS NOT NULL;
  is_test_shape  boolean := NEW.correct_count IS NOT NULL
                        AND NEW.wrong_count   IS NOT NULL
                        AND NEW.blank_count   IS NOT NULL;
BEGIN
  IF is_study_shape = is_test_shape THEN
    RETURN NEW;
  END IF;
  SELECT task_type INTO t_type FROM tasks WHERE id = NEW.task_id FOR SHARE;
  IF t_type IS NULL THEN
    RETURN NEW; -- missing task: the foreign key reports it
  END IF;
  IF (t_type = 'study') <> is_study_shape THEN
    RAISE EXCEPTION 'task_progress row shape does not match task % of type %', NEW.task_id, t_type
      USING ERRCODE = 'check_violation', CONSTRAINT = 'task_progress_matches_task_type';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER task_progress_matches_task_type BEFORE INSERT OR UPDATE ON task_progress
  FOR EACH ROW EXECUTE FUNCTION enforce_progress_matches_task_type();

-- Without this lock the trigger above could be bypassed by changing task_type afterwards.
-- +goose StatementBegin
CREATE FUNCTION guard_task_type_after_progress() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.task_type IS DISTINCT FROM OLD.task_type
     AND EXISTS (SELECT 1 FROM task_progress WHERE task_id = OLD.id) THEN
    RAISE EXCEPTION 'task % already has progress; task_type cannot change', OLD.id
      USING ERRCODE = 'check_violation', CONSTRAINT = 'tasks_task_type_locked';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER tasks_task_type_locked BEFORE UPDATE OF task_type ON tasks
  FOR EACH ROW EXECUTE FUNCTION guard_task_type_after_progress();

-- +goose Down
DROP TRIGGER tasks_task_type_locked ON tasks;
DROP FUNCTION guard_task_type_after_progress();
DROP TRIGGER task_progress_matches_task_type ON task_progress;
DROP FUNCTION enforce_progress_matches_task_type();
```

- [ ] **Step 4: Run the whole store suite to verify everything passes**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/store/... -count=1 -v`
Expected: all tests from Tasks 1-5 PASS, including the earlier shape tests in `TestTaskProgress_ShapeRules` (the trigger deliberately ignores rows with an invalid shape so those still reach `chk_progress_shape`).

- [ ] **Step 5: Regenerate sqlc output**

Run: `docker compose -f docker-compose.dev.yml run --rm --no-deps backend go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.27.0 generate`
Expected: `git status --short backend/internal/store` shows no change from the functions/triggers (they add no tables). If sqlc errors on `CREATE FUNCTION`/`CREATE TRIGGER`, report BLOCKED with the error.

- [ ] **Step 6: Commit**

```bash
git add backend/db/migrations/00006_add_cross_table_integrity_triggers.sql backend/internal/store
git commit -m "feat(db): enforce progress shape vs task type and lock task_type via triggers"
```

---

### Task 6: migration round-trip + schema inventory tests, README note and full-suite verification

**Files:**
- Create: `backend/internal/database/migrations_test.go`
- Modify: `README.md` (after the sentence "Commit the regenerated `backend/internal/store/`; CI fails if it is stale.")

- [ ] **Step 1: Write the inventory and round-trip tests**

`backend/internal/database/migrations_test.go`:

```go
package database_test

import (
	"context"
	"database/sql"
	"io/fs"
	"slices"
	"sort"
	"testing"

	"github.com/pressly/goose/v3"

	dbassets "konkoor/db"
	"konkoor/internal/database"
	"konkoor/internal/testdb"
)

var wantTables = []string{
	"ai_generations",
	"counselor_sessions",
	"counselors",
	"daily_reports",
	"plan_analyses",
	"plan_subject_analyses",
	"student_sessions",
	"students",
	"study_plans",
	"subjects",
	"task_progress",
	"tasks",
}

var wantFunctions = []string{
	"enforce_progress_matches_task_type",
	"guard_task_type_after_progress",
	"set_updated_at",
}

func publicTables(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.QueryContext(context.Background(),
		`SELECT table_name FROM information_schema.tables
		 WHERE table_schema = 'public' AND table_type = 'BASE TABLE' AND table_name <> 'goose_db_version'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		names = append(names, n)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	sort.Strings(names)
	return names
}

func ourFunctions(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.QueryContext(context.Background(),
		`SELECT p.proname FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
		 WHERE n.nspname = 'public'
		   AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.objid = p.oid AND d.deptype = 'e')`) // skip btree_gist's own functions
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		names = append(names, n)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	sort.Strings(names)
	return names
}

func TestMigrate_CreatesExactlyTheSpecTables(t *testing.T) {
	ctx := context.Background()
	dbURL := testdb.NewEmpty(t)
	if err := database.Migrate(ctx, dbURL); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if got := publicTables(t, db); !slices.Equal(got, wantTables) {
		t.Fatalf("tables = %v, want %v", got, wantTables)
	}
	if got := ourFunctions(t, db); !slices.Equal(got, wantFunctions) {
		t.Fatalf("functions = %v, want %v", got, wantFunctions)
	}
}

func TestMigrations_DownThenUpRoundTrip(t *testing.T) {
	ctx := context.Background()
	dbURL := testdb.NewEmpty(t)
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	migrations, err := fs.Sub(dbassets.Migrations, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("up: %v", err)
	}
	if got := publicTables(t, db); !slices.Equal(got, wantTables) {
		t.Fatalf("after up tables = %v", got)
	}

	// roll back everything after the Phase 1 baseline (version 1)
	if _, err := provider.DownTo(ctx, 1); err != nil {
		t.Fatalf("down to 1: %v", err)
	}
	if got := publicTables(t, db); len(got) != 0 {
		t.Fatalf("tables left after down = %v", got)
	}
	if got := ourFunctions(t, db); len(got) != 0 {
		t.Fatalf("functions left after down = %v", got)
	}

	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("second up: %v", err)
	}
	if got := publicTables(t, db); !slices.Equal(got, wantTables) {
		t.Fatalf("after second up tables = %v", got)
	}
}
```

- [ ] **Step 2: Run the new tests**

Run: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/database/... -count=1 -v`
Expected: PASS, including the Phase 1 database tests. If `TestMigrations_DownThenUpRoundTrip` fails inside a Down block, fix that migration's Down section (drop order is the reverse of creation: dependents first); do not change tests.

- [ ] **Step 3: Document the workflow in the README**

In `README.md`, directly after the line `Commit the regenerated \`backend/internal/store/\`; CI fails if it is stale.`, add:

```markdown

### Schema and integrity tests

The full data model (spec §5-1) lives in `backend/db/migrations/00002`..`00006`. Every integrity rule has a test in `backend/internal/store/*_schema_test.go` and `integrity_triggers_test.go` that deliberately violates it and asserts the PostgreSQL SQLSTATE and constraint name, so constraint names are part of the contract: if you rename one, update its test. `backend/internal/database/migrations_test.go` checks the exact table list and that every migration rolls back and re-applies cleanly. Add a violation test next to any new constraint you introduce.
```

- [ ] **Step 4: Full verification (format, vet, race tests, sqlc freshness)**

Run each and check:
1. `docker compose -f docker-compose.dev.yml run --rm --no-deps backend gofmt -l .` — Expected: no output.
2. `docker compose -f docker-compose.dev.yml run --rm backend go vet ./...` — Expected: no output, exit 0.
3. `docker compose -f docker-compose.dev.yml run --rm backend go test ./... -race -count=1` — Expected: every package `ok`.
4. `docker compose -f docker-compose.dev.yml run --rm --no-deps backend go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.27.0 generate` then `git status --short backend/internal/store` — Expected: no output (generated code is current; this mirrors the CI check).
5. `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm test` — Expected: still passes (nothing in `frontend/` changed).

- [ ] **Step 5: Manual start-up check**

Run: `docker compose -f docker-compose.dev.yml down -v` then `docker compose -f docker-compose.dev.yml up --build -d backend` and `docker compose -f docker-compose.dev.yml logs backend`
Expected: logs show the backend starting without migration errors; `docker compose -f docker-compose.dev.yml exec postgres psql -U app -d konkoor -c '\dt'` lists the 12 tables plus `goose_db_version`. Then `docker compose -f docker-compose.dev.yml down` (keep `-v` out unless a clean slate is wanted).

- [ ] **Step 6: Commit**

```bash
git add backend/internal/database/migrations_test.go README.md
git commit -m "test(db): verify schema inventory and migration round trip; document integrity tests"
```

---

## Self-review

**Spec coverage (§5-1 and Appendix B data-model rows):** counselors/sessions/students/subjects (Task 1); `study_plans` CHECKs, `uq_one_active_plan`, `uq_one_draft_plan`, `no_plan_overlap` (Task 2); `tasks` composite FKs, `chk_unit_matches_type`, `target_value`/`weight` rules, `daily_reports` unique + composite FK, `task_progress` composite FKs, `UNIQUE(task_id, daily_report_id)`, `chk_progress_shape`, `chk_progress_nonneg`, all cascades (Task 3); `plan_analyses` PK, `plan_subject_analyses`, `ai_generations`, `ON DELETE SET NULL`, NULL-vs-0 and negative `score_pct` preserved (Task 4); `updated_at` on every table that has it (Tasks 1-3 tests); cross-table trigger gaps (Task 5); migrations reversible and inventory exact (Task 6); `sqlc` output committed each task (CI parity). Items intentionally deferred are listed under "Decisions made in this plan".

**Placeholder scan:** the only placeholder is `planning_baseline=d6d8db87dbcf295760b312100cea38a4fc91d1e8` in the header line, replaced when the plan is committed.

**Name consistency:** fixture helpers (`newFx`, `exec`, `must`, `scan`, `insertID`, `count`, `day`, `counselor`, `student`, `subject`, `tryPlan`, `plan`, `world`, `task`, `report`, `studyProgress`, `testProgress`, `requireViolation`, `requireCode`, `requireNotNull`, `requireUpdatedAtTouched`) are each defined in Task 1-3 before first use in later tasks; `analysis` is defined in `analysis_schema_test.go` (same package, only used there). Constraint names used by tests match the migrations: `counselors_email_key`, `counselor_sessions_counselor_id_fkey`, `counselor_sessions_pkey`, `students_access_token_key`, `students_counselor_id_fkey`, `student_sessions_student_id_fkey`, `subjects_student_id_name_key`, `subjects_baseline_level_check`, `subjects_student_id_fkey`, `chk_plan_dates`, `study_plans_status_check`, `uq_one_active_plan`, `uq_one_draft_plan`, `no_plan_overlap`, `study_plans_previous_plan_same_student_fkey`, `study_plans_student_id_fkey`, `tasks_*`, `chk_unit_matches_type`, `daily_reports_*`, `task_progress_*`, `chk_progress_shape`, `chk_progress_nonneg`, `plan_analyses_*`, `plan_subject_analyses_*`, `ai_generations_*`, `task_progress_matches_task_type`, `tasks_task_type_locked`.
