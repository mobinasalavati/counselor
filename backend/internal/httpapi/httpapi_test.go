package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"konkoor/internal/httpapi"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	os.Exit(m.Run())
}

type fakePinger struct{ err error }

func (f fakePinger) Ping(context.Context) error { return f.err }

func newLogger() (*slog.Logger, *bytes.Buffer) {
	buf := &bytes.Buffer{}
	return slog.New(slog.NewJSONHandler(buf, nil)), buf
}

func do(h http.Handler, method, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func TestHealthz_OK(t *testing.T) {
	logger, _ := newLogger()
	r := httpapi.NewRouter(httpapi.Deps{Logger: logger, DB: fakePinger{}})

	rec := do(r, http.MethodGet, "/api/v1/healthz")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "ok" || body["database"] != "ok" {
		t.Errorf("body = %v", body)
	}
	if rec.Header().Get("X-Request-ID") == "" {
		t.Error("missing X-Request-ID header")
	}
}

func TestHealthz_DatabaseDown_UsesErrorEnvelope(t *testing.T) {
	logger, _ := newLogger()
	r := httpapi.NewRouter(httpapi.Deps{Logger: logger, DB: fakePinger{err: errors.New("boom")}})

	rec := do(r, http.MethodGet, "/api/v1/healthz")

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", rec.Code)
	}
	var body struct {
		Error struct {
			Code    string         `json:"code"`
			Message string         `json:"message"`
			Details map[string]any `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Error.Code != "database_unavailable" || body.Error.Message == "" || body.Error.Details == nil {
		t.Errorf("envelope = %+v", body)
	}
}

func TestUnknownRoute_Returns404Envelope(t *testing.T) {
	logger, _ := newLogger()
	r := httpapi.NewRouter(httpapi.Deps{Logger: logger, DB: fakePinger{}})

	rec := do(r, http.MethodGet, "/api/v1/nope")

	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"code":"not_found"`) {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
}

// Spec §11-4: never log bodies, PINs, passwords or access tokens.
func TestAccessLog_UsesRouteTemplateAndOmitsQuery(t *testing.T) {
	logger, buf := newLogger()
	r := gin.New()
	r.Use(httpapi.RequestID(), httpapi.AccessLog(logger))
	r.GET("/s/:token", func(c *gin.Context) { c.Status(http.StatusNoContent) })

	do(r, http.MethodGet, "/s/SECRET-ACCESS-TOKEN?pin=987654")

	out := buf.String()
	if strings.Contains(out, "SECRET-ACCESS-TOKEN") || strings.Contains(out, "987654") {
		t.Fatalf("log leaked sensitive data: %s", out)
	}
	for _, want := range []string{`"route":"/s/:token"`, `"request_id"`, `"status":204`, `"method":"GET"`, `"duration_ms"`} {
		if !strings.Contains(out, want) {
			t.Errorf("log missing %s: %s", want, out)
		}
	}
}

func TestRecovery_ReturnsEnvelopeWithoutLeakingPanic(t *testing.T) {
	logger, buf := newLogger()
	r := gin.New()
	r.Use(httpapi.RequestID(), httpapi.AccessLog(logger), httpapi.Recovery(logger))
	r.GET("/boom", func(c *gin.Context) { panic("secret-internal-detail") })

	rec := do(r, http.MethodGet, "/boom")

	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), `"code":"internal_error"`) {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "secret-internal-detail") {
		t.Error("panic value leaked to client")
	}
	if !strings.Contains(buf.String(), `"status":500`) {
		t.Errorf("access log should record 500: %s", buf.String())
	}
}

func TestRecovery_PartialResponse_DoesNotAppendEnvelope(t *testing.T) {
	logger, buf := newLogger()
	r := gin.New()
	r.Use(httpapi.RequestID(), httpapi.AccessLog(logger), httpapi.Recovery(logger))
	r.GET("/late", func(c *gin.Context) {
		c.String(http.StatusOK, "x")
		panic("late")
	})

	rec := do(r, http.MethodGet, "/late")

	if rec.Body.String() != "x" {
		t.Errorf("body = %q, want exactly %q", rec.Body.String(), "x")
	}
	if !strings.Contains(buf.String(), "panic recovered") {
		t.Errorf("panic should still be logged: %s", buf.String())
	}
}

func TestRecovery_LogsPanicWithRequestID(t *testing.T) {
	logger, buf := newLogger()
	r := gin.New()
	r.Use(httpapi.RequestID(), httpapi.AccessLog(logger), httpapi.Recovery(logger))
	r.GET("/boom", func(c *gin.Context) { panic("internal-detail") })

	do(r, http.MethodGet, "/boom")

	out := buf.String()
	if !strings.Contains(out, `"panic recovered"`) || !strings.Contains(out, `"request_id"`) {
		t.Errorf("log missing panic message or request_id: %s", out)
	}
}

func TestRequestID_IgnoresClientSuppliedValue(t *testing.T) {
	logger, _ := newLogger()
	r := httpapi.NewRouter(httpapi.Deps{Logger: logger, DB: fakePinger{}})

	req := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		q := httptest.NewRequest(http.MethodGet, "/api/v1/healthz", nil)
		q.Header.Set("X-Request-ID", "attacker-value")
		r.ServeHTTP(rec, q)
		return rec
	}
	a, b := req().Header().Get("X-Request-ID"), req().Header().Get("X-Request-ID")

	if a == "" || strings.Contains(a, "attacker-value") || strings.Contains(b, "attacker-value") {
		t.Errorf("client id not ignored: %q %q", a, b)
	}
	if a == b {
		t.Errorf("request ids should differ: %q", a)
	}
}

func TestHealthz_DatabaseDown_DoesNotLeakErrorText(t *testing.T) {
	logger, _ := newLogger()
	r := httpapi.NewRouter(httpapi.Deps{Logger: logger, DB: fakePinger{err: errors.New("boom")}})

	rec := do(r, http.MethodGet, "/api/v1/healthz")

	if strings.Contains(rec.Body.String(), "boom") {
		t.Errorf("raw error leaked: %s", rec.Body.String())
	}
}

func TestAccessLog_UnknownRouteIsUnmatched(t *testing.T) {
	logger, buf := newLogger()
	r := httpapi.NewRouter(httpapi.Deps{Logger: logger, DB: fakePinger{}})

	do(r, http.MethodGet, "/api/v1/secret-looking-path")

	out := buf.String()
	if !strings.Contains(out, `"route":"unmatched"`) || strings.Contains(out, "secret-looking-path") {
		t.Errorf("unexpected log: %s", out)
	}
}
