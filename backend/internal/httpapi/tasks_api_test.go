package httpapi_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"konkoor/internal/httpapi"
	"konkoor/internal/plans"
	"konkoor/internal/testdb"
)

func TestTasks_ValidationAndSubjectChecksOverHTTP(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	sid := cn.createStudent("Sara").Student.ID
	other := cn.createStudent("Other").Student.ID
	mine := cn.createSubject(sid, "Math")
	theirs := cn.createSubject(other, "Math")
	pid := itoa(cn.createPlan(sid, "2026-10-10", "2026-10-23").ID)
	url := "/api/v1/plans/" + pid + "/tasks"

	bad := cn.do(http.MethodPost, url, []map[string]any{
		{"subject_id": mine, "title": "ok", "task_type": "test", "target_value": 10, "unit": "question"},
		{"subject_id": mine, "title": "", "task_type": "test", "target_value": 0, "unit": "page"},
	})
	fields := decodeJSON[errEnvelope](t, bad).Error.Details["fields"].(map[string]any)
	if bad.Code != http.StatusBadRequest || fields["tasks[1].title"] != "required" || fields["tasks[1].target_value"] != "must_be_positive" ||
		fields["tasks[1].unit"] != "invalid_for_task_type" || fields["tasks[0].title"] != nil {
		t.Fatalf("validation = %d %v", bad.Code, fields)
	}
	if got := decodeJSON[planBody](t, cn.do(http.MethodGet, "/api/v1/plans/"+pid, nil)); len(got.Tasks) != 0 {
		t.Errorf("a rejected batch must insert nothing, found %d tasks", len(got.Tasks))
	}
	// Field validation runs first; the subject check (which needs the plan's student) follows. Another student's
	// subject is reported exactly like a missing one.
	foreign := cn.do(http.MethodPost, url, []map[string]any{
		{"subject_id": theirs, "title": "x", "task_type": "study", "target_value": 1, "unit": "item"},
	})
	fields = decodeJSON[errEnvelope](t, foreign).Error.Details["fields"].(map[string]any)
	if foreign.Code != http.StatusBadRequest || fields["tasks[0].subject_id"] != "unknown_subject" {
		t.Fatalf("foreign subject = %d %v", foreign.Code, fields)
	}
	for name, body := range map[string]any{"object": map[string]any{"title": "x"}, "empty": []any{}, "string": "x"} {
		if rec := cn.do(http.MethodPost, url, body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s body = %d", name, rec.Code)
		}
	}
}

// JSON that has the wrong type, overflows or is not JSON at all is a 400 (never a 500), and nothing is stored.
func TestTasks_WireTypeErrorsAre400(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	sid := cn.createStudent("Sara").Student.ID
	subj := cn.createSubject(sid, "Math")
	pid := itoa(cn.createPlan(sid, "2026-10-10", "2026-10-23").ID)
	url := "/api/v1/plans/" + pid + "/tasks"
	s := itoa(subj)
	item := func(overrides string) string {
		return `[{"subject_id":` + s + `,"title":"t","task_type":"study","target_value":5,"unit":"page"` + overrides + `}]`
	}
	withKey := func(key, val string) string {
		return `[{"subject_id":` + s + `,"title":"t","task_type":"study","target_value":5,"unit":"page","` + key + `":` + val + `}]`
	}
	for name, body := range map[string]string{
		"fractional weight":   withKey("weight", "1.5"),
		"string weight":       withKey("weight", `"2"`),
		"weight overflow":     withKey("weight", "1e30"),
		"weight int overflow": withKey("weight", "99999999999999999999"),
		"string subject_id":   `[{"subject_id":"` + s + `","title":"t","task_type":"study","target_value":5,"unit":"page"}]`,
		"fractional subject":  `[{"subject_id":1.5,"title":"t","task_type":"study","target_value":5,"unit":"page"}]`,
		"subject overflow":    `[{"subject_id":99999999999999999999,"title":"t","task_type":"study","target_value":5,"unit":"page"}]`,
		"string target":       `[{"subject_id":` + s + `,"title":"t","task_type":"study","target_value":"5","unit":"page"}]`,
		"target overflow":     `[{"subject_id":` + s + `,"title":"t","task_type":"study","target_value":1e999,"unit":"page"}]`,
		"number title":        `[{"subject_id":` + s + `,"title":5,"task_type":"study","target_value":5,"unit":"page"}]`,
		"object element":      `{"subject_id":` + s + `}`,
		"scalar element":      `[1]`,
		"malformed":           `[{"subject_id":`,
		"truncated array":     item("")[:len(item(""))-1],
		"null body":           `null`,
		"empty body":          ``,
	} {
		rec := cn.e.call(http.MethodPost, url, nil, cn.cookieOpt(), rawJSON(body))
		if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "validation_failed" {
			t.Errorf("%s: %d %s, want 400 validation_failed", name, rec.Code, rec.Body.String())
		}
	}
	if got := decodeJSON[planBody](t, cn.do(http.MethodGet, "/api/v1/plans/"+pid, nil)); len(got.Tasks) != 0 {
		t.Errorf("rejected bodies must insert nothing, found %d tasks", len(got.Tasks))
	}
}

// A missing or null target_value decodes to 0 (the service takes a plain float64) and is reported as
// must_be_positive; weight, when absent or null, defaults to 1.
func TestTasks_MissingTargetIsMustBePositiveAndWeightDefaults(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	sid := cn.createStudent("Sara").Student.ID
	subj := itoa(cn.createSubject(sid, "Math"))
	pid := itoa(cn.createPlan(sid, "2026-10-10", "2026-10-23").ID)
	url := "/api/v1/plans/" + pid + "/tasks"

	for name, body := range map[string]string{
		"missing": `[{"subject_id":` + subj + `,"title":"t","task_type":"study","unit":"page"}]`,
		"null":    `[{"subject_id":` + subj + `,"title":"t","task_type":"study","target_value":null,"unit":"page"}]`,
	} {
		rec := cn.e.call(http.MethodPost, url, nil, cn.cookieOpt(), rawJSON(body))
		fields, _ := decodeJSON[errEnvelope](t, rec).Error.Details["fields"].(map[string]any)
		if rec.Code != http.StatusBadRequest || fields["tasks[0].target_value"] != "must_be_positive" {
			t.Errorf("%s target_value = %d %s, want 400 must_be_positive", name, rec.Code, rec.Body.String())
		}
	}
	rec := cn.e.call(http.MethodPost, url, nil, cn.cookieOpt(),
		rawJSON(`[{"subject_id":`+subj+`,"title":"t","task_type":"study","target_value":5,"unit":"page","weight":null}]`))
	if made := decodeJSON[tasksBody](t, rec); rec.Code != http.StatusCreated || len(made.Tasks) != 1 || made.Tasks[0].Weight != 1 {
		t.Errorf("null weight = %d %s, want 201 with weight 1", rec.Code, rec.Body.String())
	}
}

// source, plan_id and student_id are not part of the wire shape: a client can neither mark a task as
// AI-made nor move it to another plan or student.
func TestTasks_ClientCannotSetSourcePlanOrStudent(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	sid := cn.createStudent("Sara").Student.ID
	other := cn.createStudent("Other").Student.ID
	subj := itoa(cn.createSubject(sid, "Math"))
	otherPlan := cn.createPlan(other, "2026-10-10", "2026-10-23")
	plan := cn.createPlan(sid, "2026-10-10", "2026-10-23")
	url := "/api/v1/plans/" + itoa(plan.ID) + "/tasks"

	rec := cn.e.call(http.MethodPost, url, nil, cn.cookieOpt(), rawJSON(
		`[{"subject_id":`+subj+`,"title":"t","task_type":"study","target_value":5,"unit":"page","source":"ai","plan_id":`+itoa(otherPlan.ID)+`,"student_id":`+itoa(other)+`,"id":987654}]`))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", rec.Code, rec.Body.String())
	}
	got := decodeJSON[planBody](t, cn.do(http.MethodGet, "/api/v1/plans/"+itoa(plan.ID), nil))
	if len(got.Tasks) != 1 || got.Tasks[0].Source != "counselor" || got.Tasks[0].ID == 987654 {
		t.Fatalf("created task = %+v", got.Tasks)
	}
	if o := decodeJSON[planBody](t, cn.do(http.MethodGet, "/api/v1/plans/"+itoa(otherPlan.ID), nil)); len(o.Tasks) != 0 {
		t.Fatalf("the task was attached to another plan: %+v", o.Tasks)
	}
	tid := itoa(got.Tasks[0].ID)
	rec = cn.e.call(http.MethodPatch, "/api/v1/tasks/"+tid, nil, cn.cookieOpt(),
		rawJSON(`{"title":"renamed","source":"ai","plan_id":`+itoa(otherPlan.ID)+`,"student_id":`+itoa(other)+`}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("patch = %d %s", rec.Code, rec.Body.String())
	}
	got = decodeJSON[planBody](t, cn.do(http.MethodGet, "/api/v1/plans/"+itoa(plan.ID), nil))
	if len(got.Tasks) != 1 || got.Tasks[0].Source != "counselor" {
		t.Fatalf("patched task = %+v", got.Tasks)
	}
	if o := decodeJSON[planBody](t, cn.do(http.MethodGet, "/api/v1/plans/"+itoa(otherPlan.ID), nil)); len(o.Tasks) != 0 {
		t.Fatalf("the patch moved the task to another plan: %+v", o.Tasks)
	}
	// A patch whose only keys are unknown has nothing to change.
	if rec := cn.e.call(http.MethodPatch, "/api/v1/tasks/"+tid, nil, cn.cookieOpt(), rawJSON(`{"source":"ai"}`)); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown-only patch = %d, want 400", rec.Code)
	}
}

func TestTasks_PatchAndDeleteOverHTTP(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	sid := cn.createStudent("Sara").Student.ID
	subj := cn.createSubject(sid, "Math")
	pid := itoa(cn.createPlan(sid, "2026-10-10", "2026-10-23").ID)
	made := decodeJSON[tasksBody](t, cn.do(http.MethodPost, "/api/v1/plans/"+pid+"/tasks", taskPayload(subj)))
	first, second := itoa(made.Tasks[0].ID), itoa(made.Tasks[1].ID)

	patch := cn.do(http.MethodPatch, "/api/v1/tasks/"+first, map[string]any{"target_value": 150.5, "title": " 150 tests "})
	body := decodeJSON[map[string]any](t, patch)
	if patch.Code != http.StatusOK || body["target_value"] != 150.5 || body["title"] != "150 tests" {
		t.Fatalf("patch = %d %v", patch.Code, patch.Body.String())
	}
	if rec := cn.do(http.MethodPatch, "/api/v1/tasks/"+first, map[string]any{"task_type": "study"}); rec.Code != http.StatusBadRequest {
		t.Errorf("study with the question unit = %d", rec.Code)
	}
	if rec := cn.do(http.MethodPatch, "/api/v1/tasks/"+first, map[string]any{}); rec.Code != http.StatusBadRequest {
		t.Errorf("empty patch = %d", rec.Code)
	}
	if rec := cn.do(http.MethodDelete, "/api/v1/tasks/"+first, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d", rec.Code)
	}
	if rec := cn.do(http.MethodDelete, "/api/v1/tasks/"+first, nil); rec.Code != http.StatusNotFound {
		t.Errorf("second delete = %d", rec.Code)
	}
	got := decodeJSON[planBody](t, cn.do(http.MethodGet, "/api/v1/plans/"+pid, nil))
	if len(got.Tasks) != 1 || itoa(got.Tasks[0].ID) != second {
		t.Errorf("remaining tasks = %+v", got.Tasks)
	}
}

// PATCH /tasks/:id: an explicit null on any column is a "required" field error (no column is nullable),
// wrongly typed or overflowing values are 400s, and a rejected patch leaves the task untouched.
func TestTaskPatch_NullsAndTypeErrors(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	sid := cn.createStudent("Sara").Student.ID
	subj := cn.createSubject(sid, "Math")
	pid := itoa(cn.createPlan(sid, "2026-10-10", "2026-10-23").ID)
	made := decodeJSON[tasksBody](t, cn.do(http.MethodPost, "/api/v1/plans/"+pid+"/tasks", taskPayload(subj)))
	url := "/api/v1/tasks/" + itoa(made.Tasks[0].ID)

	for field, body := range map[string]string{
		"subject_id":   `{"subject_id":null}`,
		"title":        `{"title":null}`,
		"task_type":    `{"task_type":null}`,
		"target_value": `{"target_value":null}`,
		"unit":         `{"unit":null}`,
		"weight":       `{"weight":null}`,
	} {
		rec := cn.e.call(http.MethodPatch, url, nil, cn.cookieOpt(), rawJSON(body))
		fields, _ := decodeJSON[errEnvelope](t, rec).Error.Details["fields"].(map[string]any)
		if rec.Code != http.StatusBadRequest || fields[field] != "required" {
			t.Errorf("null %s = %d %s, want 400 required", field, rec.Code, rec.Body.String())
		}
	}
	for name, body := range map[string]string{
		"fractional weight": `{"weight":1.5}`,
		"string weight":     `{"weight":"3"}`,
		"weight overflow":   `{"weight":1e30}`,
		"string subject":    `{"subject_id":"1"}`,
		"subject overflow":  `{"subject_id":99999999999999999999}`,
		"fractional subj":   `{"subject_id":2.5}`,
		"string target":     `{"target_value":"5"}`,
		"target overflow":   `{"target_value":1e999}`,
		"number title":      `{"title":5}`,
		"array":             `[]`,
		"malformed":         `{"title":`,
	} {
		rec := cn.e.call(http.MethodPatch, url, nil, cn.cookieOpt(), rawJSON(body))
		if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "validation_failed" {
			t.Errorf("%s = %d %s, want 400 validation_failed", name, rec.Code, rec.Body.String())
		}
	}
	for name, tc := range map[string]struct{ body, field, code string }{
		"zero target":     {`{"target_value":0}`, "target_value", "must_be_positive"},
		"negative target": {`{"target_value":-3}`, "target_value", "invalid"},
		"three decimals":  {`{"target_value":1.234}`, "target_value", "invalid"},
		"zero weight":     {`{"weight":0}`, "weight", "out_of_range"},
		"huge weight":     {`{"weight":9999999999}`, "weight", "out_of_range"},
		"unknown subject": {`{"subject_id":999999999}`, "subject_id", "unknown_subject"},
		"bad unit":        {`{"unit":"hour"}`, "unit", "invalid_choice"},
	} {
		rec := cn.e.call(http.MethodPatch, url, nil, cn.cookieOpt(), rawJSON(tc.body))
		fields, _ := decodeJSON[errEnvelope](t, rec).Error.Details["fields"].(map[string]any)
		if rec.Code != http.StatusBadRequest || fields[tc.field] != tc.code {
			t.Errorf("%s = %d %s, want 400 %s:%s", name, rec.Code, rec.Body.String(), tc.field, tc.code)
		}
	}
	got := decodeJSON[planBody](t, cn.do(http.MethodGet, "/api/v1/plans/"+pid, nil))
	if len(got.Tasks) != 2 || got.Tasks[0].Weight != 1 || got.Tasks[0].TargetValue != 100 || got.Tasks[0].SubjectName != "Math" {
		t.Errorf("rejected patches changed the task: %+v", got.Tasks)
	}
}

func TestTasks_BatchLimitAndMalformedIDs(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	sid := cn.createStudent("Sara").Student.ID
	subj := cn.createSubject(sid, "Math")
	pid := itoa(cn.createPlan(sid, "2026-10-10", "2026-10-23").ID)

	many := make([]map[string]any, 101)
	for i := range many {
		many[i] = map[string]any{"subject_id": subj, "title": "t", "task_type": "study", "target_value": 1, "unit": "item"}
	}
	rec := cn.do(http.MethodPost, "/api/v1/plans/"+pid+"/tasks", many)
	if rec.Code != http.StatusBadRequest || decodeJSON[errEnvelope](t, rec).Error.Details["fields"].(map[string]any)["body"] != "too_many" {
		t.Errorf("101 tasks = %d %s, want 400 body:too_many", rec.Code, rec.Body.String())
	}
	if rec := cn.do(http.MethodPost, "/api/v1/plans/"+pid+"/tasks", many[:100]); rec.Code != http.StatusCreated {
		t.Errorf("100 tasks = %d %s, want 201", rec.Code, rec.Body.String())
	}
	for _, p := range []string{"abc", "0", "007", "-1", "1.5", "99999999999999999999"} {
		for _, m := range []string{http.MethodPatch, http.MethodDelete} {
			if rec := cn.do(m, "/api/v1/tasks/"+p, map[string]any{"weight": 2}); rec.Code != http.StatusNotFound {
				t.Errorf("%s /tasks/%s = %d, want 404", m, p, rec.Code)
			}
		}
	}
	if rec := cn.do(http.MethodPost, "/api/v1/plans/abc/tasks", many[:1]); rec.Code != http.StatusNotFound {
		t.Errorf("POST /plans/abc/tasks = %d, want 404", rec.Code)
	}
	if rec := cn.do(http.MethodPatch, "/api/v1/tasks/999999999", map[string]any{"weight": 2}); rec.Code != http.StatusNotFound || errorCode(t, rec) != "not_found" {
		t.Errorf("unknown task = %d %s", rec.Code, rec.Body.String())
	}
}

// A database fault inside the plans service must come back as the generic 500 envelope: no SQLSTATE,
// driver text in the body, and exactly one "request failed" error log carrying the response's request id.
func TestPlanAndTaskRoutes_DatabaseFaultsAreGeneric500s(t *testing.T) {
	dead := testdb.New(t)
	dead.Close()
	e := newAuthEnvWith(t, func(d *httpapi.Deps, clock *fakeClock) {
		d.Plans = plans.New(dead, plans.Options{Location: time.UTC, Now: clock.Now})
	})
	cn := e.newCounselor("a@example.test")

	for _, r := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/api/v1/students/1/plans", nil},
		{http.MethodPost, "/api/v1/students/1/plans", map[string]any{"start_date": "2026-10-10", "end_date": "2026-10-23"}},
		{http.MethodGet, "/api/v1/plans/1", nil},
		{http.MethodPatch, "/api/v1/plans/1", map[string]any{"end_date": "2026-10-30"}},
		{http.MethodDelete, "/api/v1/plans/1", nil},
		{http.MethodPost, "/api/v1/plans/1/approve", nil},
		{http.MethodPost, "/api/v1/plans/1/cancel", nil},
		{http.MethodPost, "/api/v1/plans/1/tasks", taskPayload(1)},
		{http.MethodPatch, "/api/v1/tasks/1", map[string]any{"weight": 2}},
		{http.MethodDelete, "/api/v1/tasks/1", nil},
	} {
		e.logs.Reset()
		rec := cn.do(r.method, r.path, r.body)
		if rec.Code != http.StatusInternalServerError || errorCode(t, rec) != "internal_error" {
			t.Errorf("%s %s = %d %s, want 500 internal_error", r.method, r.path, rec.Code, rec.Body.String())
			continue
		}
		if n := strings.Count(e.logs.String(), `"msg":"request failed"`); n != 1 {
			t.Errorf("%s %s wrote %d request-failed logs, want 1: %s", r.method, r.path, n, e.logs.String())
		}
		if id := rec.Header().Get("X-Request-ID"); id == "" || !strings.Contains(e.logs.String(), `"request_id":"`+id+`"`) {
			t.Errorf("%s %s: error log does not carry request id %q: %s", r.method, r.path, id, e.logs.String())
		}
		for _, leak := range []string{"closed pool", "pgx", "SQLSTATE", "sql"} {
			if strings.Contains(strings.ToLower(rec.Body.String()), strings.ToLower(leak)) {
				t.Errorf("%s %s leaks %q: %s", r.method, r.path, leak, rec.Body.String())
			}
		}
	}
}
