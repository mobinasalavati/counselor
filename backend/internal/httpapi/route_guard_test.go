package httpapi_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"konkoor/internal/analytics"
	"konkoor/internal/httpapi"
	"konkoor/internal/plans"
	"konkoor/internal/reporting"
	"konkoor/internal/students"
	"konkoor/internal/studystats"
)

// publicRoutes are the only routes that may answer an anonymous request with something other than 401.
var publicRoutes = map[string]bool{
	"GET /api/v1/healthz":              true,
	"POST /api/v1/auth/login":          true,
	"POST /api/v1/auth/logout":         true,
	"POST /s/logout":                   true,
	"POST /s/:access_token/verify-pin": true,
}

// requiredRoutes is the spec §10 surface this codebase must have registered. It guards against the
// failure mode "Deps.Auth or a service was nil, so a whole group silently disappeared".
var requiredRoutes = []string{
	"GET /api/v1/auth/me",
	"POST /api/v1/students/:id/pin", "POST /api/v1/students/:id/regenerate-token",
	"GET /api/v1/students", "POST /api/v1/students",
	"GET /api/v1/students/:id", "PATCH /api/v1/students/:id", "POST /api/v1/students/:id/archive",
	"GET /api/v1/students/:id/subjects", "POST /api/v1/students/:id/subjects",
	"PATCH /api/v1/subjects/:id", "POST /api/v1/subjects/:id/archive",
	"GET /api/v1/students/:id/plans", "POST /api/v1/students/:id/plans",
	"GET /api/v1/plans/:id", "PATCH /api/v1/plans/:id", "DELETE /api/v1/plans/:id",
	"POST /api/v1/plans/:id/approve", "POST /api/v1/plans/:id/cancel", "POST /api/v1/plans/:id/tasks",
	"PATCH /api/v1/tasks/:id", "DELETE /api/v1/tasks/:id",
	"GET /api/v1/s/me/plan", "GET /api/v1/s/me/reports", "PUT /api/v1/s/me/reports/:date",
	"GET /api/v1/s/me/plans", "GET /api/v1/s/me/plans/:id",
	"POST /api/v1/plans/:id/complete", "POST /api/v1/plans/:id/generate-next",
	"GET /api/v1/plans/:id/analysis", "GET /api/v1/plans/:id/reports",
	"GET /api/v1/dashboard", "GET /api/v1/students/:id/subjects/:sid/history",
	"GET /api/v1/s/me/stats", "GET /api/v1/students/:id/stats",
}

// studentRoutes are the routes a student session is meant to open; every other non-public route is
// for counselors only.
var studentRoutes = map[string]bool{
	"GET /api/v1/s/me/motivation":                     true,
	"PUT /api/v1/s/me/motivation/goal":                true,
	"GET /api/v1/s/me/report-drafts":                  true,
	"GET /api/v1/s/me/report-drafts/:id/:date":        true,
	"PUT /api/v1/s/me/report-drafts/:id/:date":        true,
	"GET /api/v1/s/me/plans/:id/reports/:date/review": true,
	"GET /api/v1/s/me/plans/:id/explanation":          true,
	"GET /api/v1/s/me/reporting-status":               true,
	"GET /api/v1/s/me/report-obligations/:id":         true,
	"PUT /api/v1/s/me/report-obligations/:id":         true,
	"GET /api/v1/s/me":                                true,
	"GET /api/v1/s/me/plan":                           true,
	"GET /api/v1/s/me/reports":                        true,
	"PUT /api/v1/s/me/reports/:date":                  true,
	"GET /api/v1/s/me/plans":                          true,
	"GET /api/v1/s/me/plans/:id":                      true,
	"GET /api/v1/s/me/stats":                          true,
}

func TestEveryNonPublicRouteRejectsAnonymousRequests(t *testing.T) {
	e := newAuthEnv(t)
	engine, ok := e.router.(*gin.Engine)
	if !ok {
		t.Fatal("router is not a *gin.Engine")
	}
	registered := map[string]bool{}
	for _, r := range engine.Routes() {
		key := r.Method + " " + r.Path
		registered[key] = true
		if publicRoutes[key] {
			continue
		}
		target := strings.NewReplacer(":id", "1", ":sid", "1", ":access_token", tok("x"), ":date", "2026-10-08").Replace(r.Path)
		rec := e.call(r.Method, target, nil)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s answered an anonymous request with %d, want 401", key, rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s anonymous 401 has Cache-Control %q, want no-store", key, got)
		}
	}
	for key := range publicRoutes {
		if !registered[key] {
			t.Errorf("publicRoutes lists %q, which is not a registered route (stale allowlist entry)", key)
		}
	}
	for key := range studentRoutes {
		if !registered[key] {
			t.Errorf("studentRoutes lists %q, which is not a registered route", key)
		}
	}
	for _, key := range requiredRoutes {
		if !registered[key] {
			t.Errorf("route %q is not registered", key)
		}
	}
}

// A student session must never open a counselor route.
func TestEveryCounselorRouteRejectsAStudentSession(t *testing.T) {
	e := newAuthEnv(t)
	cid := e.seedCounselor("a@example.test").ID
	e.seedStudent(cid, tok("one"), "1234")
	v := e.call(http.MethodPost, verifyURL(tok("one")), pinBody("1234"))
	sc := cookieFrom(v, httpapi.StudentCookie)
	if v.Code != http.StatusNoContent || sc == nil {
		t.Fatalf("student login failed: %d %s", v.Code, v.Body.String())
	}
	engine := e.router.(*gin.Engine)
	checked := 0
	for _, r := range engine.Routes() {
		key := r.Method + " " + r.Path
		if publicRoutes[key] || studentRoutes[key] {
			continue
		}
		target := strings.NewReplacer(":id", "1", ":sid", "1", ":access_token", tok("x"), ":date", "2026-10-08").Replace(r.Path)
		if rec := e.call(r.Method, target, nil, withCookie(httpapi.StudentCookie, sc.Value)); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s answered a student session with %d, want 401", key, rec.Code)
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("no counselor routes were checked")
	}
}

func TestNewRouter_PanicsWhenWorkspaceServicesComeWithoutAuth(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("NewRouter must refuse to start routes that would be registered without authentication")
		}
	}()
	logger, _ := newLogger()
	httpapi.NewRouter(httpapi.Deps{Logger: logger, DB: fakePinger{}, Students: &students.Service{}})
}

func TestNewRouter_PanicsWhenPlansComeWithoutAuth(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("NewRouter must refuse plan routes without Deps.Auth")
		}
	}()
	logger, _ := newLogger()
	httpapi.NewRouter(httpapi.Deps{Logger: logger, DB: fakePinger{}, Plans: &plans.Service{}})
}

// A counselor session must never open a student route: the two cookies name different tables.
func TestEveryStudentRouteRejectsACounselorSession(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	engine := e.router.(*gin.Engine)
	checked := 0
	for _, r := range engine.Routes() {
		key := r.Method + " " + r.Path
		if !studentRoutes[key] {
			continue
		}
		target := strings.NewReplacer(":id", "1", ":sid", "1", ":access_token", tok("x"), ":date", "2026-10-08").Replace(r.Path)
		// The same cookie value under the student cookie name must not authenticate either.
		for name, opt := range map[string]reqOpt{
			"as cs_session": cn.cookieOpt(),
			"as st_session": withCookie(httpapi.StudentCookie, cn.cookie),
		} {
			if rec := e.call(r.Method, target, nil, opt); rec.Code != http.StatusUnauthorized {
				t.Errorf("%s answered a counselor session %s with %d, want 401", key, name, rec.Code)
			}
		}
		checked++
	}
	if checked != len(studentRoutes) {
		t.Fatalf("checked %d student routes, want %d", checked, len(studentRoutes))
	}
}

func TestNewRouter_PanicsWhenReportingComesWithoutAuth(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("NewRouter must refuse student report routes without Deps.Auth")
		}
	}()
	logger, _ := newLogger()
	httpapi.NewRouter(httpapi.Deps{Logger: logger, DB: fakePinger{}, Reporting: &reporting.Service{}})
}

func TestNewRouter_PanicsWhenAnalyticsComesWithoutAuth(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("NewRouter must refuse the dashboard, analysis and history routes without Deps.Auth")
		}
	}()
	logger, _ := newLogger()
	httpapi.NewRouter(httpapi.Deps{Logger: logger, DB: fakePinger{}, Analytics: &analytics.Service{}})
}

func TestNewRouter_PanicsWhenStatsComesWithoutAuth(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("NewRouter must refuse the stats routes without Deps.Auth")
		}
	}()
	logger, _ := newLogger()
	httpapi.NewRouter(httpapi.Deps{Logger: logger, DB: fakePinger{}, Stats: &studystats.Service{}})
}
