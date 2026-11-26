package httpapi_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const (
	studentPlanPath    = "/api/v1/s/me/plan"
	studentReportsPath = "/api/v1/s/me/reports"
	reportDay          = "2026-10-08" // today in Tehran for the shared fake clock
)

type planViewBody struct {
	Plan struct {
		ID        int64  `json:"id"`
		StartDate string `json:"start_date"`
		EndDate   string `json:"end_date"`
	} `json:"plan"`
	Tasks []struct {
		ID           int64   `json:"id"`
		TaskType     string  `json:"task_type"`
		DoneSoFar    float64 `json:"done_so_far"`
		CorrectTotal *int64  `json:"correct_total"`
	} `json:"tasks"`
	Today              string  `json:"today"`
	EarliestReportDate *string `json:"earliest_report_date"`
	LatestReportDate   *string `json:"latest_report_date"`
}

type reportBody struct {
	PlanID     int64   `json:"plan_id"`
	ReportDate string  `json:"report_date"`
	Note       *string `json:"note"`
	Entries    []struct {
		TaskID  int64    `json:"task_id"`
		Amount  *float64 `json:"amount"`
		Correct *int     `json:"correct"`
		Wrong   *int     `json:"wrong"`
		Blank   *int     `json:"blank"`
	} `json:"entries"`
}

type reportListBody struct {
	Reports []reportBody `json:"reports"`
}

func fieldsOf(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	f, _ := decodeJSON[errEnvelope](t, rec).Error.Details["fields"].(map[string]any)
	return f
}

func (s *studentClient) put(date, body string, opts ...reqOpt) *httptest.ResponseRecorder {
	s.e.t.Helper()
	return s.do(http.MethodPut, studentReportsPath+"/"+date, nil, append([]reqOpt{rawJSON(body)}, opts...)...)
}

// studentWorld is one counselor with one student who has an active plan 2026-10-01..2026-10-31.
type studentWorld struct {
	e           *authEnv
	cn          *counselorClient
	s           *studentClient
	plan, study int64
	test        int64
}

func newStudentWorld(t *testing.T) *studentWorld {
	t.Helper()
	e := newAuthEnv(t)
	cn := e.newCounselor("a@example.test")
	s := e.newStudent(cn.id, "one")
	plan, study, test := e.activePlanFor(s.id)
	return &studentWorld{e: e, cn: cn, s: s, plan: plan, study: study, test: test}
}

func (w *studentWorld) bothEntries(amount float64, correct, wrong, blank int) string {
	return fmt.Sprintf(`{"note":"hello","entries":[{"task_id":%d,"amount":%v,"minutes":45},{"task_id":%d,"correct":%d,"wrong":%d,"blank":%d,"minutes":30}]}`,
		w.study, amount, w.test, correct, wrong, blank)
}

func TestStudentPlan_ShowsActivePlanWithoutCounselorData(t *testing.T) {
	w := newStudentWorld(t)

	rec := w.s.do(http.MethodGet, studentPlanPath, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("plan = %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
	}
	for _, banned := range []string{`"student_id"`, `"source"`, `"previous_plan_id"`, `"updated_at"`} {
		if strings.Contains(rec.Body.String(), banned) {
			t.Errorf("student plan leaks %s: %s", banned, rec.Body.String())
		}
	}
	p := decodeJSON[planViewBody](t, rec)
	if p.Plan.ID != w.plan || p.Today != reportDay || len(p.Tasks) != 2 {
		t.Fatalf("plan view = %+v", p)
	}
	if p.EarliestReportDate == nil || *p.EarliestReportDate != reportDay || p.LatestReportDate == nil || *p.LatestReportDate != reportDay {
		t.Errorf("report window = %v..%v", p.EarliestReportDate, p.LatestReportDate)
	}
	for _, task := range p.Tasks {
		if task.DoneSoFar != 0 {
			t.Errorf("task %d done_so_far = %v before any report", task.ID, task.DoneSoFar)
		}
		if (task.TaskType == "test") != (task.CorrectTotal != nil) {
			t.Errorf("task %d (%s) correct_total = %v", task.ID, task.TaskType, task.CorrectTotal)
		}
	}

	// A student without an active plan gets the conflict, not a 404.
	other := w.e.newStudent(w.cn.id, "two")
	rec = other.do(http.MethodGet, studentPlanPath, nil)
	if rec.Code != http.StatusConflict || errorCode(t, rec) != "plan_not_active" {
		t.Fatalf("no active plan = %d %s", rec.Code, rec.Body.String())
	}
}

func TestPutReport_CreateThenCorrect(t *testing.T) {
	w := newStudentWorld(t)

	rec := w.s.put(reportDay, w.bothEntries(2.5, 8, 2, 1))
	if rec.Code != http.StatusOK {
		t.Fatalf("create = %d %s", rec.Code, rec.Body.String())
	}
	r := decodeJSON[reportBody](t, rec)
	if r.PlanID != w.plan || r.ReportDate != reportDay || r.Note == nil || *r.Note != "hello" || len(r.Entries) != 2 {
		t.Fatalf("report = %+v", r)
	}
	for _, banned := range []string{`"student_id"`, `"daily_report_id"`, `"id"`} {
		if strings.Contains(rec.Body.String(), banned) {
			t.Errorf("report leaks %s: %s", banned, rec.Body.String())
		}
	}

	list := decodeJSON[reportListBody](t, w.s.do(http.MethodGet, studentReportsPath, nil))
	if len(list.Reports) != 1 || list.Reports[0].ReportDate != reportDay || len(list.Reports[0].Entries) != 2 {
		t.Fatalf("list = %+v", list)
	}

	rec = w.s.put(reportDay, w.bothEntries(4, 5, 0, 0))
	if rec.Code != http.StatusOK {
		t.Fatalf("correct = %d %s", rec.Code, rec.Body.String())
	}
	list = decodeJSON[reportListBody](t, w.s.do(http.MethodGet, studentReportsPath, nil))
	if len(list.Reports) != 1 {
		t.Fatalf("a correction must not add a report: %+v", list)
	}
	for _, e := range list.Reports[0].Entries {
		switch e.TaskID {
		case w.study:
			if e.Amount == nil || *e.Amount != 4 {
				t.Errorf("study amount = %v, want 4", e.Amount)
			}
		case w.test:
			if e.Correct == nil || *e.Correct != 5 || *e.Wrong != 0 || *e.Blank != 0 {
				t.Errorf("test counts = %+v", e)
			}
		default:
			t.Errorf("unexpected task %d", e.TaskID)
		}
	}

	p := decodeJSON[planViewBody](t, w.s.do(http.MethodGet, studentPlanPath, nil))
	for _, task := range p.Tasks {
		want := 4.0
		if task.TaskType == "test" {
			want = 5
		}
		if task.DoneSoFar != want {
			t.Errorf("task %d done_so_far = %v, want %v (only the second submission counts)", task.ID, task.DoneSoFar, want)
		}
	}
}

func TestPutReport_FieldErrors(t *testing.T) {
	w := newStudentWorld(t)
	s, tk := w.study, w.test
	entries101 := strings.TrimSuffix(strings.Repeat(fmt.Sprintf(`{"task_id":%d,"amount":1,"minutes":0},`, s), 101), ",")

	for _, tc := range []struct {
		name, date, body string
		code             string
		fields           map[string]string
	}{
		{"month 13", "2026-13-01", `{}`, "validation_failed", map[string]string{"date": "invalid_date"}},
		{"not a date", "abc", `{}`, "validation_failed", map[string]string{"date": "invalid_date"}},
		{"future", "2026-10-09", `{}`, "validation_failed", map[string]string{"date": "in_the_future"}},
		{"eight days back", "2026-09-30", `{}`, "validation_failed", map[string]string{"date": "too_old"}},
		{"note too long", reportDay, `{"note":"` + strings.Repeat("a", 2001) + `"}`, "validation_failed", map[string]string{"note": "too_long"}},
		{"101 entries", reportDay, `{"entries":[` + entries101 + `]}`, "validation_failed", map[string]string{"entries": "too_many"}},
		{"duplicate task", reportDay, fmt.Sprintf(`{"entries":[{"task_id":%d,"amount":1,"minutes":0},{"task_id":%d,"amount":2,"minutes":0}]}`, s, s),
			"validation_failed", map[string]string{"entries[1].task_id": "duplicate"}},
		{"negative amount", reportDay, fmt.Sprintf(`{"entries":[{"task_id":%d,"amount":-1,"minutes":0}]}`, s),
			"validation_failed", map[string]string{"entries[0].amount": "invalid_number"}},
		{"three decimals", reportDay, fmt.Sprintf(`{"entries":[{"task_id":%d,"amount":1.234,"minutes":0}]}`, s),
			"validation_failed", map[string]string{"entries[0].amount": "invalid_number"}},
		{"json overflow", reportDay, fmt.Sprintf(`{"entries":[{"task_id":%d,"amount":1e400,"minutes":0}]}`, s),
			"validation_failed", map[string]string{"body": "invalid_json"}},
		{"fractional count", reportDay, fmt.Sprintf(`{"entries":[{"task_id":%d,"correct":1.5,"wrong":0,"blank":0,"minutes":0}]}`, tk),
			"validation_failed", map[string]string{"body": "invalid_json"}},
		{"negative count", reportDay, fmt.Sprintf(`{"entries":[{"task_id":%d,"correct":-1,"wrong":0,"blank":0,"minutes":0}]}`, tk),
			"validation_failed", map[string]string{"entries[0].correct": "invalid_count"}},
		{"missing count", reportDay, fmt.Sprintf(`{"entries":[{"task_id":%d,"correct":1,"wrong":0,"minutes":0}]}`, tk),
			"validation_failed", map[string]string{"entries[0].blank": "required"}},
		{"amount on a test task", reportDay, fmt.Sprintf(`{"entries":[{"task_id":%d,"amount":3,"minutes":0}]}`, tk),
			"validation_failed", map[string]string{"entries[0]": "shape_mismatch"}},
		{"counts on a study task", reportDay, fmt.Sprintf(`{"entries":[{"task_id":%d,"correct":1,"wrong":0,"blank":0,"minutes":0}]}`, s),
			"validation_failed", map[string]string{"entries[0]": "shape_mismatch"}},
		{"empty entry", reportDay, fmt.Sprintf(`{"entries":[{"task_id":%d,"minutes":0}]}`, s),
			"validation_failed", map[string]string{"entries[0]": "empty_entry"}},
		{"mixed entry", reportDay, fmt.Sprintf(`{"entries":[{"task_id":%d,"amount":1,"correct":1,"wrong":0,"blank":0,"minutes":0}]}`, s),
			"validation_failed", map[string]string{"entries[0]": "mixed_shape"}},
		{"missing task id", reportDay, `{"entries":[{"amount":1,"minutes":0}]}`,
			"validation_failed", map[string]string{"entries[0].task_id": "required"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := w.s.put(tc.date, tc.body)
			if rec.Code != http.StatusBadRequest || errorCode(t, rec) != tc.code {
				t.Fatalf("= %d %s, want 400 %s", rec.Code, rec.Body.String(), tc.code)
			}
			got := fieldsOf(t, rec)
			if len(got) != len(tc.fields) {
				t.Errorf("fields = %v, want %v", got, tc.fields)
			}
			for k, v := range tc.fields {
				if got[k] != v {
					t.Errorf("fields[%q] = %v, want %q (all: %v)", k, got[k], v, got)
				}
			}
			if n := w.e.countReports(w.s.id); n != 0 {
				t.Errorf("a refused report left %d daily_reports", n)
			}
		})
	}

	t.Run("outside the plan range", func(t *testing.T) {
		e := w.e
		late := e.newStudent(w.cn.id, "late")
		subj := e.insertSubject(late.id, "Math")
		plan := e.insertPlan(late.id, "active", "2026-10-09", "2026-10-31")
		task := e.insertStudyTask(plan, late.id, subj)
		rec := late.put(reportDay, fmt.Sprintf(`{"entries":[{"task_id":%d,"amount":1,"minutes":0}]}`, task))
		if rec.Code != http.StatusBadRequest || fieldsOf(t, rec)["date"] != "outside_plan_range" {
			t.Fatalf("= %d %s", rec.Code, rec.Body.String())
		}
		if n := e.countReports(late.id); n != 0 {
			t.Errorf("left %d daily_reports", n)
		}
	})
}

func TestPutReport_UnknownTaskForeignAndMissingAreIdentical(t *testing.T) {
	w := newStudentWorld(t)
	other := w.e.newStudent(w.cn.id, "two")
	_, foreignStudy, _ := w.e.activePlanFor(other.id)

	body := func(id int64) string { return fmt.Sprintf(`{"entries":[{"task_id":%d,"amount":1,"minutes":0}]}`, id) }
	foreign := w.s.put(reportDay, body(foreignStudy))
	missing := w.s.put(reportDay, body(987654321))
	if foreign.Code != http.StatusBadRequest || fieldsOf(t, foreign)["entries[0].task_id"] != "unknown_task" {
		t.Fatalf("foreign task = %d %s", foreign.Code, foreign.Body.String())
	}
	if foreign.Body.String() != missing.Body.String() || foreign.Code != missing.Code {
		t.Errorf("foreign %d %s differs from missing %d %s", foreign.Code, foreign.Body.String(), missing.Code, missing.Body.String())
	}
	if n := w.e.countReports(w.s.id); n != 0 {
		t.Errorf("left %d daily_reports", n)
	}
}

func TestPutReport_IgnoresOwnershipFieldsAndUnknownKeys(t *testing.T) {
	w := newStudentWorld(t)
	other := w.e.newStudent(w.cn.id, "two")
	otherPlan, _, _ := w.e.activePlanFor(other.id)

	body := fmt.Sprintf(`{"student_id":%d,"plan_id":%d,"id":1,"daily_report_id":1,"report_date":"2026-10-02","note":"n",
		"entries":[{"task_id":%d,"amount":3,"minutes":0,"student_id":%d,"plan_id":%d,"id":9,"daily_report_id":9,"report_date":"2026-10-02"}]}`,
		other.id, otherPlan, w.study, other.id, otherPlan)
	rec := w.s.put(reportDay, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("= %d %s", rec.Code, rec.Body.String())
	}
	var studentID, planID int64
	var date string
	err := w.e.pool.QueryRow(context.Background(),
		`SELECT student_id, plan_id, report_date::text FROM daily_reports WHERE student_id IN ($1, $2)`, w.s.id, other.id).
		Scan(&studentID, &planID, &date)
	if err != nil {
		t.Fatal(err)
	}
	if studentID != w.s.id || planID != w.plan || date != reportDay {
		t.Errorf("stored student=%d plan=%d date=%s, want %d %d %s", studentID, planID, date, w.s.id, w.plan, reportDay)
	}
	if n := w.e.countReports(other.id); n != 0 {
		t.Errorf("the body made a report for another student: %d", n)
	}
}

func TestPutReport_PlanStates(t *testing.T) {
	w := newStudentWorld(t)
	if rec := w.cn.do(http.MethodPost, "/api/v1/plans/"+itoa(w.plan)+"/cancel", nil); rec.Code != http.StatusOK {
		t.Fatalf("cancel = %d %s", rec.Code, rec.Body.String())
	}
	rec := w.s.put(reportDay, `{}`)
	if rec.Code != http.StatusConflict || errorCode(t, rec) != "plan_not_active" {
		t.Fatalf("cancelled plan = %d %s", rec.Code, rec.Body.String())
	}

	done := w.e.newStudent(w.cn.id, "two")
	w.e.insertPlan(done.id, "completed", "2026-09-01", "2026-09-30")
	rec = done.put(reportDay, `{}`)
	if rec.Code != http.StatusConflict || errorCode(t, rec) != "plan_not_active" {
		t.Fatalf("completed plan = %d %s", rec.Code, rec.Body.String())
	}
	if n := w.e.countReports(w.s.id) + w.e.countReports(done.id); n != 0 {
		t.Errorf("left %d daily_reports", n)
	}
}

func TestStudentRoutes_ArchivedStudentLosesAccess(t *testing.T) {
	w := newStudentWorld(t)
	if rec := w.cn.do(http.MethodPost, "/api/v1/students/"+itoa(w.s.id)+"/archive", nil); rec.Code != http.StatusOK {
		t.Fatalf("archive = %d %s", rec.Code, rec.Body.String())
	}
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, studentPlanPath},
		{http.MethodGet, studentReportsPath},
		{http.MethodPut, studentReportsPath + "/" + reportDay},
	} {
		if rec := w.s.do(tc.method, tc.path, nil); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s for an archived student = %d, want 401", tc.method, tc.path, rec.Code)
		}
	}
	if n := w.e.countReports(w.s.id); n != 0 {
		t.Errorf("left %d daily_reports", n)
	}
}

func TestStudentRoutes_RejectBadTransport(t *testing.T) {
	w := newStudentWorld(t)
	valid := fmt.Sprintf(`{"entries":[{"task_id":%d,"amount":1,"minutes":0}]}`, w.study)

	for name, opt := range map[string]reqOpt{"no origin": noOrigin(), "foreign origin": withHeader("Origin", "http://evil.example")} {
		rec := w.s.put(reportDay, valid, opt)
		if rec.Code != http.StatusForbidden || errorCode(t, rec) != "origin_not_allowed" {
			t.Errorf("%s = %d %s, want 403 origin_not_allowed", name, rec.Code, rec.Body.String())
		}
	}

	pad := strings.Repeat("a", bodyLimit)
	if rec := w.s.put(reportDay, `{"note":"`+pad+`"}`); rec.Code != http.StatusRequestEntityTooLarge || errorCode(t, rec) != "payload_too_large" {
		t.Errorf("oversized = %d %s, want 413 payload_too_large", rec.Code, rec.Body.String())
	}

	for name, body := range map[string]string{"malformed": `{"note":`, "trailing data": valid + " x", "second value": valid + valid} {
		rec := w.s.put(reportDay, body)
		if rec.Code != http.StatusBadRequest || fieldsOf(t, rec)["body"] != "invalid_json" {
			t.Errorf("%s = %d %s, want 400 invalid_json", name, rec.Code, rec.Body.String())
		}
	}
	if n := w.e.countReports(w.s.id); n != 0 {
		t.Fatalf("refused requests left %d daily_reports", n)
	}

	// An absent body is a legal empty report.
	rec := w.s.do(http.MethodPut, studentReportsPath+"/"+reportDay, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("empty body = %d %s", rec.Code, rec.Body.String())
	}
	r := decodeJSON[reportBody](t, rec)
	if r.Note != nil || len(r.Entries) != 0 || !strings.Contains(rec.Body.String(), `"entries":[]`) {
		t.Errorf("empty report = %s", rec.Body.String())
	}
}

func TestStudentRoutes_AreNoStoreAndListsAreNeverNull(t *testing.T) {
	w := newStudentWorld(t)
	for name, rec := range map[string]*httptest.ResponseRecorder{
		"GET plan":    w.s.do(http.MethodGet, studentPlanPath, nil),
		"GET reports": w.s.do(http.MethodGet, studentReportsPath, nil),
		"PUT report":  w.s.put(reportDay, `{}`),
	} {
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s = %d, Cache-Control %q", name, rec.Code, rec.Header().Get("Cache-Control"))
		}
	}
	// A student with no reports at all.
	fresh := w.e.newStudent(w.cn.id, "two")
	rec := fresh.do(http.MethodGet, studentReportsPath, nil)
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"reports":[]}` {
		t.Fatalf("empty list = %d %s", rec.Code, rec.Body.String())
	}
}

func TestStudentRoutes_SharePerSessionLimit(t *testing.T) {
	w := newStudentWorld(t)
	for i := 1; i <= 120; i++ {
		if rec := w.s.do(http.MethodGet, studentReportsPath, nil); rec.Code != http.StatusOK {
			t.Fatalf("request %d = %d", i, rec.Code)
		}
	}
	rec := w.s.do(http.MethodGet, studentPlanPath, nil)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("121st request = %d, Retry-After %q", rec.Code, rec.Header().Get("Retry-After"))
	}
}

func TestStudentList_Validation(t *testing.T) {
	w := newStudentWorld(t)
	for _, tc := range []struct {
		name, query string
		fields      map[string]string
	}{
		{"from after to", "?from=2026-10-05&to=2026-10-01", map[string]string{"from": "after_to"}},
		{"range too large", "?from=2025-01-01&to=2026-10-01", map[string]string{"to": "range_too_large"}},
		{"bad from", "?from=nope", map[string]string{"from": "invalid_date"}},
		{"bad to", "?to=2026-02-30", map[string]string{"to": "invalid_date"}},
	} {
		rec := w.s.do(http.MethodGet, studentReportsPath+tc.query, nil)
		if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "validation_failed" {
			t.Errorf("%s = %d %s", tc.name, rec.Code, rec.Body.String())
			continue
		}
		got := fieldsOf(t, rec)
		for k, v := range tc.fields {
			if got[k] != v {
				t.Errorf("%s: fields = %v, want %v", tc.name, got, tc.fields)
			}
		}
	}
}

func TestStudentList_NeverShowsAnotherStudentsReports(t *testing.T) {
	w := newStudentWorld(t)
	other := w.e.newStudent(w.cn.id, "two")
	_, otherStudy, _ := w.e.activePlanFor(other.id)

	for _, day := range []string{"2026-10-06", reportDay} {
		w.e.clock.onDay(t, day, func() {
			if rec := w.s.put(day, fmt.Sprintf(`{"note":"mine","entries":[{"task_id":%d,"amount":1,"minutes":0}]}`, w.study)); rec.Code != http.StatusOK {
				t.Fatalf("mine %s = %d %s", day, rec.Code, rec.Body.String())
			}
			if rec := other.put(day, fmt.Sprintf(`{"note":"theirs","entries":[{"task_id":%d,"amount":2,"minutes":0}]}`, otherStudy)); rec.Code != http.StatusOK {
				t.Fatalf("theirs %s = %d %s", day, rec.Code, rec.Body.String())
			}
		})
	}
	for _, tc := range []struct {
		c    *studentClient
		note string
		plan int64
	}{{w.s, "mine", w.plan}, {other, "theirs", 0}} {
		rec := tc.c.do(http.MethodGet, studentReportsPath, nil)
		list := decodeJSON[reportListBody](t, rec)
		if len(list.Reports) != 2 {
			t.Fatalf("%s list = %s", tc.note, rec.Body.String())
		}
		for _, r := range list.Reports {
			if r.Note == nil || *r.Note != tc.note || (tc.plan != 0 && r.PlanID != tc.plan) {
				t.Errorf("%s session sees %+v", tc.note, r)
			}
		}
		if list.Reports[0].ReportDate != "2026-10-06" || list.Reports[1].ReportDate != reportDay {
			t.Errorf("%s list is not ascending by date: %s", tc.note, rec.Body.String())
		}
	}
}

// Yesterday's report closes at 10:00:00 Tehran: 09:59:59 still takes it, one second later it is too_old.
func TestPutReport_CutoffOverHTTP(t *testing.T) {
	w := newStudentWorld(t)
	body := fmt.Sprintf(`{"entries":[{"task_id":%d,"amount":1,"minutes":0}]}`, w.study)

	w.e.clock.Advance(21*time.Hour + 29*time.Minute + 59*time.Second) // 2026-10-09T06:29:59Z
	if rec := w.s.put(reportDay, body); rec.Code != http.StatusOK {
		t.Fatalf("at 09:59:59 = %d %s, want 200", rec.Code, rec.Body.String())
	}

	w.e.clock.Advance(time.Second)
	rec := w.s.put(reportDay, body)
	if rec.Code != http.StatusBadRequest || fieldsOf(t, rec)["date"] != "too_old" {
		t.Fatalf("at 10:00:00 = %d %s, want 400 too_old", rec.Code, rec.Body.String())
	}
}

func TestPutReport_RequiresMinutes(t *testing.T) {
	w := newStudentWorld(t)

	rec := w.s.put(reportDay, fmt.Sprintf(`{"entries":[{"task_id":%d,"amount":1}]}`, w.study))
	if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "validation_failed" {
		t.Fatalf("= %d %s, want 400 validation_failed", rec.Code, rec.Body.String())
	}
	if got := fieldsOf(t, rec); len(got) != 1 || got["entries[0].minutes"] != "required" {
		t.Fatalf("fields = %v, want only entries[0].minutes=required", got)
	}
	if n := w.e.countReports(w.s.id); n != 0 {
		t.Errorf("a refused report left %d daily_reports", n)
	}
}

func TestStudentPlans_HTTP(t *testing.T) {
	w := newStudentWorld(t)
	plansPath := studentPlanPath + "s"

	// A student with no plan at all: 200 and an empty array, never null.
	fresh := w.e.newStudent(w.cn.id, "two")
	rec := fresh.do(http.MethodGet, plansPath, nil)
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"plans":[]}` {
		t.Fatalf("empty list = %d %s", rec.Code, rec.Body.String())
	}

	old := w.e.insertPlan(w.s.id, "completed", "2026-09-01", "2026-09-20")
	draft := w.e.insertPlan(w.s.id, "draft", "2026-11-01", "2026-11-10")
	rec = w.s.do(http.MethodGet, plansPath, nil)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("list = %d %s (Cache-Control %q)", rec.Code, rec.Body.String(), rec.Header().Get("Cache-Control"))
	}
	list := decodeJSON[struct {
		Plans []struct {
			ID      int64  `json:"id"`
			Status  string `json:"status"`
			Current bool   `json:"current"`
		} `json:"plans"`
	}](t, rec)
	if len(list.Plans) != 2 || list.Plans[0].ID != w.plan || !list.Plans[0].Current || list.Plans[1].ID != old || list.Plans[1].Current {
		t.Fatalf("plans = %s", rec.Body.String())
	}
	for _, banned := range []string{`"student_id"`, `"previous_plan_id"`, `"updated_at"`, `"source"`} {
		if strings.Contains(rec.Body.String(), banned) {
			t.Errorf("plan list leaks %s: %s", banned, rec.Body.String())
		}
	}

	rec = w.s.do(http.MethodGet, fmt.Sprintf("%s/%d", plansPath, old), nil)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("detail = %d %s", rec.Code, rec.Body.String())
	}
	detail := decodeJSON[struct {
		Plan struct {
			ID int64 `json:"id"`
		} `json:"plan"`
		Tasks   []any `json:"tasks"`
		Reports []any `json:"reports"`
	}](t, rec)
	if detail.Plan.ID != old || detail.Tasks == nil || detail.Reports == nil {
		t.Fatalf("detail = %s", rec.Body.String())
	}

	// Another student's plan, a draft, a missing id and a non-numeric id are all 404.
	foreign := w.e.insertPlan(fresh.id, "completed", "2026-09-01", "2026-09-20")
	for name, id := range map[string]string{
		"foreign": fmt.Sprint(foreign), "draft": fmt.Sprint(draft), "missing": "999999", "non-numeric": "abc",
	} {
		rec := w.s.do(http.MethodGet, plansPath+"/"+id, nil)
		if rec.Code != http.StatusNotFound || errorCode(t, rec) != "not_found" {
			t.Errorf("%s = %d %s, want 404 not_found", name, rec.Code, rec.Body.String())
		}
	}
}
