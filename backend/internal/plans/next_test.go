package plans_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"konkoor/internal/domain"
	"konkoor/internal/plans"
)

// fakeSuggester records its calls and answers with fn (skipped when fn is nil).
type fakeSuggester struct {
	mu    sync.Mutex
	calls []int64 // plan ids
	fn    func(ctx context.Context, counselorID, planID int64) (plans.TargetSuggestions, error)
}

func (f *fakeSuggester) SuggestTargets(ctx context.Context, counselorID, planID int64) (plans.TargetSuggestions, error) {
	f.mu.Lock()
	f.calls = append(f.calls, planID)
	fn := f.fn
	f.mu.Unlock()
	if fn == nil {
		return plans.TargetSuggestions{Status: "skipped"}, nil
	}
	return fn(ctx, counselorID, planID)
}

func (f *fakeSuggester) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

// newEnvSuggester is newEnv with a target suggester.
func newEnvSuggester(t *testing.T, s plans.TargetSuggester) *env {
	t.Helper()
	e := newEnv(t)
	now := e.now
	e.svc = plans.New(e.pool, plans.Options{Location: tehran, Now: func() time.Time { return *now.Load() }, Suggester: s})
	return e
}

// namedTask inserts a task with every copied column chosen by the caller and the given source.
func (e *env) namedTask(planID, studentID, subjectID int64, title, taskType string, target float64, unit string, weight int, source string) int64 {
	return e.insertID(`INSERT INTO tasks (plan_id, student_id, subject_id, title, task_type, target_value, unit, weight, source)
	                   VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
		planID, studentID, subjectID, title, taskType, target, unit, weight, source)
}

func (e *env) drafts(studentID int64) int {
	return e.count(`SELECT count(*) FROM study_plans WHERE student_id = $1 AND status = 'draft'`, studentID)
}

func TestGenerateNext_CreatesAFollowUpDraft(t *testing.T) {
	e := newEnv(t)
	e.setToday("2026-10-08")
	cid := e.counselor()
	sid := e.student(cid)
	x, y := e.subject(sid, "X"), e.subject(sid, "Y")
	prev := e.plan(sid, "completed", "2026-10-01", "2026-10-07")
	e.namedTask(prev, sid, x, "Algebra tests", "test", 40, "question", 3, "ai")
	e.namedTask(prev, sid, y, "Chapter reading", "study", 12.5, "page", 1, "counselor")

	n, err := e.svc.GenerateNext(ctx, cid, prev)
	if err != nil {
		t.Fatal(err)
	}
	if n.AlreadyExisted {
		t.Fatal("AlreadyExisted = true, want false for a new draft")
	}
	if n.Status != plans.StatusDraft || n.StartDate != "2026-10-08" || n.EndDate != "2026-10-14" || n.StudentID != sid {
		t.Fatalf("draft = %+v, want a draft 2026-10-08..2026-10-14 of the student", n.Plan)
	}
	if n.PreviousPlanID == nil || *n.PreviousPlanID != prev {
		t.Fatalf("previous_plan_id = %v, want %d", n.PreviousPlanID, prev)
	}
	if n.PlannedEndDate != nil || n.ActivatedAt != nil || n.CompletedAt != nil {
		t.Fatalf("draft has lifecycle fields set: %+v", n.Plan)
	}
	if len(n.Tasks) != 2 {
		t.Fatalf("tasks = %+v, want 2", n.Tasks)
	}
	want := []plans.Task{
		{PlanID: n.ID, SubjectID: x, SubjectName: "X", Title: "Algebra tests", TaskType: "test", TargetValue: 40, Unit: "question", Weight: 3, Source: "counselor"},
		{PlanID: n.ID, SubjectID: y, SubjectName: "Y", Title: "Chapter reading", TaskType: "study", TargetValue: 12.5, Unit: "page", Weight: 1, Source: "counselor"},
	}
	for i, got := range n.Tasks {
		want[i].ID = got.ID
		if got.Task != want[i] {
			t.Errorf("task[%d] = %+v, want %+v", i, got.Task, want[i])
		}
	}
	if c := e.count(`SELECT count(*) FROM tasks WHERE plan_id = $1`, prev); c != 2 {
		t.Fatalf("source plan tasks = %d, want 2 (untouched)", c)
	}
	e.assertLifecycleColumns()
}

func TestGenerateNext_StartsTheDayAfterAnEarlyClose(t *testing.T) {
	e := newEnv(t)
	e.setToday("2026-10-08")
	cid := e.counselor()
	sid := e.student(cid)
	active := e.activeWithTask(sid, "2026-10-01", "2026-10-14")
	if _, err := e.svc.Complete(ctx, cid, active); err != nil {
		t.Fatal(err)
	}

	n, err := e.svc.GenerateNext(ctx, cid, active)
	if err != nil {
		t.Fatal(err)
	}
	// The closed plan ran 10-01..10-08 but was planned for 10-01..10-14 (14 days): the draft starts the day
	// after the close and has the planned length, 10-09..10-22.
	if n.StartDate != "2026-10-09" || n.EndDate != "2026-10-22" || n.AlreadyExisted || len(n.Tasks) != 1 {
		t.Fatalf("draft = %+v", n)
	}
	p, err := e.svc.Approve(ctx, cid, n.ID, false)
	if err != nil {
		t.Fatalf("approve the generated draft: %v", err)
	}
	if p.Status != plans.StatusActive {
		t.Fatalf("approved plan = %+v", p)
	}
	e.assertLifecycleColumns()
}

func TestGenerateNext_StartsTodayWhenThePreviousPlanEndedLongAgo(t *testing.T) {
	e := newEnv(t)
	e.setToday("2026-10-08")
	cid := e.counselor()
	sid := e.student(cid)
	prev := e.plan(sid, "completed", "2026-09-01", "2026-09-10")
	e.task(prev, sid, e.subject(sid, "X"))

	n, err := e.svc.GenerateNext(ctx, cid, prev)
	if err != nil {
		t.Fatal(err)
	}
	if n.StartDate != "2026-10-08" || n.EndDate != "2026-10-17" {
		t.Fatalf("draft = %s..%s, want 2026-10-08..2026-10-17 (starts today, 10 days)", n.StartDate, n.EndDate)
	}
}

func TestGenerateNext_SkipsArchivedSubjects(t *testing.T) {
	e := newEnv(t)
	e.setToday("2026-10-08")
	cid := e.counselor()

	sid := e.student(cid)
	x, y := e.subject(sid, "X"), e.subject(sid, "Y")
	prev := e.plan(sid, "completed", "2026-10-01", "2026-10-07")
	e.task(prev, sid, x)
	e.task(prev, sid, y)
	e.exec(`UPDATE subjects SET is_archived = true WHERE id = $1`, y)

	n, err := e.svc.GenerateNext(ctx, cid, prev)
	if err != nil {
		t.Fatal(err)
	}
	if len(n.Tasks) != 1 || n.Tasks[0].SubjectID != x {
		t.Fatalf("tasks = %+v, want only subject X's task", n.Tasks)
	}

	sid2 := e.student(cid)
	a, b := e.subject(sid2, "A"), e.subject(sid2, "B")
	prev2 := e.plan(sid2, "completed", "2026-10-01", "2026-10-07")
	e.task(prev2, sid2, a)
	e.task(prev2, sid2, b)
	e.exec(`UPDATE subjects SET is_archived = true WHERE student_id = $1`, sid2)

	n2, err := e.svc.GenerateNext(ctx, cid, prev2)
	if err != nil {
		t.Fatal(err)
	}
	if n2.Tasks == nil || len(n2.Tasks) != 0 || n2.Status != plans.StatusDraft {
		t.Fatalf("draft = %+v, want a draft with an empty (non-nil) task list", n2)
	}
	if _, err := e.svc.Approve(ctx, cid, n2.ID, false); !errors.Is(err, plans.ErrPlanEmpty) {
		t.Fatalf("approve empty generated draft: err = %v, want ErrPlanEmpty", err)
	}
}

func TestGenerateNext_IsIdempotent(t *testing.T) {
	e := newEnv(t)
	e.setToday("2026-10-08")
	cid := e.counselor()
	sid := e.student(cid)
	prev := e.plan(sid, "completed", "2026-10-01", "2026-10-07")
	e.task(prev, sid, e.subject(sid, "X"))
	e.task(prev, sid, e.subject(sid, "Y"))

	first, err := e.svc.GenerateNext(ctx, cid, prev)
	if err != nil {
		t.Fatal(err)
	}
	second, err := e.svc.GenerateNext(ctx, cid, prev)
	if err != nil {
		t.Fatal(err)
	}
	if !second.AlreadyExisted || second.ID != first.ID || len(second.Tasks) != 2 {
		t.Fatalf("second = %+v, want the first draft (%d) with AlreadyExisted and its 2 tasks", second, first.ID)
	}
	if d := e.drafts(sid); d != 1 {
		t.Fatalf("drafts = %d, want 1", d)
	}
	if c := e.count(`SELECT count(*) FROM tasks WHERE plan_id = $1`, first.ID); c != 2 {
		t.Fatalf("draft tasks = %d, want 2 (not copied twice)", c)
	}

	// A draft the counselor made by hand is also "the student's draft" (spec §8-6).
	sid2 := e.student(cid)
	prev2 := e.plan(sid2, "completed", "2026-10-01", "2026-10-07")
	e.task(prev2, sid2, e.subject(sid2, "X"))
	manual := e.plan(sid2, "draft", "2026-11-01", "2026-11-07")
	got, err := e.svc.GenerateNext(ctx, cid, prev2)
	if err != nil {
		t.Fatal(err)
	}
	if !got.AlreadyExisted || got.ID != manual || got.PreviousPlanID != nil || len(got.Tasks) != 0 {
		t.Fatalf("got = %+v, want the hand-made draft %d with AlreadyExisted", got, manual)
	}
	if d := e.drafts(sid2); d != 1 {
		t.Fatalf("drafts = %d, want 1", d)
	}
}

func TestGenerateNext_ConcurrentCallsCreateOneDraft(t *testing.T) {
	e := newEnv(t)
	e.setToday("2026-10-08")
	cid := e.counselor()
	sid := e.student(cid)
	prev := e.plan(sid, "completed", "2026-10-01", "2026-10-07")
	e.task(prev, sid, e.subject(sid, "X"))
	e.task(prev, sid, e.subject(sid, "Y"))

	const callers = 6
	var wg sync.WaitGroup
	results := make([]plans.NextPlan, callers)
	errs := make([]error, callers)
	start := make(chan struct{})
	for i := range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results[i], errs[i] = e.svc.GenerateNext(ctx, cid, prev)
		}()
	}
	close(start)
	wg.Wait()

	created := 0
	for i, err := range errs {
		if err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
		if !results[i].AlreadyExisted {
			created++
		}
		if results[i].ID != results[0].ID || len(results[i].Tasks) != 2 {
			t.Fatalf("call %d = %+v, want draft %d with 2 tasks", i, results[i], results[0].ID)
		}
	}
	if created != 1 {
		t.Fatalf("AlreadyExisted=false in %d results, want exactly 1", created)
	}
	if d := e.drafts(sid); d != 1 {
		t.Fatalf("drafts = %d, want 1", d)
	}
	if c := e.count(`SELECT count(*) FROM tasks WHERE plan_id = $1`, results[0].ID); c != 2 {
		t.Fatalf("draft tasks = %d, want 2", c)
	}
	e.assertLifecycleColumns()
}

// The losing path made deterministic: a draft inserted by an uncommitted transaction is invisible to the
// draft check, so GenerateNext's insert waits on uq_one_draft_plan, fails once the other side commits, and
// re-reads that draft.
func TestGenerateNext_LoserOfTheDraftRaceReturnsTheWinnersDraft(t *testing.T) {
	e := newEnv(t)
	e.setToday("2026-10-08")
	cid := e.counselor()
	sid := e.student(cid)
	prev := e.plan(sid, "completed", "2026-10-01", "2026-10-07")
	e.task(prev, sid, e.subject(sid, "X"))

	tx := e.beginTx()
	var winner int64
	if err := tx.QueryRow(ctx, `INSERT INTO study_plans (student_id, start_date, end_date, status)
	                            VALUES ($1, '2026-11-01', '2026-11-07', 'draft') RETURNING id`, sid).Scan(&winner); err != nil {
		t.Fatal(err)
	}

	type result struct {
		n   plans.NextPlan
		err error
	}
	done := make(chan result, 1)
	go func() {
		n, err := e.svc.GenerateNext(ctx, cid, prev)
		done <- result{n, err}
	}()
	e.waitForLockWaiter()
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	r := waitResult(t, done)
	if r.err != nil || !r.n.AlreadyExisted || r.n.ID != winner {
		t.Fatalf("got %+v, %v; want the winner's draft %d with AlreadyExisted", r.n, r.err, winner)
	}
	if d := e.drafts(sid); d != 1 {
		t.Fatalf("drafts = %d, want 1", d)
	}
}

// The source plan's subjects are taken FOR SHARE before the copy: a subject being archived concurrently is
// waited for, and its task is then not copied.
func TestGenerateNext_WaitsForAConcurrentSubjectArchive(t *testing.T) {
	e := newEnv(t)
	e.setToday("2026-10-08")
	cid := e.counselor()
	sid := e.student(cid)
	x, y := e.subject(sid, "X"), e.subject(sid, "Y")
	prev := e.plan(sid, "completed", "2026-10-01", "2026-10-07")
	e.task(prev, sid, x)
	e.task(prev, sid, y)

	tx := e.beginTx()
	if _, err := tx.Exec(ctx, `UPDATE subjects SET is_archived = true WHERE id = $1`, y); err != nil {
		t.Fatal(err)
	}
	type result struct {
		n   plans.NextPlan
		err error
	}
	done := make(chan result, 1)
	go func() {
		n, err := e.svc.GenerateNext(ctx, cid, prev)
		done <- result{n, err}
	}()
	e.waitForLockWaiter()
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	r := waitResult(t, done)
	if r.err != nil {
		t.Fatal(r.err)
	}
	if len(r.n.Tasks) != 1 || r.n.Tasks[0].SubjectID != x {
		t.Fatalf("tasks = %+v, want only subject X's task", r.n.Tasks)
	}
}

func TestGenerateNext_Refusals(t *testing.T) {
	e := newEnv(t)
	e.setToday("2026-10-08")
	cid := e.counselor()

	t.Run("source plan not completed", func(t *testing.T) {
		sid := e.student(cid)
		subj := e.subject(sid, "X")
		active := e.plan(sid, "active", "2026-10-01", "2026-10-14")
		draft := e.plan(sid, "draft", "2026-10-15", "2026-10-21")
		cancelled := e.plan(sid, "cancelled", "2026-09-01", "2026-09-07")
		for _, id := range []int64{active, draft, cancelled} {
			e.task(id, sid, subj)
		}
		for id, status := range map[int64]string{active: "active", draft: "draft", cancelled: "cancelled"} {
			_, err := e.svc.GenerateNext(ctx, cid, id)
			if !errors.Is(err, plans.ErrPlanNotCompleted) {
				t.Fatalf("%s: err = %v, want ErrPlanNotCompleted", status, err)
			}
			if got := conflictStatus(t, err); got != status {
				t.Errorf("%s: details.status = %v", status, got)
			}
		}
		if d := e.drafts(sid); d != 1 {
			t.Fatalf("drafts = %d, want only the existing one", d)
		}
	})

	t.Run("archived student", func(t *testing.T) {
		sid := e.student(cid)
		prev := e.plan(sid, "completed", "2026-10-01", "2026-10-07")
		e.task(prev, sid, e.subject(sid, "X"))
		e.exec(`UPDATE students SET is_archived = true WHERE id = $1`, sid)
		if _, err := e.svc.GenerateNext(ctx, cid, prev); !errors.Is(err, domain.ErrStudentArchived) {
			t.Fatalf("err = %v, want ErrStudentArchived", err)
		}
		if d := e.drafts(sid); d != 0 {
			t.Fatalf("drafts = %d, want 0", d)
		}
	})

	t.Run("archived student's non-completed plan is plan_not_completed first", func(t *testing.T) {
		sid := e.student(cid)
		active := e.activeWithTask(sid, "2026-10-01", "2026-10-14")
		e.exec(`UPDATE students SET is_archived = true WHERE id = $1`, sid)
		_, err := e.svc.GenerateNext(ctx, cid, active)
		if !errors.Is(err, plans.ErrPlanNotCompleted) {
			t.Fatalf("err = %v, want ErrPlanNotCompleted", err)
		}
		if got := conflictStatus(t, err); got != "active" {
			t.Errorf("details.status = %v", got)
		}
	})

	t.Run("not the latest plan", func(t *testing.T) {
		sid := e.student(cid)
		subj := e.subject(sid, "X")
		older := e.plan(sid, "completed", "2026-09-01", "2026-09-07")
		later := e.plan(sid, "completed", "2026-09-08", "2026-09-14")
		e.task(older, sid, subj)
		e.task(later, sid, subj)
		if _, err := e.svc.GenerateNext(ctx, cid, older); !errors.Is(err, plans.ErrPlanNotLatest) {
			t.Fatalf("later completed: err = %v, want ErrPlanNotLatest", err)
		}

		sid2 := e.student(cid)
		old2 := e.plan(sid2, "completed", "2026-09-01", "2026-09-07")
		e.task(old2, sid2, e.subject(sid2, "X"))
		e.activeWithTask(sid2, "2026-10-01", "2026-10-14")
		if _, err := e.svc.GenerateNext(ctx, cid, old2); !errors.Is(err, plans.ErrPlanNotLatest) {
			t.Fatalf("later active: err = %v, want ErrPlanNotLatest", err)
		}
		if d := e.drafts(sid) + e.drafts(sid2); d != 0 {
			t.Fatalf("drafts = %d, want 0", d)
		}
	})

	t.Run("an existing draft wins over not-latest", func(t *testing.T) {
		sid := e.student(cid)
		subj := e.subject(sid, "X")
		older := e.plan(sid, "completed", "2026-09-01", "2026-09-07")
		e.task(older, sid, subj)
		e.task(e.plan(sid, "completed", "2026-09-08", "2026-09-14"), sid, subj)
		draft := e.plan(sid, "draft", "2026-11-01", "2026-11-07")
		n, err := e.svc.GenerateNext(ctx, cid, older)
		if err != nil || !n.AlreadyExisted || n.ID != draft {
			t.Fatalf("got %+v, %v; want the existing draft %d", n, err, draft)
		}
	})

	t.Run("another counselor", func(t *testing.T) {
		sid := e.student(cid)
		prev := e.plan(sid, "completed", "2026-10-01", "2026-10-07")
		e.task(prev, sid, e.subject(sid, "X"))
		if _, err := e.svc.GenerateNext(ctx, e.counselor(), prev); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("err = %v, want ErrNotFound", err)
		}
		if _, err := e.svc.GenerateNext(ctx, cid, prev+100000); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("missing plan: err = %v, want ErrNotFound", err)
		}
		if d := e.drafts(sid); d != 0 {
			t.Fatalf("drafts = %d, want 0", d)
		}
	})
}
