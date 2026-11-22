package analytics_test

import (
	"errors"
	"testing"

	"konkoor/internal/analytics"
	"konkoor/internal/domain"
	"konkoor/internal/store"
	"konkoor/internal/txn"
)

func (e *env) compute(counselorID, planID int64) (analytics.PlanAnalysis, error) {
	e.t.Helper()
	return analytics.Compute(ctx, e.q, counselorID, e.ref(planID), analytics.DefaultTrendConfig)
}

func (e *env) mustCompute(counselorID, planID int64) analytics.PlanAnalysis {
	e.t.Helper()
	a, err := e.compute(counselorID, planID)
	if err != nil {
		e.t.Fatalf("Compute: %v", err)
	}
	return a
}

func wantScore(t *testing.T, got *float64, want float64) {
	t.Helper()
	if got == nil || *got != want {
		t.Fatalf("score = %v, want %v", got, want)
	}
}

func TestCompute_SpecExample(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math", "medium")
	// previous completed plan: one test task, correct 20 / wrong 3 / blank 27 -> attempted 50, score 38
	e.testPlan(sid, subj, "completed", "2026-09-01", "2026-09-07", 20, 3, 27)
	pid := e.specExamplePlan(sid, subj, "2026-10-01")

	a := e.mustCompute(cid, pid)
	if a.PlanID != pid || a.OverallCompletionPct != 86.67 || a.AdherencePct != 100 ||
		a.ReportedDays != 3 || a.PlanDays != 3 || a.StatusColor != analytics.ColorGreen {
		t.Fatalf("plan numbers = %+v", a)
	}
	if a.Stored || a.AIStatus != nil || a.AISummary != nil || a.GeneratedAt != nil || a.RegeneratedCount != 0 || a.PlannedEndDate != nil {
		t.Fatalf("a computed analysis must not look stored: %+v", a)
	}
	if len(a.Subjects) != 1 {
		t.Fatalf("subjects = %+v", a.Subjects)
	}
	s := a.Subjects[0]
	if s.SubjectID != subj || s.SubjectName != "Math" || s.BaselineLevel != "medium" ||
		s.CompletionPct != 86.67 || s.AttemptedTotal != 60 || s.Trend != analytics.TrendImproving ||
		s.Priority != analytics.PriorityLow || s.AINotes != nil {
		t.Fatalf("subject = %+v", s)
	}
	wantScore(t, s.ScorePct, 50)
}

func TestCompute_NoReportsAtAll(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math", "medium")
	pid := e.plan(sid, "completed", "2026-10-01", "2026-10-03")
	e.testTask(pid, sid, subj, 60, 1)
	e.studyTask(pid, sid, subj, 5, 1)

	a := e.mustCompute(cid, pid)
	if a.OverallCompletionPct != 0 || a.AdherencePct != 0 || a.ReportedDays != 0 || a.PlanDays != 3 ||
		a.StatusColor != analytics.ColorRed {
		t.Fatalf("plan numbers = %+v", a)
	}
	s := a.Subjects[0]
	if s.CompletionPct != 0 || s.ScorePct != nil || s.AttemptedTotal != 0 ||
		s.Trend != analytics.TrendBaseline || s.Priority != analytics.PriorityMedium {
		t.Fatalf("subject = %+v", s)
	}
}

func TestCompute_PreviousPlanSelection(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	x := e.subject(sid, "X", "medium")
	y := e.subject(sid, "Y", "medium")

	// A: completed, X score 60 (attempted 30). B: cancelled, X score 10. C: completed without X.
	e.testPlan(sid, x, "completed", "2026-08-01", "2026-08-07", 18, 0, 12) // (18-0)/30 = 60
	e.testPlan(sid, x, "cancelled", "2026-08-08", "2026-08-14", 3, 0, 27)  // 10
	c := e.plan(sid, "completed", "2026-08-15", "2026-08-21")
	e.testTask(c, sid, y, 100, 1)
	d := e.testPlan(sid, x, "completed", "2026-09-01", "2026-09-07", 12, 0, 18) // 40

	// another student's completed plan, between A and D, with a very different score for a same-named subject
	otherStudent := e.student(cid)
	otherSubject := e.subject(otherStudent, "X", "medium")
	e.testPlan(otherStudent, otherSubject, "completed", "2026-08-25", "2026-08-31", 30, 0, 0)

	if n := e.count(`SELECT count(*) FROM plan_analyses`); n != 0 {
		t.Fatalf("no plan may have an analysis row, got %d", n)
	}
	if n := e.count(`SELECT count(*) FROM study_plans WHERE previous_plan_id IS NOT NULL`); n != 0 {
		t.Fatalf("no plan may have previous_plan_id set, got %d", n)
	}

	got := e.mustCompute(cid, d)
	s := got.Subjects[0]
	wantScore(t, s.ScorePct, 40)
	if s.Trend != analytics.TrendDeclining {
		t.Fatalf("trend = %q, want declining (compared with plan A, score 60)", s.Trend)
	}
}

func TestCompute_PreviousPlanIsTheLatestByEndDateThenID(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	x := e.subject(sid, "X", "medium")
	// inserted out of date order: the later-ending plan has the smaller id
	e.testPlan(sid, x, "completed", "2026-08-08", "2026-08-14", 3, 0, 27) // score 10, latest by date
	e.testPlan(sid, x, "completed", "2026-08-01", "2026-08-07", 18, 0, 12)
	d := e.testPlan(sid, x, "completed", "2026-09-01", "2026-09-07", 12, 0, 18) // 40: +30 vs 10

	if s := e.mustCompute(cid, d).Subjects[0]; s.Trend != analytics.TrendImproving {
		t.Fatalf("trend = %q, want improving (previous plan is the one ending latest)", s.Trend)
	}
}

func TestCompute_InsufficientAndNullTrends(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()

	t.Run("previous attempted 19", func(t *testing.T) {
		sid := e.student(cid)
		x := e.subject(sid, "X", "medium")
		e.testPlan(sid, x, "completed", "2026-08-01", "2026-08-07", 10, 0, 9)
		d := e.testPlan(sid, x, "completed", "2026-09-01", "2026-09-07", 30, 0, 0)
		if s := e.mustCompute(cid, d).Subjects[0]; s.Trend != analytics.TrendInsufficient {
			t.Fatalf("trend = %q, want insufficient_data", s.Trend)
		}
	})
	t.Run("previous plan has only study tasks of the subject", func(t *testing.T) {
		sid := e.student(cid)
		x := e.subject(sid, "X", "medium")
		prev := e.plan(sid, "completed", "2026-08-01", "2026-08-07")
		e.progressStudy(e.report(prev, sid, "2026-08-01"), prev, e.studyTask(prev, sid, x, 5, 1), 5)
		d := e.testPlan(sid, x, "completed", "2026-09-01", "2026-09-07", 30, 0, 0)
		if s := e.mustCompute(cid, d).Subjects[0]; s.Trend != analytics.TrendInsufficient {
			t.Fatalf("trend = %q, want insufficient_data", s.Trend)
		}
	})
}

func TestCompute_ArchivedSubjectIsIncluded(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math", "weak")
	pid := e.specExamplePlan(sid, subj, "2026-10-01")
	e.exec(`UPDATE subjects SET is_archived = true WHERE id = $1`, subj)

	a := e.mustCompute(cid, pid)
	if len(a.Subjects) != 1 || a.Subjects[0].SubjectID != subj || a.Subjects[0].BaselineLevel != "weak" {
		t.Fatalf("subjects = %+v", a.Subjects)
	}
	facts, subjects, err := analytics.LoadTaskFacts(ctx, e.q, cid, []int64{pid})
	if err != nil || len(facts[pid]) != 2 || subjects[subj].Name != "Math" || subjects[subj].BaselineLevel != "weak" {
		t.Fatalf("LoadTaskFacts = %+v %+v %v", facts, subjects, err)
	}
}

func TestLoadTaskFacts_ZeroTotalsForTheUnusedKind(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math", "medium")
	pid := e.specExamplePlan(sid, subj, "2026-10-01")

	facts, _, err := analytics.LoadTaskFacts(ctx, e.q, cid, []int64{pid})
	if err != nil || len(facts[pid]) != 2 {
		t.Fatalf("facts = %+v err %v", facts, err)
	}
	test, study := facts[pid][0], facts[pid][1] // ordered by task id: T1 then T2
	if test.TaskType != "test" || test.Target != 60 || test.Weight != 2 ||
		test.Correct != 35 || test.Wrong != 15 || test.Blank != 10 || test.AmountTotal != 0 {
		t.Fatalf("test task = %+v", test)
	}
	if study.TaskType != "study" || study.Target != 5 || study.Weight != 1 ||
		study.AmountTotal != 3 || study.Correct != 0 || study.Wrong != 0 || study.Blank != 0 {
		t.Fatalf("study task = %+v", study)
	}
}

func TestCompute_IsOwnershipScoped(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math", "medium")
	pid := e.specExamplePlan(sid, subj, "2026-10-01")
	other := e.counselor()

	facts, subjects, err := analytics.LoadTaskFacts(ctx, e.q, other, []int64{pid})
	if err != nil || len(facts) != 0 || len(subjects) != 0 {
		t.Fatalf("another counselor's facts = %+v %+v %v, want empty", facts, subjects, err)
	}
	if _, err := e.compute(other, pid); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("Compute for another counselor = %v, want ErrNotFound", err)
	}
	// the owner is unaffected
	e.mustCompute(cid, pid)
}

func TestWriteAndLoadStored_RoundTrip(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	m := e.subject(sid, "Math", "medium")
	b := e.subject(sid, "Bio", "good")
	pid := e.specExamplePlan(sid, m, "2026-10-01")
	// Bio: wrong answers only, so the score is negative: (0 - 15/3) / 20 * 100 = -25
	bt := e.testTask(pid, sid, b, 100, 1)
	e.progressTest(e.report(pid, sid, "2026-10-01"), pid, bt, 0, 15, 5)

	if _, ok, err := analytics.LoadStored(ctx, e.q, cid, pid); err != nil || ok {
		t.Fatalf("LoadStored before Write = %v %v, want false, nil", ok, err)
	}

	computed := e.mustCompute(cid, pid)
	if err := analytics.Write(ctx, e.q, cid, computed, "skipped"); err != nil {
		t.Fatalf("Write: %v", err)
	}
	got, ok, err := analytics.LoadStored(ctx, e.q, cid, pid)
	if err != nil || !ok {
		t.Fatalf("LoadStored = %v %v", ok, err)
	}
	if !got.Stored || got.AIStatus == nil || *got.AIStatus != "skipped" || got.GeneratedAt == nil ||
		got.AISummary != nil || got.RegeneratedCount != 0 {
		t.Fatalf("stored markers = %+v", got)
	}
	if got.PlanID != pid || got.OverallCompletionPct != computed.OverallCompletionPct ||
		got.AdherencePct != computed.AdherencePct || got.ReportedDays != computed.ReportedDays ||
		got.PlanDays != computed.PlanDays || got.StatusColor != computed.StatusColor {
		t.Fatalf("plan numbers: stored %+v, computed %+v", got, computed)
	}
	if len(got.Subjects) != 2 || got.Subjects[0].SubjectID != m || got.Subjects[1].SubjectID != b {
		t.Fatalf("subjects must be ordered by id: %+v", got.Subjects)
	}
	for i, s := range got.Subjects {
		c := computed.Subjects[i]
		if s.SubjectName != c.SubjectName || s.BaselineLevel != c.BaselineLevel || s.CompletionPct != c.CompletionPct ||
			s.AttemptedTotal != c.AttemptedTotal || s.Trend != c.Trend || s.Priority != c.Priority || s.AINotes != nil {
			t.Fatalf("subject %d: stored %+v, computed %+v", i, s, c)
		}
	}
	wantScore(t, got.Subjects[0].ScorePct, 50)
	wantScore(t, got.Subjects[1].ScorePct, -25) // (0 - 15/3) / 20 * 100
	if got.PlannedEndDate != nil || computed.PlannedEndDate != nil {
		t.Fatalf("planned_end_date must be nil when the column is NULL: %v %v", got.PlannedEndDate, computed.PlannedEndDate)
	}
}

func TestWriteAndLoadStored_PlannedEndDate(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math", "medium")
	pid := e.plan(sid, "completed", "2026-10-01", "2026-10-08")
	e.progressTest(e.report(pid, sid, "2026-10-01"), pid, e.testTask(pid, sid, subj, 100, 1), 5, 0, 5)
	e.exec(`UPDATE study_plans SET planned_end_date = $2 WHERE id = $1`, pid, day("2026-10-14"))

	computed := e.mustCompute(cid, pid)
	if computed.PlannedEndDate == nil || *computed.PlannedEndDate != "2026-10-14" {
		t.Fatalf("computed planned_end_date = %v", computed.PlannedEndDate)
	}
	if computed.PlanDays != 8 {
		t.Fatalf("plan_days must count the actual run, got %d", computed.PlanDays)
	}
	if err := analytics.Write(ctx, e.q, cid, computed, "skipped"); err != nil {
		t.Fatal(err)
	}
	got, ok, err := analytics.LoadStored(ctx, e.q, cid, pid)
	if err != nil || !ok || got.PlannedEndDate == nil || *got.PlannedEndDate != "2026-10-14" {
		t.Fatalf("stored planned_end_date = %+v %v %v", got.PlannedEndDate, ok, err)
	}
}

func TestLoadStored_IsOwnershipScoped(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math", "medium")
	pid := e.specExamplePlan(sid, subj, "2026-10-01")
	if err := analytics.Write(ctx, e.q, cid, e.mustCompute(cid, pid), "skipped"); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := analytics.LoadStored(ctx, e.q, e.counselor(), pid); err != nil || ok {
		t.Fatalf("LoadStored for another counselor = %v %v, want false, nil", ok, err)
	}
}

func TestWrite_RejectsAForeignSubject(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math", "medium")
	foreign := e.subject(e.student(cid), "Math", "medium")
	pid := e.specExamplePlan(sid, subj, "2026-10-01")

	a := e.mustCompute(cid, pid)
	bad := a
	bad.Subjects = append([]analytics.SubjectAnalysis{}, a.Subjects...)
	bad.Subjects = append(bad.Subjects, analytics.SubjectAnalysis{
		SubjectID: foreign, SubjectName: "Math", BaselineLevel: "medium",
		Trend: analytics.TrendBaseline, Priority: analytics.PriorityMedium,
	})

	err := txn.Run(ctx, e.pool, func(q *store.Queries) error {
		return analytics.Write(ctx, q, cid, bad, "skipped")
	})
	if err == nil {
		t.Fatal("Write with a foreign subject must fail")
	}
	if n := e.count(`SELECT count(*) FROM plan_analyses`) + e.count(`SELECT count(*) FROM plan_subject_analyses`); n != 0 {
		t.Fatalf("the failed transaction left %d analysis rows", n)
	}
}

func TestWrite_OnlyForCompletedOwnedPlans(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math", "medium")
	completed := e.specExamplePlan(sid, subj, "2026-10-01")
	a := e.mustCompute(cid, completed)

	active := e.plan(sid, "active", "2026-10-10", "2026-10-12")
	e.testTask(active, sid, subj, 60, 1)
	forActive := a
	forActive.PlanID = active
	if err := analytics.Write(ctx, e.q, cid, forActive, "skipped"); err == nil {
		t.Fatal("Write for an active plan must fail")
	}

	if err := analytics.Write(ctx, e.q, e.counselor(), a, "skipped"); err == nil {
		t.Fatal("Write for another counselor's plan must fail")
	}
	if n := e.count(`SELECT count(*) FROM plan_analyses`); n != 0 {
		t.Fatalf("rejected writes left %d plan_analyses rows", n)
	}
	if err := analytics.Write(ctx, e.q, cid, a, "skipped"); err != nil {
		t.Fatalf("Write for the owner's completed plan: %v", err)
	}
}

// Write stores the ai_status it is given: 'pending' while the notes are still to be written, 'skipped' when
// there will be none.
func TestWrite_StoresTheGivenAIStatus(t *testing.T) {
	for _, status := range []string{"pending", "skipped"} {
		e := newEnv(t)
		cid := e.counselor()
		sid := e.student(cid)
		subj := e.subject(sid, "Math", "medium")
		pid := e.specExamplePlan(sid, subj, "2026-10-01")
		if err := analytics.Write(ctx, e.q, cid, e.mustCompute(cid, pid), status); err != nil {
			t.Fatalf("%s: %v", status, err)
		}
		got, ok, err := analytics.LoadStored(ctx, e.q, cid, pid)
		if err != nil || !ok || got.AIStatus == nil || *got.AIStatus != status {
			t.Errorf("stored ai_status = %v (ok=%v, err=%v), want %s", got.AIStatus, ok, err, status)
		}
	}
}
