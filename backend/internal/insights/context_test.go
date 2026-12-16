package insights

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"konkoor/internal/ai"
	"konkoor/internal/analytics"
	"konkoor/internal/domain"
)

func TestPlanContext_NumbersTargetsAndRedactedNotes(t *testing.T) {
	e := newEnv(t)
	w := e.world("2026-11-07") // 30 days after the fixed today
	svc := e.service(nil)

	pc, name, err := svc.planContext(ctx, w.cid, w.plan)
	if err != nil {
		t.Fatal(err)
	}
	if name != studentName {
		t.Errorf("student name = %q, want it returned for redaction", name)
	}
	if pc.Track != "math" || pc.Grade != "12" || pc.TargetRank == nil || *pc.TargetRank != 500 {
		t.Errorf("profile = %+v", pc)
	}
	if pc.DaysToExam == nil || *pc.DaysToExam != 30 {
		t.Errorf("DaysToExam = %v, want 30", pc.DaysToExam)
	}

	want, err := analytics.New(e.pool, analytics.Options{Location: tehran, Now: clockAt(today)}).Analysis(ctx, w.cid, w.plan)
	if err != nil {
		t.Fatal(err)
	}
	if pc.OverallCompletionPct != want.OverallCompletionPct || pc.AdherencePct != want.AdherencePct ||
		pc.ReportedDays != want.ReportedDays || pc.PlanDays != want.PlanDays {
		t.Errorf("plan numbers = %+v, want those of %+v", pc, want)
	}
	if len(pc.Subjects) != len(want.Subjects) || len(pc.Subjects) != 2 {
		t.Fatalf("subjects = %+v", pc.Subjects)
	}
	for i, s := range pc.Subjects {
		a := want.Subjects[i]
		if s.SubjectID != a.SubjectID || s.Name != a.SubjectName || s.BaselineLevel != a.BaselineLevel ||
			s.CompletionPct != a.CompletionPct || !reflect.DeepEqual(s.ScorePct, a.ScorePct) ||
			s.AttemptedTotal != a.AttemptedTotal || s.Trend != a.Trend || s.Priority != a.Priority {
			t.Errorf("subject %d = %+v, want the numbers of %+v", i, s, a)
		}
	}

	// Cumulative targets of the analysed plan, per unit (sorted by unit).
	byID := map[int64][]ai.UnitTarget{}
	for _, s := range pc.Subjects {
		byID[s.SubjectID] = s.PrevTargets
	}
	if got := byID[w.math]; !reflect.DeepEqual(got, []ai.UnitTarget{{Unit: "page", Total: 5}, {Unit: "question", Total: 60}}) {
		t.Errorf("math PrevTargets = %+v", got)
	}
	if got := byID[w.physics]; !reflect.DeepEqual(got, []ai.UnitTarget{{Unit: "page", Total: 10}}) {
		t.Errorf("physics PrevTargets = %+v", got)
	}

	if len(pc.Notes) != 1 || pc.Notes[0].Date != "2026-09-21" ||
		strings.Contains(pc.Notes[0].Text, "سارا") || !strings.Contains(pc.Notes[0].Text, "امروز خسته بود") {
		t.Errorf("notes = %+v, want the one note, dated and with the student's name redacted", pc.Notes)
	}

	// Nothing identifying survives in what the provider is sent.
	raw, err := json.Marshal(pc)
	if err != nil {
		t.Fatal(err)
	}
	user := ai.NotesRequest(pc).User
	for _, got := range []string{string(raw), user} {
		for _, banned := range []string{"سارا", "محمدی", `"name":"` + studentName + `"`, token} {
			if strings.Contains(got, banned) {
				t.Errorf("provider input contains %q: %s", banned, got)
			}
		}
	}
}

func TestPlanContextExcludesRequiredNoStudyAndUnassignedReasons(t *testing.T) {
	e := newEnv(t)
	w := e.world("2026-11-07")
	e.exec("UPDATE daily_reports SET activity_kind='no_study' WHERE plan_id=$1", w.plan)
	pc, _, err := e.service(nil).planContext(ctx, w.cid, w.plan)
	if err != nil {
		t.Fatal(err)
	}
	if len(pc.Notes) != 0 {
		t.Fatalf("required explanation sent to AI: %+v", pc.Notes)
	}
	e.exec("UPDATE daily_reports SET activity_kind='unassigned' WHERE plan_id=$1", w.plan)
	pc, _, err = e.service(nil).planContext(ctx, w.cid, w.plan)
	if err != nil {
		t.Fatal(err)
	}
	if len(pc.Notes) != 0 {
		t.Fatalf("required unassigned explanation sent to AI: %+v", pc.Notes)
	}
}

func TestPlanContext_DaysToExam(t *testing.T) {
	cases := []struct {
		name, exam string
		want       *int
	}{
		{"passed", "2026-10-01", ptr(0)},
		{"today", today, ptr(0)},
		{"tomorrow", "2026-10-09", ptr(1)},
		{"none", "", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			w := e.world(c.exam)
			pc, _, err := e.service(nil).planContext(ctx, w.cid, w.plan)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(pc.DaysToExam, c.want) {
				t.Errorf("DaysToExam = %v, want %v", deref(pc.DaysToExam), deref(c.want))
			}
		})
	}
}

func deref(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

func ptr[T any](v T) *T { return &v }

// The newest 30 notes are sent, oldest first (ai.NotesBlock keeps the last 30 of what it is given).
func TestPlanContext_KeepsTheNewest30NotesOldestFirst(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid, "")
	sub := e.subject(sid, "ریاضی")
	pid := e.plan(sid, "completed", "2026-08-01", "2026-09-30")
	e.task(pid, sid, sub, "study", "page", 5)
	for i := 1; i <= 35; i++ {
		e.report(pid, sid, day("2026-08-01").AddDate(0, 0, i-1).Format(domain.DateLayout), fmt.Sprintf("note %02d", i))
	}
	e.storeAnalysis(cid, pid, "pending")

	pc, _, err := e.service(nil).planContext(ctx, cid, pid)
	if err != nil {
		t.Fatal(err)
	}
	if len(pc.Notes) != 30 {
		t.Fatalf("notes = %d, want 30", len(pc.Notes))
	}
	if pc.Notes[0].Text != "note 06" || pc.Notes[0].Date != "2026-08-06" || pc.Notes[29].Text != "note 35" || pc.Notes[29].Date != "2026-09-04" {
		t.Errorf("notes run %+v ... %+v, want note 06 .. note 35 (oldest first)", pc.Notes[0], pc.Notes[29])
	}
}

// A completed plan without a stored analysis (closed by replace_active) still gets a context, built from
// the numbers computed on the fly.
func TestPlanContext_ComputesWhenNothingIsStored(t *testing.T) {
	e := newEnv(t)
	w := e.world("")
	e.exec(`DELETE FROM plan_analyses WHERE plan_id = $1`, w.plan)
	pc, _, err := e.service(nil).planContext(ctx, w.cid, w.plan)
	if err != nil {
		t.Fatal(err)
	}
	if pc.PlanDays != 7 || pc.ReportedDays != 3 || len(pc.Subjects) != 2 {
		t.Errorf("context = %+v", pc)
	}
}

func TestPlanContext_ForeignAndNotCompletedPlans(t *testing.T) {
	e := newEnv(t)
	w := e.world("")
	svc := e.service(nil)

	if _, _, err := svc.planContext(ctx, e.counselor(), w.plan); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("another counselor: err = %v, want ErrNotFound", err)
	}
	if _, _, err := svc.planContext(ctx, w.cid, 999999); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown plan: err = %v, want ErrNotFound", err)
	}
	draft := e.plan(w.sid, "draft", "2026-11-01", "2026-11-07")
	if _, _, err := svc.planContext(ctx, w.cid, draft); !errors.Is(err, analytics.ErrPlanNotCompleted) {
		t.Errorf("draft: err = %v, want ErrPlanNotCompleted", err)
	}
}
