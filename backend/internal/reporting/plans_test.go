package reporting_test

import (
	"encoding/json"
	"errors"
	"testing"

	"konkoor/internal/domain"
)

// cancelledAfterActive inserts a plan that was activated and later cancelled.
func (e *env) cancelledAfterActive(sid int64, start, end string) int64 {
	e.t.Helper()
	return e.insertID(`INSERT INTO study_plans (student_id, start_date, end_date, status, activated_at)
	                   VALUES ($1, $2, $3, 'cancelled', now()) RETURNING id`, sid, day(start), day(end))
}

func TestListPlans_OnlyPlansThatWereActive(t *testing.T) {
	e := newEnv(t)
	sid := e.student(e.counselor())
	completed := e.plan(sid, "completed", "2026-08-01", "2026-08-31")
	cancelled := e.cancelledAfterActive(sid, "2026-09-01", "2026-09-30")
	active := e.plan(sid, "active", "2026-10-01", "2026-10-31")
	e.plan(sid, "draft", "2026-11-01", "2026-11-30")
	e.plan(sid, "cancelled", "2026-12-01", "2026-12-31") // cancelled as a draft: activated_at is NULL

	other := e.student(e.counselor())
	e.plan(other, "active", "2026-10-01", "2026-10-31")

	items, err := e.svc.ListPlans(ctx, sid)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 {
		t.Fatalf("items = %+v, want 3", items)
	}
	// Ordered by start_date DESC.
	if items[0].ID != active || items[1].ID != cancelled || items[2].ID != completed {
		t.Fatalf("order = %d, %d, %d; want %d, %d, %d", items[0].ID, items[1].ID, items[2].ID, active, cancelled, completed)
	}
	if items[0].Status != "active" || items[1].Status != "cancelled" || items[2].Status != "completed" {
		t.Fatalf("statuses = %s, %s, %s", items[0].Status, items[1].Status, items[2].Status)
	}
	if !items[0].Current || items[1].Current || items[2].Current {
		t.Fatalf("current = %v, %v, %v; only the active plan is current", items[0].Current, items[1].Current, items[2].Current)
	}
	if items[0].StartDate != "2026-10-01" || items[0].EndDate != "2026-10-31" || items[0].ActivatedAt == nil || items[0].CompletedAt != nil {
		t.Fatalf("active item = %+v", items[0])
	}
	if items[2].CompletedAt == nil || items[2].PlannedEndDate != nil {
		t.Fatalf("completed item = %+v", items[2])
	}

	// A student with no plan gets [] rather than null.
	none, err := e.svc.ListPlans(ctx, e.student(e.counselor()))
	if err != nil || none == nil || len(none) != 0 {
		t.Fatalf("empty = %#v, %v", none, err)
	}
	if raw, _ := json.Marshal(none); string(raw) != "[]" {
		t.Fatalf("json = %s, want []", raw)
	}
}

func TestListPlans_TiedStartDatesNewestIDFirst(t *testing.T) {
	e := newEnv(t)
	sid := e.student(e.counselor())
	a := e.cancelledAfterActive(sid, "2026-10-01", "2026-10-31")
	b := e.cancelledAfterActive(sid, "2026-10-01", "2026-10-31")
	items, err := e.svc.ListPlans(ctx, sid)
	if err != nil || len(items) != 2 || items[0].ID != b || items[1].ID != a {
		t.Fatalf("items = %+v, %v; want %d then %d", items, err, b, a)
	}
}

func TestPlanDetail_TasksAndReports(t *testing.T) {
	e := newEnv(t)
	sid := e.student(e.counselor())
	subj := e.subject(sid, "Math")
	planID := e.plan(sid, "completed", "2026-09-01", "2026-09-10")
	task := e.studyTask(planID, sid, subj)

	// A report with minutes, and a legacy row written before minutes existed.
	r2 := e.insertID(`INSERT INTO daily_reports (plan_id, student_id, report_date) VALUES ($1, $2, $3) RETURNING id`,
		planID, sid, day("2026-09-05"))
	e.exec(`INSERT INTO task_progress (plan_id, task_id, daily_report_id, amount, minutes) VALUES ($1, $2, $3, 4, 30)`,
		planID, task, r2)
	r1 := e.insertID(`INSERT INTO daily_reports (plan_id, student_id, report_date) VALUES ($1, $2, $3) RETURNING id`,
		planID, sid, day("2026-09-03"))
	e.exec(`INSERT INTO task_progress (plan_id, task_id, daily_report_id, amount) VALUES ($1, $2, $3, 3)`,
		planID, task, r1)

	d, err := e.svc.PlanDetail(ctx, sid, planID)
	if err != nil {
		t.Fatal(err)
	}
	if d.Plan.ID != planID || d.Plan.Status != "completed" || d.Plan.Current {
		t.Fatalf("plan = %+v", d.Plan)
	}
	if len(d.Tasks) != 1 || d.Tasks[0].ID != task || d.Tasks[0].DoneSoFar != 7 {
		t.Fatalf("tasks = %+v", d.Tasks)
	}
	if len(d.Reports) != 2 || d.Reports[0].ReportDate != "2026-09-03" || d.Reports[1].ReportDate != "2026-09-05" {
		t.Fatalf("reports = %+v", d.Reports)
	}
	if len(d.Reports[0].Entries) != 1 || d.Reports[0].Entries[0].Minutes != nil {
		t.Fatalf("legacy entry = %+v", d.Reports[0].Entries)
	}
	if m := d.Reports[1].Entries[0].Minutes; m == nil || *m != 30 {
		t.Fatalf("entry minutes = %v, want 30", m)
	}

	// A plan with no reports marshals reports as [].
	empty := e.plan(sid, "active", "2026-10-01", "2026-10-31")
	d, err = e.svc.PlanDetail(ctx, sid, empty)
	if err != nil || d.Reports == nil || d.Tasks == nil || !d.Plan.Current {
		t.Fatalf("empty detail = %+v, %v", d, err)
	}
}

func TestStudentPlanDetail_ForeignAndDraftAre404(t *testing.T) {
	e := newEnv(t)
	sid := e.student(e.counselor())
	draft := e.plan(sid, "draft", "2026-11-01", "2026-11-30")
	neverActive := e.plan(sid, "cancelled", "2026-12-01", "2026-12-31")

	other := e.student(e.counselor())
	foreign := e.plan(other, "active", "2026-10-01", "2026-10-31")

	for name, id := range map[string]int64{"foreign": foreign, "draft": draft, "never activated": neverActive, "missing": 999999} {
		if _, err := e.svc.PlanDetail(ctx, sid, id); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("%s: err = %v, want ErrNotFound", name, err)
		}
	}
}
