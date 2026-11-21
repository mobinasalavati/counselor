package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"konkoor/internal/auth"
	"konkoor/internal/config"
	"konkoor/internal/domain"
	"konkoor/internal/httpapi"
	"konkoor/internal/testdb"
)

// A nil Students, Plans, Reporting or Analytics service silently drops its routes, and main is otherwise
// untested, so this pins that the production wiring registers every Phase 4, 5 and 6 route and keeps them
// behind authentication.
func TestBuildRouter_RegistersStudentAndPlanRoutes(t *testing.T) {
	pool := testdb.New(t)
	authSvc, err := auth.New(pool, auth.Options{BcryptCost: bcrypt.MinCost})
	if err != nil {
		t.Fatal(err)
	}
	// reporting.New and analytics.New panic on a zero config, so the config carries the values the server loads.
	loc, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{Location: loc, ReportBackfillDays: 7, TrendMinAttempted: 20, TrendDeltaThreshold: 10}
	engine := buildRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), cfg, pool, authSvc)

	registered := map[string]bool{}
	for _, r := range engine.Routes() {
		registered[r.Method+" "+r.Path] = true
	}
	for _, want := range []string{
		"GET /api/v1/students", "POST /api/v1/students", "GET /api/v1/students/:id", "PATCH /api/v1/students/:id",
		"POST /api/v1/students/:id/archive", "GET /api/v1/students/:id/subjects", "POST /api/v1/students/:id/subjects",
		"PATCH /api/v1/subjects/:id", "POST /api/v1/subjects/:id/archive",
		"GET /api/v1/students/:id/plans", "POST /api/v1/students/:id/plans",
		"GET /api/v1/plans/:id", "PATCH /api/v1/plans/:id", "DELETE /api/v1/plans/:id",
		"POST /api/v1/plans/:id/approve", "POST /api/v1/plans/:id/cancel", "POST /api/v1/plans/:id/tasks",
		"PATCH /api/v1/tasks/:id", "DELETE /api/v1/tasks/:id",
		"GET /api/v1/s/me/plan", "GET /api/v1/s/me/reports", "PUT /api/v1/s/me/reports/:date",
		"POST /api/v1/plans/:id/complete", "POST /api/v1/plans/:id/generate-next",
		"GET /api/v1/plans/:id/analysis", "GET /api/v1/plans/:id/reports",
		"GET /api/v1/dashboard", "GET /api/v1/students/:id/subjects/:sid/history",
	} {
		if !registered[want] {
			t.Errorf("route %q is not registered by the server wiring", want)
		}
	}

	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/students"},
		{http.MethodGet, "/api/v1/plans/1"},
		{http.MethodGet, "/api/v1/students/1/plans"},
		{http.MethodGet, "/api/v1/s/me/plan"},
		{http.MethodGet, "/api/v1/s/me/reports"},
		{http.MethodPut, "/api/v1/s/me/reports/2026-10-08"},
		{http.MethodGet, "/api/v1/dashboard"},
		{http.MethodPost, "/api/v1/plans/1/complete"},
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(c.method, c.path, nil)
		req.Header.Set("Origin", "http://example.com") // matches httptest's host, so only authentication can refuse
		engine.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("anonymous %s %s = %d, want 401", c.method, c.path, rec.Code)
		}
	}
}

// The trend knobs come from the config, and their zero value would silently mean the defaults (20 attempted
// questions, 10 points), so this pins that buildRouter hands cfg's values to both services that use them.
// Plans with 6 attempted questions each get a trend other than insufficient_data only when TrendMinAttempted
// is 5. Both consumers are checked: the analytics read (GET /plans/:id/analysis, computed on the fly for a
// plan without a stored row) and the plans completion routine (POST /plans/:id/complete).
func TestBuildRouter_PassesTrendConfig(t *testing.T) {
	pool := testdb.New(t)
	authSvc, err := auth.New(pool, auth.Options{BcryptCost: bcrypt.MinCost})
	if err != nil {
		t.Fatal(err)
	}
	loc, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{Location: loc, ReportBackfillDays: 7, TrendMinAttempted: 5, TrendDeltaThreshold: 10}
	engine := buildRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), cfg, pool, authSvc)

	ctx := context.Background()
	counselor, err := authSvc.CreateCounselor(ctx, "trend@example.test", "Counselor", "a-long-password")
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := authSvc.LoginCounselor(ctx, "trend@example.test", "a-long-password")
	if err != nil {
		t.Fatal(err)
	}
	studentID := seedID(t, pool, `INSERT INTO students (counselor_id, name, track, grade, access_token, pin_hash)
	                              VALUES ($1, 'Student', 'math', '12', 'trend-token', 'pinhash') RETURNING id`, counselor.ID)
	subjectID := seedID(t, pool, `INSERT INTO subjects (student_id, name, baseline_level) VALUES ($1, 'Math', 'medium') RETURNING id`, studentID)

	today := domain.TodayIn(time.Now(), loc)
	// seedPlan builds a 3-day plan with one test task and one report on its first day holding the answers.
	seedPlan := func(status string, start time.Time, correct, wrong, blank int) int64 {
		planID := seedID(t, pool, `INSERT INTO study_plans (student_id, start_date, end_date, status, activated_at, completed_at)
		                           VALUES ($1, $2, $3, $4::text,
		                                   CASE WHEN $4::text IN ('active', 'completed') THEN now() END,
		                                   CASE WHEN $4::text = 'completed' THEN now() END) RETURNING id`,
			studentID, start, start.AddDate(0, 0, 2), status)
		taskID := seedID(t, pool, `INSERT INTO tasks (plan_id, student_id, subject_id, title, task_type, target_value, unit, weight)
		                           VALUES ($1, $2, $3, 'Tests', 'test', 100, 'question', 1) RETURNING id`, planID, studentID, subjectID)
		reportID := seedID(t, pool, `INSERT INTO daily_reports (plan_id, student_id, report_date) VALUES ($1, $2, $3) RETURNING id`,
			planID, studentID, start)
		if _, err := pool.Exec(ctx, `INSERT INTO task_progress (plan_id, task_id, daily_report_id, correct_count, wrong_count, blank_count)
		                             VALUES ($1, $2, $3, $4, $5, $6)`, planID, taskID, reportID, correct, wrong, blank); err != nil {
			t.Fatal(err)
		}
		return planID
	}
	seedPlan("completed", today.AddDate(0, 0, -30), 2, 2, 2)              // score 22.22
	completed := seedPlan("completed", today.AddDate(0, 0, -20), 6, 0, 0) // score 100
	active := seedPlan("active", today, 2, 2, 2)                          // score 22.22, against 100 of the plan before it

	call := func(method, path string) []byte {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Origin", "http://example.com")
		req.AddCookie(&http.Cookie{Name: httpapi.CounselorCookie, Value: session})
		engine.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s = %d, want 200: %s", method, path, rec.Code, rec.Body)
		}
		return rec.Body.Bytes()
	}
	type subjects struct {
		Subjects []struct {
			Trend string `json:"trend"`
		} `json:"subjects"`
	}
	trendOf := func(s subjects) string {
		t.Helper()
		if len(s.Subjects) != 1 {
			t.Fatalf("want one subject, got %+v", s)
		}
		return s.Subjects[0].Trend
	}

	var analysis subjects
	if err := json.Unmarshal(call(http.MethodGet, fmt.Sprintf("/api/v1/plans/%d/analysis", completed)), &analysis); err != nil {
		t.Fatal(err)
	}
	if got := trendOf(analysis); got != "improving" {
		t.Errorf("analysis trend = %q, want improving (TrendMinAttempted 5 must reach the analytics service)", got)
	}

	var completion struct {
		Analysis subjects `json:"analysis"`
	}
	if err := json.Unmarshal(call(http.MethodPost, fmt.Sprintf("/api/v1/plans/%d/complete", active)), &completion); err != nil {
		t.Fatal(err)
	}
	if got := trendOf(completion.Analysis); got != "declining" {
		t.Errorf("completion trend = %q, want declining (TrendMinAttempted 5 must reach the plans service)", got)
	}
}

func seedID(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&id); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return id
}
