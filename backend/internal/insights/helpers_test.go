package insights

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"konkoor/internal/ai"
	"konkoor/internal/ai/aitest"
	"konkoor/internal/analytics"
	"konkoor/internal/domain"
	"konkoor/internal/store"
	"konkoor/internal/testdb"
)

var (
	ctx = context.Background()
	seq atomic.Int64 // keeps emails and access tokens unique inside one test
)

// today is the fixed "today" (Tehran) of every test service.
const today = "2026-10-08"

// studentName is the name that must never reach the provider; token is the student's access token.
const (
	studentName = "سارا محمدی"
	token       = "tok-secret-7f3a9c"
)

func day(s string) time.Time {
	d, ok := domain.ParseDate(s)
	if !ok {
		panic("bad date " + s)
	}
	return d
}

// tehran is Asia/Tehran as a fixed zone: Iran has had no DST since 2022, so the tests do not depend on
// the container's tzdata.
var tehran = time.FixedZone("Asia/Tehran", 3*3600+30*60)

func clockAt(date string) func() time.Time {
	n := day(date).Add(9 * time.Hour)
	return func() time.Time { return n }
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

// student inserts a student named studentName with the secret token; examDate may be "".
func (e *env) student(counselorID int64, examDate string) int64 {
	var exam *time.Time
	if examDate != "" {
		d := day(examDate)
		exam = &d
	}
	return e.insertID(`INSERT INTO students (counselor_id, name, track, grade, target_rank, access_token, pin_hash, exam_date)
	                   VALUES ($1, $2, 'math', '12', 500, $3, 'pinhash', $4) RETURNING id`,
		counselorID, studentName, fmt.Sprintf("%s-%d", token, seq.Add(1)), exam)
}

func (e *env) subject(studentID int64, name string) int64 {
	return e.insertID(`INSERT INTO subjects (student_id, name, baseline_level) VALUES ($1, $2, 'medium') RETURNING id`,
		studentID, name)
}

func (e *env) plan(studentID int64, status, start, end string) int64 {
	return e.insertID(`INSERT INTO study_plans (student_id, start_date, end_date, status, activated_at, completed_at)
	                   VALUES ($1, $2, $3, $4::text,
	                           CASE WHEN $4::text IN ('active', 'completed') THEN now() END,
	                           CASE WHEN $4::text = 'completed' THEN now() END) RETURNING id`,
		studentID, day(start), day(end), status)
}

func (e *env) task(planID, studentID, subjectID int64, taskType, unit string, target float64) int64 {
	return e.insertID(`INSERT INTO tasks (plan_id, student_id, subject_id, title, task_type, target_value, unit, weight)
	                   VALUES ($1, $2, $3, 'T', $4, $5, $6, 1) RETURNING id`,
		planID, studentID, subjectID, taskType, target, unit)
}

// report inserts a report of the plan on date with the note ("" = NULL) and returns its id.
func (e *env) report(planID, studentID int64, date, note string) int64 {
	var n *string
	if note != "" {
		n = &note
	}
	return e.insertID(`INSERT INTO daily_reports (plan_id, student_id, report_date, note) VALUES ($1, $2, $3, $4) RETURNING id`,
		planID, studentID, day(date), n)
}

func (e *env) progressTest(reportID, planID, taskID int64, correct, wrong, blank int) {
	e.exec(`INSERT INTO task_progress (plan_id, task_id, daily_report_id, correct_count, wrong_count, blank_count)
	        VALUES ($1, $2, $3, $4, $5, $6)`, planID, taskID, reportID, correct, wrong, blank)
}

// world is a completed plan 2026-09-20..2026-09-26 of a student named studentName with two subjects, three
// reports (one with a note naming the student) and a stored analysis whose ai_status is 'pending'.
type world struct {
	cid, sid, plan, math, physics int64
}

func (e *env) world(examDate string) world {
	e.t.Helper()
	w := world{cid: e.counselor()}
	w.sid = e.student(w.cid, examDate)
	w.math = e.subject(w.sid, "ریاضی")
	w.physics = e.subject(w.sid, "فیزیک")
	w.plan = e.plan(w.sid, "completed", "2026-09-20", "2026-09-26")
	mathTests := e.task(w.plan, w.sid, w.math, "test", "question", 60)
	e.task(w.plan, w.sid, w.math, "study", "page", 5)
	e.task(w.plan, w.sid, w.physics, "study", "page", 10)
	e.progressTest(e.report(w.plan, w.sid, "2026-09-20", ""), w.plan, mathTests, 10, 5, 0)
	e.progressTest(e.report(w.plan, w.sid, "2026-09-21", "سارا امروز خسته بود"), w.plan, mathTests, 12, 3, 0)
	e.report(w.plan, w.sid, "2026-09-22", "")
	e.storeAnalysis(w.cid, w.plan, "pending")
	return w
}

// storeAnalysis computes and stores the plan's numeric analysis with the given ai_status.
func (e *env) storeAnalysis(cid, planID int64, aiStatus string) {
	e.t.Helper()
	var r analytics.PlanRef
	var planned *time.Time
	if err := e.pool.QueryRow(ctx, `SELECT id, student_id, start_date, end_date, planned_end_date, status
	                                FROM study_plans WHERE id = $1`, planID).
		Scan(&r.ID, &r.StudentID, &r.Start, &r.End, &planned, &r.Status); err != nil {
		e.t.Fatal(err)
	}
	r.PlannedEnd = planned
	a, err := analytics.Compute(ctx, e.q, cid, r, analytics.DefaultTrendConfig)
	if err != nil {
		e.t.Fatal(err)
	}
	if err := analytics.Write(ctx, e.q, cid, a, aiStatus); err != nil {
		e.t.Fatal(err)
	}
}

// service builds a Service whose provider is fake (nil fake = no generator, i.e. AI disabled).
func (e *env) service(fake *aitest.Fake) *Service {
	var gen *ai.Generator
	if fake != nil {
		gen = ai.NewGenerator(fake, store.New(e.pool), "test-model", 5*time.Second, slog.New(slog.NewTextHandler(io.Discard, nil)))
	}
	return New(e.pool, Options{Generator: gen, Location: tehran, Now: clockAt(today), Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
}
