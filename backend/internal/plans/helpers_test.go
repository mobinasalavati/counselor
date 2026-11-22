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

// tehran is Asia/Tehran as a fixed zone: Iran has had no DST since 2022, so it is UTC+03:30 for the dates
// used here, and the tests do not depend on the container's tzdata.
var tehran = time.FixedZone("Asia/Tehran", 3*3600+30*60)

type env struct {
	t    *testing.T
	pool *pgxpool.Pool
	svc  *plans.Service
	now  *atomic.Pointer[time.Time]
}

// newEnv starts with the clock at 2026-10-08T09:00:00Z, i.e. today is 2026-10-08 in Tehran.
func newEnv(t *testing.T) *env { return newEnvWith(t, nil) }

// newEnvWith is newEnv with a notes writer (nil = no AI notes).
func newEnvWith(t *testing.T, notes plans.NotesWriter) *env {
	t.Helper()
	pool := testdb.New(t)
	now := &atomic.Pointer[time.Time]{}
	e := &env{t: t, pool: pool, now: now}
	e.setToday("2026-10-08")
	e.svc = plans.New(pool, plans.Options{Location: tehran, Now: func() time.Time { return *now.Load() }, Notes: notes})
	return e
}

// setToday moves the service clock to 09:00 UTC (12:30 in Tehran) of the given date.
func (e *env) setToday(date string) {
	n := day(date).Add(9 * time.Hour)
	e.now.Store(&n)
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

// waitForLockWaiter polls pg_stat_activity until a backend of this (per-test) database is blocked on a
// heavyweight lock, i.e. a statement is queued behind a transaction the test holds open. It replaces fixed
// sleeps: seeing the waiter is the proof that the operation is blocked, not merely slow.
func (e *env) waitForLockWaiter() {
	e.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if e.count(`SELECT count(*) FROM pg_stat_activity
		            WHERE datname = current_database() AND wait_event_type = 'Lock'`) > 0 {
			return
		}
		if time.Now().After(deadline) {
			e.t.Fatal("no backend started waiting for a lock within 5s")
		}
		time.Sleep(10 * time.Millisecond)
	}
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
