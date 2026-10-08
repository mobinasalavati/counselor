package httpapi_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"konkoor/internal/httpapi"
)

func send(h http.Handler, method, target string, mut func(*http.Request)) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	if mut != nil {
		mut(req)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func ipEngine(t *testing.T, trusted []string) *gin.Engine {
	t.Helper()
	r := gin.New()
	if err := httpapi.ConfigureProxies(r, trusted); err != nil {
		t.Fatal(err)
	}
	r.GET("/ip", func(c *gin.Context) { c.String(http.StatusOK, c.ClientIP()) })
	return r
}

func TestClientIP_UntrustedPeerCannotSpoofForwardedFor(t *testing.T) {
	r := ipEngine(t, nil)
	rec := send(r, http.MethodGet, "/ip", func(q *http.Request) {
		q.RemoteAddr = "203.0.113.9:5555"
		q.Header.Set("X-Forwarded-For", "1.2.3.4")
		q.Header.Set("X-Real-IP", "1.2.3.4")
	})
	if got := rec.Body.String(); got != "203.0.113.9" {
		t.Fatalf("ClientIP = %q, want the TCP peer 203.0.113.9", got)
	}
}

func TestClientIP_PeerOutsideTrustedRangeIsNotTrusted(t *testing.T) {
	r := ipEngine(t, []string{"172.16.0.0/12"})
	rec := send(r, http.MethodGet, "/ip", func(q *http.Request) {
		q.RemoteAddr = "203.0.113.9:5555"
		q.Header.Set("X-Forwarded-For", "1.2.3.4")
	})
	if got := rec.Body.String(); got != "203.0.113.9" {
		t.Fatalf("ClientIP = %q", got)
	}
}

func TestClientIP_TrustedProxyForwardedForIsHonoured(t *testing.T) {
	r := ipEngine(t, []string{"172.16.0.0/12"})
	rec := send(r, http.MethodGet, "/ip", func(q *http.Request) {
		q.RemoteAddr = "172.18.0.5:4000"
		q.Header.Set("X-Forwarded-For", "198.51.100.7")
	})
	if got := rec.Body.String(); got != "198.51.100.7" {
		t.Fatalf("ClientIP = %q", got)
	}
}

func TestClientIP_ClientPrependedForwardedForEntriesAreIgnored(t *testing.T) {
	r := ipEngine(t, []string{"172.16.0.0/12"})
	rec := send(r, http.MethodGet, "/ip", func(q *http.Request) {
		q.RemoteAddr = "172.18.0.5:4000"
		q.Header.Set("X-Forwarded-For", "9.9.9.9, 198.51.100.7") // 9.9.9.9 was written by the client
	})
	if got := rec.Body.String(); got != "198.51.100.7" {
		t.Fatalf("ClientIP = %q, want the right-most untrusted entry", got)
	}
}

func originEngine(allowed []string) *gin.Engine {
	r := gin.New()
	r.Use(httpapi.OriginCheck(allowed))
	r.GET("/x", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	r.POST("/x", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	return r
}

func TestOriginCheck(t *testing.T) {
	r := originEngine([]string{"http://localhost:5173"})
	cases := []struct {
		name, method, origin string
		set                  bool
		want                 int
	}{
		{"GET needs no origin", http.MethodGet, "", false, http.StatusNoContent},
		{"POST without origin is rejected", http.MethodPost, "", false, http.StatusForbidden},
		{"POST with null origin is rejected", http.MethodPost, "null", true, http.StatusForbidden},
		{"POST from foreign origin is rejected", http.MethodPost, "https://evil.example", true, http.StatusForbidden},
		{"POST same host is accepted", http.MethodPost, "http://example.com", true, http.StatusNoContent}, // httptest default Host
		{"POST same host different scheme is accepted", http.MethodPost, "https://example.com", true, http.StatusNoContent},
		{"POST allow-listed origin is accepted", http.MethodPost, "http://localhost:5173", true, http.StatusNoContent},
		{"POST allow-list is exact on port", http.MethodPost, "http://localhost:9999", true, http.StatusForbidden},
		{"POST origin with a path is rejected", http.MethodPost, "http://example.com/x", true, http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := send(r, tc.method, "/x", func(q *http.Request) {
				if tc.set {
					q.Header.Set("Origin", tc.origin)
				}
			})
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tc.want, rec.Body.String())
			}
			if tc.want == http.StatusForbidden && !strings.Contains(rec.Body.String(), `"code":"origin_not_allowed"`) {
				t.Errorf("want origin_not_allowed envelope, got %s", rec.Body.String())
			}
		})
	}
}

func TestBodyLimit_RejectsOversizedBodies(t *testing.T) {
	r := gin.New()
	r.Use(httpapi.BodyLimit(64 << 10))
	r.POST("/echo", func(c *gin.Context) {
		var v map[string]string
		if err := c.ShouldBindJSON(&v); err != nil {
			c.Status(http.StatusBadRequest)
			return
		}
		c.Status(http.StatusNoContent)
	})
	big := `{"x":"` + strings.Repeat("a", 70<<10) + `"}`
	req := httptest.NewRequest(http.MethodPost, "/echo", io.NopCloser(strings.NewReader(big)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}
