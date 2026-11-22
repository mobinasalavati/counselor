package plans_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"konkoor/internal/domain"
	"konkoor/internal/plans"
)

// A plan closed early keeps its original planned end date, and the draft that follows has the planned
// length; a plan that ran to its end is sized as before.
func TestGenerateNext_PlannedLengthAfterEarlyClose(t *testing.T) {
	e := newEnv(t)
	e.setToday("2026-10-06")
	cid := e.counselor()

	sid := e.student(cid)
	early := e.plan(sid, "completed", "2026-10-01", "2026-10-05")
	e.exec(`UPDATE study_plans SET planned_end_date = $2 WHERE id = $1`, early, day("2026-10-14"))
	e.task(early, sid, e.subject(sid, "X"))
	n, err := e.svc.GenerateNext(ctx, cid, early)
	if err != nil {
		t.Fatal(err)
	}
	if n.StartDate != "2026-10-06" || n.EndDate != "2026-10-19" {
		t.Fatalf("draft after an early close = %s..%s, want 2026-10-06..2026-10-19 (14 days)", n.StartDate, n.EndDate)
	}

	sid2 := e.student(cid)
	full := e.plan(sid2, "completed", "2026-10-01", "2026-10-05")
	e.task(full, sid2, e.subject(sid2, "X"))
	n2, err := e.svc.GenerateNext(ctx, cid, full)
	if err != nil {
		t.Fatal(err)
	}
	if n2.StartDate != "2026-10-06" || n2.EndDate != "2026-10-10" {
		t.Fatalf("draft after a full run = %s..%s, want 2026-10-06..2026-10-10 (5 days)", n2.StartDate, n2.EndDate)
	}
}

func TestGenerateNext_AITargets(t *testing.T) {
	setup := func(t *testing.T, s plans.TargetSuggester) (e *env, cid, sid, prev, t1, t2 int64) {
		e = newEnvSuggester(t, s)
		cid = e.counselor()
		sid = e.student(cid)
		x, y := e.subject(sid, "X"), e.subject(sid, "Y")
		prev = e.plan(sid, "completed", "2026-10-01", "2026-10-07")
		t1 = e.namedTask(prev, sid, x, "Algebra", "test", 40, "question", 3, "counselor")
		t2 = e.namedTask(prev, sid, y, "Reading", "study", 12, "page", 1, "counselor")
		return
	}

	t.Run("a suggestion re-targets one task", func(t *testing.T) {
		sug := &fakeSuggester{}
		e, cid, _, prev, t1, _ := setup(t, sug)
		sug.fn = func(context.Context, int64, int64) (plans.TargetSuggestions, error) {
			return plans.TargetSuggestions{Targets: map[int64]float64{t1: 150}, Status: "ok"}, nil
		}
		n, err := e.svc.GenerateNext(ctx, cid, prev)
		if err != nil {
			t.Fatal(err)
		}
		if n.AIStatus == nil || *n.AIStatus != "ok" || n.AlreadyExisted {
			t.Fatalf("ai_status = %v, existed = %v", n.AIStatus, n.AlreadyExisted)
		}
		if n.Status != plans.StatusDraft || n.ActivatedAt != nil || n.PreviousPlanID == nil || *n.PreviousPlanID != prev {
			t.Fatalf("draft = %+v", n.Plan)
		}
		if len(n.Tasks) != 2 {
			t.Fatalf("tasks = %+v", n.Tasks)
		}
		first, second := n.Tasks[0], n.Tasks[1]
		if first.Title != "Algebra" || first.TargetValue != 150 || first.Source != "ai" || first.Weight != 3 || first.Unit != "question" {
			t.Errorf("first task = %+v, want the Algebra task at 150 from the AI", first.Task)
		}
		if second.Title != "Reading" || second.TargetValue != 12 || second.Source != "counselor" {
			t.Errorf("second task = %+v, want the Reading task kept at 12 by the counselor", second.Task)
		}
		if got := sug.callCount(); got != 1 || sug.calls[0] != prev {
			t.Errorf("suggester calls = %v, want one call for the source plan %d", sug.calls, prev)
		}
		if c := e.count(`SELECT count(*) FROM tasks WHERE plan_id = $1 AND source = 'counselor'`, prev); c != 2 {
			t.Errorf("source plan was touched: %d counselor tasks", c)
		}
		e.assertLifecycleColumns()
	})

	t.Run("failed keeps every target", func(t *testing.T) {
		sug := &fakeSuggester{fn: func(context.Context, int64, int64) (plans.TargetSuggestions, error) {
			return plans.TargetSuggestions{Status: "failed"}, nil
		}}
		e, cid, _, prev, _, _ := setup(t, sug)
		n, err := e.svc.GenerateNext(ctx, cid, prev)
		if err != nil {
			t.Fatal(err)
		}
		if n.AIStatus == nil || *n.AIStatus != "failed" || len(n.Tasks) != 2 {
			t.Fatalf("got ai_status %v and %d tasks", n.AIStatus, len(n.Tasks))
		}
		for _, task := range n.Tasks {
			if task.Source != "counselor" {
				t.Errorf("task %+v not from the counselor", task.Task)
			}
		}
		if n.Tasks[0].TargetValue != 40 || n.Tasks[1].TargetValue != 12 {
			t.Errorf("targets = %v, %v, want 40, 12", n.Tasks[0].TargetValue, n.Tasks[1].TargetValue)
		}
	})

	t.Run("no suggester is skipped", func(t *testing.T) {
		e, cid, _, prev, _, _ := setup(t, nil)
		n, err := e.svc.GenerateNext(ctx, cid, prev)
		if err != nil {
			t.Fatal(err)
		}
		if n.AIStatus == nil || *n.AIStatus != "skipped" || len(n.Tasks) != 2 || n.Tasks[0].Source != "counselor" {
			t.Fatalf("got ai_status %v, tasks %+v", n.AIStatus, n.Tasks)
		}
	})

	t.Run("a suggestion for an archived subject's task is ignored", func(t *testing.T) {
		sug := &fakeSuggester{}
		e, cid, _, prev, t1, t2 := setup(t, sug)
		sug.fn = func(context.Context, int64, int64) (plans.TargetSuggestions, error) {
			// t2's subject is archived while the suggestion is out.
			e.exec(`UPDATE subjects SET is_archived = true WHERE id = (SELECT subject_id FROM tasks WHERE id = $1)`, t2)
			return plans.TargetSuggestions{Targets: map[int64]float64{t1: 99, t2: 77}, Status: "ok"}, nil
		}
		n, err := e.svc.GenerateNext(ctx, cid, prev)
		if err != nil {
			t.Fatal(err)
		}
		if len(n.Tasks) != 1 || n.Tasks[0].Title != "Algebra" || n.Tasks[0].TargetValue != 99 || n.Tasks[0].Source != "ai" {
			t.Fatalf("tasks = %+v, want only the Algebra task at 99", n.Tasks)
		}
	})

	t.Run("a database error of the suggester aborts without a draft", func(t *testing.T) {
		boom := errors.New("boom")
		sug := &fakeSuggester{fn: func(context.Context, int64, int64) (plans.TargetSuggestions, error) {
			return plans.TargetSuggestions{}, boom
		}}
		e, cid, sid, prev, _, _ := setup(t, sug)
		if _, err := e.svc.GenerateNext(ctx, cid, prev); !errors.Is(err, boom) {
			t.Fatalf("err = %v, want boom", err)
		}
		if d := e.drafts(sid); d != 0 {
			t.Fatalf("drafts = %d", d)
		}
	})
}

// Refusals and an existing draft never reach the provider.
func TestGenerateNext_SuggesterIsNotCalledWhenNothingIsGenerated(t *testing.T) {
	sug := &fakeSuggester{}
	e := newEnvSuggester(t, sug)
	e.setToday("2026-10-08")
	cid := e.counselor()

	notCompleted := func() int64 {
		sid := e.student(cid)
		return e.activeWithTask(sid, "2026-10-01", "2026-10-14")
	}()
	archived := func() int64 {
		sid := e.student(cid)
		p := e.plan(sid, "completed", "2026-10-01", "2026-10-07")
		e.task(p, sid, e.subject(sid, "X"))
		e.exec(`UPDATE students SET is_archived = true WHERE id = $1`, sid)
		return p
	}()
	notLatest := func() int64 {
		sid := e.student(cid)
		subj := e.subject(sid, "X")
		older := e.plan(sid, "completed", "2026-09-01", "2026-09-07")
		e.task(older, sid, subj)
		e.task(e.plan(sid, "completed", "2026-09-08", "2026-09-14"), sid, subj)
		return older
	}()
	foreign := func() int64 {
		sid := e.student(e.counselor())
		p := e.plan(sid, "completed", "2026-10-01", "2026-10-07")
		e.task(p, sid, e.subject(sid, "X"))
		return p
	}()

	for name, plan := range map[string]int64{"not completed": notCompleted, "archived student": archived, "not latest": notLatest, "not owned": foreign} {
		if _, err := e.svc.GenerateNext(ctx, cid, plan); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := e.svc.GenerateNext(ctx, cid, 999999); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("missing plan: err = %v", err)
	}

	sid := e.student(cid)
	prev := e.plan(sid, "completed", "2026-10-01", "2026-10-07")
	e.task(prev, sid, e.subject(sid, "X"))
	draft := e.plan(sid, "draft", "2026-11-01", "2026-11-07")
	n, err := e.svc.GenerateNext(ctx, cid, prev)
	if err != nil || !n.AlreadyExisted || n.ID != draft {
		t.Fatalf("existing draft: got %+v, %v", n, err)
	}
	if n.AIStatus != nil {
		t.Errorf("ai_status of an existing draft = %q, want null", *n.AIStatus)
	}
	if got := sug.callCount(); got != 0 {
		t.Fatalf("suggester was called %d times, want 0", got)
	}
}

// No transaction or lock is held while the suggester runs: archiving the student from inside it must not
// block, and the transaction's re-check then refuses with student_archived and creates no draft.
func TestGenerateNext_NoLockDuringSuggestion(t *testing.T) {
	var e *env
	var sid int64
	archiveErr := make(chan error, 1)
	sug := &fakeSuggester{fn: func(context.Context, int64, int64) (plans.TargetSuggestions, error) {
		cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		_, err := e.pool.Exec(cctx, `UPDATE students SET is_archived = true WHERE id = $1`, sid)
		archiveErr <- err
		return plans.TargetSuggestions{Status: "ok"}, nil
	}}
	e = newEnvSuggester(t, sug)
	cid := e.counselor()
	sid = e.student(cid)
	prev := e.plan(sid, "completed", "2026-10-01", "2026-10-07")
	e.task(prev, sid, e.subject(sid, "X"))

	_, err := e.svc.GenerateNext(ctx, cid, prev)
	if aerr := <-archiveErr; aerr != nil {
		t.Fatalf("archiving the student while the suggester ran: %v (a lock was held across the call)", aerr)
	}
	if !errors.Is(err, domain.ErrStudentArchived) {
		t.Fatalf("err = %v, want ErrStudentArchived", err)
	}
	if d := e.drafts(sid); d != 0 {
		t.Fatalf("drafts = %d, want 0", d)
	}
}

// Two slow suggestions overlap; exactly one creates the draft and the other answers with it.
func TestGenerateNext_ConcurrentSlowAI(t *testing.T) {
	var inside atomic.Int32
	release := make(chan struct{})
	sug := &fakeSuggester{fn: func(context.Context, int64, int64) (plans.TargetSuggestions, error) {
		if inside.Add(1) == 2 {
			close(release)
		}
		select {
		case <-release:
			return plans.TargetSuggestions{Status: "ok"}, nil
		case <-time.After(5 * time.Second):
			return plans.TargetSuggestions{}, errors.New("the second call never arrived")
		}
	}}
	e := newEnvSuggester(t, sug)
	cid := e.counselor()
	sid := e.student(cid)
	prev := e.plan(sid, "completed", "2026-10-01", "2026-10-07")
	e.task(prev, sid, e.subject(sid, "X"))

	type result struct {
		n   plans.NextPlan
		err error
	}
	out := make(chan result, 2)
	for range 2 {
		go func() {
			n, err := e.svc.GenerateNext(ctx, cid, prev)
			out <- result{n, err}
		}()
	}
	var rs []result
	for range 2 {
		select {
		case r := <-out:
			rs = append(rs, r)
		case <-time.After(10 * time.Second):
			t.Fatal("GenerateNext did not return")
		}
	}
	for i, r := range rs {
		if r.err != nil {
			t.Fatalf("call %d: %v", i, r.err)
		}
	}
	if rs[0].n.ID != rs[1].n.ID || rs[0].n.AlreadyExisted == rs[1].n.AlreadyExisted {
		t.Fatalf("results = %+v / %+v, want one draft, one created and one already existing", rs[0].n.AlreadyExisted, rs[1].n.AlreadyExisted)
	}
	if d := e.drafts(sid); d != 1 {
		t.Fatalf("drafts = %d, want 1", d)
	}
	if c := e.count(`SELECT count(*) FROM tasks WHERE plan_id = $1`, rs[0].n.ID); c != 1 {
		t.Fatalf("draft tasks = %d, want 1", c)
	}
	if got := sug.callCount(); got != 2 {
		t.Fatalf("suggester calls = %d, want 2", got)
	}
}
