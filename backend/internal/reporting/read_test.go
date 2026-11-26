package reporting_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"konkoor/internal/domain"
	"konkoor/internal/reporting"
)

// reportOn records a report through the service, failing the test on error. A report is only writable
// for today and, until the cutoff, yesterday, so the clock is moved to noon Tehran on the report's date
// for the call and put back afterwards; the window rule itself is never bypassed.
func (e *env) reportOn(sid int64, date string, entries ...reporting.EntryInput) {
	e.t.Helper()
	saved := e.now.Load()
	e.setNow(date + "T09:00:00Z")
	defer e.now.Store(saved)
	if _, err := e.svc.Upsert(ctx, sid, date, reporting.UpsertInput{Entries: entries}); err != nil {
		e.t.Fatalf("report %s: %v", date, err)
	}
}

// oldReport inserts a report with one study entry straight into the tables, for a plan that is not
// active (the service only writes to the active plan).
func (e *env) oldReport(sid, planID, taskID int64, date string, amount float64) {
	e.t.Helper()
	rid := e.insertID(`INSERT INTO daily_reports (plan_id, student_id, report_date) VALUES ($1, $2, $3) RETURNING id`,
		planID, sid, day(date))
	e.exec(`INSERT INTO task_progress (plan_id, task_id, daily_report_id, amount) VALUES ($1, $2, $3, $4)`,
		planID, taskID, rid, amount)
}

func TestActivePlan_ReturnsTasksWithRawCumulativeSums(t *testing.T) {
	e := newEnv(t)
	f := e.activePlanWithTasks()
	idleID := e.studyTask(f.planID, f.sid, e.subject(f.sid, "Physics")) // no progress at all

	e.reportOn(f.sid, "2026-10-05", studyEntry(f.studyID, 2), testEntry(f.testID, 5, 3, 2))
	e.reportOn(f.sid, "2026-10-08", studyEntry(f.studyID, 3.5), testEntry(f.testID, 10, 1, 4))

	p, err := e.svc.ActivePlan(ctx, f.sid)
	if err != nil {
		t.Fatal(err)
	}
	if p.Plan.ID != f.planID || p.Plan.StartDate != "2026-10-01" || p.Plan.EndDate != "2026-10-31" || p.Plan.ActivatedAt == nil {
		t.Fatalf("plan = %+v", p.Plan)
	}
	if p.Today != "2026-10-08" || p.EarliestReportDate == nil || *p.EarliestReportDate != "2026-10-08" ||
		p.LatestReportDate == nil || *p.LatestReportDate != "2026-10-08" {
		t.Fatalf("window = today %q, earliest %v, latest %v", p.Today, p.EarliestReportDate, p.LatestReportDate)
	}
	if len(p.Tasks) != 3 || p.Tasks[0].ID != f.studyID || p.Tasks[1].ID != f.testID || p.Tasks[2].ID != idleID {
		t.Fatalf("tasks not ordered by id: %+v", p.Tasks)
	}

	study, test, idle := p.Tasks[0], p.Tasks[1], p.Tasks[2]
	if study.SubjectName != "Math" || study.Title != "Read" || study.TaskType != "study" || study.TargetValue != 50 ||
		study.Unit != "page" || study.Weight == 0 || study.SubjectID == 0 {
		t.Fatalf("study task fields = %+v", study)
	}
	if study.DoneSoFar != 5.5 || study.CorrectTotal != nil || study.WrongTotal != nil || study.BlankTotal != nil {
		t.Fatalf("study totals = %+v", study)
	}
	if test.DoneSoFar != 25 || test.CorrectTotal == nil || *test.CorrectTotal != 15 || test.WrongTotal == nil ||
		*test.WrongTotal != 4 || test.BlankTotal == nil || *test.BlankTotal != 6 || test.TargetValue != 100 {
		t.Fatalf("test totals = %+v", test)
	}
	if idle.DoneSoFar != 0 || idle.SubjectName != "Physics" {
		t.Fatalf("idle task = %+v", idle)
	}

	// A test task with no progress reports zero counts (not nil, not missing).
	lone := e.activePlanWithTasks()
	lp, err := e.svc.ActivePlan(ctx, lone.sid)
	if err != nil {
		t.Fatal(err)
	}
	lt := lp.Tasks[1]
	if lt.DoneSoFar != 0 || lt.CorrectTotal == nil || *lt.CorrectTotal != 0 || *lt.WrongTotal != 0 || *lt.BlankTotal != 0 {
		t.Fatalf("untouched test task = %+v", lt)
	}
}

func TestActivePlan_NoReportableDays(t *testing.T) {
	e := newEnv(t)

	future := e.student(e.counselor())
	fp := e.plan(future, "active", "2026-10-09", "2026-10-31") // starts tomorrow
	e.studyTask(fp, future, e.subject(future, "Math"))
	p, err := e.svc.ActivePlan(ctx, future)
	if err != nil {
		t.Fatal(err)
	}
	if p.Plan.ID != fp || len(p.Tasks) != 1 || p.EarliestReportDate != nil || p.LatestReportDate != nil {
		t.Fatalf("future plan = %+v", p)
	}

	past := e.student(e.counselor())
	pp := e.plan(past, "active", "2026-09-01", "2026-09-18") // ended 20 days ago, still active
	e.studyTask(pp, past, e.subject(past, "Math"))
	p, err = e.svc.ActivePlan(ctx, past)
	if err != nil {
		t.Fatal(err)
	}
	if p.Plan.ID != pp || len(p.Tasks) != 1 || p.EarliestReportDate != nil || p.LatestReportDate != nil {
		t.Fatalf("ended plan = %+v", p)
	}
}

func TestActivePlan_StatesAndIsolation(t *testing.T) {
	e := newEnv(t)

	for _, status := range []string{"draft", "completed", "cancelled"} {
		sid := e.student(e.counselor())
		e.plan(sid, status, "2026-10-01", "2026-10-31")
		if _, err := e.svc.ActivePlan(ctx, sid); !errors.Is(err, reporting.ErrPlanNotActive) {
			t.Errorf("%s plan: err = %v, want ErrPlanNotActive", status, err)
		}
	}
	if _, err := e.svc.ActivePlan(ctx, e.student(e.counselor())); !errors.Is(err, reporting.ErrPlanNotActive) {
		t.Errorf("no plan: err = %v, want ErrPlanNotActive", err)
	}

	mine, other := e.activePlanWithTasks(), e.activePlanWithTasks()
	e.reportOn(mine.sid, "2026-10-08", studyEntry(mine.studyID, 2))
	e.reportOn(other.sid, "2026-10-08", studyEntry(other.studyID, 40), testEntry(other.testID, 9, 9, 9))

	p, err := e.svc.ActivePlan(ctx, mine.sid)
	if err != nil {
		t.Fatal(err)
	}
	if p.Plan.ID != mine.planID || len(p.Tasks) != 2 || p.Tasks[0].DoneSoFar != 2 || p.Tasks[1].DoneSoFar != 0 {
		t.Fatalf("another student's data leaked: %+v", p)
	}
	for _, task := range p.Tasks {
		if task.ID == other.studyID || task.ID == other.testID {
			t.Fatalf("another student's task listed: %+v", task)
		}
	}

	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"student_id", "source", "previous_plan_id", "updated_at", "counselor_id"} {
		if strings.Contains(string(b), `"`+key+`"`) {
			t.Errorf("response exposes %q: %s", key, b)
		}
	}
}

func TestActivePlan_WindowFollowsTheTehranClock(t *testing.T) {
	e := newEnv(t)
	f := e.activePlanWithTasks()

	e.setNow("2026-10-08T21:00:00Z") // 00:30 on the 9th in Tehran
	p, err := e.svc.ActivePlan(ctx, f.sid)
	if err != nil {
		t.Fatal(err)
	}
	if p.Today != "2026-10-09" || p.LatestReportDate == nil || *p.LatestReportDate != "2026-10-09" {
		t.Fatalf("today = %q, latest = %v", p.Today, p.LatestReportDate)
	}

	if p.EarliestReportDate == nil || *p.EarliestReportDate != "2026-10-08" {
		t.Fatalf("00:30 on the 9th: earliest = %v, want yesterday (before the cutoff)", p.EarliestReportDate)
	}

	e.setNow("2026-10-08T20:29:59Z") // 23:59:59 on the 8th
	if p, err = e.svc.ActivePlan(ctx, f.sid); err != nil || p.Today != "2026-10-08" {
		t.Fatalf("before midnight: %q, %v", p.Today, err)
	}

	e.setNow("2026-10-09T06:29:59Z") // 09:59:59 on the 9th: yesterday is still writable
	if p, err = e.svc.ActivePlan(ctx, f.sid); err != nil || p.Today != "2026-10-09" ||
		p.EarliestReportDate == nil || *p.EarliestReportDate != "2026-10-08" {
		t.Fatalf("09:59:59: %+v, %v", p, err)
	}

	e.setNow("2026-10-09T06:30:00Z") // 10:00:00: only today
	if p, err = e.svc.ActivePlan(ctx, f.sid); err != nil || p.Today != "2026-10-09" ||
		p.EarliestReportDate == nil || *p.EarliestReportDate != "2026-10-09" {
		t.Fatalf("10:00:00: %+v, %v", p, err)
	}
}

// listFixture: reports on 2026-09-30 (plan A, completed) and 2026-10-06 / 2026-10-08 (plan B, active) for
// one student. The old report sits one day outside the default window (2026-10-01..2026-10-08).
func listFixture(e *env) (sid int64, taskA, studyB, testB int64) {
	sid = e.student(e.counselor())
	subj := e.subject(sid, "Math")
	planA := e.plan(sid, "completed", "2026-09-20", "2026-10-03")
	taskA = e.studyTask(planA, sid, subj)
	e.oldReport(sid, planA, taskA, "2026-09-30", 7)

	planB := e.plan(sid, "active", "2026-10-04", "2026-10-31")
	studyB, testB = e.studyTask(planB, sid, subj), e.testTask(planB, sid, subj)
	e.reportOn(sid, "2026-10-06", studyEntry(studyB, 2))
	e.reportOn(sid, "2026-10-08", studyEntry(studyB, 3), testEntry(testB, 5, 3, 2))
	return sid, taskA, studyB, testB
}

func dates(rs []reporting.Report) []string {
	out := make([]string, 0, len(rs))
	for _, r := range rs {
		out = append(out, r.ReportDate)
	}
	return out
}

func sameDates(t *testing.T, label string, rs []reporting.Report, want ...string) {
	t.Helper()
	got := dates(rs)
	if len(got) != len(want) {
		t.Fatalf("%s: dates = %v, want %v", label, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%s: dates = %v, want %v", label, got, want)
		}
	}
}

func TestList_DefaultsAndRanges(t *testing.T) {
	e := newEnv(t)
	sid, taskA, studyB, testB := listFixture(e)

	rs, err := e.svc.List(ctx, sid, "", "") // 2026-10-01..2026-10-08
	if err != nil {
		t.Fatal(err)
	}
	sameDates(t, "default", rs, "2026-10-06", "2026-10-08")
	if len(rs[0].Entries) != 1 || rs[0].Entries[0].TaskID != studyB || *rs[0].Entries[0].Amount != 2 {
		t.Fatalf("10-06 entries = %+v", rs[0].Entries)
	}
	if len(rs[1].Entries) != 2 || rs[1].Entries[0].TaskID != studyB || *rs[1].Entries[0].Amount != 3 ||
		rs[1].Entries[1].TaskID != testB || *rs[1].Entries[1].Correct != 5 || *rs[1].Entries[1].Wrong != 3 || *rs[1].Entries[1].Blank != 2 {
		t.Fatalf("10-08 entries = %+v", rs[1].Entries)
	}

	rs, err = e.svc.List(ctx, sid, "2026-09-30", "2026-10-08") // across both plans
	if err != nil {
		t.Fatal(err)
	}
	sameDates(t, "explicit", rs, "2026-09-30", "2026-10-06", "2026-10-08")
	if len(rs[0].Entries) != 1 || rs[0].Entries[0].TaskID != taskA || *rs[0].Entries[0].Amount != 7 || rs[0].PlanID == rs[1].PlanID {
		t.Fatalf("old plan report = %+v", rs[0])
	}

	rs, err = e.svc.List(ctx, sid, "2026-10-06", "") // from only: to = today
	if err != nil {
		t.Fatal(err)
	}
	sameDates(t, "from only", rs, "2026-10-06", "2026-10-08")

	rs, err = e.svc.List(ctx, sid, "", "2026-10-06") // to only: from = to - 7 = 2026-09-29
	if err != nil {
		t.Fatal(err)
	}
	sameDates(t, "to only", rs, "2026-09-30", "2026-10-06")

	rs, err = e.svc.List(ctx, sid, "2026-10-07", "2026-10-07")
	if err != nil || rs == nil || len(rs) != 0 {
		t.Fatalf("empty range = %v (nil %v), %v", rs, rs == nil, err)
	}
	if b, _ := json.Marshal(rs); string(b) != "[]" {
		t.Fatalf("empty range encodes as %s", b)
	}
}

func TestList_DefaultWindowIncludesItsFirstDay(t *testing.T) {
	e := newEnv(t)
	f := e.activePlanWithTasks()
	e.reportOn(f.sid, "2026-10-01", studyEntry(f.studyID, 1)) // today(10-08) - 7 days

	rs, err := e.svc.List(ctx, f.sid, "", "")
	if err != nil {
		t.Fatal(err)
	}
	sameDates(t, "default window", rs, "2026-10-01")
}

func TestList_Validation(t *testing.T) {
	e := newEnv(t)
	sid := e.student(e.counselor())

	cases := []struct {
		name, from, to string
		want           map[string]string // nil = ok
	}{
		{"from after to", "2026-10-08", "2026-10-01", map[string]string{"from": "after_to"}},
		{"367 days", "2026-01-01", "2027-01-02", map[string]string{"to": "range_too_large"}},
		{"366 days", "2026-01-01", "2027-01-01", nil},
		{"from after the default to", "2026-10-09", "", map[string]string{"from": "after_to"}},
		{"far from with the default to", "2024-01-01", "", map[string]string{"to": "range_too_large"}},
		{"bad from", "abc", "2026-10-08", map[string]string{"from": "invalid_date"}},
		{"bad to", "2026-10-01", "abc", map[string]string{"to": "invalid_date"}},
		{"both bad", "abc", "2026-13-45", map[string]string{"from": "invalid_date", "to": "invalid_date"}},
		{"bad to, default from", "", "abc", map[string]string{"to": "invalid_date"}},
		{"wrong format", "2026-1-1", "2026-10-08", map[string]string{"from": "invalid_date"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rs, err := e.svc.List(ctx, sid, c.from, c.to)
			if c.want == nil {
				if err != nil || rs == nil {
					t.Fatalf("rs = %v, err = %v, want ok", rs, err)
				}
				return
			}
			wantFields(t, err, c.want)
		})
	}
}

func TestList_IsolatedPerStudent(t *testing.T) {
	e := newEnv(t)
	mine, other := e.activePlanWithTasks(), e.activePlanWithTasks()
	e.reportOn(mine.sid, "2026-10-07", studyEntry(mine.studyID, 1))
	e.reportOn(other.sid, "2026-10-07", studyEntry(other.studyID, 50), testEntry(other.testID, 1, 2, 3))
	e.reportOn(other.sid, "2026-10-08", studyEntry(other.studyID, 5))

	rs, err := e.svc.List(ctx, mine.sid, "", "")
	if err != nil {
		t.Fatal(err)
	}
	sameDates(t, "mine", rs, "2026-10-07")
	if rs[0].PlanID != mine.planID || len(rs[0].Entries) != 1 || rs[0].Entries[0].TaskID != mine.studyID || *rs[0].Entries[0].Amount != 1 {
		t.Fatalf("report = %+v", rs[0])
	}

	b, err := json.Marshal(rs)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"student_id", "id", "source", "counselor_id"} {
		if strings.Contains(string(b), `"`+key+`"`) {
			t.Errorf("response exposes %q: %s", key, b)
		}
	}
}

// Cancelled plans are exempt from no_plan_overlap, so one student can hold two reports for the same date
// (one on a cancelled plan, one on the active plan). The list must order them deterministically: by date,
// then by report id. The cancelled plan is created first (lower plan id) but its report is inserted last,
// so an order by plan id, or an arbitrary heap order that favours the first plan, would not pass.
func TestList_SameDateAcrossCancelledAndActivePlan_OrderedByReportID(t *testing.T) {
	e := newEnv(t)
	sid := e.student(e.counselor())
	cancelled := e.plan(sid, "cancelled", "2026-10-01", "2026-10-31")
	active := e.plan(sid, "active", "2026-10-01", "2026-10-31")

	e.insertID(`INSERT INTO daily_reports (plan_id, student_id, report_date) VALUES ($1, $2, $3) RETURNING id`,
		active, sid, day("2026-10-06"))
	e.insertID(`INSERT INTO daily_reports (plan_id, student_id, report_date) VALUES ($1, $2, $3) RETURNING id`,
		cancelled, sid, day("2026-10-06"))
	e.insertID(`INSERT INTO daily_reports (plan_id, student_id, report_date) VALUES ($1, $2, $3) RETURNING id`,
		cancelled, sid, day("2026-10-05"))

	for i := 0; i < 2; i++ {
		rs, err := e.svc.List(ctx, sid, "", "")
		if err != nil {
			t.Fatal(err)
		}
		sameDates(t, "same-date list", rs, "2026-10-05", "2026-10-06", "2026-10-06")
		if rs[0].PlanID != cancelled || rs[1].PlanID != active || rs[2].PlanID != cancelled {
			t.Fatalf("call %d: plan ids = %d, %d, %d; want %d, %d, %d (date, then report id)",
				i+1, rs[0].PlanID, rs[1].PlanID, rs[2].PlanID, cancelled, active, cancelled)
		}
	}
}

func TestActivePlan_IncludesProgressPct(t *testing.T) {
	e := newEnv(t)
	f := e.activePlanWithTasks() // study target 50, test target 100

	// No reports: 0, not missing.
	p, err := e.svc.ActivePlan(ctx, f.sid)
	if err != nil || len(p.Tasks) != 2 {
		t.Fatalf("plan = %+v, %v", p, err)
	}
	if p.Tasks[0].ProgressPct != 0 || p.Tasks[1].ProgressPct != 0 {
		t.Fatalf("progress with no reports = %v, %v, want 0, 0", p.Tasks[0].ProgressPct, p.Tasks[1].ProgressPct)
	}

	// Study over-reported (70 of 50) is capped at 100 while done_so_far stays raw; the test task is
	// 15 + 3 + 2 = 20 attempted of 100 = 20 %.
	e.reportOn(f.sid, "2026-10-05", studyEntry(f.studyID, 70), testEntry(f.testID, 15, 3, 2))
	p, err = e.svc.ActivePlan(ctx, f.sid)
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Tasks[0]; got.ProgressPct != 100 || got.DoneSoFar != 70 {
		t.Errorf("over-reported study = %+v, want progress 100 and raw done 70", got)
	}
	if got := p.Tasks[1]; got.ProgressPct != 20 || got.DoneSoFar != 20 {
		t.Errorf("test = %+v, want progress 20 and done 20", got)
	}

	// Rounded to two decimals: 1 of 3 pages is 33.33.
	f2 := e.activePlanWithTasks()
	e.exec(`UPDATE tasks SET target_value = 3 WHERE id = $1`, f2.studyID)
	e.reportOn(f2.sid, "2026-10-05", studyEntry(f2.studyID, 1))
	p, err = e.svc.ActivePlan(ctx, f2.sid)
	if err != nil || p.Tasks[0].ProgressPct != 33.33 {
		t.Fatalf("progress = %+v, %v, want 33.33", p.Tasks, err)
	}
	raw, err := json.Marshal(p.Tasks[0])
	if err != nil || !strings.Contains(string(raw), `"progress_pct":33.33`) {
		t.Fatalf("json = %s, %v", raw, err)
	}
}

func TestListForPlan_CounselorSeesThePlansReports(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math")
	cancelled := e.plan(sid, "cancelled", "2026-09-01", "2026-09-30")
	cancelledTask := e.studyTask(cancelled, sid, subj)
	e.oldReport(sid, cancelled, cancelledTask, "2026-09-12", 4)
	e.oldReport(sid, cancelled, cancelledTask, "2026-09-10", 2)

	active := e.plan(sid, "active", "2026-10-01", "2026-10-31")
	study, test := e.studyTask(active, sid, subj), e.testTask(active, sid, subj)
	e.reportOn(sid, "2026-10-06", studyEntry(study, 2))
	e.reportOn(sid, "2026-10-02", studyEntry(study, 1), testEntry(test, 5, 3, 2))
	empty := e.plan(sid, "draft", "2026-11-01", "2026-11-10")

	got, err := e.svc.ListForPlan(ctx, cid, active)
	if err != nil {
		t.Fatal(err)
	}
	sameDates(t, "active plan", got, "2026-10-02", "2026-10-06")
	for _, r := range got {
		if r.PlanID != active {
			t.Errorf("report of plan %d in the answer for plan %d", r.PlanID, active)
		}
	}
	if len(got[0].Entries) != 2 || got[0].Entries[0].TaskID != study || got[0].Entries[0].Amount == nil ||
		*got[0].Entries[0].Amount != 1 || got[0].Entries[1].TaskID != test || got[0].Entries[1].Correct == nil ||
		*got[0].Entries[1].Correct != 5 || *got[0].Entries[1].Wrong != 3 || *got[0].Entries[1].Blank != 2 {
		t.Errorf("entries of the first report = %+v", got[0].Entries)
	}
	if len(got[1].Entries) != 1 || got[1].Entries[0].TaskID != study {
		t.Errorf("entries of the second report = %+v", got[1].Entries)
	}

	old, err := e.svc.ListForPlan(ctx, cid, cancelled)
	if err != nil {
		t.Fatal(err)
	}
	sameDates(t, "cancelled plan", old, "2026-09-10", "2026-09-12")
	if len(old[0].Entries) != 1 || *old[0].Entries[0].Amount != 2 {
		t.Errorf("entries of the cancelled plan's first report = %+v", old[0].Entries)
	}

	// A plan without reports is an empty list, and it marshals as [] not null.
	none, err := e.svc.ListForPlan(ctx, cid, empty)
	if err != nil || none == nil || len(none) != 0 {
		t.Fatalf("empty plan = %#v, %v, want a non-nil empty list", none, err)
	}
	if raw, _ := json.Marshal(none); string(raw) != "[]" {
		t.Errorf("json = %s, want []", raw)
	}

	// Another counselor, and a missing plan, are not found.
	other := e.counselor()
	if _, err := e.svc.ListForPlan(ctx, other, active); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("another counselor: err = %v, want ErrNotFound", err)
	}
	if _, err := e.svc.ListForPlan(ctx, cid, 999999); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("missing plan: err = %v, want ErrNotFound", err)
	}
}

func TestList_LegacyNullMinutesStayNull(t *testing.T) {
	e := newEnv(t)
	f := e.activePlanWithTasks()
	// A row written before migration 00011: minutes is omitted, so it is NULL ("not recorded", never 0).
	rid := e.insertID(`INSERT INTO daily_reports (plan_id, student_id, report_date) VALUES ($1, $2, $3) RETURNING id`,
		f.planID, f.sid, day("2026-10-07"))
	e.exec(`INSERT INTO task_progress (plan_id, task_id, daily_report_id, amount) VALUES ($1, $2, $3, 2)`,
		f.planID, f.studyID, rid)

	rs, err := e.svc.List(ctx, f.sid, "2026-10-07", "2026-10-07")
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != 1 || len(rs[0].Entries) != 1 {
		t.Fatalf("reports = %+v", rs)
	}
	entry := rs[0].Entries[0]
	if entry.Minutes != nil {
		t.Fatalf("Minutes = %v, want nil for a legacy row", *entry.Minutes)
	}
	raw, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"minutes":null`) {
		t.Fatalf("entry JSON = %s, want it to contain \"minutes\":null", raw)
	}
}
