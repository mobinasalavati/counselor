package httpapi_test

import (
	"context"
	"net/http"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"konkoor/internal/ai"
	"konkoor/internal/ai/aitest"
	"konkoor/internal/httpapi"
	"konkoor/internal/insights"
	"konkoor/internal/store"
)

type completionBody struct {
	Plan     planBody `json:"plan"`
	Analysis struct {
		PlanID         int64            `json:"plan_id"`
		PlannedEndDate *string          `json:"planned_end_date"`
		AIStatus       *string          `json:"ai_status"`
		Stored         bool             `json:"stored"`
		PlanDays       int              `json:"plan_days"`
		ReportedDays   int              `json:"reported_days"`
		Subjects       []map[string]any `json:"subjects"`
	} `json:"analysis"`
}

type nextPlanBody struct {
	planBody
	PreviousPlanID *int64 `json:"previous_plan_id"`
	AlreadyExisted bool   `json:"already_existed"`
}

func planURL(id int64, suffix string) string { return "/api/v1/plans/" + itoa(id) + suffix }

// reportBoth files the world's report for date: the study task gets amount 50, the test task 8 correct,
// 3 wrong and 1 blank (12 attempted, score 58.33).
func (w *studentWorld) reportBoth(date string) {
	w.e.t.Helper()
	w.e.clock.onDay(w.e.t, date, func() {
		rec := w.s.put(date, w.bothEntries(50, 8, 3, 1))
		if rec.Code != http.StatusOK {
			w.e.t.Fatalf("report %s = %d %s", date, rec.Code, rec.Body.String())
		}
	})
}

func (w *studentWorld) complete() completionBody {
	w.e.t.Helper()
	rec := w.cn.do(http.MethodPost, planURL(w.plan, "/complete"), nil)
	if rec.Code != http.StatusOK {
		w.e.t.Fatalf("complete = %d %s", rec.Code, rec.Body.String())
	}
	return decodeJSON[completionBody](w.e.t, rec)
}

func TestComplete_HTTP(t *testing.T) {
	w := newStudentWorld(t)
	w.reportBoth("2026-10-07")
	w.reportBoth("2026-10-08")

	// A body that is not a single JSON value is refused before anything changes.
	bad := w.e.call(http.MethodPost, planURL(w.plan, "/complete"), nil, w.cn.cookieOpt(), rawJSON(`{} x`))
	if bad.Code != http.StatusBadRequest || fieldsOf(t, bad)["body"] != "invalid_json" {
		t.Fatalf("trailing data = %d %s, want 400 invalid_json", bad.Code, bad.Body.String())
	}
	if got := w.cn.planStatus(w.plan); got != "active" {
		t.Fatalf("a refused body must not complete the plan, status = %s", got)
	}

	rec := w.cn.do(http.MethodPost, planURL(w.plan, "/complete"), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("complete = %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
	}
	got := decodeJSON[completionBody](t, rec)
	if got.Plan.Status != "completed" || got.Plan.CompletedAt == nil || got.Plan.EndDate != "2026-10-08" ||
		got.Plan.PlannedEndDate == nil || *got.Plan.PlannedEndDate != "2026-10-31" {
		t.Errorf("plan = %+v", got.Plan)
	}
	a := got.Analysis
	if a.PlanID != w.plan || !a.Stored || a.AIStatus == nil || *a.AIStatus != "skipped" || a.PlanDays != 8 || a.ReportedDays != 2 {
		t.Errorf("analysis = %+v", a)
	}
	if len(a.Subjects) != 1 {
		t.Fatalf("analysis subjects = %v", a.Subjects)
	}
	var keys []string
	for k := range a.Subjects[0] {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	wantKeys := []string{"ai_notes", "attempted_total", "baseline_level", "completion_pct", "priority", "score_pct", "subject_id", "subject_name", "trend"}
	if !reflect.DeepEqual(keys, wantKeys) {
		t.Errorf("subject keys = %v, want %v", keys, wantKeys)
	}
	if a.Subjects[0]["subject_name"] != "Math" || a.Subjects[0]["attempted_total"] != float64(24) || a.Subjects[0]["trend"] != "baseline" {
		t.Errorf("subject = %v", a.Subjects[0])
	}

	// Completing again names the status the plan is in now.
	dup := w.cn.do(http.MethodPost, planURL(w.plan, "/complete"), nil)
	if dup.Code != http.StatusConflict || errorCode(t, dup) != "plan_not_active" ||
		decodeJSON[errEnvelope](t, dup).Error.Details["status"] != "completed" {
		t.Errorf("second complete = %d %s", dup.Code, dup.Body.String())
	}

	// The student can no longer write reports into the closed plan.
	late := w.s.put("2026-10-08", w.bothEntries(60, 9, 2, 1))
	if late.Code != http.StatusConflict || errorCode(t, late) != "plan_not_active" {
		t.Errorf("report after completion = %d %s", late.Code, late.Body.String())
	}
}

func TestComplete_HTTP_NotStartedAndForeign(t *testing.T) {
	e := newAuthEnv(t)
	a := e.newCounselor("a@example.test")
	b := e.newCounselor("b@example.test")
	st := e.seedStudent(a.id, tok("one"), "1234")
	subj := e.insertSubject(st, "Math")
	future := e.insertPlan(st, "active", "2026-10-10", "2026-10-20")
	e.insertTask(future, st, subj)

	rec := a.do(http.MethodPost, planURL(future, "/complete"), nil)
	if rec.Code != http.StatusConflict || errorCode(t, rec) != "plan_not_started" {
		t.Errorf("complete before start = %d %s", rec.Code, rec.Body.String())
	}
	if rec := b.do(http.MethodPost, planURL(future, "/complete"), nil); rec.Code != http.StatusNotFound {
		t.Errorf("another counselor's complete = %d %s", rec.Code, rec.Body.String())
	}
	if got := a.planStatus(future); got != "active" {
		t.Errorf("status = %s, a refused complete must change nothing", got)
	}
}

func TestCompleteThenGenerateNextThenApprove_HTTP(t *testing.T) {
	w := newStudentWorld(t)
	w.reportBoth("2026-10-07")
	done := w.complete()

	rec := w.cn.do(http.MethodPost, planURL(w.plan, "/generate-next"), nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("generate-next = %d %s", rec.Code, rec.Body.String())
	}
	next := decodeJSON[nextPlanBody](t, rec)
	if next.Status != "draft" || next.AlreadyExisted || next.PreviousPlanID == nil || *next.PreviousPlanID != w.plan ||
		next.StartDate != "2026-10-09" || next.EndDate != "2026-11-08" || len(next.Tasks) != 2 { // the planned 31 days, not the 8 that ran
		t.Fatalf("next = %+v", next)
	}
	if done.Plan.EndDate != "2026-10-08" {
		t.Fatalf("completed plan end = %s", done.Plan.EndDate)
	}

	// No active plan is left, so the draft is approved without replace_active.
	ap := w.cn.do(http.MethodPost, planURL(next.ID, "/approve"), nil)
	if ap.Code != http.StatusOK || decodeJSON[planBody](t, ap).Status != "active" {
		t.Fatalf("approve = %d %s", ap.Code, ap.Body.String())
	}
	sp := decodeJSON[planViewBody](t, w.s.do(http.MethodGet, studentPlanPath, nil))
	if sp.Plan.ID != next.ID || sp.Plan.StartDate != "2026-10-09" {
		t.Errorf("student plan = %+v, want plan %d", sp.Plan, next.ID)
	}
}

func TestApproveReplaceActive_OverlapIsNowResolved_HTTP(t *testing.T) {
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	st := e.seedStudent(cn.id, tok("one"), "1234")
	subj := e.insertSubject(st, "Math")
	old := e.insertPlan(st, "active", "2026-10-01", "2026-10-31")
	e.insertTask(old, st, subj)
	draft := cn.createPlan(st, "2026-10-09", "2026-10-20")
	if rec := cn.do(http.MethodPost, planURL(draft.ID, "/tasks"), taskPayload(subj)); rec.Code != http.StatusCreated {
		t.Fatalf("draft tasks = %d %s", rec.Code, rec.Body.String())
	}

	rec := cn.do(http.MethodPost, planURL(draft.ID, "/approve"), map[string]any{"replace_active": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("approve with replace_active = %d %s", rec.Code, rec.Body.String())
	}

	closed := decodeJSON[planBody](t, cn.do(http.MethodGet, planURL(old, ""), nil))
	if closed.Status != "completed" || closed.EndDate != "2026-10-08" || closed.PlannedEndDate == nil || *closed.PlannedEndDate != "2026-10-31" {
		t.Errorf("replaced plan = %+v", closed)
	}
	an := cn.do(http.MethodGet, planURL(old, "/analysis"), nil)
	if an.Code != http.StatusOK {
		t.Fatalf("analysis = %d %s", an.Code, an.Body.String())
	}
	am := decodeJSON[map[string]any](t, an)
	if am["stored"] != true || am["planned_end_date"] != "2026-10-31" {
		t.Errorf("analysis = %v", am)
	}

	raw := cn.do(http.MethodGet, planURL(draft.ID, ""), nil)
	fresh := decodeJSON[map[string]any](t, raw)
	if v, present := fresh["planned_end_date"]; !present || v != nil {
		t.Errorf("new plan planned_end_date = %v (present %v), want null", v, present)
	}
	if fresh["status"] != "active" {
		t.Errorf("new plan status = %v", fresh["status"])
	}
}

func TestGenerateNext_HTTP(t *testing.T) {
	w := newStudentWorld(t)
	w.reportBoth("2026-10-07")

	notDone := w.cn.do(http.MethodPost, planURL(w.plan, "/generate-next"), nil)
	if notDone.Code != http.StatusConflict || errorCode(t, notDone) != "plan_not_completed" ||
		decodeJSON[errEnvelope](t, notDone).Error.Details["status"] != "active" {
		t.Fatalf("generate-next on an active plan = %d %s", notDone.Code, notDone.Body.String())
	}
	w.complete()

	bad := w.e.call(http.MethodPost, planURL(w.plan, "/generate-next"), nil, w.cn.cookieOpt(), rawJSON(`{} x`))
	if bad.Code != http.StatusBadRequest || fieldsOf(t, bad)["body"] != "invalid_json" {
		t.Fatalf("generate-next with trailing data = %d %s", bad.Code, bad.Body.String())
	}

	first := w.cn.do(http.MethodPost, planURL(w.plan, "/generate-next"), nil)
	if first.Code != http.StatusCreated {
		t.Fatalf("first generate-next = %d %s", first.Code, first.Body.String())
	}
	one := decodeJSON[nextPlanBody](t, first)
	if one.AlreadyExisted || one.PreviousPlanID == nil || *one.PreviousPlanID != w.plan {
		t.Errorf("first = %+v", one)
	}

	second := w.cn.do(http.MethodPost, planURL(w.plan, "/generate-next"), nil)
	if second.Code != http.StatusOK {
		t.Fatalf("second generate-next = %d %s", second.Code, second.Body.String())
	}
	two := decodeJSON[nextPlanBody](t, second)
	if !two.AlreadyExisted || two.ID != one.ID {
		t.Errorf("second = %+v, want the same draft %d", two, one.ID)
	}

	other := w.e.newCounselor("b@example.test")
	if rec := other.do(http.MethodPost, planURL(w.plan, "/generate-next"), nil); rec.Code != http.StatusNotFound {
		t.Errorf("another counselor's generate-next = %d", rec.Code)
	}
}

func TestAnalysis_HTTP(t *testing.T) {
	w := newStudentWorld(t)
	w.reportBoth("2026-10-07")

	active := w.cn.do(http.MethodGet, planURL(w.plan, "/analysis"), nil)
	if active.Code != http.StatusConflict || errorCode(t, active) != "plan_not_completed" ||
		decodeJSON[errEnvelope](t, active).Error.Details["status"] != "active" {
		t.Errorf("analysis of an active plan = %d %s", active.Code, active.Body.String())
	}

	w.complete()
	rec := w.cn.do(http.MethodGet, planURL(w.plan, "/analysis"), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("analysis = %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
	}
	got := decodeJSON[map[string]any](t, rec)
	if got["plan_id"] != float64(w.plan) || got["stored"] != true || got["ai_status"] != "skipped" {
		t.Errorf("analysis = %v", got)
	}
	if subs, _ := got["subjects"].([]any); len(subs) != 1 {
		t.Errorf("subjects = %v", got["subjects"])
	}

	if rec := w.cn.do(http.MethodGet, planURL(999999, "/analysis"), nil); rec.Code != http.StatusNotFound {
		t.Errorf("unknown plan = %d", rec.Code)
	}
	if rec := w.cn.do(http.MethodGet, "/api/v1/plans/abc/analysis", nil); rec.Code != http.StatusNotFound {
		t.Errorf("non-numeric id = %d", rec.Code)
	}
	other := w.e.newCounselor("b@example.test")
	if rec := other.do(http.MethodGet, planURL(w.plan, "/analysis"), nil); rec.Code != http.StatusNotFound {
		t.Errorf("another counselor's analysis = %d", rec.Code)
	}
}

func TestPlanReports_HTTP(t *testing.T) {
	w := newStudentWorld(t)

	empty := w.cn.do(http.MethodGet, planURL(w.plan, "/reports"), nil)
	if empty.Code != http.StatusOK || !strings.Contains(empty.Body.String(), `"reports":[]`) {
		t.Fatalf("empty reports = %d %s, want an empty array, not null", empty.Code, empty.Body.String())
	}

	w.reportBoth("2026-10-07")
	w.reportBoth("2026-10-08")
	rec := w.cn.do(http.MethodGet, planURL(w.plan, "/reports"), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("reports = %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
	}
	got := decodeJSON[reportListBody](t, rec).Reports
	if len(got) != 2 || got[0].ReportDate != "2026-10-07" || got[1].ReportDate != "2026-10-08" ||
		got[0].PlanID != w.plan || len(got[0].Entries) != 2 {
		t.Errorf("reports = %+v", got)
	}

	other := w.e.newCounselor("b@example.test")
	if rec := other.do(http.MethodGet, planURL(w.plan, "/reports"), nil); rec.Code != http.StatusNotFound {
		t.Errorf("another counselor's reports = %d", rec.Code)
	}
	if rec := w.s.do(http.MethodGet, planURL(w.plan, "/reports"), nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("a student session on the counselor reports route = %d, want 401", rec.Code)
	}
}

func TestDashboard_HTTP(t *testing.T) {
	w := newStudentWorld(t)
	w.reportBoth("2026-10-07")

	// An archived student who still has an active plan is not on the dashboard.
	gone := w.e.seedStudent(w.cn.id, tok("gone"), "1234")
	w.e.activePlanFor(gone)
	if _, err := w.e.pool.Exec(context.Background(), `UPDATE students SET is_archived = true WHERE id = $1`, gone); err != nil {
		t.Fatal(err)
	}

	rec := w.cn.do(http.MethodGet, "/api/v1/dashboard", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("dashboard = %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
	}
	got := decodeJSON[struct {
		Today    string `json:"today"`
		Students []struct {
			StudentID  int64          `json:"student_id"`
			ActivePlan map[string]any `json:"active_plan"`
		} `json:"students"`
	}](t, rec)
	if got.Today != "2026-10-08" || len(got.Students) != 1 || got.Students[0].StudentID != w.s.id {
		t.Fatalf("dashboard = %+v", got)
	}
	ap := got.Students[0].ActivePlan
	if ap == nil {
		t.Fatal("active_plan is missing")
	}
	for _, k := range []string{"status_color", "adherence_pct"} {
		if v, present := ap[k]; !present || v == nil {
			t.Errorf("active_plan.%s = %v (present %v)", k, v, present)
		}
	}
	// One reported day out of the 8 elapsed days.
	if ap["adherence_pct"] != 12.5 || ap["status_color"] != "red" || ap["plan_id"] != float64(w.plan) {
		t.Errorf("active_plan = %v", ap)
	}
	if ap["last_report_date"] != "2026-10-07" {
		t.Errorf("active_plan.last_report_date = %v, want 2026-10-07", ap["last_report_date"])
	}

	fresh := w.e.newCounselor("b@example.test")
	empty := fresh.do(http.MethodGet, "/api/v1/dashboard", nil)
	if empty.Code != http.StatusOK || !strings.Contains(empty.Body.String(), `"students":[]`) {
		t.Errorf("a counselor without students = %d %s, want an empty array", empty.Code, empty.Body.String())
	}
}

func TestSubjectHistory_HTTP(t *testing.T) {
	w := newStudentWorld(t)
	w.reportBoth("2026-10-07")
	w.complete()
	subj := w.e.subjectOf(t, w.plan)
	path := "/api/v1/students/" + itoa(w.s.id) + "/subjects/" + itoa(subj) + "/history"

	rec := w.cn.do(http.MethodGet, path, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("history = %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
	}
	got := decodeJSON[struct {
		SubjectID   int64  `json:"subject_id"`
		SubjectName string `json:"subject_name"`
		Points      []struct {
			PlanID         int64    `json:"plan_id"`
			CompletionPct  float64  `json:"completion_pct"`
			ScorePct       *float64 `json:"score_pct"`
			AttemptedTotal int64    `json:"attempted_total"`
		} `json:"points"`
	}](t, rec)
	if got.SubjectID != subj || got.SubjectName != "Math" || len(got.Points) != 1 ||
		got.Points[0].PlanID != w.plan || got.Points[0].ScorePct == nil || *got.Points[0].ScorePct != 58.33 ||
		got.Points[0].AttemptedTotal != 12 || got.Points[0].CompletionPct != 31 {
		t.Errorf("history = %+v", got)
	}

	// A subject of another student of the same counselor is not this student's subject.
	otherStudent := w.e.seedStudent(w.cn.id, tok("two"), "1234")
	foreign := w.e.insertSubject(otherStudent, "Physics")
	if rec := w.cn.do(http.MethodGet, "/api/v1/students/"+itoa(w.s.id)+"/subjects/"+itoa(foreign)+"/history", nil); rec.Code != http.StatusNotFound {
		t.Errorf("another student's subject = %d %s", rec.Code, rec.Body.String())
	}
	for _, bad := range []string{"abc", "0", "-1", "01"} {
		if rec := w.cn.do(http.MethodGet, "/api/v1/students/"+itoa(w.s.id)+"/subjects/"+bad+"/history", nil); rec.Code != http.StatusNotFound || errorCode(t, rec) != "not_found" {
			t.Errorf("subject id %q = %d %s, want 404 not_found", bad, rec.Code, rec.Body.String())
		}
	}
	other := w.e.newCounselor("b@example.test")
	if rec := other.do(http.MethodGet, path, nil); rec.Code != http.StatusNotFound {
		t.Errorf("another counselor's history = %d", rec.Code)
	}
}

// subjectOf returns the subject of the plan's first task.
func (e *authEnv) subjectOf(t *testing.T, planID int64) int64 {
	t.Helper()
	var id int64
	if err := e.pool.QueryRow(context.Background(), `SELECT subject_id FROM tasks WHERE plan_id = $1 ORDER BY id LIMIT 1`, planID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestPlanDetail_HTTP_ShowsProgress(t *testing.T) {
	w := newStudentWorld(t)
	w.reportBoth("2026-10-07")

	rec := w.cn.do(http.MethodGet, planURL(w.plan, ""), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("detail = %d %s", rec.Code, rec.Body.String())
	}
	got := decodeJSON[struct {
		Tasks []map[string]any `json:"tasks"`
	}](t, rec)
	if len(got.Tasks) != 2 {
		t.Fatalf("tasks = %v", got.Tasks)
	}
	for _, task := range got.Tasks {
		for _, k := range []string{"done_so_far", "progress_pct", "attempted", "score_pct"} {
			if _, present := task[k]; !present {
				t.Errorf("task %v lacks %q", task["id"], k)
			}
		}
		switch task["id"] {
		case float64(w.study):
			if task["done_so_far"] != float64(50) || task["progress_pct"] != float64(50) || task["attempted"] != nil || task["score_pct"] != nil {
				t.Errorf("study task = %v", task)
			}
		case float64(w.test):
			if task["done_so_far"] != float64(12) || task["progress_pct"] != float64(12) || task["attempted"] != float64(12) || task["score_pct"] != 58.33 {
				t.Errorf("test task = %v", task)
			}
		default:
			t.Errorf("unexpected task %v", task["id"])
		}
	}
}

// newRegenWorld is newStudentWorld whose router also serves regenerate-notes through an insights service
// whose provider is fake (a nil fake means AI is disabled: a service without a generator).
func newRegenWorld(t *testing.T, fake *aitest.Fake) *studentWorld {
	t.Helper()
	e := newAuthEnvWith(t, func(d *httpapi.Deps, clock *fakeClock) {
		pool := d.DB.(*pgxpool.Pool)
		var gen *ai.Generator
		if fake != nil {
			gen = ai.NewGenerator(fake, store.New(pool), "test-model", 5*time.Second, d.Logger)
		}
		tehran, err := time.LoadLocation("Asia/Tehran")
		if err != nil {
			t.Fatal(err)
		}
		d.Insights = insights.New(pool, insights.Options{Generator: gen, Location: tehran, Now: clock.Now, Logger: d.Logger})
	})
	cn := e.newCounselor("a@example.test")
	s := e.newStudent(cn.id, "one")
	plan, study, test := e.activePlanFor(s.id)
	return &studentWorld{e: e, cn: cn, s: s, plan: plan, study: study, test: test}
}

func regenURL(planID int64) string { return planURL(planID, "/analysis/regenerate-notes") }

const regenReply = `{"summary":"خلاصه عملکرد","subjects":[]}`

func TestRegenerateNotes_HTTP(t *testing.T) {
	fake := &aitest.Fake{Reply: aitest.Text(regenReply)}
	w := newRegenWorld(t, fake)
	w.reportBoth("2026-10-07")

	active := w.cn.do(http.MethodPost, regenURL(w.plan), nil)
	if active.Code != http.StatusConflict || errorCode(t, active) != "plan_not_completed" ||
		decodeJSON[errEnvelope](t, active).Error.Details["status"] != "active" {
		t.Fatalf("regenerate on an active plan = %d %s", active.Code, active.Body.String())
	}

	w.complete()
	rec := w.cn.do(http.MethodPost, regenURL(w.plan), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("regenerate = %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
	}
	got := decodeJSON[map[string]any](t, rec)
	if got["plan_id"] != float64(w.plan) || got["stored"] != true || got["ai_status"] != "ok" ||
		got["ai_summary"] != "خلاصه عملکرد" || got["regenerated_count"] != float64(1) {
		t.Errorf("analysis = %v", got)
	}
	if n := len(fake.Requests()); n != 1 {
		t.Errorf("provider calls = %d, want 1", n)
	}

	// A provider failure is not an HTTP error: the analysis comes back as failed, the old text kept.
	fake.Reply = func(ai.Request) (ai.Response, error) { return ai.Response{}, ai.ErrUnavailable }
	rec = w.cn.do(http.MethodPost, regenURL(w.plan), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("regenerate with a failing provider = %d %s", rec.Code, rec.Body.String())
	}
	got = decodeJSON[map[string]any](t, rec)
	if got["ai_status"] != "failed" || got["ai_summary"] != "خلاصه عملکرد" || got["regenerated_count"] != float64(2) {
		t.Errorf("analysis after a failure = %v", got)
	}

	// A body that is not a single JSON value is refused before anything happens.
	bad := w.e.call(http.MethodPost, regenURL(w.plan), nil, w.cn.cookieOpt(), rawJSON(`{} x`))
	if bad.Code != http.StatusBadRequest {
		t.Errorf("trailing data = %d, want 400", bad.Code)
	}

	if rec := w.cn.do(http.MethodPost, regenURL(999999), nil); rec.Code != http.StatusNotFound {
		t.Errorf("unknown plan = %d", rec.Code)
	}
	if rec := w.cn.do(http.MethodPost, "/api/v1/plans/abc/analysis/regenerate-notes", nil); rec.Code != http.StatusNotFound {
		t.Errorf("non-numeric id = %d", rec.Code)
	}
	calls := len(fake.Requests())
	other := w.e.newCounselor("b@example.test")
	if rec := other.do(http.MethodPost, regenURL(w.plan), nil); rec.Code != http.StatusNotFound {
		t.Errorf("another counselor's plan = %d", rec.Code)
	}
	if n := len(fake.Requests()); n != calls {
		t.Errorf("a refused request reached the provider (%d calls, want %d)", n, calls)
	}
	if rec := w.e.call(http.MethodPost, regenURL(w.plan), nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("without a session = %d, want 401", rec.Code)
	}
}

func TestRegenerateNotes_HTTP_AnalysisNotStored(t *testing.T) {
	w := newRegenWorld(t, &aitest.Fake{Reply: aitest.Text(regenReply)})
	// A completed plan closed without an analysis, like one ended by replace_active.
	pid := w.e.insertPlan(w.s.id, "completed", "2026-08-01", "2026-08-05")
	w.e.insertStudyTask(pid, w.s.id, w.e.insertSubject(w.s.id, "Chemistry"))
	rec := w.cn.do(http.MethodPost, regenURL(pid), nil)
	if rec.Code != http.StatusConflict || errorCode(t, rec) != "analysis_not_stored" {
		t.Fatalf("regenerate without a stored analysis = %d %s", rec.Code, rec.Body.String())
	}
}

func TestRegenerateNotes_HTTP_NotConfigured(t *testing.T) {
	w := newRegenWorld(t, nil)
	w.complete()
	rec := w.cn.do(http.MethodPost, regenURL(w.plan), nil)
	if rec.Code != http.StatusServiceUnavailable || errorCode(t, rec) != "ai_not_configured" {
		t.Fatalf("regenerate without AI = %d %s", rec.Code, rec.Body.String())
	}
	if msg := decodeJSON[errEnvelope](t, rec).Error.Message; msg != "سرویس هوش مصنوعی پیکربندی نشده است" {
		t.Errorf("message = %q", msg)
	}
}

func TestRegenerateNotes_HTTP_LimitIsPerCounselor(t *testing.T) {
	w := newRegenWorld(t, &aitest.Fake{Reply: aitest.Text(regenReply)})
	w.complete()
	for i := 1; i <= 10; i++ {
		if rec := w.cn.do(http.MethodPost, regenURL(w.plan), nil); rec.Code != http.StatusOK {
			t.Fatalf("call %d = %d %s", i, rec.Code, rec.Body.String())
		}
	}
	rec := w.cn.do(http.MethodPost, regenURL(w.plan), nil)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" || errorCode(t, rec) != "rate_limited" {
		t.Fatalf("11th call = %d %q %s, want 429 with Retry-After", rec.Code, rec.Header().Get("Retry-After"), rec.Body.String())
	}

	// Another counselor has a budget of their own.
	other := w.e.newCounselor("b@example.test")
	sid := w.e.seedStudent(other.id, tok("b"), "1234")
	plan, _, _ := w.e.activePlanFor(sid)
	if rec := other.do(http.MethodPost, planURL(plan, "/complete"), nil); rec.Code != http.StatusOK {
		t.Fatalf("complete = %d %s", rec.Code, rec.Body.String())
	}
	if rec := other.do(http.MethodPost, regenURL(plan), nil); rec.Code != http.StatusOK {
		t.Fatalf("second counselor = %d %s", rec.Code, rec.Body.String())
	}

	// The window slides: an hour later the first counselor can call again.
	w.e.clock.Advance(61 * time.Minute)
	if rec := w.cn.do(http.MethodPost, regenURL(w.plan), nil); rec.Code != http.StatusOK {
		t.Errorf("after the window = %d %s", rec.Code, rec.Body.String())
	}
}

func copyURL(planID int64) string { return planURL(planID, "/copy-message") }

const copyReply = `{"intro":"امیدوارم هفتهٔ خوبی داشته باشی.","closing":"موفق باشی."}`

type copyBody struct {
	PlanID  int64  `json:"plan_id"`
	Message string `json:"message"`
	Source  string `json:"source"`
}

func TestCopyMessage_HTTP(t *testing.T) {
	fake := &aitest.Fake{Reply: aitest.Text(copyReply)}
	w := newRegenWorld(t, fake)

	rec := w.cn.do(http.MethodGet, copyURL(w.plan), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("copy-message = %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
	}
	got := decodeJSON[copyBody](t, rec)
	if got.PlanID != w.plan || got.Source != "ai" || !strings.HasPrefix(got.Message, "سلام ") ||
		!strings.Contains(got.Message, "امیدوارم هفتهٔ خوبی داشته باشی.") ||
		!strings.Contains(got.Message, "برنامهٔ این دوره (۱۴۰۵/۰۷/۰۹ تا ۱۴۰۵/۰۸/۰۹، ۳۱ روز):\n• Math — Work: ۱۰۰ صفحه\n• Math — Work: ۱۰۰ سؤال") ||
		!strings.HasSuffix(got.Message, "\n\nموفق باشی.") {
		t.Errorf("copy-message = %+v", got)
	}
	if keys := decodeJSON[map[string]any](t, rec); len(keys) != 3 {
		t.Errorf("response keys = %v, want plan_id, message and source", keys)
	}

	// A failing provider is not an HTTP error: the template answers.
	fake.Reply = func(ai.Request) (ai.Response, error) { return ai.Response{}, ai.ErrUnavailable }
	rec = w.cn.do(http.MethodGet, copyURL(w.plan), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("copy-message with a failing provider = %d %s", rec.Code, rec.Body.String())
	}
	if got := decodeJSON[copyBody](t, rec); got.Source != "template" || !strings.Contains(got.Message, "موفق باشی!") {
		t.Errorf("copy-message after a failure = %+v", got)
	}

	if rec := w.cn.do(http.MethodGet, copyURL(999999), nil); rec.Code != http.StatusNotFound {
		t.Errorf("unknown plan = %d", rec.Code)
	}
	if rec := w.cn.do(http.MethodGet, "/api/v1/plans/abc/copy-message", nil); rec.Code != http.StatusNotFound {
		t.Errorf("non-numeric id = %d", rec.Code)
	}
	calls := len(fake.Requests())
	other := w.e.newCounselor("b@example.test")
	if rec := other.do(http.MethodGet, copyURL(w.plan), nil); rec.Code != http.StatusNotFound {
		t.Errorf("another counselor's plan = %d", rec.Code)
	}
	if n := len(fake.Requests()); n != calls {
		t.Errorf("a refused request reached the provider (%d calls, want %d)", n, calls)
	}
	if rec := w.e.call(http.MethodGet, copyURL(w.plan), nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("without a session = %d, want 401", rec.Code)
	}
	if rec := w.e.call(http.MethodGet, copyURL(w.plan), nil, withCookie(httpapi.StudentCookie, w.s.cookie)); rec.Code != http.StatusUnauthorized {
		t.Errorf("with a student session = %d, want 401", rec.Code)
	}
}

func TestCopyMessage_HTTP_TemplateWithoutAI(t *testing.T) {
	w := newRegenWorld(t, nil)
	rec := w.cn.do(http.MethodGet, copyURL(w.plan), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("copy-message without AI = %d %s", rec.Code, rec.Body.String())
	}
	got := decodeJSON[copyBody](t, rec)
	if got.Source != "template" || !strings.Contains(got.Message, "برنامهٔ مطالعهٔ این دوره آماده است.") {
		t.Errorf("copy-message = %+v", got)
	}
}

func TestCopyMessage_HTTP_PlanNotActive(t *testing.T) {
	w := newRegenWorld(t, &aitest.Fake{Reply: aitest.Text(copyReply)})
	w.reportBoth("2026-10-07")
	w.complete()
	rec := w.cn.do(http.MethodGet, copyURL(w.plan), nil)
	if rec.Code != http.StatusConflict || errorCode(t, rec) != "plan_not_active" ||
		decodeJSON[errEnvelope](t, rec).Error.Details["status"] != "completed" {
		t.Fatalf("copy-message on a completed plan = %d %s", rec.Code, rec.Body.String())
	}
	draft := w.e.insertPlan(w.s.id, "draft", "2026-11-01", "2026-11-07")
	rec = w.cn.do(http.MethodGet, copyURL(draft), nil)
	if rec.Code != http.StatusConflict || errorCode(t, rec) != "plan_not_active" ||
		decodeJSON[errEnvelope](t, rec).Error.Details["status"] != "draft" {
		t.Fatalf("copy-message on a draft plan = %d %s", rec.Code, rec.Body.String())
	}
}
