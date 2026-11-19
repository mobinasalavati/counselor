package httpapi_test

import (
	"net/http"
	"testing"

	"konkoor/internal/httpapi"
)

func TestSubjects_BatchCreateListPatchArchive(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	s := cn.createStudent("Sara")
	base := "/api/v1/students/" + itoa(s.Student.ID) + "/subjects"

	rec := cn.do(http.MethodPost, base, []map[string]any{
		{"name": "Math", "baseline_level": "weak", "resource": "Gaj"},
		{"name": "Physics", "baseline_level": "good"},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", rec.Code, rec.Body.String())
	}
	made := decodeJSON[subjectsBody](t, rec)
	if len(made.Subjects) != 2 || made.Subjects[0].Name != "Math" {
		t.Fatalf("made = %+v", made)
	}
	mathID := itoa(made.Subjects[0].ID)

	patch := cn.do(http.MethodPatch, "/api/v1/subjects/"+mathID, map[string]any{"baseline_level": "medium", "resource": nil})
	if patch.Code != http.StatusOK {
		t.Fatalf("patch = %d %s", patch.Code, patch.Body.String())
	}
	body := decodeJSON[map[string]any](t, patch)
	if body["baseline_level"] != "medium" || body["resource"] != nil {
		t.Errorf("patched = %v", body)
	}
	if rec := cn.do(http.MethodPost, "/api/v1/subjects/"+mathID+"/archive", nil); rec.Code != http.StatusOK {
		t.Fatalf("archive = %d", rec.Code)
	}
	live := decodeJSON[subjectsBody](t, cn.do(http.MethodGet, base, nil))
	if len(live.Subjects) != 1 || live.Subjects[0].Name != "Physics" {
		t.Errorf("live = %+v", live)
	}
	old := decodeJSON[subjectsBody](t, cn.do(http.MethodGet, base+"?archived=true", nil))
	if len(old.Subjects) != 1 || !old.Subjects[0].IsArchived {
		t.Errorf("archived = %+v", old)
	}
}

func TestSubjects_ErrorsMapToTheEnvelope(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	s := cn.createStudent("Sara")
	base := "/api/v1/students/" + itoa(s.Student.ID) + "/subjects"
	cn.createSubject(s.Student.ID, "Math")

	dup := cn.do(http.MethodPost, base, []map[string]any{{"name": "Chem", "baseline_level": "weak"}, {"name": "Math", "baseline_level": "weak"}})
	if dup.Code != http.StatusConflict || errorCode(t, dup) != "subject_name_taken" {
		t.Fatalf("duplicate = %d %s", dup.Code, dup.Body.String())
	}
	if idx := decodeJSON[errEnvelope](t, dup).Error.Details["index"]; idx != float64(1) {
		t.Errorf("details.index = %v, want 1", idx)
	}
	if left := decodeJSON[subjectsBody](t, cn.do(http.MethodGet, base, nil)); len(left.Subjects) != 1 {
		t.Errorf("the failed batch must not leave Chem behind: %+v", left)
	}

	bad := cn.do(http.MethodPost, base, []map[string]any{{"name": "", "baseline_level": "expert"}})
	fields := decodeJSON[errEnvelope](t, bad).Error.Details["fields"].(map[string]any)
	if bad.Code != http.StatusBadRequest || fields["subjects[0].name"] != "required" || fields["subjects[0].baseline_level"] != "invalid_choice" {
		t.Errorf("validation = %d %v", bad.Code, fields)
	}
	if rec := cn.do(http.MethodPost, base, []map[string]any{}); rec.Code != http.StatusBadRequest {
		t.Errorf("empty batch = %d", rec.Code)
	}
	if rec := cn.do(http.MethodPost, base, map[string]any{"name": "Not an array"}); rec.Code != http.StatusBadRequest {
		t.Errorf("object instead of array = %d", rec.Code)
	}

	cn.do(http.MethodPost, "/api/v1/students/"+itoa(s.Student.ID)+"/archive", nil)
	arch := cn.do(http.MethodPost, base, []map[string]any{{"name": "Bio", "baseline_level": "weak"}})
	if arch.Code != http.StatusConflict || errorCode(t, arch) != "student_archived" {
		t.Errorf("archived student = %d %s", arch.Code, arch.Body.String())
	}
}

// An explicit null for name or baseline_level is a "required" validation error, not "absent".
func TestPatchSubject_ExplicitNullOnRequiredFieldsIsRejected(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	s := cn.createStudent("Sara")
	subj := cn.createSubject(s.Student.ID, "Math")
	url := "/api/v1/subjects/" + itoa(subj)

	for _, tc := range []struct{ body, field string }{
		{`{"name":null}`, "name"},
		{`{"baseline_level":null}`, "baseline_level"},
		{`{"name":null,"baseline_level":"weak"}`, "name"},
	} {
		rec := e.call(http.MethodPatch, url, nil, withCookie(httpapi.CounselorCookie, cn.cookie), rawJSON(tc.body))
		if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "validation_failed" {
			t.Errorf("%s: %d %s", tc.body, rec.Code, rec.Body.String())
			continue
		}
		if fields := decodeJSON[errEnvelope](t, rec).Error.Details["fields"].(map[string]any); fields[tc.field] != "required" {
			t.Errorf("%s: fields = %v", tc.body, fields)
		}
	}
	got := decodeJSON[map[string]any](t, cn.do(http.MethodPost, "/api/v1/subjects/"+itoa(subj)+"/archive", nil))
	if got["name"] != "Math" || got["baseline_level"] != "medium" {
		t.Fatalf("rejected patches changed the subject: %v", got)
	}
}
