package analytics_test

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"konkoor/internal/analytics"
	"konkoor/internal/domain"
	"konkoor/internal/store"
	"konkoor/internal/testdb"
)

var (
	ctx = context.Background()
	seq atomic.Int64 // keeps emails and access tokens unique inside one test
)

func ptr[T any](v T) *T { return &v }

func day(s string) time.Time {
	d, ok := domain.ParseDate(s)
	if !ok {
		panic("bad date " + s)
	}
	return d
}

type env struct {
	t    *testing.T
	pool *pgxpool.Pool
	q    *store.Queries
}

func newEnv(t *testing.T) *env {
	t.Helper()
	pool := testdb.New(t)
	return &env{t: t, pool: pool, q: store.New(pool)}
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

func (e *env) subject(studentID int64, name, baseline string) int64 {
	return e.insertID(`INSERT INTO subjects (student_id, name, baseline_level) VALUES ($1, $2, $3) RETURNING id`,
		studentID, name, baseline)
}

// plan inserts a plan whose activated_at/completed_at agree with its status, like the service would.
func (e *env) plan(studentID int64, status, start, end string) int64 {
	return e.insertID(`INSERT INTO study_plans (student_id, start_date, end_date, status, activated_at, completed_at)
	                   VALUES ($1, $2, $3, $4::text,
	                           CASE WHEN $4::text IN ('active', 'completed') THEN now() END,
	                           CASE WHEN $4::text = 'completed' THEN now() END) RETURNING id`,
		studentID, day(start), day(end), status)
}

func (e *env) studyTask(planID, studentID, subjectID int64, target float64, weight int) int64 {
	return e.insertID(`INSERT INTO tasks (plan_id, student_id, subject_id, title, task_type, target_value, unit, weight)
	                   VALUES ($1, $2, $3, 'Read', 'study', $4, 'page', $5) RETURNING id`,
		planID, studentID, subjectID, target, weight)
}

func (e *env) testTask(planID, studentID, subjectID int64, target float64, weight int) int64 {
	return e.insertID(`INSERT INTO tasks (plan_id, student_id, subject_id, title, task_type, target_value, unit, weight)
	                   VALUES ($1, $2, $3, 'Tests', 'test', $4, 'question', $5) RETURNING id`,
		planID, studentID, subjectID, target, weight)
}

// report returns the id of the plan's report of that date, creating it when it does not exist yet.
func (e *env) report(planID, studentID int64, date string) int64 {
	return e.insertID(`INSERT INTO daily_reports (plan_id, student_id, report_date) VALUES ($1, $2, $3)
	                   ON CONFLICT (plan_id, report_date) DO UPDATE SET note = daily_reports.note RETURNING id`,
		planID, studentID, day(date))
}

func (e *env) progressStudy(reportID, planID, taskID int64, amount float64) {
	e.exec(`INSERT INTO task_progress (plan_id, task_id, daily_report_id, amount) VALUES ($1, $2, $3, $4)`,
		planID, taskID, reportID, amount)
}

func (e *env) progressTest(reportID, planID, taskID int64, correct, wrong, blank int) {
	e.exec(`INSERT INTO task_progress (plan_id, task_id, daily_report_id, correct_count, wrong_count, blank_count)
	        VALUES ($1, $2, $3, $4, $5, $6)`, planID, taskID, reportID, correct, wrong, blank)
}

// testPlan builds a completed plan start..end with one test task of the subject and one report holding
// the given answers on the plan's first day.
func (e *env) testPlan(studentID, subjectID int64, status, start, end string, correct, wrong, blank int) int64 {
	pid := e.plan(studentID, status, start, end)
	task := e.testTask(pid, studentID, subjectID, 100, 1)
	e.progressTest(e.report(pid, studentID, start), pid, task, correct, wrong, blank)
	return pid
}

// specExamplePlan builds the spec section 6-8 plan: three days from start, a test task T1 (target 60,
// weight 2) and a study task T2 (target 5 pages, weight 1) of the subject, and three reports adding up
// to T1 correct 35 / wrong 15 / blank 10 and T2 amount 3.
func (e *env) specExamplePlan(studentID, subjectID int64, start string) int64 {
	s := day(start)
	pid := e.plan(studentID, "completed", start, s.AddDate(0, 0, 2).Format(domain.DateLayout))
	t1 := e.testTask(pid, studentID, subjectID, 60, 2)
	t2 := e.studyTask(pid, studentID, subjectID, 5, 1)
	days := []struct {
		c, w, b int
		amount  float64
	}{{15, 5, 0, 1}, {10, 5, 5, 1}, {10, 5, 5, 1}}
	for i, d := range days {
		rid := e.report(pid, studentID, s.AddDate(0, 0, i).Format(domain.DateLayout))
		e.progressTest(rid, pid, t1, d.c, d.w, d.b)
		e.progressStudy(rid, pid, t2, d.amount)
	}
	return pid
}

// ref reads a plan back as the PlanRef a caller would pass to Compute.
func (e *env) ref(planID int64) analytics.PlanRef {
	e.t.Helper()
	var r analytics.PlanRef
	var planned *time.Time
	if err := e.pool.QueryRow(ctx, `SELECT id, student_id, start_date, end_date, planned_end_date, status
	                                FROM study_plans WHERE id = $1`, planID).
		Scan(&r.ID, &r.StudentID, &r.Start, &r.End, &planned, &r.Status); err != nil {
		e.t.Fatal(err)
	}
	r.PlannedEnd = planned
	return r
}

// tehran is Asia/Tehran as a fixed zone: Iran has had no DST since 2022, so it is UTC+03:30 for the dates
// used here, and the tests do not depend on the container's tzdata.
var tehran = time.FixedZone("Asia/Tehran", 3*3600+30*60)

// clockAt is a clock fixed at 09:00 UTC (12:30 in Tehran) of the given date.
func clockAt(date string) func() time.Time {
	n := day(date).Add(9 * time.Hour)
	return func() time.Time { return n }
}

// service builds the read service with today = the given Tehran date.
func (e *env) service(today string) *analytics.Service {
	return analytics.New(e.pool, analytics.Options{Location: tehran, Now: clockAt(today)})
}

// namedStudent inserts a student with the dashboard-visible fields; examDate may be empty.
func (e *env) namedStudent(counselorID int64, name, examDate string, archived bool) int64 {
	var exam *time.Time
	if examDate != "" {
		d := day(examDate)
		exam = &d
	}
	return e.insertID(`INSERT INTO students (counselor_id, name, track, grade, access_token, pin_hash, exam_date, is_archived)
	                   VALUES ($1, $2, 'math', '12', $3, 'pinhash', $4, $5) RETURNING id`,
		counselorID, name, fmt.Sprintf("token-%d", seq.Add(1)), exam, archived)
}
