package httpapi_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"konkoor/internal/httpapi"
)

// counselorClient sends requests with one counselor's session cookie.
type counselorClient struct {
	e      *authEnv
	id     int64
	cookie string
}

// newCounselor seeds a counselor and logs in (login is limited to 5/minute per IP, so a test
// creates at most a few clients).
func (e *authEnv) newCounselor(email string) *counselorClient {
	e.t.Helper()
	c := e.seedCounselor(email)
	return &counselorClient{e: e, id: c.ID, cookie: e.loginCounselor(email)}
}

func (c *counselorClient) do(method, target string, body any) *httptest.ResponseRecorder {
	c.e.t.Helper()
	return c.e.call(method, target, body, withCookie(httpapi.CounselorCookie, c.cookie))
}

type createdStudent struct {
	Student struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	} `json:"student"`
	Pin         string `json:"pin"`
	AccessToken string `json:"access_token"`
	AccessPath  string `json:"access_path"`
}

func (c *counselorClient) createStudent(name string) createdStudent {
	c.e.t.Helper()
	rec := c.do(http.MethodPost, "/api/v1/students", map[string]any{"name": name, "track": "math", "grade": "12"})
	if rec.Code != http.StatusCreated {
		c.e.t.Fatalf("create student: %d %s", rec.Code, rec.Body.String())
	}
	return decodeJSON[createdStudent](c.e.t, rec)
}

type subjectsBody struct {
	Subjects []struct {
		ID         int64  `json:"id"`
		Name       string `json:"name"`
		IsArchived bool   `json:"is_archived"`
	} `json:"subjects"`
}

func (c *counselorClient) createSubject(studentID int64, name string) int64 {
	c.e.t.Helper()
	rec := c.do(http.MethodPost, "/api/v1/students/"+itoa(studentID)+"/subjects",
		[]map[string]any{{"name": name, "baseline_level": "medium"}})
	if rec.Code != http.StatusCreated {
		c.e.t.Fatalf("create subject: %d %s", rec.Code, rec.Body.String())
	}
	return decodeJSON[subjectsBody](c.e.t, rec).Subjects[0].ID
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	return decodeJSON[errEnvelope](t, rec).Error.Code
}

// rawJSON replaces the request body with literal JSON text, for bodies json.Marshal cannot produce
// from a map without losing the distinction under test (for example an explicit null next to other keys).
func rawJSON(body string) reqOpt {
	return func(r *http.Request) {
		r.Body = io.NopCloser(strings.NewReader(body))
		r.ContentLength = int64(len(body))
		r.Header.Set("Content-Type", "application/json")
	}
}

// cookieOpt attaches this counselor's session cookie, for calls that also need a raw body or header option.
func (c *counselorClient) cookieOpt() reqOpt { return withCookie(httpapi.CounselorCookie, c.cookie) }
