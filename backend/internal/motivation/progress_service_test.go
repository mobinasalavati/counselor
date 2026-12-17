package motivation

import (
	"encoding/json"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"konkoor/internal/domain"
)

func enroll(t *testing.T, e *testEnv, when string) {
	t.Helper()
	if _, err := e.pool.Exec(ctx, `INSERT INTO motivation_enrollments(student_id,enrolled_at) VALUES($1,$2)`, e.sid, at(when)); err != nil {
		t.Fatal(err)
	}
}
func seedDuty(t *testing.T, e *testEnv, pid int64, day, due, submitted string) int64 {
	t.Helper()
	var reportID *int64
	state := "open"
	var submittedAt *time.Time
	if submitted != "" {
		var id int64
		v := at(submitted)
		submittedAt = &v
		state = "submitted"
		if err := e.pool.QueryRow(ctx, `INSERT INTO daily_reports(plan_id,student_id,report_date,activity_kind,note,created_at,updated_at) VALUES($1,$2,$3,'no_study','استراحت',$4,$4) RETURNING id`, pid, e.sid, date(day), v).Scan(&id); err != nil {
			t.Fatal(err)
		}
		reportID = &id
	}
	var id int64
	if err := e.pool.QueryRow(ctx, `INSERT INTO report_obligations(student_id,plan_id,report_date,due_at,state,report_id,submitted_at,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,'2026-10-01T00:00:00+03:30') RETURNING id`, e.sid, pid, date(day), at(due), state, reportID, submittedAt).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}
func TestStatusUsesAllPlanHistoryOnePointPerDayAndImmutableWeek(t *testing.T) {
	e := setup(t)
	enroll(t, e, "2026-10-03T00:00:00+03:30")
	var otherPlan int64
	if err := e.pool.QueryRow(ctx, `INSERT INTO study_plans(student_id,start_date,end_date,status,activated_at) VALUES($1,'2026-10-03','2026-10-09','cancelled','2026-10-02') RETURNING id`, e.sid).Scan(&otherPlan); err != nil {
		t.Fatal(err)
	}
	seedDuty(t, e, otherPlan, "2026-10-04", "2026-10-04T23:00:00+03:30", "2026-10-04T20:00:00+03:30")
	seedDuty(t, e, e.pid, "2026-10-04", "2026-10-04T23:00:00+03:30", "2026-10-04T21:00:00+03:30")
	missed := seedDuty(t, e, e.pid, "2026-10-05", "2026-10-05T23:00:00+03:30", "")
	seedDuty(t, e, e.pid, "2026-10-07", "2026-10-07T23:00:00+03:30", "2026-10-07T20:00:00+03:30")
	seedDuty(t, e, e.pid, "2026-10-08", "2026-10-08T23:00:00+03:30", "2026-10-08T10:00:00+03:30")
	first, err := e.svc.Status(ctx, e.sid)
	if err != nil {
		t.Fatal(err)
	}
	if first.Points != 3 || first.Current.Progress != 3 || first.Current.Due != 3 || first.Current.OnTime != 2 {
		t.Fatalf("status %+v", first)
	}
	again, err := e.svc.Status(ctx, e.sid)
	if err != nil || again.Points != 3 {
		t.Fatalf("duplicate awards %+v %v", again, err)
	}
	e.now = at("2026-10-10T08:00:00+03:30")
	closed, err := e.svc.Status(ctx, e.sid)
	if err != nil {
		t.Fatal(err)
	}
	if closed.Previous == nil || closed.Previous.Eligible != 4 || closed.Previous.OnTime != 3 {
		t.Fatalf("closed %+v", closed)
	}
	e.now = at("2026-10-10T12:00:00+03:30")
	if _, err = e.pool.Exec(ctx, `UPDATE report_obligations SET state='waived',waived_at=$2,waived_by=$3,waiver_reason='بیماری' WHERE id=$1`, missed, e.now, e.cid); err != nil {
		t.Fatal(err)
	}
	corrected, err := e.svc.Status(ctx, e.sid)
	if err != nil {
		t.Fatal(err)
	}
	if corrected.Previous.Eligible != 4 || corrected.Previous.OnTime != 3 || corrected.Previous.Corrections != 1 || corrected.BestStreak != 2 {
		t.Fatalf("waiver rewrote history %+v", corrected)
	}
}
func TestGoalMovesToNextWeekAfterFirstDueAndCapsWithoutRemovingObligations(t *testing.T) {
	e := setup(t)
	enroll(t, e, "2026-10-03T00:00:00+03:30")
	seedDuty(t, e, e.pid, "2026-10-08", "2026-10-08T23:00:00+03:30", "")
	seedDuty(t, e, e.pid, "2026-10-09", "2026-10-09T23:00:00+03:30", "")
	current, err := e.svc.SetGoal(ctx, e.sid, 2)
	if err != nil || current.GoalWeek.Start != "2026-10-03" || current.Current.Target != 2 {
		t.Fatalf("current goal %+v %v", current, err)
	}
	seedDuty(t, e, e.pid, "2026-10-11", "2026-10-11T23:00:00+03:30", "")
	e.now = at("2026-10-08T23:00:00+03:30")
	next, err := e.svc.SetGoal(ctx, e.sid, 1)
	if err != nil || next.GoalWeek.Start != "2026-10-10" || next.Current.Target != 2 {
		t.Fatalf("next goal %+v %v", next, err)
	}
	if _, err = e.svc.SetGoal(ctx, e.sid, 2); err == nil {
		t.Fatal("accepted goal beyond known eligible schedule")
	}
}

func motivationRows(t *testing.T, e *testEnv) (n int) {
	t.Helper()
	for _, table := range []string{"motivation_weeks", "motivation_goals", "motivation_points", "motivation_badges"} {
		var c int
		if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&c); err != nil {
			t.Fatal(err)
		}
		n += c
	}
	return n
}
func statusJSON(t *testing.T, e *testEnv) string {
	t.Helper()
	st, err := e.svc.Status(ctx, e.sid)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
func seedWeek(t *testing.T, e *testEnv) {
	t.Helper()
	enroll(t, e, "2026-10-03T00:00:00+03:30")
	seedDuty(t, e, e.pid, "2026-10-04", "2026-10-04T23:00:00+03:30", "2026-10-04T21:00:00+03:30")
	seedDuty(t, e, e.pid, "2026-10-05", "2026-10-05T23:00:00+03:30", "")
	seedDuty(t, e, e.pid, "2026-10-07", "2026-10-07T23:00:00+03:30", "2026-10-07T20:00:00+03:30")
	seedDuty(t, e, e.pid, "2026-10-08", "2026-10-08T23:00:00+03:30", "2026-10-08T10:00:00+03:30")
}

// The first-ever read of a student who has no enrollment yet is empty and writes nothing.
func TestStatusFirstReadWithoutEnrollmentWritesNothing(t *testing.T) {
	e := setup(t)
	st, err := e.svc.Status(ctx, e.sid)
	if err != nil || st.EnrolledAt != nil || st.Points != 0 || len(st.Badges) != 0 {
		t.Fatalf("status %+v %v", st, err)
	}
	if n := motivationRows(t, e); n != 0 {
		t.Fatalf("a GET wrote %d motivation rows", n)
	}
}

// A GET never writes and never waits for the student lock; the job writes, and the output is byte-identical
// before and after the job settled, for an open week and for a closed one.
func TestStatusIsPureReadAndJobSettlesTheSameBytes(t *testing.T) {
	e := setup(t)
	seedWeek(t, e)
	for _, now := range []string{"2026-10-08T12:00:00+03:30", "2026-10-10T08:00:00+03:30"} {
		e.now = at(now)
		rowsBefore := motivationRows(t, e)
		before := statusJSON(t, e)
		if n := motivationRows(t, e); n != rowsBefore {
			t.Fatalf("%s: a GET wrote %d rows", now, n-rowsBefore)
		}
		if err := e.svc.SettleStudent(ctx, e.sid); err != nil {
			t.Fatal(err)
		}
		if motivationRows(t, e) == rowsBefore {
			t.Fatalf("%s: the job wrote nothing", now)
		}
		if after := statusJSON(t, e); after != before {
			t.Fatalf("%s: output changed once settled\nbefore %s\nafter  %s", now, before, after)
		}
		rows := motivationRows(t, e)
		if err := e.svc.SettleStudent(ctx, e.sid); err != nil || motivationRows(t, e) != rows {
			t.Fatalf("%s: the job is not idempotent: %v", now, err)
		}
	}
}

// A report filing holds the student row lock; a GET in the meantime must answer instead of queueing.
func TestStatusDoesNotWaitForTheStudentLock(t *testing.T) {
	e := setup(t)
	seedWeek(t, e)
	e.now = at("2026-10-08T12:00:00+03:30")
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT 1 FROM students WHERE id=$1 FOR UPDATE`, e.sid); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := e.svc.Status(ctx, e.sid); done <- err }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the GET is waiting for the student lock")
	}
}

// The job gives up on a busy student (lock timeout) instead of queueing, and the pass counts it as skipped.
func TestSettleSkipsABusyStudent(t *testing.T) {
	e := setup(t)
	seedWeek(t, e)
	e.now = at("2026-10-08T12:00:00+03:30")
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT 1 FROM students WHERE id=$1 FOR UPDATE`, e.sid); err != nil {
		t.Fatal(err)
	}
	err = e.svc.SettleStudent(ctx, e.sid)
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != "55P03" {
		t.Fatalf("want a lock timeout, got %v", err)
	}
	if settled, skipped := e.svc.SettleAll(ctx, slog.Default()); settled != 0 || skipped != 1 {
		t.Fatalf("settled=%d skipped=%d", settled, skipped)
	}
}

// The job pins a default goal only when none exists: a goal the student set is never overwritten.
func TestSettleNeverOverwritesAStudentGoal(t *testing.T) {
	e := setup(t)
	seedWeek(t, e)
	e.now = at("2026-10-08T12:00:00+03:30")
	if _, err := e.pool.Exec(ctx, `INSERT INTO motivation_goals(student_id,week_start,requested_target,updated_at) VALUES($1,'2026-10-03',2,$2)`, e.sid, e.now); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.SettleStudent(ctx, e.sid); err != nil {
		t.Fatal(err)
	}
	var target int
	if err := e.pool.QueryRow(ctx, `SELECT requested_target FROM motivation_goals WHERE student_id=$1 AND week_start='2026-10-03'`, e.sid).Scan(&target); err != nil || target != 2 {
		t.Fatalf("target %d %v", target, err)
	}
}

// An archived student is skipped by the job and refused by the GET.
func TestArchivedStudentIsSkippedByJobAndRefusedByGet(t *testing.T) {
	e := setup(t)
	seedWeek(t, e)
	e.now = at("2026-10-08T12:00:00+03:30")
	if _, err := e.pool.Exec(ctx, `UPDATE students SET is_archived=true WHERE id=$1`, e.sid); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.SettleStudent(ctx, e.sid); err != nil || motivationRows(t, e) != 0 {
		t.Fatalf("job on an archived student: %v rows=%d", err, motivationRows(t, e))
	}
	if _, err := e.svc.Status(ctx, e.sid); !errors.Is(err, domain.ErrStudentArchived) {
		t.Fatalf("GET = %v, want student_archived", err)
	}
}
