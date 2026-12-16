package httpapi_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"konkoor/internal/httpapi"
	"konkoor/internal/plans"
)

type planBody struct {
	ID             int64   `json:"id"`
	StudentID      int64   `json:"student_id"`
	Status         string  `json:"status"`
	StartDate      string  `json:"start_date"`
	EndDate        string  `json:"end_date"`
	PlannedEndDate *string `json:"planned_end_date"`
	ActivatedAt    *string `json:"activated_at"`
	CompletedAt    *string `json:"completed_at"`
	Tasks          []struct {
		ID          int64   `json:"id"`
		SubjectName string  `json:"subject_name"`
		Weight      int     `json:"weight"`
		TargetValue float64 `json:"target_value"`
		Source      string  `json:"source"`
	} `json:"tasks"`
}

type tasksBody struct {
	Tasks []struct {
		ID     int64 `json:"id"`
		Weight int   `json:"weight"`
	} `json:"tasks"`
}

func (c *counselorClient) createPlan(studentID int64, start, end string) planBody {
	c.e.t.Helper()
	rec := c.do(http.MethodPost, "/api/v1/students/"+itoa(studentID)+"/plans", map[string]any{"start_date": start, "end_date": end})
	if rec.Code != http.StatusCreated {
		c.e.t.Fatalf("create plan: %d %s", rec.Code, rec.Body.String())
	}
	return decodeJSON[planBody](c.e.t, rec)
}

func taskPayload(subjectID int64) []map[string]any {
	return []map[string]any{
		{"subject_id": subjectID, "title": "100 tests", "task_type": "test", "target_value": 100, "unit": "question"},
		{"subject_id": subjectID, "title": "Chapters 3-7", "task_type": "study", "target_value": 5, "unit": "chapter", "weight": 2},
	}
}

func (c *counselorClient) planStatus(id int64) string {
	c.e.t.Helper()
	return decodeJSON[planBody](c.e.t, c.do(http.MethodGet, "/api/v1/plans/"+itoa(id), nil)).Status
}

// insertPlan seeds a plan directly (statuses the API cannot reach yet, such as completed).
func (e *authEnv) insertPlan(studentID int64, status, start, end string) int64 {
	e.t.Helper()
	s, _ := time.Parse("2006-01-02", start)
	en, _ := time.Parse("2006-01-02", end)
	var id int64
	err := e.pool.QueryRow(context.Background(),
		`INSERT INTO study_plans (student_id, start_date, end_date, status, activated_at, completed_at)
		 VALUES ($1, $2, $3, $4::text,
		         CASE WHEN $4::text IN ('active', 'completed') THEN now() END,
		         CASE WHEN $4::text = 'completed' THEN now() END) RETURNING id`, studentID, s, en, status).Scan(&id)
	if err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *authEnv) insertTask(planID, studentID, subjectID int64) {
	e.t.Helper()
	_, err := e.pool.Exec(context.Background(),
		`INSERT INTO tasks (plan_id, student_id, subject_id, title, task_type, target_value, unit)
		 VALUES ($1, $2, $3, 'Tests', 'test', 10, 'question')`, planID, studentID, subjectID)
	if err != nil {
		e.t.Fatal(err)
	}
}

func TestPlanLifecycle_EndToEnd(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	st := cn.createStudent("Sara")
	sid := st.Student.ID
	subj := cn.createSubject(sid, "Math")

	plan := cn.createPlan(sid, "2026-10-10", "2026-10-23")
	if plan.Status != "draft" || plan.ActivatedAt != nil || plan.StudentID != sid {
		t.Fatalf("created plan = %+v", plan)
	}
	pid := itoa(plan.ID)

	if rec := cn.do(http.MethodPost, "/api/v1/plans/"+pid+"/approve", nil); rec.Code != http.StatusConflict || errorCode(t, rec) != "plan_empty" {
		t.Fatalf("approving an empty plan = %d %s", rec.Code, rec.Body.String())
	}

	rec := cn.do(http.MethodPost, "/api/v1/plans/"+pid+"/tasks", taskPayload(subj))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create tasks = %d %s", rec.Code, rec.Body.String())
	}
	made := decodeJSON[tasksBody](t, rec)
	if len(made.Tasks) != 2 || made.Tasks[0].Weight != 1 || made.Tasks[1].Weight != 2 {
		t.Fatalf("tasks = %+v", made)
	}
	if rec := cn.do(http.MethodPatch, "/api/v1/tasks/"+itoa(made.Tasks[0].ID), map[string]any{"weight": 3}); rec.Code != http.StatusOK {
		t.Fatalf("patch task = %d %s", rec.Code, rec.Body.String())
	}
	got := decodeJSON[planBody](t, cn.do(http.MethodGet, "/api/v1/plans/"+pid, nil))
	if len(got.Tasks) != 2 || got.Tasks[0].Weight != 3 || got.Tasks[0].SubjectName != "Math" || got.Tasks[0].Source != "counselor" {
		t.Fatalf("detail = %+v", got)
	}

	approve := cn.do(http.MethodPost, "/api/v1/plans/"+pid+"/approve", nil) // no body at all is fine
	if approve.Code != http.StatusOK {
		t.Fatalf("approve = %d %s", approve.Code, approve.Body.String())
	}
	if a := decodeJSON[planBody](t, approve); a.Status != "active" || a.ActivatedAt == nil || a.CompletedAt != nil {
		t.Fatalf("approved plan = %+v", a)
	}

	// Sending/activating a plan keeps its tasks editable by the counselor.
	if rec := cn.do(http.MethodPost, "/api/v1/plans/"+pid+"/tasks", taskPayload(subj)); rec.Code != http.StatusCreated {
		t.Fatalf("add active tasks = %d %s", rec.Code, rec.Body.String())
	}
	if rec := cn.do(http.MethodPatch, "/api/v1/tasks/"+itoa(made.Tasks[0].ID), map[string]any{"weight": 5}); rec.Code != http.StatusOK {
		t.Fatalf("edit active task = %d %s", rec.Code, rec.Body.String())
	}
	if rec := cn.do(http.MethodDelete, "/api/v1/tasks/"+itoa(made.Tasks[0].ID), nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete unreported active task = %d %s", rec.Code, rec.Body.String())
	}
	// Deleting or approving the plan itself still requires a draft.
	for _, r := range []struct {
		method, path string
		body         any
	}{
		{http.MethodDelete, "/api/v1/plans/" + pid, nil},
		{http.MethodPost, "/api/v1/plans/" + pid + "/approve", nil},
	} {
		rec := cn.do(r.method, r.path, r.body)
		if rec.Code != http.StatusConflict || errorCode(t, rec) != "plan_not_draft" {
			t.Errorf("%s %s = %d %s, want 409 plan_not_draft", r.method, r.path, rec.Code, rec.Body.String())
		}
	}
	// A duplicate approve reports the status the plan is in now.
	if dup := cn.do(http.MethodPost, "/api/v1/plans/"+pid+"/approve", nil); decodeJSON[errEnvelope](t, dup).Error.Details["status"] != "active" {
		t.Errorf("duplicate approve details = %s", dup.Body.String())
	}

	detail := decodeJSON[map[string]any](t, cn.do(http.MethodGet, "/api/v1/students/"+itoa(sid), nil))
	if ap, _ := detail["active_plan"].(map[string]any); ap == nil || ap["id"] != float64(plan.ID) {
		t.Errorf("student detail must show the active plan: %v", detail["active_plan"])
	}
	if p := cn.do(http.MethodPatch, "/api/v1/plans/"+pid, map[string]any{"end_date": "2026-10-30"}); p.Code != http.StatusOK ||
		decodeJSON[planBody](t, p).EndDate != "2026-10-30" {
		t.Errorf("an active plan's end date can move: %d %s", p.Code, p.Body.String())
	}

	cancel := cn.do(http.MethodPost, "/api/v1/plans/"+pid+"/cancel", nil)
	if cancel.Code != http.StatusOK || decodeJSON[planBody](t, cancel).Status != "cancelled" {
		t.Fatalf("cancel = %d %s", cancel.Code, cancel.Body.String())
	}
	dup := cn.do(http.MethodPost, "/api/v1/plans/"+pid+"/cancel", nil)
	if dup.Code != http.StatusConflict || errorCode(t, dup) != "plan_not_cancellable" ||
		decodeJSON[errEnvelope](t, dup).Error.Details["status"] != "cancelled" {
		t.Errorf("second cancel = %d %s", dup.Code, dup.Body.String())
	}
	if rec := cn.do(http.MethodPatch, "/api/v1/plans/"+pid, map[string]any{"end_date": "2026-11-30"}); rec.Code != http.StatusConflict || errorCode(t, rec) != "plan_not_editable" {
		t.Errorf("patch of a cancelled plan = %d %s", rec.Code, rec.Body.String())
	}

	type history struct {
		Plans []planBody `json:"plans"`
	}
	list := decodeJSON[history](t, cn.do(http.MethodGet, "/api/v1/students/"+itoa(sid)+"/plans", nil))
	if len(list.Plans) != 1 || list.Plans[0].Status != "cancelled" {
		t.Errorf("history = %+v", list)
	}
}

func TestPlanDraft_CreateValidationDuplicateDeleteAndFreeSlot(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	sid := cn.createStudent("Sara").Student.ID
	base := "/api/v1/students/" + itoa(sid) + "/plans"

	bad := cn.do(http.MethodPost, base, map[string]any{"start_date": "2026-10-10", "end_date": "2026-10-09"})
	fields := decodeJSON[errEnvelope](t, bad).Error.Details["fields"].(map[string]any)
	if bad.Code != http.StatusBadRequest || fields["end_date"] != "before_start" {
		t.Fatalf("validation = %d %v", bad.Code, fields)
	}
	plan := cn.createPlan(sid, "2026-10-10", "2026-10-23")
	dup := cn.do(http.MethodPost, base, map[string]any{"start_date": "2026-11-01", "end_date": "2026-11-14"})
	if dup.Code != http.StatusConflict || errorCode(t, dup) != "draft_plan_exists" {
		t.Fatalf("second draft = %d %s", dup.Code, dup.Body.String())
	}
	if rec := cn.do(http.MethodDelete, "/api/v1/plans/"+itoa(plan.ID), nil); rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Fatalf("delete = %d %q", rec.Code, rec.Body.String())
	}
	if rec := cn.do(http.MethodGet, "/api/v1/plans/"+itoa(plan.ID), nil); rec.Code != http.StatusNotFound {
		t.Errorf("deleted plan = %d", rec.Code)
	}
	cn.createPlan(sid, "2026-11-01", "2026-11-14") // the draft slot is free again

	cn.do(http.MethodPost, "/api/v1/students/"+itoa(sid)+"/archive", nil)
	arch := cn.do(http.MethodPost, base, map[string]any{"start_date": "2026-12-01", "end_date": "2026-12-14"})
	if arch.Code != http.StatusConflict || errorCode(t, arch) != "student_archived" {
		t.Errorf("archived student = %d %s", arch.Code, arch.Body.String())
	}
}

// The roadmap's Phase 2 carry-over: all three database errors raised while approving are HTTP 409.
func TestApprove_DatabaseConflictsAreAll409(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")

	// 23505 uq_one_active_plan, then resolved by replace_active (complete + activate in one transaction).
	s1 := cn.createStudent("One").Student.ID
	subj1 := cn.createSubject(s1, "Math")
	old := e.insertPlan(s1, "active", "2026-10-01", "2026-10-14")
	e.insertTask(old, s1, subj1) // an active plan has tasks; completing it stores their analysis
	draft := cn.createPlan(s1, "2026-10-15", "2026-10-28").ID
	e.insertTask(draft, s1, subj1)
	rec := cn.do(http.MethodPost, "/api/v1/plans/"+itoa(draft)+"/approve", nil)
	if rec.Code != http.StatusConflict || errorCode(t, rec) != "active_plan_exists" {
		t.Fatalf("active exists = %d %s", rec.Code, rec.Body.String())
	}
	rec = cn.do(http.MethodPost, "/api/v1/plans/"+itoa(draft)+"/approve", map[string]any{"replace_active": true})
	if rec.Code != http.StatusOK || cn.planStatus(old) != "completed" || cn.planStatus(draft) != "active" {
		t.Fatalf("replace = %d %s (old=%s)", rec.Code, rec.Body.String(), cn.planStatus(old))
	}

	// 23P01 no_plan_overlap: a plain approve of a draft that overlaps a completed plan (shared inclusive end day).
	s2 := cn.createStudent("Two").Student.ID
	subj2 := cn.createSubject(s2, "Math")
	e.insertPlan(s2, "completed", "2026-09-01", "2026-09-14")
	draft2 := cn.createPlan(s2, "2026-09-14", "2026-09-28").ID
	e.insertTask(draft2, s2, subj2)
	rec = cn.do(http.MethodPost, "/api/v1/plans/"+itoa(draft2)+"/approve", nil)
	if rec.Code != http.StatusConflict || errorCode(t, rec) != "plan_overlap" {
		t.Fatalf("overlap = %d %s", rec.Code, rec.Body.String())
	}
	// An overlapping replace closes the old plan at the day before the draft (today 2026-10-08 is earlier,
	// so at today) and keeps its original end in planned_end_date; only a draft that starts on or before
	// the old plan's first day is still plan_overlap, and then nothing changes.
	s3 := cn.createStudent("Three").Student.ID
	subj3 := cn.createSubject(s3, "Math")
	active3 := e.insertPlan(s3, "active", "2026-10-01", "2026-10-14")
	e.insertTask(active3, s3, subj3)
	draft3 := cn.createPlan(s3, "2026-10-10", "2026-10-28").ID
	e.insertTask(draft3, s3, subj3)
	rec = cn.do(http.MethodPost, "/api/v1/plans/"+itoa(draft3)+"/approve", map[string]any{"replace_active": true})
	if rec.Code != http.StatusOK || cn.planStatus(active3) != "completed" || cn.planStatus(draft3) != "active" {
		t.Fatalf("overlapping replace = %d %s (old=%s)", rec.Code, rec.Body.String(), cn.planStatus(active3))
	}
	closed := decodeJSON[planBody](t, cn.do(http.MethodGet, "/api/v1/plans/"+itoa(active3), nil))
	if closed.EndDate != "2026-10-08" || closed.PlannedEndDate == nil || *closed.PlannedEndDate != "2026-10-14" {
		t.Fatalf("closed plan = %+v", closed)
	}
	s5 := cn.createStudent("Five").Student.ID
	subj5 := cn.createSubject(s5, "Math")
	active5 := e.insertPlan(s5, "active", "2026-10-01", "2026-10-14")
	e.insertTask(active5, s5, subj5)
	draft5 := cn.createPlan(s5, "2026-10-01", "2026-10-28").ID
	e.insertTask(draft5, s5, subj5)
	rec = cn.do(http.MethodPost, "/api/v1/plans/"+itoa(draft5)+"/approve", map[string]any{"replace_active": true})
	if rec.Code != http.StatusConflict || errorCode(t, rec) != "plan_overlap" || cn.planStatus(active5) != "active" || cn.planStatus(draft5) != "draft" {
		t.Fatalf("replace from the old start = %d %s (old=%s)", rec.Code, rec.Body.String(), cn.planStatus(active5))
	}

	// 23503 plan_referenced on delete.
	s4 := cn.createStudent("Four").Student.ID
	draft4 := cn.createPlan(s4, "2026-10-10", "2026-10-23").ID
	if _, err := e.pool.Exec(context.Background(),
		`INSERT INTO study_plans (student_id, start_date, end_date, status, previous_plan_id) VALUES ($1, '2026-11-01', '2026-11-14', 'cancelled', $2)`,
		s4, draft4); err != nil {
		t.Fatal(err)
	}
	rec = cn.do(http.MethodDelete, "/api/v1/plans/"+itoa(draft4), nil)
	if rec.Code != http.StatusConflict || errorCode(t, rec) != "plan_referenced" {
		t.Fatalf("referenced delete = %d %s", rec.Code, rec.Body.String())
	}
	if rec := cn.do(http.MethodPost, "/api/v1/plans/"+itoa(draft4)+"/cancel", nil); rec.Code != http.StatusOK {
		t.Errorf("cancel is the way out: %d", rec.Code)
	}
}

func TestPlansAndTasks_AnotherCounselorsResourcesAre404(t *testing.T) {
	e := newAuthEnv(t)
	owner, intruder := e.newCounselor("a@example.test"), e.newCounselor("b@example.test")
	sid := owner.createStudent("Sara").Student.ID
	subj := owner.createSubject(sid, "Math")
	plan := owner.createPlan(sid, "2026-10-10", "2026-10-23")
	pid := itoa(plan.ID)
	made := decodeJSON[tasksBody](t, owner.do(http.MethodPost, "/api/v1/plans/"+pid+"/tasks", taskPayload(subj)))
	tid := itoa(made.Tasks[0].ID)

	for _, r := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/api/v1/students/" + itoa(sid) + "/plans", nil},
		{http.MethodPost, "/api/v1/students/" + itoa(sid) + "/plans", map[string]any{"start_date": "2026-12-01", "end_date": "2026-12-14"}},
		{http.MethodGet, "/api/v1/plans/" + pid, nil},
		{http.MethodPatch, "/api/v1/plans/" + pid, map[string]any{"end_date": "2026-10-30"}},
		{http.MethodPost, "/api/v1/plans/" + pid + "/approve", nil},
		{http.MethodPost, "/api/v1/plans/" + pid + "/approve", map[string]any{"replace_active": true}},
		{http.MethodPost, "/api/v1/plans/" + pid + "/cancel", nil},
		{http.MethodDelete, "/api/v1/plans/" + pid, nil},
		{http.MethodPost, "/api/v1/plans/" + pid + "/tasks", taskPayload(subj)},
		{http.MethodPatch, "/api/v1/tasks/" + tid, map[string]any{"title": "Hijack"}},
		{http.MethodDelete, "/api/v1/tasks/" + tid, nil},
	} {
		rec := intruder.do(r.method, r.path, r.body)
		if rec.Code != http.StatusNotFound || errorCode(t, rec) != "not_found" {
			t.Errorf("%s %s = %d %s, want 404 not_found", r.method, r.path, rec.Code, rec.Body.String())
		}
	}
	got := decodeJSON[planBody](t, owner.do(http.MethodGet, "/api/v1/plans/"+pid, nil))
	if got.Status != "draft" || got.EndDate != "2026-10-23" || len(got.Tasks) != 2 || got.Tasks[0].Weight != 1 {
		t.Fatalf("the intruder changed something: %+v", got)
	}
	for _, path := range []string{"/api/v1/plans/abc", "/api/v1/plans/0", "/api/v1/plans/007", "/api/v1/plans/-1", "/api/v1/plans/99999999999999999999"} {
		if rec := owner.do(http.MethodGet, path, nil); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, rec.Code)
		}
	}
}

// An intruder cannot attach a task of their own plan to the owner's subject either: the subject must
// belong to the plan's student, and a miss reads exactly like an unknown subject.
func TestTasks_ForeignCounselorSubjectIsUnknown(t *testing.T) {
	e := newAuthEnv(t)
	owner, intruder := e.newCounselor("a@example.test"), e.newCounselor("b@example.test")
	ownerSubj := owner.createSubject(owner.createStudent("Sara").Student.ID, "Math")
	mine := intruder.createStudent("Mine").Student.ID
	pid := itoa(intruder.createPlan(mine, "2026-10-10", "2026-10-23").ID)
	rec := intruder.do(http.MethodPost, "/api/v1/plans/"+pid+"/tasks", taskPayload(ownerSubj))
	fields, _ := decodeJSON[errEnvelope](t, rec).Error.Details["fields"].(map[string]any)
	if rec.Code != http.StatusBadRequest || fields["tasks[0].subject_id"] != "unknown_subject" {
		t.Fatalf("foreign subject = %d %s", rec.Code, rec.Body.String())
	}
}

// PATCH /plans/:id decodes into a wire struct so that an explicit null is a "required" field error
// instead of being treated like an absent key.
func TestPlanPatch_NullAndTypeErrors(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	sid := cn.createStudent("Sara").Student.ID
	plan := cn.createPlan(sid, "2026-10-10", "2026-10-23")
	url := "/api/v1/plans/" + itoa(plan.ID)

	for name, tc := range map[string]struct {
		body   string
		status int
		field  string
		code   string
	}{
		"null start":        {`{"start_date":null}`, http.StatusBadRequest, "start_date", "required"},
		"null end":          {`{"end_date":null,"start_date":"2026-10-11"}`, http.StatusBadRequest, "end_date", "required"},
		"both null":         {`{"start_date":null,"end_date":null}`, http.StatusBadRequest, "start_date", "required"},
		"number for date":   {`{"end_date":20261030}`, http.StatusBadRequest, "body", "invalid_json"},
		"bad date":          {`{"end_date":"2026-02-30"}`, http.StatusBadRequest, "end_date", "invalid_date"},
		"no fields":         {`{}`, http.StatusBadRequest, "body", "no_fields"},
		"unknown key only":  {`{"status":"active"}`, http.StatusBadRequest, "body", "no_fields"},
		"end before start":  {`{"end_date":"2026-10-01"}`, http.StatusBadRequest, "end_date", "before_start"},
		"malformed":         {`{"end_date":`, http.StatusBadRequest, "body", "invalid_json"},
		"valid with status": {`{"end_date":"2026-10-25","status":"completed","student_id":999}`, http.StatusOK, "", ""},
	} {
		rec := cn.e.call(http.MethodPatch, url, nil, cn.cookieOpt(), rawJSON(tc.body))
		if rec.Code != tc.status {
			t.Errorf("%s: %s = %d %s, want %d", name, tc.body, rec.Code, rec.Body.String(), tc.status)
			continue
		}
		if tc.field != "" {
			if got := decodeJSON[errEnvelope](t, rec).Error.Details["fields"].(map[string]any)[tc.field]; got != tc.code {
				t.Errorf("%s: fields[%s] = %v, want %s", name, tc.field, got, tc.code)
			}
		}
	}
	got := decodeJSON[planBody](t, cn.do(http.MethodGet, url, nil))
	if got.Status != "draft" || got.StudentID != sid || got.StartDate != "2026-10-10" || got.EndDate != "2026-10-25" {
		t.Errorf("unknown keys must be ignored and rejected requests must change nothing: %+v", got)
	}
}

func TestPlanCreate_BadBodies(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	sid := cn.createStudent("Sara").Student.ID
	url := "/api/v1/students/" + itoa(sid) + "/plans"
	for name, body := range map[string]string{
		"empty object":  `{}`,
		"null dates":    `{"start_date":null,"end_date":null}`,
		"number dates":  `{"start_date":1,"end_date":2}`,
		"array":         `[]`,
		"malformed":     `{`,
		"too long":      `{"start_date":"2026-01-01","end_date":"2028-01-01"}`,
		"out of range":  `{"start_date":"1999-01-01","end_date":"1999-02-01"}`,
		"wrong format":  `{"start_date":"2026/10/10","end_date":"2026/10/12"}`,
		"padded dates":  `{"start_date":" 2026-10-10","end_date":"2026-10-12 "}`,
		"empty strings": `{"start_date":"","end_date":""}`,
	} {
		rec := cn.e.call(http.MethodPost, url, nil, cn.cookieOpt(), rawJSON(body))
		if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "validation_failed" {
			t.Errorf("%s = %d %s, want 400 validation_failed", name, rec.Code, rec.Body.String())
		}
	}
	list := decodeJSON[struct {
		Plans []planBody `json:"plans"`
	}](t, cn.do(http.MethodGet, url, nil))
	if list.Plans == nil || len(list.Plans) != 0 {
		t.Errorf("a rejected create must leave no plan, and the list must be [] not null: %+v", list)
	}
}

func TestApprove_BodyHandling(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	sid := cn.createStudent("Sara").Student.ID
	subj := cn.createSubject(sid, "Math")
	plan := cn.createPlan(sid, "2026-10-10", "2026-10-23")
	e.insertTask(plan.ID, sid, subj)
	url := "/api/v1/plans/" + itoa(plan.ID) + "/approve"

	for name, body := range map[string]string{
		"string flag":   `{"replace_active":"yes"}`,
		"number flag":   `{"replace_active":1}`,
		"malformed":     `{"replace_active":`,
		"array":         `[true]`,
		"scalar string": `"yes"`,
	} {
		rec := cn.e.call(http.MethodPost, url, nil, cn.cookieOpt(), rawJSON(body))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s = %d %s, want 400", name, rec.Code, rec.Body.String())
		}
	}
	if s := cn.planStatus(plan.ID); s != "draft" {
		t.Fatalf("a rejected approve changed the plan to %s", s)
	}
	// Absent, blank, null and empty-object bodies all mean "do not replace": each approves a fresh
	// draft (that student has no active plan, so there is nothing to replace and no 409).
	for _, body := range []string{``, ` `, `null`, `{}`} {
		sid2 := cn.createStudent("Blank " + body).Student.ID
		subj2 := cn.createSubject(sid2, "Math")
		p2 := cn.createPlan(sid2, "2026-10-10", "2026-10-23")
		e.insertTask(p2.ID, sid2, subj2)
		rec := cn.e.call(http.MethodPost, "/api/v1/plans/"+itoa(p2.ID)+"/approve", nil, cn.cookieOpt(), rawJSON(body))
		if a := decodeJSON[planBody](t, rec); rec.Code != http.StatusOK || a.Status != "active" {
			t.Errorf("approve with body %q = %d %s, want 200 active", body, rec.Code, rec.Body.String())
		}
	}
	// Unknown keys and a null flag also mean "do not replace".
	rec := cn.e.call(http.MethodPost, url, nil, cn.cookieOpt(), rawJSON(`{"replace_active":null,"status":"completed","student_id":7}`))
	if a := decodeJSON[planBody](t, rec); rec.Code != http.StatusOK || a.Status != "active" || a.StudentID != sid {
		t.Errorf("approve with null flag and unknown keys = %d %s", rec.Code, rec.Body.String())
	}
}

func TestApprove_ArchivedStudentIs409StudentArchived(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	intruder := e.newCounselor("b@example.test")
	sid := cn.createStudent("Sara").Student.ID
	subj := cn.createSubject(sid, "Math")
	plan := cn.createPlan(sid, "2026-10-10", "2026-10-23")
	if rec := cn.do(http.MethodPost, "/api/v1/plans/"+itoa(plan.ID)+"/tasks", taskPayload(subj)); rec.Code != http.StatusCreated {
		t.Fatalf("create tasks = %d %s", rec.Code, rec.Body.String())
	}
	if rec := cn.do(http.MethodPost, "/api/v1/students/"+itoa(sid)+"/archive", nil); rec.Code != http.StatusOK {
		t.Fatalf("archive = %d %s", rec.Code, rec.Body.String())
	}
	url := "/api/v1/plans/" + itoa(plan.ID) + "/approve"

	for name, body := range map[string]any{"no body": nil, "replace_active": map[string]any{"replace_active": true}} {
		rec := cn.do(http.MethodPost, url, body)
		if rec.Code != http.StatusConflict || errorCode(t, rec) != "student_archived" {
			t.Errorf("%s: approve = %d %s, want 409 student_archived", name, rec.Code, rec.Body.String())
		}
		if d := decodeJSON[errEnvelope](t, rec).Error.Details; len(d) != 0 {
			t.Errorf("%s: details = %v, want none", name, d)
		}
	}
	if s := cn.planStatus(plan.ID); s != "draft" {
		t.Errorf("plan status = %s, want draft", s)
	}
	if rec := intruder.do(http.MethodPost, url, nil); rec.Code != http.StatusNotFound || errorCode(t, rec) != "not_found" {
		t.Errorf("another counselor = %d %s, want 404 not_found", rec.Code, rec.Body.String())
	}
}

func TestApprove_TrailingJSONIsRejectedAndChangesNothing(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	sid := cn.createStudent("Sara").Student.ID
	subj := cn.createSubject(sid, "Math")
	plan := cn.createPlan(sid, "2026-10-10", "2026-10-23")
	e.insertTask(plan.ID, sid, subj)

	rec := cn.e.call(http.MethodPost, "/api/v1/plans/"+itoa(plan.ID)+"/approve", nil, cn.cookieOpt(), rawJSON(`{"replace_active":false} {"x":1}`))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid_json") {
		t.Errorf("approve with trailing JSON = %d %s, want 400 invalid_json", rec.Code, rec.Body.String())
	}
	if s := cn.planStatus(plan.ID); s != "draft" {
		t.Errorf("a rejected approve changed the plan to %s", s)
	}
}

func TestPlanRoutes_OversizedBodiesAreRejected(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	sid := cn.createStudent("Sara").Student.ID
	subj := cn.createSubject(sid, "Math")
	plan := cn.createPlan(sid, "2026-10-10", "2026-10-23")
	made := decodeJSON[tasksBody](t, cn.do(http.MethodPost, "/api/v1/plans/"+itoa(plan.ID)+"/tasks", taskPayload(subj)))
	pad := make([]byte, bodyLimit)
	for i := range pad {
		pad[i] = 'a'
	}
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPost, "/api/v1/students/" + itoa(sid) + "/plans", `{"start_date":"` + string(pad) + `"}`},
		{http.MethodPatch, "/api/v1/plans/" + itoa(plan.ID), `{"end_date":"` + string(pad) + `"}`},
		{http.MethodPost, "/api/v1/plans/" + itoa(plan.ID) + "/approve", `{"pad":"` + string(pad) + `"}`},
		{http.MethodPost, "/api/v1/plans/" + itoa(plan.ID) + "/tasks", `[{"title":"` + string(pad) + `"}]`},
		{http.MethodPatch, "/api/v1/tasks/" + itoa(made.Tasks[0].ID), `{"title":"` + string(pad) + `"}`},
	} {
		rec := cn.e.call(tc.method, tc.path, nil, cn.cookieOpt(), rawJSON(tc.body))
		if rec.Code != http.StatusRequestEntityTooLarge || errorCode(t, rec) != "payload_too_large" {
			t.Errorf("%s %s = %d %s, want 413 payload_too_large", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}
	if s := cn.planStatus(plan.ID); s != "draft" {
		t.Errorf("an oversized approve changed the plan to %s", s)
	}
}

func TestPlanMutationsWithoutOriginAreForbidden(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	sid := cn.createStudent("Sara").Student.ID
	subj := cn.createSubject(sid, "Math")
	plan := cn.createPlan(sid, "2026-10-10", "2026-10-23")
	pid := itoa(plan.ID)
	made := decodeJSON[tasksBody](t, cn.do(http.MethodPost, "/api/v1/plans/"+pid+"/tasks", taskPayload(subj)))
	tid := itoa(made.Tasks[0].ID)

	for _, tc := range []struct {
		method, path string
		body         any
	}{
		{http.MethodPost, "/api/v1/students/" + itoa(sid) + "/plans", map[string]any{"start_date": "2026-12-01", "end_date": "2026-12-14"}},
		{http.MethodPatch, "/api/v1/plans/" + pid, map[string]any{"end_date": "2026-10-30"}},
		{http.MethodDelete, "/api/v1/plans/" + pid, nil},
		{http.MethodPost, "/api/v1/plans/" + pid + "/approve", nil},
		{http.MethodPost, "/api/v1/plans/" + pid + "/cancel", nil},
		{http.MethodPost, "/api/v1/plans/" + pid + "/tasks", taskPayload(subj)},
		{http.MethodPatch, "/api/v1/tasks/" + tid, map[string]any{"weight": 9}},
		{http.MethodDelete, "/api/v1/tasks/" + tid, nil},
	} {
		rec := cn.e.call(tc.method, tc.path, tc.body, cn.cookieOpt(), noOrigin())
		if rec.Code != http.StatusForbidden || errorCode(t, rec) != "origin_not_allowed" {
			t.Errorf("%s %s without Origin = %d %s, want 403 origin_not_allowed", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}
	got := decodeJSON[planBody](t, cn.do(http.MethodGet, "/api/v1/plans/"+pid, nil))
	if got.Status != "draft" || got.EndDate != "2026-10-23" || len(got.Tasks) != 2 || got.Tasks[0].Weight != 1 {
		t.Errorf("a forbidden request changed the plan: %+v", got)
	}
}

func TestPlanResponsesAreNoStoreAndListsAreNeverNull(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	sid := cn.createStudent("Sara").Student.ID
	plan := cn.createPlan(sid, "2026-10-10", "2026-10-23")
	pid := itoa(plan.ID)

	for _, path := range []string{"/api/v1/students/" + itoa(sid) + "/plans", "/api/v1/plans/" + pid} {
		rec := cn.do(http.MethodGet, path, nil)
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("GET %s = %d, Cache-Control %q, want 200 no-store", path, rec.Code, rec.Header().Get("Cache-Control"))
		}
	}
	for _, r := range []struct {
		method, path string
		body         any
	}{
		{http.MethodPatch, "/api/v1/plans/" + pid, map[string]any{"end_date": "2026-10-24"}},
		{http.MethodPost, "/api/v1/plans/" + pid + "/approve", nil}, // 409 plan_empty
		{http.MethodDelete, "/api/v1/plans/" + pid, nil},
	} {
		if rec := cn.do(r.method, r.path, r.body); rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s %s Cache-Control %q, want no-store", r.method, r.path, rec.Header().Get("Cache-Control"))
		}
	}
	// A fresh plan has no tasks: the key must be [] not null.
	plan = cn.createPlan(sid, "2026-10-10", "2026-10-23")
	raw := decodeJSON[map[string]any](t, cn.do(http.MethodGet, "/api/v1/plans/"+itoa(plan.ID), nil))
	if tasks, ok := raw["tasks"].([]any); !ok || len(tasks) != 0 {
		t.Errorf("tasks = %#v, want an empty array", raw["tasks"])
	}
}

// stubSuggester answers generate-next with fixed suggestions (set before the request is sent).
type stubSuggester struct {
	targets map[int64]float64
	status  string
}

func (s *stubSuggester) SuggestTargets(context.Context, int64, int64) (plans.TargetSuggestions, error) {
	return plans.TargetSuggestions{Targets: s.targets, Status: s.status}, nil
}

// newNextWorld is newStudentWorld whose plan service asks stub for the targets of generate-next.
func newNextWorld(t *testing.T, stub *stubSuggester) *studentWorld {
	t.Helper()
	e := newAuthEnvWith(t, func(d *httpapi.Deps, clock *fakeClock) {
		tehran, err := time.LoadLocation("Asia/Tehran")
		if err != nil {
			t.Fatal(err)
		}
		d.Plans = plans.New(d.DB.(*pgxpool.Pool), plans.Options{Location: tehran, Now: clock.Now, Suggester: stub})
	})
	cn := e.newCounselor("a@example.test")
	s := e.newStudent(cn.id, "one")
	plan, study, test := e.activePlanFor(s.id)
	return &studentWorld{e: e, cn: cn, s: s, plan: plan, study: study, test: test}
}

func TestGenerateNext_HTTP_AIStatusAndTargets(t *testing.T) {
	stub := &stubSuggester{status: "ok"}
	w := newNextWorld(t, stub)
	w.reportBoth("2026-10-07")
	w.complete()
	stub.targets = map[int64]float64{w.study: 77}

	rec := w.cn.do(http.MethodPost, planURL(w.plan, "/generate-next"), nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("generate-next = %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"ai_status":"ok"`) {
		t.Errorf("response lacks ai_status ok: %s", rec.Body.String())
	}
	next := decodeJSON[planBody](t, rec)
	var ai, counselor int
	for _, task := range next.Tasks {
		switch task.Source {
		case "ai":
			ai++
			if task.TargetValue != 77 {
				t.Errorf("ai task target = %v, want 77", task.TargetValue)
			}
		case "counselor":
			counselor++
		}
	}
	if next.Status != "draft" || ai != 1 || counselor != 1 {
		t.Fatalf("draft = %+v, want a draft with one ai and one counselor task", next)
	}

	again := w.cn.do(http.MethodPost, planURL(w.plan, "/generate-next"), nil)
	if again.Code != http.StatusOK {
		t.Fatalf("second generate-next = %d %s", again.Code, again.Body.String())
	}
	if !strings.Contains(again.Body.String(), `"already_existed":true`) || !strings.Contains(again.Body.String(), `"ai_status":null`) {
		t.Errorf("an existing draft must answer ai_status null: %s", again.Body.String())
	}
}

func TestGenerateNext_HTTP_LimitIsPerCounselor(t *testing.T) {
	w := newStudentWorld(t)
	w.reportBoth("2026-10-07")
	w.complete()
	// Every request counts: the first creates the draft, the others (and refusals) are answered as usual.
	for i := 1; i <= 10; i++ {
		if rec := w.cn.do(http.MethodPost, planURL(w.plan, "/generate-next"), nil); rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
			t.Fatalf("call %d = %d %s", i, rec.Code, rec.Body.String())
		}
	}
	rec := w.cn.do(http.MethodPost, planURL(w.plan, "/generate-next"), nil)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" || errorCode(t, rec) != "rate_limited" {
		t.Fatalf("11th call = %d %q %s, want 429 with Retry-After", rec.Code, rec.Header().Get("Retry-After"), rec.Body.String())
	}

	// Another counselor has a budget of their own: their request reaches the handler (404, not 429).
	other := w.e.newCounselor("b@example.test")
	if rec := other.do(http.MethodPost, planURL(w.plan, "/generate-next"), nil); rec.Code != http.StatusNotFound {
		t.Errorf("second counselor = %d %s, want 404", rec.Code, rec.Body.String())
	}

	w.e.clock.Advance(61 * time.Minute)
	if rec := w.cn.do(http.MethodPost, planURL(w.plan, "/generate-next"), nil); rec.Code != http.StatusOK {
		t.Errorf("after the window = %d %s", rec.Code, rec.Body.String())
	}
}
