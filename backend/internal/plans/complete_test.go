package plans_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"testing"
	"time"

	"konkoor/internal/analytics"
	"konkoor/internal/domain"
	"konkoor/internal/plans"
	"konkoor/internal/reporting"
)

// activeWithTask is an active plan with one test task, so it can be completed (an analysis needs tasks).
func (e *env) activeWithTask(studentID int64, start, end string) int64 {
	id := e.plan(studentID, "active", start, end)
	e.task(id, studentID, e.subject(studentID, "A"+start+end))
	return id
}

// taskOf inserts a task of the given type ("study" or "test") with a target and a weight.
func (e *env) taskOf(planID, studentID, subjectID int64, taskType string, target float64, weight int) int64 {
	unit := "question"
	if taskType == "study" {
		unit = "page"
	}
	return e.insertID(`INSERT INTO tasks (plan_id, student_id, subject_id, title, task_type, target_value, unit, weight)
	                   VALUES ($1, $2, $3, 'T', $4, $5, $6, $7) RETURNING id`,
		planID, studentID, subjectID, taskType, target, unit, weight)
}

// reportID inserts a daily report and returns its id.
func (e *env) reportID(planID, studentID int64, date string) int64 {
	return e.insertID(`INSERT INTO daily_reports (plan_id, student_id, report_date) VALUES ($1, $2, $3) RETURNING id`,
		planID, studentID, day(date))
}

func (e *env) progressTest(reportID, planID, taskID int64, correct, wrong, blank int) {
	e.exec(`INSERT INTO task_progress (plan_id, task_id, daily_report_id, correct_count, wrong_count, blank_count)
	        VALUES ($1, $2, $3, $4, $5, $6)`, planID, taskID, reportID, correct, wrong, blank)
}

func (e *env) progressStudy(reportID, planID, taskID int64, amount float64) {
	e.exec(`INSERT INTO task_progress (plan_id, task_id, daily_report_id, amount) VALUES ($1, $2, $3, $4)`,
		planID, taskID, reportID, amount)
}

// dates returns a plan's end_date and planned_end_date ("" when NULL) as stored.
func (e *env) dates(planID int64) (end, planned string) {
	e.t.Helper()
	var p *string
	if err := e.pool.QueryRow(ctx, `SELECT end_date::text, planned_end_date::text FROM study_plans WHERE id = $1`, planID).
		Scan(&end, &p); err != nil {
		e.t.Fatal(err)
	}
	if p != nil {
		planned = *p
	}
	return end, planned
}

func (e *env) analysisRows(planID int64) (plan, subjects int) {
	e.t.Helper()
	return e.count(`SELECT count(*) FROM plan_analyses WHERE plan_id = $1`, planID),
		e.count(`SELECT count(*) FROM plan_subject_analyses WHERE plan_id = $1`, planID)
}

// reportingSvc is a reporting service on the same database and clock as the plan service.
func (e *env) reportingSvc() *reporting.Service {
	return reporting.New(e.pool, reporting.Options{Location: tehran, BackfillDays: 7, Now: func() time.Time { return *e.now.Load() }})
}

func strOf(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}

func TestComplete_EarlyClosingTruncatesEndDateAndStoresTheAnalysis(t *testing.T) {
	e := newEnv(t)
	e.setToday("2026-10-08")
	cid := e.counselor()
	sid := e.student(cid)
	pid := e.plan(sid, "active", "2026-10-01", "2026-10-14")
	e.task(pid, sid, e.subject(sid, "Math"))
	e.task(pid, sid, e.subject(sid, "Physics"))
	for _, d := range []string{"2026-10-01", "2026-10-02", "2026-10-03"} {
		e.report(pid, sid, d)
	}

	c, err := e.svc.Complete(ctx, cid, pid)
	if err != nil {
		t.Fatal(err)
	}
	if c.Plan.ID != pid || c.Plan.Status != plans.StatusCompleted || c.Plan.EndDate != "2026-10-08" ||
		strOf(c.Plan.PlannedEndDate) != "2026-10-14" || c.Plan.CompletedAt == nil {
		t.Fatalf("plan = %+v (planned %s)", c.Plan, strOf(c.Plan.PlannedEndDate))
	}
	a := c.Analysis
	if a.PlanID != pid || a.PlanDays != 8 || a.ReportedDays != 3 || a.AdherencePct != 37.5 || !a.Stored ||
		a.AIStatus == nil || *a.AIStatus != "skipped" || strOf(a.PlannedEndDate) != "2026-10-14" || len(a.Subjects) != 2 {
		t.Fatalf("analysis = %+v", a)
	}
	if end, planned := e.dates(pid); end != "2026-10-08" || planned != "2026-10-14" {
		t.Fatalf("stored end=%s planned=%s", end, planned)
	}
	if np, ns := e.analysisRows(pid); np != 1 || ns != 2 {
		t.Fatalf("plan_analyses=%d plan_subject_analyses=%d, want 1 and 2", np, ns)
	}
	var days, reported int
	var adherence float64
	if err := e.pool.QueryRow(ctx, `SELECT plan_days, reported_days, adherence_pct::float8 FROM plan_analyses WHERE plan_id = $1`, pid).
		Scan(&days, &reported, &adherence); err != nil {
		t.Fatal(err)
	}
	if days != 8 || reported != 3 || adherence != 37.5 {
		t.Fatalf("stored plan_days=%d reported_days=%d adherence=%v", days, reported, adherence)
	}
	e.assertLifecycleColumns()
}

func TestComplete_AfterEndDateKeepsTheRange(t *testing.T) {
	e := newEnv(t)
	e.setToday("2026-10-08")
	cid := e.counselor()
	sid := e.student(cid)
	pid := e.activeWithTask(sid, "2026-10-01", "2026-10-03")

	c, err := e.svc.Complete(ctx, cid, pid)
	if err != nil {
		t.Fatal(err)
	}
	if c.Plan.EndDate != "2026-10-03" || c.Plan.PlannedEndDate != nil || c.Analysis.PlanDays != 3 || c.Analysis.PlannedEndDate != nil {
		t.Fatalf("completion = %+v", c)
	}
	if end, planned := e.dates(pid); end != "2026-10-03" || planned != "" {
		t.Fatalf("stored end=%s planned=%q, want 2026-10-03 and NULL", end, planned)
	}
	e.assertLifecycleColumns()
}

func TestComplete_LastDayKeepsTheRange(t *testing.T) {
	e := newEnv(t)
	e.setToday("2026-10-08")
	cid := e.counselor()
	sid := e.student(cid)
	pid := e.activeWithTask(sid, "2026-10-01", "2026-10-08")

	c, err := e.svc.Complete(ctx, cid, pid)
	if err != nil {
		t.Fatal(err)
	}
	if c.Plan.EndDate != "2026-10-08" || c.Plan.PlannedEndDate != nil || c.Analysis.PlanDays != 8 || c.Analysis.PlannedEndDate != nil {
		t.Fatalf("completion = %+v", c)
	}
	if end, planned := e.dates(pid); end != "2026-10-08" || planned != "" {
		t.Fatalf("stored end=%s planned=%q, want 2026-10-08 and NULL", end, planned)
	}
}

func TestPlannedEndDate_NeverChangesAfterCompletion(t *testing.T) {
	e := newEnv(t)
	e.setToday("2026-10-08")
	cid := e.counselor()
	sid := e.student(cid)
	pid := e.activeWithTask(sid, "2026-10-01", "2026-10-14")
	if _, err := e.svc.Complete(ctx, cid, pid); err != nil {
		t.Fatal(err)
	}

	if _, err := e.svc.Update(ctx, cid, pid, plans.UpdateInput{EndDate: ptr("2026-10-20")}); !errors.Is(err, plans.ErrPlanNotEditable) {
		t.Fatalf("update: err = %v, want ErrPlanNotEditable", err)
	}
	if _, err := e.svc.Cancel(ctx, cid, pid); !errors.Is(err, plans.ErrPlanNotCancellable) {
		t.Fatalf("cancel: err = %v, want ErrPlanNotCancellable", err)
	}
	if end, planned := e.dates(pid); end != "2026-10-08" || planned != "2026-10-14" {
		t.Fatalf("stored end=%s planned=%s", end, planned)
	}
	if p, err := e.svc.Get(ctx, cid, pid); err != nil || strOf(p.PlannedEndDate) != "2026-10-14" {
		t.Fatalf("get completed = %+v, %v", p, err)
	}

	// Draft and active plans never carry a planned end date.
	sid2 := e.student(cid)
	active := e.activeWithTask(sid2, "2026-10-01", "2026-10-14")
	draft := e.plan(sid2, "draft", "2026-10-15", "2026-10-28")
	for _, id := range []int64{active, draft} {
		if p, err := e.svc.Get(ctx, cid, id); err != nil || p.PlannedEndDate != nil {
			t.Fatalf("get %d = %+v, %v", id, p, err)
		}
	}
	list, err := e.svc.List(ctx, cid, sid2)
	if err != nil || len(list) != 2 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	for _, p := range list {
		if p.PlannedEndDate != nil {
			t.Fatalf("listed %s plan has planned_end_date %s", p.Status, *p.PlannedEndDate)
		}
	}
}

// The spec section 6-8 example, completed through the service: the stored numbers are the ones
// analytics.TestCompute_SpecExample computes (completion 86.67, score 50, adherence 100, improving, low).
func TestComplete_SpecExampleThroughTheService(t *testing.T) {
	e := newEnv(t)
	e.setToday("2026-10-08")
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math")

	// previous completed plan: correct 20 / wrong 3 / blank 27 -> attempted 50, score 38
	prev := e.plan(sid, "completed", "2026-09-01", "2026-09-07")
	pt := e.taskOf(prev, sid, subj, "test", 100, 1)
	e.progressTest(e.reportID(prev, sid, "2026-09-01"), prev, pt, 20, 3, 27)

	pid := e.plan(sid, "active", "2026-10-01", "2026-10-03")
	t1 := e.taskOf(pid, sid, subj, "test", 60, 2)
	t2 := e.taskOf(pid, sid, subj, "study", 5, 1)
	for _, d := range []struct {
		date    string
		c, w, b int
	}{{"2026-10-01", 15, 5, 0}, {"2026-10-02", 10, 5, 5}, {"2026-10-03", 10, 5, 5}} {
		rid := e.reportID(pid, sid, d.date)
		e.progressTest(rid, pid, t1, d.c, d.w, d.b)
		e.progressStudy(rid, pid, t2, 1)
	}

	c, err := e.svc.Complete(ctx, cid, pid)
	if err != nil {
		t.Fatal(err)
	}
	a := c.Analysis
	if a.OverallCompletionPct != 86.67 || a.AdherencePct != 100 || a.ReportedDays != 3 || a.PlanDays != 3 ||
		a.StatusColor != analytics.ColorGreen || len(a.Subjects) != 1 {
		t.Fatalf("analysis = %+v", a)
	}
	s := a.Subjects[0]
	if s.SubjectID != subj || s.CompletionPct != 86.67 || s.ScorePct == nil || *s.ScorePct != 50 || s.AttemptedTotal != 60 ||
		s.Trend != analytics.TrendImproving || s.Priority != analytics.PriorityLow {
		t.Fatalf("subject = %+v", s)
	}

	var overall, adherence, completion, score float64
	var reported, days, attempted int
	var trend, priority, aiStatus string
	if err := e.pool.QueryRow(ctx, `
		SELECT a.overall_completion_pct::float8, a.adherence_pct::float8, a.reported_days, a.plan_days, a.ai_status,
		       s.completion_pct::float8, s.score_pct::float8, s.attempted_total, s.trend, s.priority
		FROM plan_analyses a JOIN plan_subject_analyses s ON s.plan_id = a.plan_id
		WHERE a.plan_id = $1`, pid).
		Scan(&overall, &adherence, &reported, &days, &aiStatus, &completion, &score, &attempted, &trend, &priority); err != nil {
		t.Fatal(err)
	}
	if overall != 86.67 || adherence != 100 || reported != 3 || days != 3 || aiStatus != "skipped" ||
		completion != 86.67 || score != 50 || attempted != 60 || trend != "improving" || priority != "low" {
		t.Fatalf("stored = %v %v %d %d %s | %v %v %d %s %s",
			overall, adherence, reported, days, aiStatus, completion, score, attempted, trend, priority)
	}
}

func TestComplete_Refusals(t *testing.T) {
	e := newEnv(t)
	e.setToday("2026-10-08")
	cid := e.counselor()

	// Not active -> plan_not_active with the current status; it wins over "not started yet".
	for _, status := range []string{"draft", "completed", "cancelled"} {
		sid := e.student(cid)
		id := e.plan(sid, status, "2026-10-20", "2026-10-28")
		e.task(id, sid, e.subject(sid, "Math"))
		_, err := e.svc.Complete(ctx, cid, id)
		if !errors.Is(err, plans.ErrPlanNotCompletable) {
			t.Fatalf("%s: err = %v, want ErrPlanNotCompletable", status, err)
		}
		if got := conflictStatus(t, err); got != status {
			t.Errorf("%s: details.status = %v", status, got)
		}
		if e.status(id) != status {
			t.Errorf("%s: a refused completion changed the plan to %s", status, e.status(id))
		}
	}

	// Today before start_date -> plan_not_started; the plan stays active.
	sid := e.student(cid)
	future := e.activeWithTask(sid, "2026-10-09", "2026-10-20")
	if _, err := e.svc.Complete(ctx, cid, future); !errors.Is(err, plans.ErrPlanNotStarted) {
		t.Fatalf("not started: err = %v, want ErrPlanNotStarted", err)
	}
	if e.status(future) != "active" {
		t.Fatalf("a refused completion must keep the plan active, is %s", e.status(future))
	}
	if np, _ := e.analysisRows(future); np != 0 {
		t.Fatal("a refused completion must not store an analysis")
	}

	// Another counselor's plan, and a missing plan, are not found.
	mine := e.activeWithTask(e.student(cid), "2026-10-01", "2026-10-14")
	if _, err := e.svc.Complete(ctx, e.counselor(), mine); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another counselor: err = %v, want ErrNotFound", err)
	}
	if _, err := e.svc.Complete(ctx, cid, 999999); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing plan: err = %v, want ErrNotFound", err)
	}
	if e.status(mine) != "active" {
		t.Fatal("another counselor's attempt changed the plan")
	}

	// An archived student's active plan can still be closed.
	sidA := e.student(cid)
	archived := e.activeWithTask(sidA, "2026-10-01", "2026-10-14")
	e.exec(`UPDATE students SET is_archived = true WHERE id = $1`, sidA)
	if c, err := e.svc.Complete(ctx, cid, archived); err != nil || c.Plan.Status != plans.StatusCompleted {
		t.Fatalf("archived student = %+v, %v", c, err)
	}
	e.assertLifecycleColumns()
}

func TestComplete_ThenReportsAreRefused(t *testing.T) {
	e := newEnv(t)
	e.setToday("2026-10-08")
	cid := e.counselor()
	sid := e.student(cid)
	pid := e.plan(sid, "active", "2026-10-01", "2026-10-14")
	task := e.task(pid, sid, e.subject(sid, "Math"))
	if _, err := e.svc.Complete(ctx, cid, pid); err != nil {
		t.Fatal(err)
	}

	_, err := e.reportingSvc().Upsert(ctx, sid, "2026-10-05", reporting.UpsertInput{
		Entries: []reporting.EntryInput{{TaskID: task, Correct: ptr(1), Wrong: ptr(0), Blank: ptr(0), Minutes: ptr(0)}},
	})
	if !errors.Is(err, reporting.ErrPlanNotActive) {
		t.Fatalf("err = %v, want reporting.ErrPlanNotActive", err)
	}
	if n := e.count(`SELECT count(*) FROM daily_reports WHERE plan_id = $1`, pid); n != 0 {
		t.Fatalf("daily_reports = %d, want 0", n)
	}
}

// notesProbe is a plans.NotesWriter that records what the world looks like when it is called, reading
// through the pool (a connection other than the completion's own), and then answers like the AI would.
type notesProbe struct {
	e      *env
	result string // the ai_status the probe stores: "ok" or "failed"

	calls          int
	planStatus     string // status of the plan as another connection sees it
	analysisStatus string // ai_status of the stored analysis as another connection sees it
	cancellable    bool   // whether the context the writer got can be cancelled by the request
}

func (n *notesProbe) WriteNotes(ctx context.Context, counselorID, planID int64) {
	n.calls++
	n.cancellable = ctx.Done() != nil
	n.planStatus = n.e.status(planID)
	n.e.t.Helper()
	// An analysis that is not committed yet is invisible here, so this reads "" and the UPDATE below
	// changes nothing: the test would then see the wrong status.
	_ = n.e.pool.QueryRow(context.Background(), `SELECT ai_status FROM plan_analyses WHERE plan_id = $1`, planID).Scan(&n.analysisStatus)
	if _, err := n.e.pool.Exec(context.Background(),
		`UPDATE plan_analyses SET ai_status = $2, ai_summary = 'خلاصه' WHERE plan_id = $1`, planID, n.result); err != nil {
		n.e.t.Error(err)
	}
}

func (e *env) aiStatusOf(planID int64) string {
	e.t.Helper()
	var s string
	if err := e.pool.QueryRow(ctx, `SELECT ai_status FROM plan_analyses WHERE plan_id = $1`, planID).Scan(&s); err != nil {
		e.t.Fatal(err)
	}
	return s
}

// The notes writer runs after the completion transaction committed (never under the plan lock), is
// detached from the request's cancellation, sees the stored analysis as 'pending', and Complete answers
// with the analysis as the writer left it.
func TestComplete_NotesRunAfterTheCommitAndTheReloadedAnalysisIsReturned(t *testing.T) {
	probe := &notesProbe{result: "ok"}
	e := newEnvWith(t, probe)
	probe.e = e
	cid := e.counselor()
	sid := e.student(cid)
	pid := e.activeWithTask(sid, "2026-10-01", "2026-10-14")
	e.report(pid, sid, "2026-10-02")

	reqCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	c, err := e.svc.Complete(reqCtx, cid, pid)
	if err != nil {
		t.Fatal(err)
	}
	if probe.calls != 1 {
		t.Fatalf("notes writer calls = %d, want 1", probe.calls)
	}
	if probe.planStatus != plans.StatusCompleted {
		t.Errorf("another connection saw the plan as %q while the notes ran, want completed (notes must run after the commit)", probe.planStatus)
	}
	if probe.analysisStatus != "pending" {
		t.Errorf("stored analysis was %q when the notes ran, want pending", probe.analysisStatus)
	}
	if probe.cancellable {
		t.Error("the notes context must be detached from the request's cancellation")
	}
	a := c.Analysis
	if c.Plan.Status != plans.StatusCompleted || a.AIStatus == nil || *a.AIStatus != "ok" || a.AISummary == nil || *a.AISummary != "خلاصه" ||
		!a.Stored || a.PlanDays != 8 || a.ReportedDays != 1 || len(a.Subjects) != 1 {
		t.Fatalf("completion = %+v / %+v", c.Plan, a)
	}
}

// closingNotes is a notes writer that takes the database away, so the reload after it fails.
type closingNotes struct{ e *env }

func (n closingNotes) WriteNotes(context.Context, int64, int64) { n.e.pool.Close() }

// When the stored analysis cannot be reloaded after the notes ran, the completion still succeeds with the
// analysis the transaction stored ('pending') and the failure is logged with the plan id and the error only.
func TestComplete_ReloadFailureIsLoggedAndTheCompletionStands(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	pid := e.activeWithTask(sid, "2026-10-01", "2026-10-14")
	var logs bytes.Buffer
	svc := plans.New(e.pool, plans.Options{
		Location: tehran, Now: func() time.Time { return *e.now.Load() },
		Notes: closingNotes{e}, Logger: slog.New(slog.NewTextHandler(&logs, nil)),
	})

	c, err := svc.Complete(ctx, cid, pid)
	if err != nil {
		t.Fatal(err)
	}
	if c.Plan.Status != plans.StatusCompleted || c.Analysis.AIStatus == nil || *c.Analysis.AIStatus != "pending" {
		t.Errorf("completion = %+v / %+v, want the completed plan with the pending analysis", c.Plan, c.Analysis)
	}
	out := logs.String()
	if !strings.Contains(out, "plan_id="+strconv.FormatInt(pid, 10)) || !strings.Contains(out, "level=WARN") || !strings.Contains(out, "err=") {
		t.Errorf("log = %q, want a warning with the plan id and the error", out)
	}
}

// A failed notes run never fails the completion (spec §8-7): the plan is closed and the numbers are there.
func TestComplete_NotesFailureStillReturnsTheCompletion(t *testing.T) {
	probe := &notesProbe{result: "failed"}
	e := newEnvWith(t, probe)
	probe.e = e
	cid := e.counselor()
	sid := e.student(cid)
	pid := e.activeWithTask(sid, "2026-10-01", "2026-10-14")

	c, err := e.svc.Complete(ctx, cid, pid)
	if err != nil {
		t.Fatalf("Complete = %v, want success even though the notes failed", err)
	}
	a := c.Analysis
	if a.AIStatus == nil || *a.AIStatus != "failed" || !a.Stored || a.PlanDays != 8 || len(a.Subjects) != 1 {
		t.Fatalf("analysis = %+v", a)
	}
	if e.status(pid) != plans.StatusCompleted {
		t.Fatalf("plan is %s", e.status(pid))
	}
}

// Without a writer (AI disabled) the analysis is stored as 'skipped'; with one, replace_active still
// stores 'skipped' and never calls it: a provider call must not sit inside an approval.
func TestComplete_WithoutNotesStoresSkippedAndReplaceActiveNeverCallsTheWriter(t *testing.T) {
	plain := newEnv(t)
	cid := plain.counselor()
	sid := plain.student(cid)
	pid := plain.activeWithTask(sid, "2026-10-01", "2026-10-14")
	if c, err := plain.svc.Complete(ctx, cid, pid); err != nil || c.Analysis.AIStatus == nil || *c.Analysis.AIStatus != "skipped" {
		t.Fatalf("complete without a writer = %+v, %v, want skipped", c.Analysis, err)
	}

	probe := &notesProbe{result: "ok"}
	e := newEnvWith(t, probe)
	probe.e = e
	cid = e.counselor()
	sid = e.student(cid)
	old := e.activeWithTask(sid, "2026-10-01", "2026-10-31")
	draft := e.draftWithTask(sid, "2026-10-09", "2026-10-20")
	if _, err := e.svc.Approve(ctx, cid, draft, true); err != nil {
		t.Fatal(err)
	}
	if probe.calls != 0 {
		t.Errorf("replace_active called the notes writer %d times, want 0", probe.calls)
	}
	if got := e.aiStatusOf(old); got != "skipped" {
		t.Errorf("replaced plan's ai_status = %q, want skipped", got)
	}
}
