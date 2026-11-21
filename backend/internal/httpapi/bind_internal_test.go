package httpapi

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestResourceID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		in     string
		want   int64
		wantOK bool
	}{
		{"1", 1, true},
		{"42", 42, true},
		{"9223372036854775807", 9223372036854775807, true},
		{"0", 0, false},
		{"007", 0, false},
		{"+5", 0, false},
		{"-1", 0, false},
		{" 5", 0, false},
		{"5 ", 0, false},
		{"1e3", 0, false},
		{"", 0, false},
		{"abc", 0, false},
		{"9223372036854775808", 0, false},
	} {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
		c.Params = gin.Params{{Key: "id", Value: tc.in}}
		got, ok := resourceID(c)
		if ok != tc.wantOK || got != tc.want {
			t.Errorf("resourceID(%q) = %d, %v; want %d, %v", tc.in, got, ok, tc.want, tc.wantOK)
		}
		if !tc.wantOK && rec.Code != http.StatusNotFound {
			t.Errorf("resourceID(%q) answered %d, want the 404 envelope", tc.in, rec.Code)
		}
		if tc.wantOK && c.IsAborted() {
			t.Errorf("resourceID(%q) aborted the request", tc.in)
		}
	}
}

func TestBindJSON_TrailingData(t *testing.T) {
	gin.SetMode(gin.TestMode)
	binders := []struct {
		name     string
		bind     func(*gin.Context, any) bool
		optional bool
	}{
		{"bindJSON", bindJSON, false},
		{"bindOptionalJSON", bindOptionalJSON, true},
	}
	run := func(bind func(*gin.Context, any) bool, body string, limit int64) (ok bool, rec *httptest.ResponseRecorder) {
		rec = httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		if limit > 0 {
			c.Request.Body = http.MaxBytesReader(rec, c.Request.Body, limit)
		}
		var dst struct {
			A int `json:"a"`
		}
		return bind(c, &dst), rec
	}

	for _, b := range binders {
		for _, tc := range []struct {
			name, body string
			want       bool
			wantCode   int
			wantText   string
		}{
			{"single value", `{"a":1}`, true, http.StatusOK, ""},
			{"trailing whitespace", "{\"a\":1}\n  \t", true, http.StatusOK, ""},
			{"trailing garbage", `{"a":1} garbage`, false, http.StatusBadRequest, "invalid_json"},
			{"adjacent values", `{"a":1}{"b":2}`, false, http.StatusBadRequest, "invalid_json"},
			{"second value", `{"a":1} {"a":2}`, false, http.StatusBadRequest, "invalid_json"},
		} {
			ok, rec := run(b.bind, tc.body, 0)
			if ok != tc.want || rec.Code != tc.wantCode || !strings.Contains(rec.Body.String(), tc.wantText) {
				t.Errorf("%s %s: ok=%v status=%d body=%s; want ok=%v status=%d containing %q",
					b.name, tc.name, ok, rec.Code, rec.Body.String(), tc.want, tc.wantCode, tc.wantText)
			}
		}

		// The first value fits the limit but the padding after it does not: that is a 413, not a 400.
		ok, rec := run(b.bind, `{"a":1}`+strings.Repeat(" ", 40)+"x", 16)
		if ok || rec.Code != http.StatusRequestEntityTooLarge || !strings.Contains(rec.Body.String(), "payload_too_large") {
			t.Errorf("%s oversized trailing padding: ok=%v status=%d body=%s; want 413 payload_too_large", b.name, ok, rec.Code, rec.Body.String())
		}
	}

	for _, tc := range []struct {
		name, body string
		want       bool
		wantCode   int
	}{
		{"empty body", ``, true, http.StatusOK},
		{"whitespace-only body", " \n\t ", true, http.StatusOK},
		{"null", `null`, true, http.StatusOK},
		{"two empty objects", `{} {}`, false, http.StatusBadRequest},
	} {
		ok, rec := run(bindOptionalJSON, tc.body, 0)
		if ok != tc.want || rec.Code != tc.wantCode {
			t.Errorf("bindOptionalJSON %s: ok=%v status=%d body=%s; want ok=%v status=%d", tc.name, ok, rec.Code, rec.Body.String(), tc.want, tc.wantCode)
		}
	}
	// A required body may not be empty.
	if ok, rec := run(bindJSON, ``, 0); ok || rec.Code != http.StatusBadRequest {
		t.Errorf("bindJSON empty body: ok=%v status=%d, want false 400", ok, rec.Code)
	}
}

func TestWriteServiceError_ClientDisconnectIsNotLoggedAsAnError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	run := func(err error) (code int, logs string) {
		var buf strings.Builder
		logger := slog.New(slog.NewJSONHandler(&buf, nil))
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
		writeServiceError(c, logger, err)
		return rec.Code, buf.String()
	}

	code, logs := run(fmt.Errorf("list students: %w", context.Canceled))
	if code != http.StatusInternalServerError {
		t.Errorf("canceled: status = %d, want the same 500 response", code)
	}
	if strings.Contains(logs, `"level":"ERROR"`) {
		t.Errorf("a client disconnect must not be logged at error level: %s", logs)
	}

	code, logs = run(fmt.Errorf("boom"))
	if code != http.StatusInternalServerError || !strings.Contains(logs, `"level":"ERROR"`) {
		t.Errorf("other errors must still be logged: %d %s", code, logs)
	}
}
