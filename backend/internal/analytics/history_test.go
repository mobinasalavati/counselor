package analytics_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"konkoor/internal/analytics"
	"konkoor/internal/domain"
	"konkoor/internal/plans"
)

func (e *env) plansService(today string) *plans.Service {
	return plans.New(e.pool, plans.Options{Location: tehran, Now: clockAt(today)})
}

func TestAnalysis_StoredAndComputedAndRefused(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	sub := e.subject(sid, "Math", "medium")
	svc := e.service("2026-10-08")

	// Completed through the plan service: the stored row is read back as it was written.
	active := e.plan(sid, "active", "2026-10-01", "2026-10-14")
	task := e.testTask(active, sid, sub, 100, 1)
	e.progressTest(e.report(active, sid, "2026-10-02"), active, task, 10, 3, 2)
	completion, err := e.plansService("2026-10-08").Complete(ctx, cid, active)
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.Analysis(ctx, cid, active)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Stored || got.AIStatus == nil || *got.AIStatus != "skipped" {
		t.Fatalf("stored = %v, ai_status = %v", got.Stored, got.AIStatus)
	}
	if !reflect.DeepEqual(got, completion.Analysis) {
		t.Fatalf("analysis = %+v\nwant the one written at completion %+v", got, completion.Analysis)
	}
	if got.OverallCompletionPct != 15 || len(got.Subjects) != 1 || got.Subjects[0].ScorePct == nil || *got.Subjects[0].ScorePct != 60 {
		t.Fatalf("numbers = %+v", got)
	}

	// Completed by plain SQL (the Phase 4 replace path): no row, computed on the fly.
	bare := e.testPlan(sid, sub, "completed", "2026-08-01", "2026-08-07", 10, 3, 2)
	got, err = svc.Analysis(ctx, cid, bare)
	if err != nil {
		t.Fatal(err)
	}
	if got.Stored || got.AIStatus != nil {
		t.Fatalf("stored = %v, ai_status = %v, want false/nil", got.Stored, got.AIStatus)
	}
	if got.PlanDays != 7 || got.ReportedDays != 1 || got.OverallCompletionPct != 15 || got.AdherencePct != 14.29 ||
		got.StatusColor != analytics.ColorRed || len(got.Subjects) != 1 {
		t.Fatalf("computed = %+v", got)
	}
	if s := got.Subjects[0]; s.SubjectName != "Math" || s.AttemptedTotal != 15 || s.Trend != analytics.TrendBaseline {
		t.Fatalf("computed subject = %+v", s)
	}

	// Not completed: refused with the status.
	for _, c := range []struct{ status, start, end string }{
		{"active", "2026-11-01", "2026-11-10"},
		{"draft", "2026-12-01", "2026-12-10"},
		{"cancelled", "2027-01-01", "2027-01-10"},
	} {
		pid := e.plan(sid, c.status, c.start, c.end)
		_, err := svc.Analysis(ctx, cid, pid)
		var ce *domain.ConflictError
		if !errors.Is(err, analytics.ErrPlanNotCompleted) || !errors.As(err, &ce) || ce.Details["status"] != c.status {
			t.Fatalf("%s: err = %v (%+v)", c.status, err, ce)
		}
	}

	// Another counselor's plan, and a plan that does not exist.
	if _, err := svc.Analysis(ctx, e.counselor(), active); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("other counselor: err = %v", err)
	}
	if _, err := svc.Analysis(ctx, cid, 999999); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing plan: err = %v", err)
	}
}

func TestSubjectHistory_PointsAcrossCompletedPlans(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	sub := e.subject(sid, "Math", "medium")
	other := e.subject(sid, "Physics", "medium")

	// Created out of order on purpose; the points follow end_date.
	// P2: completed through the service (stored rows), with a second subject that must not leak in.
	p2 := e.plan(sid, "active", "2026-09-01", "2026-09-10")
	t2 := e.testTask(p2, sid, sub, 50, 2)
	s2 := e.studyTask(p2, sid, sub, 4, 1)
	o2 := e.testTask(p2, sid, other, 10, 1)
	r2 := e.report(p2, sid, "2026-09-02")
	e.progressTest(r2, p2, t2, 20, 6, 4)
	e.progressStudy(r2, p2, s2, 2)
	e.progressTest(r2, p2, o2, 1, 1, 1)
	// P1: completed by SQL, no analysis row.
	p1 := e.testPlan(sid, sub, "completed", "2026-08-01", "2026-08-07", 10, 3, 2)
	// P3: completed by SQL, only a study task of the subject, so no score.
	p3 := e.plan(sid, "completed", "2026-08-10", "2026-08-17")
	e.progressStudy(e.report(p3, sid, "2026-08-10"), p3, e.studyTask(p3, sid, sub, 10, 1), 5)
	if _, err := e.plansService("2026-10-08").Complete(ctx, cid, p2); err != nil {
		t.Fatal(err)
	}
	// Neither a cancelled nor an active plan of the subject counts.
	cancelled := e.plan(sid, "cancelled", "2026-09-15", "2026-09-20")
	e.testTask(cancelled, sid, sub, 10, 1)
	active := e.plan(sid, "active", "2026-10-01", "2026-10-14")
	e.testTask(active, sid, sub, 10, 1)

	svc := e.service("2026-10-08")
	h, err := svc.SubjectHistory(ctx, cid, sid, sub)
	if err != nil {
		t.Fatal(err)
	}
	if h.SubjectID != sub || h.SubjectName != "Math" || len(h.Points) != 3 {
		t.Fatalf("history = %+v", h)
	}
	a, b, c := h.Points[0], h.Points[1], h.Points[2]
	if a.PlanID != p1 || b.PlanID != p3 || c.PlanID != p2 {
		t.Fatalf("order = %d, %d, %d; want %d, %d, %d", a.PlanID, b.PlanID, c.PlanID, p1, p3, p2)
	}

	if a.StartDate != "2026-08-01" || a.EndDate != "2026-08-07" || a.CompletionPct != 15 || a.AttemptedTotal != 15 {
		t.Fatalf("p1 = %+v", a)
	}
	wantPct(t, "p1 score", a.ScorePct, 60)
	if b.ScorePct != nil || b.AttemptedTotal != 0 || b.CompletionPct != 50 {
		t.Fatalf("p3 = %+v, want a nil score and completion 50", b)
	}

	// P2 equals its stored subject row: completion (2*60 + 1*50)/3 = 56.67, score (20 - 6/3)/30 = 60.
	stored, err := svc.Analysis(ctx, cid, p2)
	if err != nil || !stored.Stored {
		t.Fatalf("stored analysis: %v (%+v)", err, stored)
	}
	var row *analytics.SubjectAnalysis
	for i := range stored.Subjects {
		if stored.Subjects[i].SubjectID == sub {
			row = &stored.Subjects[i]
		}
	}
	if row == nil {
		t.Fatal("no stored row for the subject")
	}
	if c.CompletionPct != row.CompletionPct || c.AttemptedTotal != row.AttemptedTotal || !reflect.DeepEqual(c.ScorePct, row.ScorePct) {
		t.Fatalf("p2 point = %+v, stored = %+v", c, row)
	}
	if c.CompletionPct != 56.67 || c.AttemptedTotal != 30 {
		t.Fatalf("p2 numbers = %+v", c)
	}
	wantPct(t, "p2 score", c.ScorePct, 60)

	raw, _ := json.Marshal(b)
	if !strings.Contains(string(raw), `"score_pct":null`) {
		t.Fatalf("json = %s", raw)
	}
}

func TestSubjectHistory_Ownership(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	sub := e.subject(sid, "Math", "medium")
	svc := e.service("2026-10-08")

	// Another student of the same counselor, and another counselor's student.
	sibling := e.student(cid)
	siblingSub := e.subject(sibling, "Math", "medium")
	foreignCounselor := e.counselor()
	foreign := e.student(foreignCounselor)
	foreignSub := e.subject(foreign, "Math", "medium")

	for name, c := range map[string]struct{ cid, sid, sub int64 }{
		"subject of a sibling student":  {cid, sid, siblingSub},
		"student of another counselor":  {cid, foreign, foreignSub},
		"counselor without the student": {foreignCounselor, sid, sub},
		"missing subject":               {cid, sid, 999999},
	} {
		if _, err := svc.SubjectHistory(ctx, c.cid, c.sid, c.sub); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("%s: err = %v, want ErrNotFound", name, err)
		}
	}

	// An archived subject still has its history; with no completed plan the points are an empty list.
	e.exec(`UPDATE subjects SET is_archived = true WHERE id = $1`, sub)
	h, err := svc.SubjectHistory(ctx, cid, sid, sub)
	if err != nil {
		t.Fatal(err)
	}
	if h.Points == nil || len(h.Points) != 0 {
		t.Fatalf("points = %#v, want an empty non-nil slice", h.Points)
	}
	raw, _ := json.Marshal(h)
	if !strings.Contains(string(raw), `"points":[]`) {
		t.Fatalf("json = %s", raw)
	}

	e.testPlan(sid, sub, "completed", "2026-08-01", "2026-08-07", 1, 0, 0)
	if h, err = svc.SubjectHistory(ctx, cid, sid, sub); err != nil || len(h.Points) != 1 {
		t.Fatalf("archived subject history: %v (%+v)", err, h)
	}
}
