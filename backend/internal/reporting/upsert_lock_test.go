package reporting_test

import (
	"errors"
	"fmt"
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

func txExec(t *testing.T, tx pgx.Tx, sql string, args ...any) {
	t.Helper()
	if _, err := tx.Exec(ctx, sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

// upsertAsync runs Upsert in a goroutine; the result arrives on the returned channel.
func (e *env) upsertAsync(studentID int64, date string, in reporting.UpsertInput) <-chan error {
	done := make(chan error, 1)
	go func() {
		_, err := e.svc.Upsert(ctx, studentID, date, in)
		done <- err
	}()
	return done
}

func waitResult(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("still blocked after the lock holder committed")
		return nil
	}
}

// A counselor's date edit holds the plan FOR UPDATE: the report waits for it and then checks the date
// against the new range, because the plan lock is taken before the range comparison.
func TestUpsert_WaitsForPlanDateChangeAndSeesTheNewRange(t *testing.T) {
	e := newEnv(t)
	f := e.activePlanWithTasks()

	tx := e.beginTx()
	txExec(t, tx, `SELECT id FROM study_plans WHERE id = $1 FOR UPDATE`, f.planID)
	txExec(t, tx, `UPDATE study_plans SET end_date = '2026-10-06' WHERE id = $1`, f.planID)

	done := e.upsertAsync(f.sid, "2026-10-07", reporting.UpsertInput{Entries: []reporting.EntryInput{studyEntry(f.studyID, 1)}})
	e.waitForLockWaiter()
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	wantFields(t, waitResult(t, done), map[string]string{"date": "outside_plan_range"})
	if n := e.count(`SELECT count(*) FROM daily_reports`); n != 0 {
		t.Fatalf("daily_reports rows = %d, want 0", n)
	}
}

// A plan cancelled while the report waits for its lock stops matching the active-plan lookup.
func TestUpsert_WaitsForCancelAndReportsPlanNotActive(t *testing.T) {
	e := newEnv(t)
	f := e.activePlanWithTasks()

	tx := e.beginTx()
	txExec(t, tx, `SELECT id FROM study_plans WHERE id = $1 FOR UPDATE`, f.planID)
	txExec(t, tx, `UPDATE study_plans SET status = 'cancelled' WHERE id = $1`, f.planID)

	done := e.upsertAsync(f.sid, "2026-10-07", reporting.UpsertInput{Entries: []reporting.EntryInput{studyEntry(f.studyID, 1)}})
	e.waitForLockWaiter()
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := waitResult(t, done); !errors.Is(err, reporting.ErrPlanNotActive) {
		t.Fatalf("err = %v, want ErrPlanNotActive", err)
	}
	if n := e.count(`SELECT count(*) FROM daily_reports`); n != 0 {
		t.Fatalf("daily_reports rows = %d, want 0", n)
	}
}

// The other direction: an in-flight report holds the plan FOR SHARE, so the counselor's date change
// (FOR UPDATE) waits for it and then its reports-outside-range guard sees the committed report.
func TestUpsert_BlocksACounselorDateChangeUntilItCommits(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math")
	pid := e.plan(sid, "active", "2026-10-01", "2026-10-31")
	e.studyTask(pid, sid, subj)

	tx := e.beginTx()
	q := store.New(tx)
	if archived, err := q.LockStudentShare(ctx, sid); err != nil || archived {
		t.Fatalf("lock student: %v, %v", archived, err)
	}
	plan, err := q.LockActivePlanShareForStudent(ctx, sid)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.UpsertDailyReport(ctx, store.UpsertDailyReportParams{
		PlanID: plan.ID, StudentID: sid, ReportDate: domain.PgDate(day("2026-10-08")),
		Earliest: domain.PgDate(day("2026-10-01")), Today: domain.PgDate(day("2026-10-08")),
	}); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := plans.New(e.pool, plans.Options{Location: tehran, Now: func() time.Time { return *e.now.Load() }}).Update(ctx, cid, pid, plans.UpdateInput{EndDate: ptr("2026-10-07")})
		done <- err
	}()
	e.waitForLockWaiter()
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := waitResult(t, done); !errors.Is(err, plans.ErrReportsOutsideRange) {
		t.Fatalf("err = %v, want ErrReportsOutsideRange", err)
	}
	if n := e.count(`SELECT count(*) FROM study_plans WHERE id = $1 AND end_date = '2026-10-31'`, pid); n != 1 {
		t.Fatal("the plan range changed under a report")
	}
}

// An archive in flight holds the student row: the report waits and then sees the archive.
func TestUpsert_WaitsForStudentArchive(t *testing.T) {
	e := newEnv(t)
	f := e.activePlanWithTasks()

	tx := e.beginTx()
	txExec(t, tx, `UPDATE students SET is_archived = true WHERE id = $1`, f.sid)

	done := e.upsertAsync(f.sid, "2026-10-08", reporting.UpsertInput{Entries: []reporting.EntryInput{studyEntry(f.studyID, 1)}})
	e.waitForLockWaiter()
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := waitResult(t, done); !errors.Is(err, domain.ErrStudentArchived) {
		t.Fatalf("err = %v, want ErrStudentArchived", err)
	}
	if n := e.count(`SELECT count(*) FROM daily_reports`); n != 0 {
		t.Fatalf("daily_reports rows = %d, want 0", n)
	}
}

// Real concurrency: the report row lock serialises submissions of one day, so the stored day is exactly
// one of the submissions, never a mix of two.
func TestUpsert_ConcurrentSubmissionsOfOneDayStaySerialisable(t *testing.T) {
	e := newEnv(t)
	f := e.activePlanWithTasks()

	const n = 8
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = e.svc.Upsert(ctx, f.sid, "2026-10-08", reporting.UpsertInput{
				Note:    ptr(fmt.Sprintf("submission %d", i)),
				Entries: []reporting.EntryInput{studyEntry(f.studyID, float64(i+1)), testEntry(f.testID, i, i, i)},
			})
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("submission %d: %v", i, err)
		}
	}

	if c := e.count(`SELECT count(*) FROM daily_reports WHERE plan_id = $1`, f.planID); c != 1 {
		t.Fatalf("daily_reports rows = %d, want 1", c)
	}
	if c := e.progressCount("2026-10-08"); c != 2 {
		t.Fatalf("task_progress rows = %d, want 2", c)
	}
	var note string
	var amount float64
	var correct, wrong, blank int
	if err := e.pool.QueryRow(ctx, `
		SELECT r.note, s.amount::float8, t.correct_count, t.wrong_count, t.blank_count
		FROM daily_reports r
		JOIN task_progress s ON s.daily_report_id = r.id AND s.task_id = $2
		JOIN task_progress t ON t.daily_report_id = r.id AND t.task_id = $3
		WHERE r.plan_id = $1`, f.planID, f.studyID, f.testID).Scan(&note, &amount, &correct, &wrong, &blank); err != nil {
		t.Fatal(err)
	}
	k := int(amount) - 1
	if k < 0 || k >= n || float64(k+1) != amount || correct != k || wrong != k || blank != k || note != fmt.Sprintf("submission %d", k) {
		t.Fatalf("stored day mixes submissions: note %q, amount %v, counts %d/%d/%d", note, amount, correct, wrong, blank)
	}
}

// The task_progress trigger reads tasks.task_type FOR SHARE, which is race-free only under READ
// COMMITTED (it waits for and then sees a concurrent task_type change). This pins the isolation level
// that txn.Run gets; it fails loudly if the default ever changes.
func TestUpsert_TaskTypeTriggerSeesNoRaceUnderReadCommitted(t *testing.T) {
	e := newEnv(t)
	// txn.Run begins with pool.Begin(ctx) and default options, exactly like this; store.Queries exposes no
	// raw query to run SHOW inside a txn.Run callback.
	tx := e.beginTx()
	var level string
	if err := tx.QueryRow(ctx, `SHOW transaction_isolation`).Scan(&level); err != nil {
		t.Fatal(err)
	}
	if level != "read committed" {
		t.Fatalf("transaction_isolation = %q, want %q", level, "read committed")
	}
}
