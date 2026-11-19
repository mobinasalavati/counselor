package httpapi_test

import (
	"net/http"
	"strings"
	"testing"

	"konkoor/internal/httpapi"
)

// bodyLimit mirrors the unexported maxBodyBytes of BodyLimit (64 KiB).
const bodyLimit = 64 << 10

// studentJSONOfSize returns a valid create-student body of exactly n bytes; the padding sits in an
// unknown key, which the decoder ignores, so only the size decides the outcome.
func studentJSONOfSize(t *testing.T, n int) string {
	t.Helper()
	const head = `{"name":"Sara","track":"math","grade":"12","pad":"`
	const tail = `"}`
	if n < len(head)+len(tail) {
		t.Fatalf("size %d too small", n)
	}
	return head + strings.Repeat("a", n-len(head)-len(tail)) + tail
}

func TestOversizedBodyIs413PayloadTooLarge(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	s := cn.createStudent("Sara")
	subj := cn.createSubject(s.Student.ID, "Math")
	cookie := withCookie(httpapi.CounselorCookie, cn.cookie)

	over := studentJSONOfSize(t, bodyLimit+1)
	pad := strings.Repeat("a", bodyLimit)
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPost, "/api/v1/students", over},
		{http.MethodPatch, "/api/v1/students/" + itoa(s.Student.ID), `{"name":"` + pad + `"}`},
		{http.MethodPost, "/api/v1/students/" + itoa(s.Student.ID) + "/subjects", `[{"name":"` + pad + `","baseline_level":"weak"}]`},
		{http.MethodPatch, "/api/v1/subjects/" + itoa(subj), `{"note":"` + pad + `"}`},
		{http.MethodPost, "/api/v1/students/" + itoa(s.Student.ID) + "/pin", `{"pin":"` + pad + `"}`},
	} {
		rec := e.call(tc.method, tc.path, nil, cookie, rawJSON(tc.body))
		if rec.Code != http.StatusRequestEntityTooLarge || errorCode(t, rec) != "payload_too_large" {
			t.Errorf("%s %s = %d %s, want 413 payload_too_large", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}
	got := decodeJSON[errEnvelope](t, e.call(http.MethodPost, "/api/v1/students", nil, cookie, rawJSON(over)))
	if got.Error.Message == "" || got.Error.Details == nil {
		t.Errorf("413 must use the standard envelope: %+v", got)
	}

	// Exactly at the limit still works; malformed JSON is still a 400 invalid_json.
	if rec := e.call(http.MethodPost, "/api/v1/students", nil, cookie, rawJSON(studentJSONOfSize(t, bodyLimit))); rec.Code != http.StatusCreated {
		t.Errorf("body at the limit = %d, want 201", rec.Code)
	}
	rec := e.call(http.MethodPost, "/api/v1/students", nil, cookie, rawJSON(`{"name":`))
	if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "validation_failed" ||
		decodeJSON[errEnvelope](t, rec).Error.Details["fields"].(map[string]any)["body"] != "invalid_json" {
		t.Errorf("malformed JSON = %d %s, want 400 invalid_json", rec.Code, rec.Body.String())
	}
}

func TestStudents_IntruderListsAreEmpty(t *testing.T) {
	e := newAuthEnv(t)
	owner, intruder := e.newCounselor("a@example.test"), e.newCounselor("b@example.test")
	owner.createStudent("Sara")
	old := owner.createStudent("Old")
	owner.do(http.MethodPost, "/api/v1/students/"+itoa(old.Student.ID)+"/archive", nil)

	for _, path := range []string{"/api/v1/students", "/api/v1/students?archived=true"} {
		rec := intruder.do(http.MethodGet, path, nil)
		got := decodeJSON[struct {
			Students []any `json:"students"`
		}](t, rec)
		if rec.Code != http.StatusOK || got.Students == nil || len(got.Students) != 0 {
			t.Errorf("%s = %d %s, want an empty list", path, rec.Code, rec.Body.String())
		}
	}
}

func TestSubjects_ExtraHTTPCases(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	s := cn.createStudent("Sara")
	subj := cn.createSubject(s.Student.ID, "Math")

	if rec := cn.do(http.MethodPatch, "/api/v1/subjects/999999999", map[string]any{"name": "X"}); rec.Code != http.StatusNotFound || errorCode(t, rec) != "not_found" {
		t.Errorf("patch unknown subject = %d %s, want 404", rec.Code, rec.Body.String())
	}
	if rec := cn.do(http.MethodPost, "/api/v1/subjects/999999999/archive", nil); rec.Code != http.StatusNotFound || errorCode(t, rec) != "not_found" {
		t.Errorf("archive unknown subject = %d %s, want 404", rec.Code, rec.Body.String())
	}

	rec := cn.do(http.MethodPatch, "/api/v1/subjects/"+itoa(subj), map[string]any{})
	if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "validation_failed" ||
		decodeJSON[errEnvelope](t, rec).Error.Details["fields"].(map[string]any)["body"] != "no_fields" {
		t.Errorf("empty subject patch = %d %s, want 400 body:no_fields", rec.Code, rec.Body.String())
	}

	many := make([]map[string]any, 51)
	for i := range many {
		many[i] = map[string]any{"name": "Subject " + itoa(int64(i)), "baseline_level": "weak"}
	}
	rec = cn.do(http.MethodPost, "/api/v1/students/"+itoa(s.Student.ID)+"/subjects", many)
	if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "validation_failed" ||
		decodeJSON[errEnvelope](t, rec).Error.Details["fields"].(map[string]any)["body"] != "too_many" {
		t.Errorf("51 subjects = %d %s, want 400 body:too_many", rec.Code, rec.Body.String())
	}
}

// OriginCheck rejects every non-GET request without an Origin header; the new routes sit behind it.
func TestWorkspaceMutationsWithoutOriginAreForbidden(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	s := cn.createStudent("Sara")
	subj := cn.createSubject(s.Student.ID, "Math")
	sid := itoa(s.Student.ID)

	for _, tc := range []struct {
		method, path string
		body         any
	}{
		{http.MethodPost, "/api/v1/students", map[string]any{"name": "N", "track": "math", "grade": "12"}},
		{http.MethodPatch, "/api/v1/students/" + sid, map[string]any{"name": "Hijack"}},
		{http.MethodPost, "/api/v1/students/" + sid + "/archive", nil},
		{http.MethodPost, "/api/v1/students/" + sid + "/subjects", []map[string]any{{"name": "X", "baseline_level": "weak"}}},
		{http.MethodPatch, "/api/v1/subjects/" + itoa(subj), map[string]any{"name": "Hijack"}},
		{http.MethodPost, "/api/v1/subjects/" + itoa(subj) + "/archive", nil},
	} {
		rec := e.call(tc.method, tc.path, tc.body, withCookie(httpapi.CounselorCookie, cn.cookie), noOrigin())
		if rec.Code != http.StatusForbidden || errorCode(t, rec) != "origin_not_allowed" {
			t.Errorf("%s %s without Origin = %d %s, want 403 origin_not_allowed", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}
	detail := decodeJSON[map[string]any](t, cn.do(http.MethodGet, "/api/v1/students/"+sid, nil))
	if detail["name"] != "Sara" || detail["is_archived"] != false {
		t.Errorf("a forbidden request changed the student: %v", detail)
	}
	if got := decodeJSON[subjectsBody](t, cn.do(http.MethodGet, "/api/v1/students/"+sid+"/subjects", nil)); len(got.Subjects) != 1 || got.Subjects[0].Name != "Math" {
		t.Errorf("a forbidden request changed the subjects: %+v", got)
	}
	if list := decodeJSON[struct {
		Students []any `json:"students"`
	}](t, cn.do(http.MethodGet, "/api/v1/students", nil)); len(list.Students) != 1 {
		t.Errorf("a forbidden create added a student: %+v", list)
	}
}

func TestWorkspaceResponsesAreNoStore(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	s := cn.createStudent("Sara")
	subj := cn.createSubject(s.Student.ID, "Math")
	sid := itoa(s.Student.ID)

	for _, path := range []string{
		"/api/v1/students", "/api/v1/students/" + sid, "/api/v1/students/" + sid + "/subjects",
	} {
		rec := cn.do(http.MethodGet, path, nil)
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("GET %s = %d, Cache-Control %q, want 200 no-store", path, rec.Code, rec.Header().Get("Cache-Control"))
		}
	}
	rec := cn.do(http.MethodPatch, "/api/v1/subjects/"+itoa(subj), map[string]any{"note": "n"})
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("PATCH subject = %d, Cache-Control %q, want 200 no-store", rec.Code, rec.Header().Get("Cache-Control"))
	}
}
