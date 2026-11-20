package plans_test

import (
	"errors"
	"sync"
	"testing"

	"konkoor/internal/domain"
	"konkoor/internal/plans"
)

// draftWithTask is a draft plan that may be approved (it has one task).
func (e *env) draftWithTask(studentID int64, start, end string) int64 {
	id := e.plan(studentID, "draft", start, end)
	e.task(id, studentID, e.subject(studentID, "S"+start+end))
	return id
}

func TestApprove_ActivatesADraftAndStampsActivatedAt(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	draft := e.draftWithTask(sid, "2026-10-10", "2026-10-23")

	p, err := e.svc.Approve(ctx, cid, draft, false)
	if err != nil {
		t.Fatal(err)
	}
	if p.Status != plans.StatusActive || p.ActivatedAt == nil || p.CompletedAt != nil {
		t.Fatalf("plan = %+v", p)
	}
	e.assertLifecycleColumns()
}

func TestApprove_RefusesNonDraftEmptyAndForeignPlans(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	for _, status := range []string{"active", "completed", "cancelled"} {
		id := e.plan(e.student(cid), status, "2026-01-01", "2026-01-14")
		if _, err := e.svc.Approve(ctx, cid, id, false); !errors.Is(err, plans.ErrPlanNotDraft) {
			t.Errorf("%s: err = %v, want ErrPlanNotDraft", status, err)
		}
	}
	empty := e.plan(e.student(cid), "draft", "2026-10-10", "2026-10-23")
	if _, err := e.svc.Approve(ctx, cid, empty, false); !errors.Is(err, plans.ErrPlanEmpty) {
		t.Errorf("empty plan: err = %v, want ErrPlanEmpty", err)
	}
	if e.status(empty) != "draft" {
		t.Error("a refused approval must not change the plan")
	}
	mine := e.draftWithTask(e.student(cid), "2026-10-10", "2026-10-23")
	if _, err := e.svc.Approve(ctx, e.counselor(), mine, false); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("another counselor: err = %v, want ErrNotFound", err)
	}
	if _, err := e.svc.Approve(ctx, cid, 999999, false); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("missing plan: err = %v", err)
	}
	e.assertLifecycleColumns()
}

func TestApprove_ConflictsWithExistingActivePlanUnlessReplacing(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	old := e.plan(sid, "active", "2026-10-01", "2026-10-14")
	draft := e.draftWithTask(sid, "2026-10-15", "2026-10-28")

	if _, err := e.svc.Approve(ctx, cid, draft, false); !errors.Is(err, plans.ErrActivePlanExists) {
		t.Fatalf("err = %v, want ErrActivePlanExists (23505 uq_one_active_plan)", err)
	}
	if e.status(old) != "active" || e.status(draft) != "draft" {
		t.Fatal("a refused approval must change nothing")
	}

	p, err := e.svc.Approve(ctx, cid, draft, true)
	if err != nil || p.Status != plans.StatusActive {
		t.Fatalf("replacing approval = %+v, %v", p, err)
	}
	if e.status(old) != "completed" {
		t.Errorf("the old plan must be completed, is %s", e.status(old))
	}
	e.assertLifecycleColumns() // completed_at was stamped on the old plan, activated_at on the new one
}

func TestApprove_ReplaceIsAtomicWhenTheNewRangeOverlaps(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	old := e.plan(sid, "active", "2026-10-01", "2026-10-14")
	draft := e.draftWithTask(sid, "2026-10-10", "2026-10-28") // overlaps the plan it would replace

	_, err := e.svc.Approve(ctx, cid, draft, true)
	if !errors.Is(err, plans.ErrPlanOverlap) {
		t.Fatalf("err = %v, want ErrPlanOverlap (23P01 no_plan_overlap)", err)
	}
	if e.status(old) != "active" || e.status(draft) != "draft" {
		t.Fatalf("the failed activation must roll the completion back: old=%s draft=%s", e.status(old), e.status(draft))
	}
	e.assertLifecycleColumns()
}

// conflictStatus returns the "status" detail attached to a lifecycle conflict.
func conflictStatus(t *testing.T, err error) any {
	t.Helper()
	var ce *domain.ConflictError
	if !errors.As(err, &ce) {
		t.Fatalf("err = %v, want a *domain.ConflictError", err)
	}
	return ce.Details["status"]
}

func TestApprove_NotDraftConflictReportsTheCurrentStatus(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	for _, status := range []string{"active", "completed", "cancelled"} {
		id := e.plan(e.student(cid), status, "2026-01-01", "2026-01-14")
		_, err := e.svc.Approve(ctx, cid, id, false)
		if !errors.Is(err, plans.ErrPlanNotDraft) {
			t.Fatalf("%s: err = %v, want ErrPlanNotDraft", status, err)
		}
		if got := conflictStatus(t, err); got != status {
			t.Errorf("%s: details.status = %v", status, got)
		}
	}
}

// Precedence follows PostgreSQL's index check order, not the service: with an active plan whose range
// overlaps the draft, the unique index uq_one_active_plan fires before the no_plan_overlap exclusion
// constraint, so the counselor hears "active_plan_exists", not "plan_overlap".
func TestApprove_ActivePlanExistsWinsOverOverlapWhenNotReplacing(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	old := e.plan(sid, "active", "2026-10-01", "2026-10-14")
	draft := e.draftWithTask(sid, "2026-10-10", "2026-10-28") // overlaps the active plan

	if _, err := e.svc.Approve(ctx, cid, draft, false); !errors.Is(err, plans.ErrActivePlanExists) {
		t.Fatalf("err = %v, want ErrActivePlanExists", err)
	}
	if e.status(old) != "active" || e.status(draft) != "draft" {
		t.Fatalf("a refused approval must change nothing: old=%s draft=%s", e.status(old), e.status(draft))
	}
}

func TestApprove_ReplaceActiveWithoutAnActivePlanIsAPlainApprove(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	draft := e.draftWithTask(e.student(cid), "2026-10-10", "2026-10-23")

	p, err := e.svc.Approve(ctx, cid, draft, true)
	if err != nil || p.Status != plans.StatusActive || p.ActivatedAt == nil {
		t.Fatalf("approve(replace) without an active plan = %+v, %v", p, err)
	}
	e.assertLifecycleColumns()
}

func TestApprove_ReplaceActiveByAForeignCounselorIsNotFoundAndTouchesNothing(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	old := e.plan(sid, "active", "2026-10-01", "2026-10-14")
	draft := e.draftWithTask(sid, "2026-10-15", "2026-10-28")

	if _, err := e.svc.Approve(ctx, e.counselor(), draft, true); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	if e.status(old) != "active" || e.status(draft) != "draft" {
		t.Fatalf("the owner's plans must be untouched: old=%s draft=%s", e.status(old), e.status(draft))
	}
	e.assertLifecycleColumns()
}

func TestApprove_OverlapWithACompletedPlanIsAConflict(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	e.plan(sid, "completed", "2026-10-01", "2026-10-14")
	draft := e.draftWithTask(sid, "2026-10-14", "2026-10-28") // shares the inclusive end day

	if _, err := e.svc.Approve(ctx, cid, draft, false); !errors.Is(err, plans.ErrPlanOverlap) {
		t.Fatalf("err = %v, want ErrPlanOverlap", err)
	}
	// A draft or cancelled plan never blocks (spec §5-1): same dates are fine for another student's draft.
	other := e.draftWithTask(e.student(cid), "2026-10-14", "2026-10-28")
	if _, err := e.svc.Approve(ctx, cid, other, false); err != nil {
		t.Fatalf("a different student is unaffected: %v", err)
	}
}

func TestApprove_ConcurrentApprovalsOfTheSameDraftActivateItOnce(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	draft := e.draftWithTask(e.student(cid), "2026-10-10", "2026-10-23")

	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = e.svc.Approve(ctx, cid, draft, false)
		}()
	}
	wg.Wait()
	ok, notDraft := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, plans.ErrPlanNotDraft):
			notDraft++
		default:
			t.Errorf("unexpected error: %v", err)
		}
	}
	if ok != 1 || notDraft != 3 {
		t.Fatalf("successes=%d notDraft=%d, want 1 and 3", ok, notDraft)
	}
	e.assertLifecycleColumns()
}

// OPEN PRODUCT DECISION (pinned, not decided): the spec forbids NEW subjects and NEW plans for an archived
// student, but says nothing about moving an EXISTING draft forward. Approve does not look at
// students.is_archived, so a draft that predates the archiving can still be approved (and an active plan of an
// archived student can still be replaced). If the product decides otherwise, this test is the one to change.
func TestApprove_AnExistingDraftOfAnArchivedStudentCanStillBeApproved(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	draft := e.draftWithTask(sid, "2026-10-10", "2026-10-23")
	e.exec(`UPDATE students SET is_archived = true WHERE id = $1`, sid)

	p, err := e.svc.Approve(ctx, cid, draft, false)
	if err != nil || p.Status != plans.StatusActive {
		t.Fatalf("approve for an archived student = %+v, %v (current behavior: allowed)", p, err)
	}
	e.assertLifecycleColumns()
}

func TestCancel_DraftAndActivePlansOnly(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)

	draft := e.plan(sid, "draft", "2026-10-10", "2026-10-23")
	p, err := e.svc.Cancel(ctx, cid, draft)
	if err != nil || p.Status != plans.StatusCancelled || p.ActivatedAt != nil || p.CompletedAt != nil {
		t.Fatalf("cancel draft = %+v, %v", p, err)
	}
	active := e.plan(sid, "active", "2026-10-01", "2026-10-14")
	p, err = e.svc.Cancel(ctx, cid, active)
	if err != nil || p.Status != plans.StatusCancelled || p.ActivatedAt == nil || p.CompletedAt != nil {
		t.Fatalf("cancel active = %+v, %v (activated_at stays, completed_at stays empty)", p, err)
	}
	e.assertLifecycleColumns()

	for _, status := range []string{"completed", "cancelled"} {
		id := e.plan(e.student(cid), status, "2026-01-01", "2026-01-14")
		if _, err := e.svc.Cancel(ctx, cid, id); !errors.Is(err, plans.ErrPlanNotCancellable) {
			t.Errorf("%s: err = %v, want ErrPlanNotCancellable", status, err)
		} else if got := conflictStatus(t, err); got != status {
			t.Errorf("%s: details.status = %v", status, got)
		}
	}
	if _, err := e.svc.Cancel(ctx, e.counselor(), e.plan(e.student(cid), "draft", "2026-02-01", "2026-02-14")); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("another counselor: err = %v, want ErrNotFound", err)
	}
}

func TestCancel_FreesTheActiveSlotAndKeepsReferencedPlans(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	active := e.plan(sid, "active", "2026-10-01", "2026-10-14")
	draft := e.draftWithTask(sid, "2026-10-15", "2026-10-28")
	if _, err := e.svc.Approve(ctx, cid, draft, false); !errors.Is(err, plans.ErrActivePlanExists) {
		t.Fatal("precondition: the active plan blocks the approval")
	}
	if _, err := e.svc.Cancel(ctx, cid, active); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Approve(ctx, cid, draft, false); err != nil {
		t.Fatalf("after cancelling the active plan the draft can be approved: %v", err)
	}
	e.assertLifecycleColumns()
}

func TestDelete_DraftOnlyAndCascadesTasks(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	draft := e.draftWithTask(sid, "2026-10-10", "2026-10-23")

	if err := e.svc.Delete(ctx, e.counselor(), draft); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another counselor: err = %v, want ErrNotFound", err)
	}
	if err := e.svc.Delete(ctx, cid, draft); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT count(*) FROM study_plans WHERE id = $1`, draft) + e.count(`SELECT count(*) FROM tasks WHERE plan_id = $1`, draft); n != 0 {
		t.Fatalf("plan and tasks must be gone, %d rows remain", n)
	}
	if err := e.svc.Delete(ctx, cid, draft); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("second delete: err = %v, want ErrNotFound", err)
	}
	for _, status := range []string{"active", "completed", "cancelled"} {
		id := e.plan(e.student(cid), status, "2026-01-01", "2026-01-14")
		if err := e.svc.Delete(ctx, cid, id); !errors.Is(err, plans.ErrPlanNotDraft) {
			t.Errorf("%s: err = %v, want ErrPlanNotDraft", status, err)
		}
		if e.status(id) != status {
			t.Errorf("a refused delete must keep the %s plan", status)
		}
	}
}

// A plan that another plan points at through previous_plan_id cannot be deleted (23503); the counselor
// cancels it instead. (Phase 9's generate-next only points at completed plans; this simulates a chain.)
func TestDelete_ReferencedPlanIsAConflictAndCancelStillWorks(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	draft := e.plan(sid, "draft", "2026-10-10", "2026-10-23")
	e.exec(`INSERT INTO study_plans (student_id, start_date, end_date, status, previous_plan_id)
	        VALUES ($1, $2, $3, 'cancelled', $4)`, sid, day("2026-11-01"), day("2026-11-14"), draft)

	if err := e.svc.Delete(ctx, cid, draft); !errors.Is(err, plans.ErrPlanReferenced) {
		t.Fatalf("err = %v, want ErrPlanReferenced (23503)", err)
	}
	if e.status(draft) != "draft" {
		t.Fatal("the plan must survive the refused delete")
	}
	if _, err := e.svc.Cancel(ctx, cid, draft); err != nil {
		t.Fatalf("cancel is the supported way out: %v", err)
	}
	e.assertLifecycleColumns()
}
