package main

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"konkoor/internal/auth"
	"konkoor/internal/config"
	"konkoor/internal/testdb"
)

// A nil Students or Plans service silently drops its routes, and main is otherwise untested, so this
// pins that the production wiring registers every Phase 4 route and keeps them behind authentication.
func TestBuildRouter_RegistersStudentAndPlanRoutes(t *testing.T) {
	pool := testdb.New(t)
	authSvc, err := auth.New(pool, auth.Options{BcryptCost: bcrypt.MinCost})
	if err != nil {
		t.Fatal(err)
	}
	engine := buildRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), config.Config{}, pool, authSvc)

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
	} {
		if !registered[want] {
			t.Errorf("route %q is not registered by the server wiring", want)
		}
	}

	for _, path := range []string{"/api/v1/students", "/api/v1/plans/1", "/api/v1/students/1/plans"} {
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("anonymous GET %s = %d, want 401", path, rec.Code)
		}
	}
}
