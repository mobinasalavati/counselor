package reporting_test

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"konkoor/internal/reporting"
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
	svc  *reporting.Service
	now  *atomic.Pointer[time.Time]
}

// newEnv starts with the clock at 2026-10-08T09:00:00Z, i.e. today is 2026-10-08 in Tehran, and a
// cutoff of 10:00 (12:30 Tehran, so only 2026-10-08 is writable by default).
func newEnv(t *testing.T) *env {
	t.Helper()
	pool := testdb.New(t)
	now := &atomic.Pointer[time.Time]{}
	e := &env{t: t, pool: pool, now: now}
	e.setNow("2026-10-08T09:00:00Z")
	e.svc = reporting.New(pool, reporting.Options{
		Location:   tehran,
		CutoffHour: 10,
		Now:        func() time.Time { return *now.Load() },
	})
	return e
}

func (e *env) setNow(rfc3339 string) {
	e.t.Helper()
	n, err := time.Parse(time.RFC3339, rfc3339)
	if err != nil {
		e.t.Fatal(err)
	}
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

func (e *env) studyTask(planID, studentID, subjectID int64) int64 {
	return e.insertID(`INSERT INTO tasks (plan_id, student_id, subject_id, title, task_type, target_value, unit)
	                   VALUES ($1, $2, $3, 'Read', 'study', 50, 'page') RETURNING id`, planID, studentID, subjectID)
}

func (e *env) testTask(planID, studentID, subjectID int64) int64 {
	return e.insertID(`INSERT INTO tasks (plan_id, student_id, subject_id, title, task_type, target_value, unit)
	                   VALUES ($1, $2, $3, 'Tests', 'test', 100, 'question') RETURNING id`, planID, studentID, subjectID)
}

func (e *env) status(planID int64) string {
	e.t.Helper()
	var s string
	if err := e.pool.QueryRow(ctx, `SELECT status FROM study_plans WHERE id = $1`, planID).Scan(&s); err != nil {
		e.t.Fatal(err)
	}
	return s
}

type fixture struct {
	sid, planID, studyID, testID int64
}

// activePlanWithTasks creates a student with an active plan 2026-10-01..2026-10-31 holding one study task
// and one test task (in that id order).
func (e *env) activePlanWithTasks() fixture {
	sid := e.student(e.counselor())
	subj := e.subject(sid, "Math")
	pid := e.plan(sid, "active", "2026-10-01", "2026-10-31")
	return fixture{sid: sid, planID: pid, studyID: e.studyTask(pid, sid, subj), testID: e.testTask(pid, sid, subj)}
}

// progressCount counts the task_progress rows of every report dated reportDate.
func (e *env) progressCount(reportDate string) int {
	return e.count(`SELECT count(*) FROM task_progress tp JOIN daily_reports r ON r.id = tp.daily_report_id
	                WHERE r.report_date = $1`, day(reportDate))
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
