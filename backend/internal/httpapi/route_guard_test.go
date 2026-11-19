package httpapi_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"konkoor/internal/httpapi"
	"konkoor/internal/students"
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
		target := strings.NewReplacer(":id", "1", ":access_token", tok("x")).Replace(r.Path)
		if rec := e.call(r.Method, target, nil); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s answered an anonymous request with %d, want 401", key, rec.Code)
		}
	}
	for _, key := range requiredRoutes {
		if !registered[key] {
			t.Errorf("route %q is not registered", key)
		}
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
