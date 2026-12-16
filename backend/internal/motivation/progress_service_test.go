package motivation

import (
	"testing"
	"time"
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
