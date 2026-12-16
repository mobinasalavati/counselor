package analytics_test

import (
	"encoding/json"
	"strings"
	"testing"

	"konkoor/internal/analytics"
)

func TestDashboardSeparatesOverdueAndReadinessFromLegacyCompletion(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	sub := e.subject(sid, "Math", "medium")
	pid := e.plan(sid, "active", "2026-10-01", "2026-10-07")
	e.studyTask(pid, sid, sub, 14, 1)
	if _, err := e.pool.Exec(ctx, `INSERT INTO report_obligations(student_id,plan_id,report_date,due_at) VALUES($1,$2,'2026-10-07','2026-10-07T23:00:00+03:30')`, sid, pid); err != nil {
		t.Fatal(err)
	}
	c := dashboardCard(t, e.service("2026-10-08"), cid)
	if c.OverdueReports != 1 || c.UnsettledReports != 1 || c.ActivePlan.ReadyToClose {
		t.Fatalf("unsettled dashboard: %+v / %+v", c, c.ActivePlan)
	}
}

// dashboardCard returns the only card of a one-student counselor's dashboard.
func dashboardCard(t *testing.T, svc *analytics.Service, cid int64) analytics.DashboardCard {
	t.Helper()
	d, err := svc.Dashboard(ctx, cid)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Students) != 1 {
		t.Fatalf("cards = %d, want 1", len(d.Students))
	}
	return d.Students[0]
}

func wantPct(t *testing.T, name string, got *float64, want float64) {
	t.Helper()
	if got == nil || *got != want {
		t.Fatalf("%s = %v, want %v", name, got, want)
	}
}

func TestDashboard_RunningPlanNumbers(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	sub := e.subject(sid, "Math", "medium")
	pid := e.plan(sid, "active", "2026-10-01", "2026-10-14")
	task := e.studyTask(pid, sid, sub, 14, 1)
	for _, d := range []string{"2026-10-01", "2026-10-02", "2026-10-03", "2026-10-04", "2026-10-05", "2026-10-06"} {
		e.progressStudy(e.report(pid, sid, d), pid, task, 1)
	}

	d, err := e.service("2026-10-08").Dashboard(ctx, cid)
	if err != nil {
		t.Fatal(err)
	}
	if d.Today != "2026-10-08" {
		t.Fatalf("today = %q", d.Today)
	}
	if len(d.Students) != 1 || d.Students[0].ActivePlan == nil {
		t.Fatalf("students = %+v", d.Students)
	}
	p := d.Students[0].ActivePlan
	if p.PlanID != pid || p.StartDate != "2026-10-01" || p.EndDate != "2026-10-14" {
		t.Fatalf("plan identity = %+v", p)
	}
	if p.PlanDays != 14 || p.ElapsedDays != 8 || p.DaysToEnd != 6 || p.ReadyToClose || p.ReportedDays != 6 {
		t.Fatalf("plan counters = %+v", p)
	}
	if p.ExpectedPct != 57.14 || p.OverallCompletionPct != 42.86 {
		t.Fatalf("expected/overall = %v/%v, want 57.14/42.86", p.ExpectedPct, p.OverallCompletionPct)
	}
	wantPct(t, "adherence", p.AdherencePct, 75)
	if p.StatusColor == nil || *p.StatusColor != analytics.ColorYellow {
		t.Fatalf("color = %v, want yellow (ratio 0.75)", p.StatusColor)
	}
}

func TestDashboard_NoReportsIsZeroAndRed(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	sub := e.subject(sid, "Math", "medium")
	pid := e.plan(sid, "active", "2026-10-01", "2026-10-14")
	e.studyTask(pid, sid, sub, 14, 1)

	p := dashboardCard(t, e.service("2026-10-08"), cid).ActivePlan
	if p == nil || p.OverallCompletionPct != 0 || p.ReportedDays != 0 {
		t.Fatalf("plan = %+v", p)
	}
	wantPct(t, "adherence", p.AdherencePct, 0)
	if p.StatusColor == nil || *p.StatusColor != analytics.ColorRed {
		t.Fatalf("color = %v, want red", p.StatusColor)
	}
}

func TestDashboard_LastReportDate(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	sub := e.subject(sid, "Math", "medium")
	pid := e.plan(sid, "active", "2026-10-01", "2026-10-14")
	task := e.studyTask(pid, sid, sub, 14, 1)
	svc := e.service("2026-10-08")

	if p := dashboardCard(t, svc, cid).ActivePlan; p == nil || p.LastReportDate != nil {
		t.Fatalf("without a report last_report_date = %v, want nil", p)
	}

	for _, d := range []string{"2026-10-03", "2026-10-07"} {
		e.progressStudy(e.report(pid, sid, d), pid, task, 1)
	}
	want := func(date string) {
		t.Helper()
		p := dashboardCard(t, svc, cid).ActivePlan
		if p == nil || p.LastReportDate == nil || *p.LastReportDate != date {
			t.Fatalf("last_report_date = %v, want %s", p.LastReportDate, date)
		}
	}
	want("2026-10-07")

	e.progressStudy(e.report(pid, sid, "2026-10-08"), pid, task, 1)
	want("2026-10-08")

	// A row after today (the fake clock) is not a report yet.
	e.report(pid, sid, "2026-10-09")
	want("2026-10-08")
}

func TestDashboard_NotStartedAndOverdue(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	notStarted := e.student(cid) // named "Student", sorts before "Zed"
	overdue := e.namedStudent(cid, "Zed", "", false)
	for _, c := range []struct {
		sid        int64
		start, end string
	}{{notStarted, "2026-10-10", "2026-10-20"}, {overdue, "2026-09-20", "2026-10-05"}} {
		sub := e.subject(c.sid, "Math", "medium")
		e.studyTask(e.plan(c.sid, "active", c.start, c.end), c.sid, sub, 10, 1)
	}

	d, err := e.service("2026-10-08").Dashboard(ctx, cid)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Students) != 2 || d.Students[0].StudentID != notStarted || d.Students[1].StudentID != overdue {
		t.Fatalf("cards = %+v", d.Students)
	}

	p := d.Students[0].ActivePlan
	if p.ElapsedDays != 0 || p.AdherencePct != nil || p.StatusColor != nil || p.ExpectedPct != 0 || p.ReadyToClose {
		t.Fatalf("not started = %+v", p)
	}
	if p.DaysToEnd != 12 {
		t.Fatalf("days to end = %d, want 12", p.DaysToEnd)
	}
	raw, _ := json.Marshal(p)
	if !strings.Contains(string(raw), `"adherence_pct":null`) || !strings.Contains(string(raw), `"status_color":null`) {
		t.Fatalf("json = %s", raw)
	}

	q := d.Students[1].ActivePlan
	if q.PlanDays != 16 || q.ElapsedDays != q.PlanDays || q.DaysToEnd != 0 || !q.ReadyToClose || q.ExpectedPct != 100 {
		t.Fatalf("overdue = %+v", q)
	}
}

func TestDashboard_Scope(t *testing.T) {
	e := newEnv(t)
	cid, other := e.counselor(), e.counselor()

	bravo := e.namedStudent(cid, "Bravo", "", false)
	alphaFirst := e.namedStudent(cid, "Alpha", "", false)
	alphaSecond := e.namedStudent(cid, "Alpha", "", false)
	archived := e.namedStudent(cid, "Aaa", "", true)
	foreign := e.namedStudent(other, "Alpha", "", false)
	for _, sid := range []int64{bravo, archived, foreign} {
		sub := e.subject(sid, "Math", "medium")
		e.studyTask(e.plan(sid, "active", "2026-10-01", "2026-10-14"), sid, sub, 14, 1)
	}

	d, err := e.service("2026-10-08").Dashboard(ctx, cid)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, c := range d.Students {
		ids = append(ids, c.StudentID)
	}
	want := []int64{alphaFirst, alphaSecond, bravo} // name, then id; no archived, no foreign
	if len(ids) != len(want) || ids[0] != want[0] || ids[1] != want[1] || ids[2] != want[2] {
		t.Fatalf("ids = %v, want %v", ids, want)
	}
	if d.Students[0].ActivePlan != nil || d.Students[1].ActivePlan != nil || d.Students[2].ActivePlan == nil {
		t.Fatalf("active plans = %+v", d.Students)
	}
	if c := d.Students[2]; c.Name != "Bravo" || c.Track != "math" || c.Grade != "12" || c.TargetRank != nil || c.ExamDate != nil || c.DaysToExam != nil {
		t.Fatalf("card fields = %+v", c)
	}
	raw, _ := json.Marshal(d.Students[0])
	if !strings.Contains(string(raw), `"active_plan":null`) || !strings.Contains(string(raw), `"exam_date":null`) {
		t.Fatalf("json = %s", raw)
	}

	empty, err := e.service("2026-10-08").Dashboard(ctx, e.counselor())
	if err != nil {
		t.Fatal(err)
	}
	if empty.Students == nil {
		t.Fatal("Students is nil, want an empty slice")
	}
	raw, _ = json.Marshal(empty)
	if !strings.Contains(string(raw), `"students":[]`) {
		t.Fatalf("json = %s", raw)
	}
}

func TestDashboard_ExamCountdown(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	future := e.namedStudent(cid, "A", "2026-10-18", false)
	none := e.namedStudent(cid, "B", "", false)
	past := e.namedStudent(cid, "C", "2026-10-01", false)
	e.exec(`UPDATE students SET target_rank = 120 WHERE id = $1`, future)

	d, err := e.service("2026-10-08").Dashboard(ctx, cid)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[int64]analytics.DashboardCard{}
	for _, c := range d.Students {
		byID[c.StudentID] = c
	}
	if c := byID[future]; c.DaysToExam == nil || *c.DaysToExam != 10 || c.ExamDate == nil || *c.ExamDate != "2026-10-18" ||
		c.TargetRank == nil || *c.TargetRank != 120 {
		t.Fatalf("future = %+v", c)
	}
	if c := byID[none]; c.DaysToExam != nil || c.ExamDate != nil {
		t.Fatalf("none = %+v", c)
	}
	if c := byID[past]; c.DaysToExam == nil || *c.DaysToExam != -7 {
		t.Fatalf("past = %+v", c)
	}
}

func TestDashboard_AdherenceOverrideBeatsProgress(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	sub := e.subject(sid, "Math", "medium")
	pid := e.plan(sid, "active", "2026-10-01", "2026-10-14")
	task := e.studyTask(pid, sid, sub, 10, 1)
	for _, d := range []string{"2026-10-01", "2026-10-02", "2026-10-03"} {
		e.progressStudy(e.report(pid, sid, d), pid, task, 3)
	}

	p := dashboardCard(t, e.service("2026-10-08"), cid).ActivePlan
	if p.OverallCompletionPct != 90 || p.ExpectedPct != 57.14 {
		t.Fatalf("overall/expected = %v/%v: ahead of schedule expected", p.OverallCompletionPct, p.ExpectedPct)
	}
	wantPct(t, "adherence", p.AdherencePct, 37.5)
	if p.StatusColor == nil || *p.StatusColor != analytics.ColorRed {
		t.Fatalf("color = %v, want red (adherence under 50)", p.StatusColor)
	}
}

// Day 1 of a plan (Review Focus 4): elapsed is 1, so a student who has not reported yet today has
// adherence 0 and is red, and one report today makes adherence 100.
func TestDashboard_DayOne(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	sub := e.subject(sid, "Math", "medium")
	pid := e.plan(sid, "active", "2026-10-08", "2026-10-21")
	task := e.studyTask(pid, sid, sub, 14, 1)

	p := dashboardCard(t, e.service("2026-10-08"), cid).ActivePlan
	if p == nil || p.ElapsedDays != 1 || p.ReportedDays != 0 || p.OverallCompletionPct != 0 || p.ExpectedPct != 7.14 {
		t.Fatalf("day 1 without reports = %+v", p)
	}
	wantPct(t, "adherence", p.AdherencePct, 0)
	if p.StatusColor == nil || *p.StatusColor != analytics.ColorRed {
		t.Fatalf("color = %v, want red", p.StatusColor)
	}

	e.progressStudy(e.report(pid, sid, "2026-10-08"), pid, task, 1)
	p = dashboardCard(t, e.service("2026-10-08"), cid).ActivePlan
	if p == nil || p.ReportedDays != 1 || p.OverallCompletionPct != 7.14 {
		t.Fatalf("day 1 with a report = %+v", p)
	}
	wantPct(t, "adherence", p.AdherencePct, 100)
	if p.StatusColor == nil || *p.StatusColor != analytics.ColorGreen {
		t.Fatalf("color = %v, want green (7.14 of 7.14 expected)", p.StatusColor)
	}
}
