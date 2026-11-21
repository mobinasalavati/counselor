package main

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"konkoor/internal/auth"
	"konkoor/internal/config"
	"konkoor/internal/testdb"
)

// A nil Students, Plans or Reporting service silently drops its routes, and main is otherwise untested,
// so this pins that the production wiring registers every Phase 4 and Phase 5 route and keeps them
// behind authentication.
func TestBuildRouter_RegistersStudentAndPlanRoutes(t *testing.T) {
	pool := testdb.New(t)
	authSvc, err := auth.New(pool, auth.Options{BcryptCost: bcrypt.MinCost})
	if err != nil {
		t.Fatal(err)
	}
	// reporting.New panics on a zero config, so the config carries the values the server loads.
	loc, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{Location: loc, ReportBackfillDays: 7}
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
