package plans_test

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"konkoor/internal/domain"
	"konkoor/internal/plans"
	"konkoor/internal/reporting"
	"konkoor/internal/store"
)

// beginTx opens a raw transaction that the test holds open to stand for a concurrent writer.
func (e *env) beginTx() pgx.Tx {
	e.t.Helper()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { _ = tx.Rollback(ctx) })
	return tx
}

// inFlightReport runs the reporting lock sequence (student FOR SHARE -> active plan FOR SHARE -> report
// row) for date in tx and leaves the transaction open, like a student's report that has not committed yet.
func (e *env) inFlightReport(tx pgx.Tx, studentID int64, date string) {
	e.t.Helper()
	q := store.New(tx)
	if archived, err := q.LockStudentShare(ctx, studentID); err != nil || archived {
		e.t.Fatalf("lock student: %v, %v", archived, err)
	}
	plan, err := q.LockActivePlanShareForStudent(ctx, studentID)
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := q.UpsertDailyReport(ctx, store.UpsertDailyReportParams{
		PlanID: plan.ID, StudentID: studentID, ReportDate: domain.PgDate(day(date)),
		Earliest: domain.PgDate(plan.StartDate.Time), Today: domain.PgDate(day(date)),
	}); err != nil {
		e.t.Fatal(err)
	}
}

func waitResult[T any](t *testing.T, done <-chan T) T {
	t.Helper()
	select {
	case v := <-done:
		return v
	case <-time.After(5 * time.Second):
		t.Fatal("still blocked after the lock holder committed")
		var zero T
		return zero
	}
}

type completeResult struct {
	c   plans.Completion
	err error
}

// A report in flight holds the plan FOR SHARE: Complete (FOR UPDATE) waits for it and then counts it.
func TestComplete_WaitsForAnInFlightReportAndCountsIt(t *testing.T) {
	e := newEnv(t)
	e.setToday("2026-10-08")
	cid := e.counselor()
	sid := e.student(cid)
	pid := e.activeWithTask(sid, "2026-10-01", "2026-10-14")
	e.report(pid, sid, "2026-10-01")

	tx := e.beginTx()
	e.inFlightReport(tx, sid, "2026-10-08")

	done := make(chan completeResult, 1)
	go func() {
		c, err := e.svc.Complete(ctx, cid, pid)
		done <- completeResult{c, err}
	}()
	e.waitForLockWaiter()
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	r := waitResult(t, done)
	if r.err != nil {
		t.Fatal(r.err)
	}
	if r.c.Analysis.ReportedDays != 2 || r.c.Plan.EndDate != "2026-10-08" {
		t.Fatalf("completion = %+v, want the 10-08 report counted (2 days) inside 10-01..10-08", r.c)
	}
	if n := e.count(`SELECT reported_days FROM plan_analyses WHERE plan_id = $1`, pid); n != 2 {
		t.Fatalf("stored reported_days = %d, want 2", n)
	}
}

// A completion in flight holds the plan FOR UPDATE: the report waits and then finds no active plan.
func TestComplete_AReportWaitingBehindCompleteGetsPlanNotActive(t *testing.T) {
	e := newEnv(t)
	e.setToday("2026-10-08")
	cid := e.counselor()
	sid := e.student(cid)
	pid := e.plan(sid, "active", "2026-10-01", "2026-10-14")
	task := e.task(pid, sid, e.subject(sid, "Math"))

	tx := e.beginTx()
	if _, err := tx.Exec(ctx, `SELECT id FROM study_plans WHERE id = $1 FOR UPDATE`, pid); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE study_plans SET status = 'completed', completed_at = now() WHERE id = $1`, pid); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := e.reportingSvc().Upsert(ctx, sid, "2026-10-08", reporting.UpsertInput{
			Entries: []reporting.EntryInput{{TaskID: task, Correct: ptr(1), Wrong: ptr(0), Blank: ptr(0), Minutes: ptr(0)}},
		})
		done <- err
	}()
	e.waitForLockWaiter()
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := waitResult(t, done); !errors.Is(err, reporting.ErrPlanNotActive) {
		t.Fatalf("err = %v, want reporting.ErrPlanNotActive", err)
	}
	if n := e.count(`SELECT count(*) FROM daily_reports`); n != 0 {
		t.Fatalf("daily_reports rows = %d, want 0", n)
	}
}

// A double-clicked complete: the plan lock serialises the two, the loser sees a completed plan, and
// exactly one analysis is stored.
func TestComplete_ConcurrentCompletesWriteOneAnalysis(t *testing.T) {
	e := newEnv(t)
	e.setToday("2026-10-08")
	cid := e.counselor()
	sid := e.student(cid)
	pid := e.activeWithTask(sid, "2026-10-01", "2026-10-14")

	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = e.svc.Complete(ctx, cid, pid)
		}()
	}
	wg.Wait()
	ok, refused := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, plans.ErrPlanNotCompletable):
			refused++
			if got := conflictStatus(t, err); got != "completed" {
				t.Errorf("details.status = %v, want completed", got)
			}
		default:
			t.Errorf("unexpected error: %v", err)
		}
	}
	if ok != 1 || refused != 1 {
		t.Fatalf("successes=%d refused=%d, want 1 and 1", ok, refused)
	}
	if np, ns := e.analysisRows(pid); np != 1 || ns != 1 {
		t.Fatalf("analyses = %d/%d, want 1/1", np, ns)
	}
	e.assertLifecycleColumns()
}

// Approve(replace_active) takes the old plan FOR UPDATE after the draft, so it waits for an in-flight
// report on the old plan and counts it; the report lies inside the truncated range.
func TestApprove_ReplaceWaitsForAnInFlightReportOnTheOldPlan(t *testing.T) {
	e := newEnv(t)
	e.setToday("2026-10-08")
	cid := e.counselor()
	sid := e.student(cid)
	old := e.activeWithTask(sid, "2026-10-01", "2026-10-31")
	draft := e.draftWithTask(sid, "2026-10-09", "2026-10-20")

	tx := e.beginTx()
	e.inFlightReport(tx, sid, "2026-10-08")

	type approveResult struct {
		p   plans.Plan
		err error
	}
	done := make(chan approveResult, 1)
	go func() {
		p, err := e.svc.Approve(ctx, cid, draft, true)
		done <- approveResult{p, err}
	}()
	e.waitForLockWaiter()
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	r := waitResult(t, done)
	if r.err != nil || r.p.Status != plans.StatusActive {
		t.Fatalf("approve(replace) = %+v, %v", r.p, r.err)
	}
	if end, planned := e.dates(old); end != "2026-10-08" || planned != "2026-10-31" {
		t.Fatalf("old plan end=%s planned=%s", end, planned)
	}
	if n := e.count(`SELECT reported_days FROM plan_analyses WHERE plan_id = $1`, old); n != 1 {
		t.Fatalf("stored reported_days = %d, want 1 (the in-flight 10-08 report)", n)
	}
	if n := e.count(`SELECT count(*) FROM daily_reports WHERE plan_id = $1 AND report_date = '2026-10-08'`, old); n != 1 {
		t.Fatal("the in-flight report must survive")
	}
	e.assertLifecycleColumns()
}
