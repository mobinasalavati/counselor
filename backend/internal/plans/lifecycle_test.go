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
	old := e.activeWithTask(sid, "2026-10-01", "2026-10-14")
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

// replace_active closes the old plan through the completion routine at min(today, draft start - 1): an
// overlapping draft no longer fails, the old plan keeps its original end in planned_end_date and gets its
// analysis, all in the approval's transaction.
func TestApprove_ReplaceClosesTheOldPlanAtTheDayBeforeTheDraft(t *testing.T) {
	e := newEnv(t)
	e.setToday("2026-10-08")
	cid := e.counselor()
	sid := e.student(cid)
	old := e.activeWithTask(sid, "2026-10-01", "2026-10-31")
	draft := e.draftWithTask(sid, "2026-10-09", "2026-10-20") // overlaps the plan it replaces

	p, err := e.svc.Approve(ctx, cid, draft, true)
	if err != nil || p.ID != draft || p.Status != plans.StatusActive || p.PlannedEndDate != nil {
		t.Fatalf("approve(replace) = %+v, %v", p, err)
	}
	if e.status(old) != "completed" {
		t.Fatalf("old plan is %s, want completed", e.status(old))
	}
	if end, planned := e.dates(old); end != "2026-10-08" || planned != "2026-10-31" {
		t.Fatalf("old plan end=%s planned=%s, want 2026-10-08 and 2026-10-31", end, planned)
	}
	if np, ns := e.analysisRows(old); np != 1 || ns != 1 {
		t.Fatalf("old plan analyses = %d/%d, want 1/1", np, ns)
	}
	if np, _ := e.analysisRows(draft); np != 0 {
		t.Fatal("the activated draft must not have an analysis")
	}
	e.assertLifecycleColumns()
}

func TestApprove_ReplaceWithAFutureDraftClosesAtToday(t *testing.T) {
	e := newEnv(t)
	e.setToday("2026-10-08")
	cid := e.counselor()
	sid := e.student(cid)
	old := e.activeWithTask(sid, "2026-10-01", "2026-10-31")
	draft := e.draftWithTask(sid, "2026-10-15", "2026-10-20")

	if _, err := e.svc.Approve(ctx, cid, draft, true); err != nil {
		t.Fatal(err)
	}
	// min(today 10-08, day before the draft 10-14)
	if end, planned := e.dates(old); end != "2026-10-08" || planned != "2026-10-31" {
		t.Fatalf("old plan end=%s planned=%s, want 2026-10-08 and 2026-10-31", end, planned)
	}
	if e.status(old) != "completed" || e.status(draft) != "active" {
		t.Fatalf("old=%s draft=%s", e.status(old), e.status(draft))
	}
	e.assertLifecycleColumns()
}

func TestApprove_ReplaceAfterTheOldPlanEndedLeavesPlannedEndNull(t *testing.T) {
	e := newEnv(t)
	e.setToday("2026-10-08")
	cid := e.counselor()
	sid := e.student(cid)
	old := e.activeWithTask(sid, "2026-09-20", "2026-10-05") // past its end, still active
	draft := e.draftWithTask(sid, "2026-10-09", "2026-10-20")

	if _, err := e.svc.Approve(ctx, cid, draft, true); err != nil {
		t.Fatal(err)
	}
	if end, planned := e.dates(old); end != "2026-10-05" || planned != "" {
		t.Fatalf("old plan end=%s planned=%q, want 2026-10-05 and NULL", end, planned)
	}
	if np, _ := e.analysisRows(old); np != 1 {
		t.Fatalf("old plan analyses = %d, want 1", np)
	}
	e.assertLifecycleColumns()
}

func TestApprove_ReplaceRefusedWhenOldReportsFallAfterTheCutoff(t *testing.T) {
	e := newEnv(t)
	e.setToday("2026-10-08")
	cid := e.counselor()
	sid := e.student(cid)
	old := e.activeWithTask(sid, "2026-10-01", "2026-10-31")
	e.report(old, sid, "2026-10-06")
	draft := e.draftWithTask(sid, "2026-10-05", "2026-10-20") // cutoff 10-04, before the 10-06 report

	if _, err := e.svc.Approve(ctx, cid, draft, true); !errors.Is(err, plans.ErrReportsOutsideRange) {
		t.Fatalf("err = %v, want ErrReportsOutsideRange", err)
	}
	if e.status(old) != "active" || e.status(draft) != "draft" {
		t.Fatalf("a refused replacement must change nothing: old=%s draft=%s", e.status(old), e.status(draft))
	}
	if end, planned := e.dates(old); end != "2026-10-31" || planned != "" {
		t.Fatalf("old plan end=%s planned=%q", end, planned)
	}
	if np, ns := e.analysisRows(old); np != 0 || ns != 0 {
		t.Fatalf("analyses = %d/%d, want none", np, ns)
	}
	e.assertLifecycleColumns()
}

func TestApprove_ReplaceRefusedWhenTheDraftStartsBeforeTheOldPlan(t *testing.T) {
	e := newEnv(t)
	e.setToday("2026-10-08")
	cid := e.counselor()
	for _, draftStart := range []string{"2026-10-01", "2026-09-20"} { // on and before the old start
		sid := e.student(cid)
		old := e.activeWithTask(sid, "2026-10-01", "2026-10-31")
		draft := e.draftWithTask(sid, draftStart, "2026-10-20")

		if _, err := e.svc.Approve(ctx, cid, draft, true); !errors.Is(err, plans.ErrPlanOverlap) {
			t.Fatalf("draft from %s: err = %v, want ErrPlanOverlap", draftStart, err)
		}
		if e.status(old) != "active" || e.status(draft) != "draft" {
			t.Fatalf("draft from %s: old=%s draft=%s, want unchanged", draftStart, e.status(old), e.status(draft))
		}
		if end, planned := e.dates(old); end != "2026-10-31" || planned != "" {
			t.Fatalf("draft from %s: old plan end=%s planned=%q", draftStart, end, planned)
		}
		if np, _ := e.analysisRows(old); np != 0 {
			t.Fatalf("draft from %s: an analysis was stored", draftStart)
		}
	}
	e.assertLifecycleColumns()
}

// An old plan that has not started yet (today < its start_date) never ran, so it is closed at the day
// before the draft, not at today: a later, disjoint draft replaces it as before Phase 6.
func TestApprove_ReplaceANotYetStartedPlanWithALaterDraftKeepsItsRange(t *testing.T) {
	e := newEnv(t)
	e.setToday("2026-10-08")
	cid := e.counselor()
	sid := e.student(cid)
	old := e.activeWithTask(sid, "2026-10-10", "2026-10-20")
	draft := e.draftWithTask(sid, "2026-10-21", "2026-10-30")

	if p, err := e.svc.Approve(ctx, cid, draft, true); err != nil || p.Status != plans.StatusActive {
		t.Fatalf("approve(replace) = %+v, %v", p, err)
	}
	if e.status(old) != "completed" {
		t.Fatalf("old plan is %s, want completed", e.status(old))
	}
	if end, planned := e.dates(old); end != "2026-10-20" || planned != "" {
		t.Fatalf("old plan end=%s planned=%q, want 2026-10-20 and NULL", end, planned)
	}
	if np, _ := e.analysisRows(old); np != 1 {
		t.Fatalf("old plan analyses = %d, want 1", np)
	}
	var days, reported int
	if err := e.pool.QueryRow(ctx, `SELECT plan_days, reported_days FROM plan_analyses WHERE plan_id = $1`, old).
		Scan(&days, &reported); err != nil {
		t.Fatal(err)
	}
	if days != 11 || reported != 0 {
		t.Fatalf("plan_days=%d reported_days=%d, want 11 and 0", days, reported)
	}
	e.assertLifecycleColumns()
}

func TestApprove_ReplaceANotYetStartedPlanWithAnOverlappingDraftClosesAtTheDayBefore(t *testing.T) {
	e := newEnv(t)
	e.setToday("2026-10-08")
	cid := e.counselor()
	sid := e.student(cid)
	old := e.activeWithTask(sid, "2026-10-10", "2026-10-20")
	draft := e.draftWithTask(sid, "2026-10-15", "2026-10-30")

	if _, err := e.svc.Approve(ctx, cid, draft, true); err != nil {
		t.Fatal(err)
	}
	if end, planned := e.dates(old); end != "2026-10-14" || planned != "2026-10-20" {
		t.Fatalf("old plan end=%s planned=%s, want 2026-10-14 and 2026-10-20", end, planned)
	}
	if n := e.count(`SELECT plan_days FROM plan_analyses WHERE plan_id = $1`, old); n != 5 {
		t.Fatalf("plan_days = %d, want 5", n)
	}
	if e.status(old) != "completed" || e.status(draft) != "active" {
		t.Fatalf("old=%s draft=%s", e.status(old), e.status(draft))
	}
	e.assertLifecycleColumns()
}

func TestApprove_ReplaceANotYetStartedPlanRefusedWhenTheDraftStartsOnItsFirstDay(t *testing.T) {
	e := newEnv(t)
	e.setToday("2026-10-08")
	cid := e.counselor()
	for _, draftStart := range []string{"2026-10-10", "2026-10-09"} { // on and before the old start, not before today
		sid := e.student(cid)
		old := e.activeWithTask(sid, "2026-10-10", "2026-10-20")
		draft := e.draftWithTask(sid, draftStart, "2026-10-30")

		if _, err := e.svc.Approve(ctx, cid, draft, true); !errors.Is(err, plans.ErrPlanOverlap) {
			t.Fatalf("draft from %s: err = %v, want ErrPlanOverlap", draftStart, err)
		}
		if e.status(old) != "active" || e.status(draft) != "draft" {
			t.Fatalf("draft from %s: old=%s draft=%s, want unchanged", draftStart, e.status(old), e.status(draft))
		}
		if end, planned := e.dates(old); end != "2026-10-20" || planned != "" {
			t.Fatalf("draft from %s: old plan end=%s planned=%q", draftStart, end, planned)
		}
		if np, _ := e.analysisRows(old); np != 0 {
			t.Fatalf("draft from %s: an analysis was stored", draftStart)
		}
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

func TestApprove_ReplaceWithoutActivePlanJustActivates(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	done := e.plan(sid, "completed", "2026-09-01", "2026-09-14")
	draft := e.draftWithTask(sid, "2026-10-10", "2026-10-23")

	p, err := e.svc.Approve(ctx, cid, draft, true)
	if err != nil || p.Status != plans.StatusActive || p.ActivatedAt == nil {
		t.Fatalf("approve(replace) without an active plan = %+v, %v", p, err)
	}
	if e.count(`SELECT count(*) FROM plan_analyses`) != 0 {
		t.Fatal("nothing was completed, so no analysis may be stored")
	}
	if end, planned := e.dates(done); end != "2026-09-14" || planned != "" {
		t.Fatalf("an earlier completed plan was touched: end=%s planned=%q", end, planned)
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

// Product decision (Phase 4 review): a draft of an archived student cannot be approved, with or without
// replace_active. The check sits after the not-a-draft check and before the empty-plan check.
func TestApprove_ArchivedStudentIsRefused(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()

	// Plain approve.
	sid := e.student(cid)
	draft := e.draftWithTask(sid, "2026-10-10", "2026-10-23")
	e.exec(`UPDATE students SET is_archived = true WHERE id = $1`, sid)
	if _, err := e.svc.Approve(ctx, cid, draft, false); !errors.Is(err, domain.ErrStudentArchived) {
		t.Fatalf("err = %v, want ErrStudentArchived", err)
	}
	if e.status(draft) != "draft" {
		t.Errorf("a refused approval must leave the draft a draft, is %s", e.status(draft))
	}
	e.assertLifecycleColumns()

	// replace_active does not get around it: the active plan is not completed, the draft is not activated.
	sid2 := e.student(cid)
	old := e.plan(sid2, "active", "2026-10-01", "2026-10-14")
	draft2 := e.draftWithTask(sid2, "2026-10-15", "2026-10-28")
	e.exec(`UPDATE students SET is_archived = true WHERE id = $1`, sid2)
	if _, err := e.svc.Approve(ctx, cid, draft2, true); !errors.Is(err, domain.ErrStudentArchived) {
		t.Fatalf("replace_active: err = %v, want ErrStudentArchived", err)
	}
	if e.status(old) != "active" || e.status(draft2) != "draft" {
		t.Errorf("a refused replacing approval must change nothing: old=%s draft=%s", e.status(old), e.status(draft2))
	}
	e.assertLifecycleColumns()

	// Precedence: not-a-draft wins over archived ...
	sid3 := e.student(cid)
	completed := e.plan(sid3, "completed", "2026-01-01", "2026-01-14")
	e.exec(`UPDATE students SET is_archived = true WHERE id = $1`, sid3)
	_, err := e.svc.Approve(ctx, cid, completed, false)
	if !errors.Is(err, plans.ErrPlanNotDraft) {
		t.Fatalf("completed plan of an archived student: err = %v, want ErrPlanNotDraft", err)
	}
	if got := conflictStatus(t, err); got != "completed" {
		t.Errorf("details.status = %v, want completed", got)
	}
	// ... and archived wins over an empty draft.
	sid4 := e.student(cid)
	empty := e.plan(sid4, "draft", "2026-10-10", "2026-10-23")
	e.exec(`UPDATE students SET is_archived = true WHERE id = $1`, sid4)
	if _, err := e.svc.Approve(ctx, cid, empty, false); !errors.Is(err, domain.ErrStudentArchived) {
		t.Errorf("empty draft of an archived student: err = %v, want ErrStudentArchived (not ErrPlanEmpty)", err)
	}

	// Another counselor learns nothing about the archived flag.
	if _, err := e.svc.Approve(ctx, e.counselor(), draft, false); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("foreign counselor: err = %v, want ErrNotFound", err)
	}
	e.assertLifecycleColumns()
}

func TestCancelAndDelete_StillWorkForArchivedStudents(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	draftToCancel := e.draftWithTask(sid, "2026-10-10", "2026-10-23")
	active := e.plan(sid, "active", "2026-09-01", "2026-09-14")
	sid2 := e.student(cid)
	draftToDelete := e.draftWithTask(sid2, "2026-10-10", "2026-10-23")
	e.exec(`UPDATE students SET is_archived = true WHERE id IN ($1, $2)`, sid, sid2)

	if p, err := e.svc.Cancel(ctx, cid, draftToCancel); err != nil || p.Status != plans.StatusCancelled {
		t.Fatalf("cancel draft = %+v, %v", p, err)
	}
	if p, err := e.svc.Cancel(ctx, cid, active); err != nil || p.Status != plans.StatusCancelled {
		t.Fatalf("cancel active = %+v, %v", p, err)
	}
	if err := e.svc.Delete(ctx, cid, draftToDelete); err != nil {
		t.Fatalf("delete draft: %v", err)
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
