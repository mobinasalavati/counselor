package plans_test

import (
	"errors"
	"testing"
	"time"

	"konkoor/internal/accountability"
	"konkoor/internal/plans"
	"konkoor/internal/students"
)

func TestNightlyPolicyPreventsRangeCancellationAndClosureBypass(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math")
	pid := e.plan(sid, "active", "2026-10-01", "2026-10-31")
	e.task(pid, sid, subj)
	duties := accountability.New(e.pool, accountability.Options{Location: tehran, Now: func() time.Time { return *e.now.Load() }})
	if _, err := duties.SetPolicy(ctx, cid, sid, accountability.PolicyInput{Enabled: true, DeadlineMinutes: 1380}); err != nil {
		t.Fatal(err)
	}
	e.setToday("2026-10-09") // today's obligation is pending, not overdue; truncating it must still be refused.
	end := "2026-10-08"
	if _, err := e.svc.Update(ctx, cid, pid, plans.UpdateInput{EndDate: &end}); !errors.Is(err, accountability.ErrObligationsOutsideRange) {
		t.Errorf("range removal: %v", err)
	}
	if _, err := e.svc.Cancel(ctx, cid, pid); !errors.Is(err, accountability.ErrUnsettled) {
		t.Errorf("cancel: %v", err)
	}
	if _, err := e.svc.Complete(ctx, cid, pid); !errors.Is(err, accountability.ErrUnsettled) {
		t.Errorf("complete: %v", err)
	}
	profiles := students.New(e.pool, nil, students.ClockOptions{Location: tehran, Now: func() time.Time { return *e.now.Load() }})
	if _, err := profiles.Archive(ctx, cid, sid); !errors.Is(err, accountability.ErrUnsettled) {
		t.Errorf("archive: %v", err)
	}
	draft := e.plan(sid, "draft", "2026-11-01", "2026-11-07")
	e.task(draft, sid, subj)
	if _, err := e.svc.Approve(ctx, cid, draft, true); !errors.Is(err, accountability.ErrUnsettled) {
		t.Errorf("replace: %v", err)
	}
	status, err := duties.ForCounselor(ctx, cid, sid)
	if err != nil {
		t.Fatal(err)
	}
	ids := []int64{}
	for _, o := range status.Obligations {
		if o.ReportDate == "2026-10-09" {
			ids = append(ids, o.ID)
		}
	}
	if _, err := duties.Waive(ctx, cid, sid, ids, "بیماری"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Complete(ctx, cid, pid); err != nil {
		t.Fatalf("complete after explicit waiver: %v", err)
	}
	if _, err := e.svc.Approve(ctx, cid, draft, false); err != nil {
		t.Fatalf("activate after settlement: %v", err)
	}
	status, err = duties.ForCounselor(ctx, cid, sid)
	if err != nil || len(status.Obligations) == 0 {
		t.Fatalf("successor schedule: %+v / %v", status, err)
	}
}

func TestNightlyArchivedPlanEditCannotReopenFutureDebt(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	sub := e.subject(sid, "Math")
	pid := e.plan(sid, "active", "2026-10-01", "2026-10-31")
	e.task(pid, sid, sub)
	duties := accountability.New(e.pool, accountability.Options{Location: tehran, Now: func() time.Time { return *e.now.Load() }})
	if _, err := duties.SetPolicy(ctx, cid, sid, accountability.PolicyInput{Enabled: true, DeadlineMinutes: 1380}); err != nil {
		t.Fatal(err)
	}
	profiles := students.New(e.pool, nil, students.ClockOptions{Location: tehran, Now: func() time.Time { return *e.now.Load() }})
	if _, err := profiles.Archive(ctx, cid, sid); err != nil {
		t.Fatal(err)
	}
	end := "2026-10-31"
	if _, err := e.svc.Update(ctx, cid, pid, plans.UpdateInput{EndDate: &end}); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := e.pool.QueryRow(ctx, "SELECT count(*) FROM report_obligations WHERE student_id=$1 AND state='open'", sid).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("archived student regained %d debts", count)
	}
}

func TestNightlyReaddedEligibleTodayIsRequired(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	sub := e.subject(sid, "Math")
	pid := e.plan(sid, "active", "2026-10-01", "2026-10-31")
	e.task(pid, sid, sub)
	duties := accountability.New(e.pool, accountability.Options{Location: tehran, Now: func() time.Time { return *e.now.Load() }})
	if _, err := duties.SetPolicy(ctx, cid, sid, accountability.PolicyInput{Enabled: true, DeadlineMinutes: 1380}); err != nil {
		t.Fatal(err)
	}
	end := "2026-10-08"
	if _, err := e.svc.Update(ctx, cid, pid, plans.UpdateInput{EndDate: &end}); err != nil {
		t.Fatal(err)
	}
	e.setToday("2026-10-09")
	end = "2026-10-31"
	if _, err := e.svc.Update(ctx, cid, pid, plans.UpdateInput{EndDate: &end}); err != nil {
		t.Fatal(err)
	}
	var state string
	if err := e.pool.QueryRow(ctx, "SELECT state FROM report_obligations WHERE plan_id=$1 AND report_date='2026-10-09'", pid).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "open" {
		t.Fatalf("eligible readded day: %s", state)
	}
}

func TestNightlyMidnightMutationUsesOnePostLockDay(t *testing.T) {
	for _, operation := range []string{"complete", "cancel", "range"} {
		t.Run(operation, func(t *testing.T) {
			e := newEnv(t)
			cid := e.counselor()
			sid := e.student(cid)
			sub := e.subject(sid, "Math")
			pid := e.plan(sid, "active", "2026-10-01", "2026-10-31")
			e.task(pid, sid, sub)
			duties := accountability.New(e.pool, accountability.Options{Location: tehran, Now: func() time.Time { return *e.now.Load() }})
			if _, err := duties.SetPolicy(ctx, cid, sid, accountability.PolicyInput{Enabled: true, DeadlineMinutes: 1380}); err != nil {
				t.Fatal(err)
			}
			before, _ := time.Parse(time.RFC3339, "2026-10-08T23:59:59+03:30")
			calls := 0
			svc := plans.New(e.pool, plans.Options{Location: tehran, Now: func() time.Time {
				calls++
				limit := 1
				if operation == "complete" {
					limit = 2
				}
				if calls <= limit {
					return before
				}
				return before.Add(2 * time.Second)
			}})
			var err error
			switch operation {
			case "complete":
				_, err = svc.Complete(ctx, cid, pid)
			case "cancel":
				_, err = svc.Cancel(ctx, cid, pid)
			case "range":
				end := "2026-10-08"
				_, err = svc.Update(ctx, cid, pid, plans.UpdateInput{EndDate: &end})
			}
			if err != nil {
				t.Fatal(err)
			}
			var count int
			if err := e.pool.QueryRow(ctx, "SELECT count(*) FROM report_obligations WHERE plan_id=$1 AND state='open'", pid).Scan(&count); err != nil {
				t.Fatal(err)
			}
			if count != 0 {
				t.Fatalf("midnight left %d unreachable duties", count)
			}
		})
	}
}
