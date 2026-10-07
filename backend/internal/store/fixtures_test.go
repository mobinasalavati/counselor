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
