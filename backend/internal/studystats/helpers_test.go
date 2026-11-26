package studystats_test

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"konkoor/internal/studystats"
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
	svc  *studystats.Service
	now  *atomic.Pointer[time.Time]
}

// newEnv starts with the clock at 2026-11-25T09:00:00Z, i.e. today is Wednesday 2026-11-25 in Tehran.
func newEnv(t *testing.T) *env {
	t.Helper()
	pool := testdb.New(t)
	now := &atomic.Pointer[time.Time]{}
	e := &env{t: t, pool: pool, now: now}
	e.setNow("2026-11-25T09:00:00Z")
	e.svc = studystats.New(pool, studystats.Options{
		Location: tehran,
		Now:      func() time.Time { return *now.Load() },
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
	                           CASE WHEN $4::text IN ('active', 'completed', 'cancelled') THEN now() END,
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

// report inserts a daily report of the plan for date and returns its id.
func (e *env) report(planID, studentID int64, date string) int64 {
	return e.insertID(`INSERT INTO daily_reports (plan_id, student_id, report_date) VALUES ($1, $2, $3) RETURNING id`,
		planID, studentID, day(date))
}

// progress inserts a study-shaped progress row (amount 10) of taskID on reportID. minutes is an int or nil;
// nil writes SQL NULL, the shape of a legacy row recorded before minutes existed.
func (e *env) progress(reportID, taskID int64, minutes any) {
	e.exec(`INSERT INTO task_progress (plan_id, task_id, daily_report_id, amount, minutes)
	        SELECT t.plan_id, t.id, $2, 10, $3::int FROM tasks t WHERE t.id = $1`, taskID, reportID, minutes)
}

// testProgress inserts a test-shaped progress row of taskID on reportID.
func (e *env) testProgress(reportID, taskID int64, correct, wrong, blank int, minutes any) {
	e.exec(`INSERT INTO task_progress (plan_id, task_id, daily_report_id, correct_count, wrong_count, blank_count, minutes)
	        SELECT t.plan_id, t.id, $2, $3, $4, $5, $6::int FROM tasks t WHERE t.id = $1`,
		taskID, reportID, correct, wrong, blank, minutes)
}
