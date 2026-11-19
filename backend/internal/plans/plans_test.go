package plans_test

import (
	"errors"
	"testing"

	"konkoor/internal/domain"
	"konkoor/internal/plans"
	"konkoor/internal/store"
)

func TestCreate_MakesADraftAndEnforcesOneDraftPerStudent(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)

	p, err := e.svc.Create(ctx, cid, sid, plans.CreateInput{StartDate: "2026-10-10", EndDate: "2026-10-23"})
	if err != nil {
		t.Fatal(err)
	}
	if p.Status != plans.StatusDraft || p.StartDate != "2026-10-10" || p.EndDate != "2026-10-23" ||
		p.ActivatedAt != nil || p.CompletedAt != nil || p.PreviousPlanID != nil || p.StudentID != sid {
		t.Fatalf("plan = %+v", p)
	}
	e.assertLifecycleColumns()

	_, err = e.svc.Create(ctx, cid, sid, plans.CreateInput{StartDate: "2026-11-01", EndDate: "2026-11-14"})
	if !errors.Is(err, plans.ErrDraftPlanExists) {
		t.Fatalf("second draft err = %v, want ErrDraftPlanExists", err)
	}
}

func TestCreate_ValidatesDates(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	cases := []struct {
		name, start, end, field, code string
	}{
		{"bad start", "10/10/2026", "2026-10-23", "start_date", "invalid_date"},
		{"bad end", "2026-10-10", "", "end_date", "invalid_date"},
		{"end before start", "2026-10-10", "2026-10-09", "end_date", "before_start"},
		{"too long", "2026-01-01", "2027-01-02", "end_date", "too_long"}, // 367 days
	}
	for _, c := range cases {
		_, err := e.svc.Create(ctx, cid, sid, plans.CreateInput{StartDate: c.start, EndDate: c.end})
		var ve *domain.ValidationError
		if !errors.As(err, &ve) || ve.Fields[c.field] != c.code {
			t.Errorf("%s: err = %v", c.name, err)
		}
	}
	if _, err := e.svc.Create(ctx, cid, sid, plans.CreateInput{StartDate: "2026-01-01", EndDate: "2026-12-31"}); err != nil {
		t.Errorf("a 365-day plan is valid: %v", err)
	}
	if _, err := e.svc.Create(ctx, cid, e.student(cid), plans.CreateInput{StartDate: "2026-10-10", EndDate: "2026-10-10"}); err != nil {
		t.Errorf("a one-day plan is valid: %v", err)
	}
	// 2026-01-01..2027-01-01 is exactly MaxPlanDays (366) days: the boundary is inclusive.
	if _, err := e.svc.Create(ctx, cid, e.student(cid), plans.CreateInput{StartDate: "2026-01-01", EndDate: "2027-01-01"}); err != nil {
		t.Errorf("a 366-day plan is valid: %v", err)
	}
}

func TestCreate_OwnershipAndArchivedStudent(t *testing.T) {
	e := newEnv(t)
	c1, c2 := e.counselor(), e.counselor()
	sid := e.student(c1)
	in := plans.CreateInput{StartDate: "2026-10-10", EndDate: "2026-10-23"}

	if _, err := e.svc.Create(ctx, c2, sid, in); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another counselor: err = %v, want ErrNotFound", err)
	}
	if _, err := e.svc.Create(ctx, c1, 999999, in); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing student: err = %v", err)
	}
	e.exec(`UPDATE students SET is_archived = true WHERE id = $1`, sid)
	if _, err := e.svc.Create(ctx, c1, sid, in); !errors.Is(err, domain.ErrStudentArchived) {
		t.Fatalf("archived student: err = %v, want ErrStudentArchived", err)
	}
	// Archive state must not leak across counselors: another counselor still sees "not found".
	if _, err := e.svc.Create(ctx, c2, sid, in); !errors.Is(err, domain.ErrNotFound) || errors.Is(err, domain.ErrStudentArchived) {
		t.Fatalf("another counselor's archived student: err = %v, want ErrNotFound", err)
	}
	if n := e.count(`SELECT count(*) FROM study_plans`); n != 0 {
		t.Fatalf("%d plans were created", n)
	}
}

func TestGetAndList_AreOwnershipScopedAndNewestFirst(t *testing.T) {
	e := newEnv(t)
	c1, c2 := e.counselor(), e.counselor()
	sid := e.student(c1)
	old := e.plan(sid, "completed", "2026-08-01", "2026-08-14")
	mid := e.plan(sid, "cancelled", "2026-09-01", "2026-09-14")
	cur := e.plan(sid, "active", "2026-10-01", "2026-10-14")
	other := e.plan(e.student(c2), "draft", "2026-10-01", "2026-10-14")

	list, err := e.svc.List(ctx, c1, sid)
	if err != nil || len(list) != 3 || list[0].ID != cur || list[1].ID != mid || list[2].ID != old {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if _, err := e.svc.List(ctx, c2, sid); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("list of another counselor's student: err = %v, want ErrNotFound (not an empty list)", err)
	}
	if empty, err := e.svc.List(ctx, c2, e.student(c2)); err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("empty list must be a non-nil empty slice: %#v %v", empty, err)
	}
	if p, err := e.svc.Get(ctx, c1, cur); err != nil || p.Status != plans.StatusActive || p.ActivatedAt == nil {
		t.Fatalf("get = %+v, %v", p, err)
	}
	for _, id := range []int64{other, 999999} {
		if _, err := e.svc.Get(ctx, c1, id); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("get %d: err = %v, want ErrNotFound", id, err)
		}
	}
}

func TestUpdate_ChangesDatesOfDraftAndActivePlansOnly(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	draft := e.plan(sid, "draft", "2026-10-10", "2026-10-23")

	p, err := e.svc.Update(ctx, cid, draft, plans.UpdateInput{EndDate: ptr("2026-10-30")})
	if err != nil || p.StartDate != "2026-10-10" || p.EndDate != "2026-10-30" {
		t.Fatalf("draft update = %+v, %v", p, err)
	}
	var ve *domain.ValidationError
	if _, err := e.svc.Update(ctx, cid, draft, plans.UpdateInput{StartDate: ptr("2026-11-05")}); !errors.As(err, &ve) || ve.Fields["end_date"] != "before_start" {
		t.Errorf("merged range must be validated: %v", err)
	}
	if _, err := e.svc.Update(ctx, cid, draft, plans.UpdateInput{}); !errors.As(err, &ve) || ve.Fields["body"] != "no_fields" {
		t.Errorf("empty patch: %v", err)
	}
	for _, status := range []string{"completed", "cancelled"} {
		id := e.plan(e.student(cid), status, "2026-01-01", "2026-01-14")
		if _, err := e.svc.Update(ctx, cid, id, plans.UpdateInput{EndDate: ptr("2026-01-20")}); !errors.Is(err, plans.ErrPlanNotEditable) {
			t.Errorf("%s plan: err = %v, want ErrPlanNotEditable", status, err)
		}
	}
	if _, err := e.svc.Update(ctx, e.counselor(), draft, plans.UpdateInput{EndDate: ptr("2026-11-30")}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("another counselor: err = %v, want ErrNotFound", err)
	}
	e.assertLifecycleColumns()
}

func TestUpdate_ActivePlanCannotOverlapOrOrphanReports(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	e.plan(sid, "completed", "2026-10-15", "2026-10-28")
	active := e.plan(sid, "active", "2026-10-01", "2026-10-14")
	e.report(active, sid, "2026-10-03")

	if _, err := e.svc.Update(ctx, cid, active, plans.UpdateInput{EndDate: ptr("2026-10-20")}); !errors.Is(err, plans.ErrPlanOverlap) {
		t.Errorf("overlap with a completed plan: err = %v, want ErrPlanOverlap", err)
	}
	if _, err := e.svc.Update(ctx, cid, active, plans.UpdateInput{StartDate: ptr("2026-10-05")}); !errors.Is(err, plans.ErrReportsOutsideRange) {
		t.Errorf("report on 10-03 would fall outside: err = %v, want ErrReportsOutsideRange", err)
	}
	p, err := e.svc.Update(ctx, cid, active, plans.UpdateInput{StartDate: ptr("2026-09-28"), EndDate: ptr("2026-10-10")})
	if err != nil || p.StartDate != "2026-09-28" || p.EndDate != "2026-10-10" {
		t.Errorf("a range that keeps the report inside is fine: %+v, %v", p, err)
	}
}

func TestUpdate_ActivePlanStartCannotOverlapEarlierCompletedPlan(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	e.plan(sid, "completed", "2026-09-15", "2026-09-30")
	active := e.plan(sid, "active", "2026-10-01", "2026-10-14")

	if _, err := e.svc.Update(ctx, cid, active, plans.UpdateInput{StartDate: ptr("2026-09-20")}); !errors.Is(err, plans.ErrPlanOverlap) {
		t.Errorf("start inside the earlier plan: err = %v, want ErrPlanOverlap", err)
	}
	if p, err := e.svc.Update(ctx, cid, active, plans.UpdateInput{StartDate: ptr("2026-09-30")}); !errors.Is(err, plans.ErrPlanOverlap) {
		t.Errorf("start on the earlier plan's last day: %+v, %v, want ErrPlanOverlap", p, err)
	}
	if p, err := e.svc.Update(ctx, cid, active, plans.UpdateInput{StartDate: ptr("2026-10-01")}); err != nil || p.StartDate != "2026-10-01" {
		t.Errorf("a start after the earlier plan is fine: %+v, %v", p, err)
	}
}

// CreateDraftPlanForCounselor checks "student is not archived" in the same statement that inserts. That is
// only race-free if the student row is share-locked until commit; the insert's own foreign-key lock
// (FOR KEY SHARE) is too weak, because archiving is a FOR NO KEY UPDATE and would not wait for it.
func TestCreateDraftPlanForCounselor_KeepsStudentRowLockedUntilCommit(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)

	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := store.New(tx).CreateDraftPlanForCounselor(ctx, store.CreateDraftPlanForCounselorParams{
		StartDate: domain.PgDate(day("2026-10-10")), EndDate: domain.PgDate(day("2026-10-23")), StudentID: sid, CounselorID: cid,
	}); err != nil {
		t.Fatal(err)
	}

	_, err = e.pool.Exec(ctx, `SELECT 1 FROM students WHERE id = $1 FOR NO KEY UPDATE NOWAIT`, sid)
	if code, _, ok := domain.PgError(err); !ok || code != "55P03" {
		t.Fatalf("archiving the student while a draft insert is uncommitted: err = %v, want lock_not_available (55P03)", err)
	}
}
