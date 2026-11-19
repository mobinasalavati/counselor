package httpapi_test

import (
	"net/http"
	"strings"
	"testing"

	"konkoor/internal/auth"
	"konkoor/internal/httpapi"
)

func TestCreateStudent_ReturnsCredentialsOnceAndTheyWork(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")

	rec := cn.do(http.MethodPost, "/api/v1/students", map[string]any{
		"name": "Sara", "track": "math", "grade": "12", "target_rank": 500, "exam_date": "2027-06-20",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
	}
	out := decodeJSON[createdStudent](t, rec)
	if !auth.PlausibleToken(out.AccessToken) || out.AccessPath != "/s/"+out.AccessToken || !auth.ValidPin(out.Pin) {
		t.Fatalf("credentials = %+v", out)
	}
	// The PIN and link open the student's session.
	v := e.call(http.MethodPost, verifyURL(out.AccessToken), pinBody(out.Pin))
	if v.Code != http.StatusNoContent {
		t.Fatalf("verify-pin = %d %s", v.Code, v.Body.String())
	}
	me := e.call(http.MethodGet, "/api/v1/s/me", nil, withCookie(httpapi.StudentCookie, cookieFrom(v, httpapi.StudentCookie).Value))
	if me.Code != http.StatusOK {
		t.Fatalf("/s/me = %d", me.Code)
	}
	// Neither secret is ever logged.
	assertNoLeak(t, e.logs.String(), out.Pin, out.AccessToken)

	// The detail endpoint re-shows the link but never the PIN, and neither list nor detail has updated_at.
	detail := decodeJSON[map[string]any](t, cn.do(http.MethodGet, "/api/v1/students/"+itoa(out.Student.ID), nil))
	if detail["access_token"] != out.AccessToken || detail["access_path"] != out.AccessPath {
		t.Errorf("detail must re-show the access link: %v", detail)
	}
	for _, banned := range []string{"pin", "pin_hash", "updated_at", "failed_pin_attempts"} {
		if _, present := detail[banned]; present {
			t.Errorf("detail must not contain %q", banned)
		}
	}
	list := cn.do(http.MethodGet, "/api/v1/students", nil)
	if body := list.Body.String(); strings.Contains(body, out.AccessToken) || strings.Contains(body, "updated_at") {
		t.Errorf("list must not expose tokens or updated_at: %s", body)
	}
}

func TestCreateStudent_Validation(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")

	rec := cn.do(http.MethodPost, "/api/v1/students", map[string]any{"name": " ", "track": "math", "grade": "12", "exam_date": "x"})
	if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "validation_failed" {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	fields := decodeJSON[errEnvelope](t, rec).Error.Details["fields"].(map[string]any)
	if fields["name"] != "required" || fields["exam_date"] != "invalid_date" {
		t.Errorf("fields = %v", fields)
	}
	// A body that is not an object is invalid JSON for this endpoint.
	rec = cn.do(http.MethodPost, "/api/v1/students", "just a string")
	if rec.Code != http.StatusBadRequest || decodeJSON[errEnvelope](t, rec).Error.Details["fields"].(map[string]any)["body"] != "invalid_json" {
		t.Errorf("bad body: %d %s", rec.Code, rec.Body.String())
	}
}

func TestStudents_ListPatchArchiveRoundTrip(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	a, b := cn.createStudent("Zahra"), cn.createStudent("Ali")
	base := "/api/v1/students/"

	patch := cn.do(http.MethodPatch, base+itoa(a.Student.ID), map[string]any{"name": "Zahra K", "exam_date": "2027-06-20"})
	if patch.Code != http.StatusOK || decodeJSON[map[string]any](t, patch)["name"] != "Zahra K" {
		t.Fatalf("patch = %d %s", patch.Code, patch.Body.String())
	}
	cleared := cn.do(http.MethodPatch, base+itoa(a.Student.ID), map[string]any{"exam_date": nil})
	if cleared.Code != http.StatusOK || decodeJSON[map[string]any](t, cleared)["exam_date"] != nil {
		t.Fatalf("null must clear exam_date: %d %s", cleared.Code, cleared.Body.String())
	}
	if rec := cn.do(http.MethodPatch, base+itoa(a.Student.ID), "x"); rec.Code != http.StatusBadRequest {
		t.Errorf("string body = %d", rec.Code)
	}
	if rec := cn.do(http.MethodPatch, base+itoa(a.Student.ID), map[string]any{}); rec.Code != http.StatusBadRequest {
		t.Errorf("empty patch = %d", rec.Code)
	}

	if rec := cn.do(http.MethodPost, base+itoa(b.Student.ID)+"/archive", nil); rec.Code != http.StatusOK ||
		decodeJSON[map[string]any](t, rec)["is_archived"] != true {
		t.Fatalf("archive = %d %s", rec.Code, rec.Body.String())
	}
	type listBody struct {
		Students []struct {
			ID int64 `json:"id"`
		} `json:"students"`
	}
	live := decodeJSON[listBody](t, cn.do(http.MethodGet, "/api/v1/students", nil))
	if len(live.Students) != 1 || live.Students[0].ID != a.Student.ID {
		t.Fatalf("live list = %+v", live)
	}
	arch := decodeJSON[listBody](t, cn.do(http.MethodGet, "/api/v1/students?archived=true", nil))
	if len(arch.Students) != 1 || arch.Students[0].ID != b.Student.ID {
		t.Fatalf("archived list = %+v", arch)
	}
	if rec := cn.do(http.MethodGet, "/api/v1/students?archived=maybe", nil); rec.Code != http.StatusBadRequest {
		t.Errorf("bad archived flag = %d", rec.Code)
	}
}

// An explicit JSON null for a required profile field (name, track, grade) is a validation error, not
// "absent": otherwise {"name":null,"grade":"11"} would silently drop the name change.
func TestPatchStudent_ExplicitNullOnRequiredFieldsIsRejected(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	s := cn.createStudent("Sara")
	url := "/api/v1/students/" + itoa(s.Student.ID)

	for _, tc := range []struct {
		name string
		body string
		want []string // fields that must be reported as "required"
	}{
		{"name", `{"name":null}`, []string{"name"}},
		{"grade", `{"grade":null}`, []string{"grade"}},
		{"track", `{"track":null}`, []string{"track"}},
		{"null next to a valid field", `{"name":null,"grade":"11"}`, []string{"name"}},
		{"all three", `{"name":null,"track":null,"grade":null}`, []string{"name", "track", "grade"}},
	} {
		rec := e.call(http.MethodPatch, url, nil, withCookie(httpapi.CounselorCookie, cn.cookie), rawJSON(tc.body))
		if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "validation_failed" {
			t.Errorf("%s: status = %d %s, want 400 validation_failed", tc.name, rec.Code, rec.Body.String())
			continue
		}
		fields := decodeJSON[errEnvelope](t, rec).Error.Details["fields"].(map[string]any)
		for _, f := range tc.want {
			if fields[f] != "required" {
				t.Errorf("%s: fields = %v, want %s=required", tc.name, fields, f)
			}
		}
	}
	// Nothing was applied by any of the rejected requests (including the valid grade next to a null name).
	detail := decodeJSON[map[string]any](t, cn.do(http.MethodGet, url, nil))
	if detail["name"] != "Sara" || detail["track"] != "math" || detail["grade"] != "12" {
		t.Fatalf("rejected patches changed the student: %v", detail)
	}

	// Absent keys still work, and so do real values.
	if rec := cn.do(http.MethodPatch, url, map[string]any{"grade": "11"}); rec.Code != http.StatusOK || decodeJSON[map[string]any](t, rec)["grade"] != "11" {
		t.Errorf("grade only = %d %s", rec.Code, rec.Body.String())
	}
	rec := cn.do(http.MethodPatch, url, map[string]any{"name": "Sara K", "track": "science"})
	got := decodeJSON[map[string]any](t, rec)
	if rec.Code != http.StatusOK || got["name"] != "Sara K" || got["track"] != "science" || got["grade"] != "11" {
		t.Errorf("name+track = %d %s", rec.Code, rec.Body.String())
	}
	// null still clears the two nullable fields.
	if rec := cn.do(http.MethodPatch, url, map[string]any{"target_rank": nil, "exam_date": nil}); rec.Code != http.StatusOK {
		t.Errorf("clearing nullable fields = %d %s", rec.Code, rec.Body.String())
	}
	// A wrongly typed value is invalid JSON, as before.
	if rec := cn.do(http.MethodPatch, url, map[string]any{"name": 5}); rec.Code != http.StatusBadRequest {
		t.Errorf("name=5 = %d", rec.Code)
	}
}

func TestStudents_AnotherCounselorsStudentIsA404EverywhereAndUnchanged(t *testing.T) {
	e := newAuthEnv(t)
	owner, intruder := e.newCounselor("a@example.test"), e.newCounselor("b@example.test")
	s := owner.createStudent("Sara")
	subj := owner.createSubject(s.Student.ID, "Math")
	id := itoa(s.Student.ID)

	for _, r := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/api/v1/students/" + id, nil},
		{http.MethodPatch, "/api/v1/students/" + id, map[string]any{"name": "Hijack"}},
		{http.MethodPost, "/api/v1/students/" + id + "/archive", nil},
		{http.MethodGet, "/api/v1/students/" + id + "/subjects", nil},
		{http.MethodPost, "/api/v1/students/" + id + "/subjects", []map[string]any{{"name": "X", "baseline_level": "weak"}}},
		{http.MethodPatch, "/api/v1/subjects/" + itoa(subj), map[string]any{"name": "Hijack"}},
		{http.MethodPost, "/api/v1/subjects/" + itoa(subj) + "/archive", nil},
		{http.MethodPost, "/api/v1/students/" + id + "/pin", map[string]any{}},
	} {
		rec := intruder.do(r.method, r.path, r.body)
		if rec.Code != http.StatusNotFound || errorCode(t, rec) != "not_found" {
			t.Errorf("%s %s = %d %s, want 404 not_found", r.method, r.path, rec.Code, rec.Body.String())
		}
	}
	detail := decodeJSON[map[string]any](t, owner.do(http.MethodGet, "/api/v1/students/"+id, nil))
	if detail["name"] != "Sara" || detail["is_archived"] != false {
		t.Fatalf("the intruder changed something: %v", detail)
	}
	if rec := owner.do(http.MethodGet, "/api/v1/students/abc", nil); rec.Code != http.StatusNotFound {
		t.Errorf("malformed id = %d, want 404", rec.Code)
	}
}

func TestStudentDetail_ShowsPinLockToTheCounselor(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	s := cn.createStudent("Sara")
	wrong := "0000"
	if s.Pin == wrong {
		wrong = "1111"
	}
	for i := 0; i < auth.MaxPinAttempts; i++ {
		e.call(http.MethodPost, verifyURL(s.AccessToken), pinBody(wrong))
	}
	detail := decodeJSON[map[string]any](t, cn.do(http.MethodGet, "/api/v1/students/"+itoa(s.Student.ID), nil))
	if detail["pin_locked_until"] == nil {
		t.Fatalf("lock must be visible to the counselor: %v", detail)
	}
}
