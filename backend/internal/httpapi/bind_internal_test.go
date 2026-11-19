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
