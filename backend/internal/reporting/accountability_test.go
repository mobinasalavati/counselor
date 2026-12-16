package reporting_test

import (
	"errors"
	"konkoor/internal/accountability"
	"konkoor/internal/domain"
	"konkoor/internal/reporting"
	"testing"
	"time"
)

func TestObligationLateReceiptRetryAndOwnership(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	sub := e.subject(sid, "Math")
	pid := e.plan(sid, "active", "2026-10-01", "2026-10-31")
	task := e.studyTask(pid, sid, sub)
	duties := accountability.New(e.pool, accountability.Options{Location: tehran, Now: func() time.Time { return *e.now.Load() }})
	status, err := duties.SetPolicy(ctx, cid, sid, accountability.PolicyInput{Enabled: true, DeadlineMinutes: 1380})
	if err != nil {
		t.Fatal(err)
	}
	id := status.Obligations[0].ID
	e.setNow("2026-10-10T09:00:00Z") // old daily-report window is closed; recovery remains available.
	form, err := e.svc.ObligationForm(ctx, sid, id)
	if err != nil {
		t.Fatal(err)
	}
	in := reporting.ObligationInput{ActivityKind: "tasks", TaskRevision: form.TaskRevision, Entries: []reporting.EntryInput{studyEntry(task, 2)}}
	first, err := e.svc.SubmitObligation(ctx, sid, id, in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Upsert(ctx, sid, "2026-10-09", reporting.UpsertInput{}); !errors.Is(err, accountability.ErrUpdatedForm) {
		t.Fatalf("legacy bypass: %v", err)
	}
	in.Entries[0] = studyEntry(task, 3)
	if _, err := e.svc.SubmitObligation(ctx, sid, id, in); !errors.Is(err, accountability.ErrReportFinalized) {
		t.Fatalf("late edit: %v", err)
	}
	e.exec("UPDATE study_plans SET status='cancelled' WHERE id=$1", pid)
	in.Entries[0] = studyEntry(task, 2)
	again, err := e.svc.SubmitObligation(ctx, sid, id, in)
	if err != nil || !again.UpdatedAt.Equal(first.UpdatedAt) {
		t.Fatalf("lost receipt retry: %+v / %v", again, err)
	}
	other := e.student(e.counselor())
	if _, err := e.svc.ObligationForm(ctx, other, id); err == nil {
		t.Fatal("foreign obligation exposed")
	}
}

func TestObligationRejectsEmptyActivityAndStaleMeaning(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	sub := e.subject(sid, "Math")
	pid := e.plan(sid, "active", "2026-10-01", "2026-10-31")
	task := e.studyTask(pid, sid, sub)
	duties := accountability.New(e.pool, accountability.Options{Location: tehran, Now: func() time.Time { return *e.now.Load() }})
	status, err := duties.SetPolicy(ctx, cid, sid, accountability.PolicyInput{Enabled: true, DeadlineMinutes: 1380})
	if err != nil {
		t.Fatal(err)
	}
	id := status.Obligations[0].ID
	e.setNow("2026-10-09T09:00:00Z")
	form, err := e.svc.ObligationForm(ctx, sid, id)
	if err != nil {
		t.Fatal(err)
	}
	in := reporting.ObligationInput{ActivityKind: "tasks", TaskRevision: form.TaskRevision}
	if _, err := e.svc.SubmitObligation(ctx, sid, id, in); err == nil {
		t.Fatal("empty report fulfilled duty")
	}
	in.Entries = []reporting.EntryInput{studyEntry(task, 1)}
	e.exec("UPDATE tasks SET unit='chapter' WHERE id=$1", task)
	if _, err := e.svc.SubmitObligation(ctx, sid, id, in); !errors.Is(err, accountability.ErrTaskRevision) {
		t.Fatalf("stale unit: %v", err)
	}
	in.ActivityKind = "unassigned"
	in.Entries = nil
	in.Note = ptr("مطالعه خارج از تسک‌های برنامه")
	form, _ = e.svc.ObligationForm(ctx, sid, id)
	in.TaskRevision = form.TaskRevision
	saved, err := e.svc.SubmitObligation(ctx, sid, id, in)
	if err != nil || saved.ActivityKind != "unassigned" {
		t.Fatalf("honest activity: %+v / %v", saved, err)
	}
}

func TestObligationTwoTabsAndDeadlineFinalization(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	sub := e.subject(sid, "Math")
	pid := e.plan(sid, "active", "2026-10-01", "2026-10-31")
	task := e.studyTask(pid, sid, sub)
	duties := accountability.New(e.pool, accountability.Options{Location: tehran, Now: func() time.Time { return *e.now.Load() }})
	status, err := duties.SetPolicy(ctx, cid, sid, accountability.PolicyInput{Enabled: true, DeadlineMinutes: 1380})
	if err != nil {
		t.Fatal(err)
	}
	id := status.Obligations[0].ID
	e.setNow("2026-10-09T09:00:00Z")
	form, err := e.svc.ObligationForm(ctx, sid, id)
	if err != nil {
		t.Fatal(err)
	}
	in := reporting.ObligationInput{ActivityKind: "tasks", TaskRevision: form.TaskRevision, Entries: []reporting.EntryInput{studyEntry(task, 1)}}
	first, err := e.svc.SubmitObligation(ctx, sid, id, in)
	if err != nil {
		t.Fatal(err)
	}
	in.Entries = []reporting.EntryInput{studyEntry(task, 2)}
	if _, err := e.svc.SubmitObligation(ctx, sid, id, in); !errors.Is(err, accountability.ErrReportRevision) {
		t.Fatalf("two tabs lost update: %v", err)
	}
	in.ReportRevision = first.Revision
	edited, err := e.svc.SubmitObligation(ctx, sid, id, in)
	if err != nil || edited.Revision <= first.Revision {
		t.Fatalf("valid before-deadline edit: %+v / %v", edited, err)
	}
	e.setNow("2026-10-09T19:30:00Z") // exactly 23:00 Tehran
	in.ReportRevision = edited.Revision
	in.Entries = []reporting.EntryInput{studyEntry(task, 3)}
	if _, err := e.svc.SubmitObligation(ctx, sid, id, in); !errors.Is(err, accountability.ErrReportFinalized) {
		t.Fatalf("deadline edit: %v", err)
	}
	got, err := duties.ForStudent(ctx, sid)
	if err != nil || got.OverdueCount != 0 || got.Obligations[0].State != "on_time" {
		t.Fatalf("first receipt classification changed: %+v / %v", got, err)
	}
}

func TestObligationWaiverAndReportRaceHasOneWinner(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	sub := e.subject(sid, "Math")
	pid := e.plan(sid, "active", "2026-10-01", "2026-10-31")
	e.studyTask(pid, sid, sub)
	duties := accountability.New(e.pool, accountability.Options{Location: tehran, Now: func() time.Time { return *e.now.Load() }})
	status, err := duties.SetPolicy(ctx, cid, sid, accountability.PolicyInput{Enabled: true, DeadlineMinutes: 1380})
	if err != nil {
		t.Fatal(err)
	}
	id := status.Obligations[0].ID
	e.setNow("2026-10-10T09:00:00Z")
	form, err := e.svc.ObligationForm(ctx, sid, id)
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	go func() { <-start; _, err := duties.Waive(ctx, cid, sid, []int64{id}, "بیماری"); results <- err }()
	go func() {
		<-start
		_, err := e.svc.SubmitObligation(ctx, sid, id, reporting.ObligationInput{ActivityKind: "no_study", Note: ptr("بیماری"), TaskRevision: form.TaskRevision})
		results <- err
	}()
	close(start)
	a, b := <-results, <-results
	if (a == nil) == (b == nil) {
		t.Fatalf("expected one winner: %v / %v", a, b)
	}
	loser := a
	if loser == nil {
		loser = b
	}
	if !errors.Is(loser, accountability.ErrReportFinalized) {
		t.Fatalf("race loser: %v", loser)
	}
	var state string
	var linked bool
	if err := e.pool.QueryRow(ctx, "SELECT state,report_id IS NOT NULL FROM report_obligations WHERE id=$1", id).Scan(&state, &linked); err != nil {
		t.Fatal(err)
	}
	if (state == "submitted") != linked || (state != "submitted" && state != "waived") {
		t.Fatalf("invalid ledger receipt: %s / %v", state, linked)
	}
}

func TestDisabledPolicyKeepsOptionalLegacyReportingAvailable(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	sub := e.subject(sid, "Math")
	pid := e.plan(sid, "active", "2026-10-01", "2026-10-31")
	task := e.studyTask(pid, sid, sub)
	duties := accountability.New(e.pool, accountability.Options{Location: tehran, Now: func() time.Time { return *e.now.Load() }})
	if _, err := duties.SetPolicy(ctx, cid, sid, accountability.PolicyInput{Enabled: true, DeadlineMinutes: 1380}); err != nil {
		t.Fatal(err)
	}
	if _, err := duties.SetPolicy(ctx, cid, sid, accountability.PolicyInput{Enabled: false, DeadlineMinutes: 1380}); err != nil {
		t.Fatal(err)
	}
	e.setNow("2026-10-09T09:00:00Z")
	if _, err := e.svc.Upsert(ctx, sid, "2026-10-09", reporting.UpsertInput{Entries: []reporting.EntryInput{studyEntry(task, 2)}}); err != nil {
		t.Fatalf("optional report rejected after disabling policy: %v", err)
	}
}

func TestCancelledRecoveryWithoutReceiptDoesNotRevealPlanTasks(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	sub := e.subject(sid, "Math")
	pid := e.plan(sid, "active", "2026-10-01", "2026-10-31")
	e.studyTask(pid, sid, sub)
	duties := accountability.New(e.pool, accountability.Options{Location: tehran, Now: func() time.Time { return *e.now.Load() }})
	status, err := duties.SetPolicy(ctx, cid, sid, accountability.PolicyInput{Enabled: true, DeadlineMinutes: 1380})
	if err != nil {
		t.Fatal(err)
	}
	id := status.Obligations[0].ID
	if _, err := duties.SetPolicy(ctx, cid, sid, accountability.PolicyInput{Enabled: false, DeadlineMinutes: 1380}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.ObligationForm(ctx, sid, id); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("cancelled task listing: %v", err)
	}
}

func TestLegacyMinutesNullUpdatedToZeroPersistsAndIncrementsRevision(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	sub := e.subject(sid, "Math")
	pid := e.plan(sid, "active", "2026-10-01", "2026-10-31")
	task := e.studyTask(pid, sid, sub)
	e.setNow("2026-10-09T09:00:00Z")
	var rid int64
	if err := e.pool.QueryRow(ctx, `INSERT INTO daily_reports(plan_id,student_id,report_date,created_at,updated_at) VALUES($1,$2,'2026-10-09',now(),now()) RETURNING id`, pid, sid).Scan(&rid); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO task_progress(daily_report_id,task_id,plan_id,amount,minutes) VALUES($1,$2,$3,2,NULL)`, rid, task, pid); err != nil {
		t.Fatal(err)
	}
	zero := 0
	amt := 2.0
	updated, err := e.svc.Upsert(ctx, sid, "2026-10-09", reporting.UpsertInput{
		Entries: []reporting.EntryInput{{TaskID: task, Amount: &amt, Minutes: &zero}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Revision != 2 || len(updated.Entries) != 1 || updated.Entries[0].Minutes == nil || *updated.Entries[0].Minutes != 0 {
		t.Fatalf("expected revision=2 and minutes=0, got %+v", updated)
	}
}
