package accountability

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"konkoor/internal/domain"
	"konkoor/internal/store"
	"konkoor/internal/testdb"
	"konkoor/internal/txn"
)

func fixture(t *testing.T) (*Service, *pgxpool.Pool, int64, int64, int64, *time.Time) {
	t.Helper()
	ctx := context.Background()
	pool := testdb.New(t)
	var cid, sid, pid int64
	for _, item := range []struct {
		sql  string
		args []any
		out  *int64
	}{
		{`INSERT INTO counselors(email,password_hash,name) VALUES('c@example.test','hash','C') RETURNING id`, nil, &cid},
		{`INSERT INTO students(counselor_id,name,track,grade,access_token,pin_hash) VALUES($1,'S','math','12','test-token','hash') RETURNING id`, []any{&cid}, &sid},
		{`INSERT INTO study_plans(student_id,start_date,end_date,status,activated_at) VALUES($1,'2026-12-13','2026-12-20','active',now()) RETURNING id`, []any{&sid}, &pid},
	} {
		if err := pool.QueryRow(ctx, item.sql, item.args...).Scan(item.out); err != nil {
			t.Fatal(err)
		}
	}
	now, _ := time.Parse(time.RFC3339, "2026-12-13T20:00:00+03:30")
	svc := New(pool, Options{Location: time.FixedZone("Asia/Tehran", 12600), Now: func() time.Time { return now }})
	return svc, pool, cid, sid, pid, &now
}

func TestPolicyIsProspectiveAndWaiverUnblocksWithoutFakeReport(t *testing.T) {
	svc, pool, cid, sid, _, now := fixture(t)
	ctx := context.Background()
	initial, err := svc.ForStudent(ctx, sid)
	if err != nil || initial.CurrentPolicy.Enabled || initial.Blocked || len(initial.Obligations) != 0 {
		t.Fatalf("default status: %+v / %v", initial, err)
	}
	scheduled, err := svc.SetPolicy(ctx, cid, sid, PolicyInput{Enabled: true, DeadlineMinutes: 1380})
	if err != nil || scheduled.CurrentPolicy.Enabled || scheduled.PendingPolicy == nil || scheduled.PendingPolicy.EffectiveDate != "2026-12-14" {
		t.Fatalf("scheduled: %+v / %v", scheduled, err)
	}
	*now, _ = time.Parse(time.RFC3339, "2026-12-14T23:00:00+03:30")
	status, err := svc.ForStudent(ctx, sid)
	if err != nil || !status.Blocked || status.OverdueCount != 1 {
		t.Fatalf("due status: %+v / %v", status, err)
	}
	var overdueID int64
	for _, o := range status.Obligations {
		if o.State == "overdue" {
			overdueID = o.ID
		}
	}
	status, err = svc.Waive(ctx, cid, sid, []int64{overdueID}, "بیماری")
	if err != nil || status.Blocked {
		t.Fatalf("waived: %+v / %v", status, err)
	}
	var reports int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM daily_reports`).Scan(&reports); err != nil || reports != 0 {
		t.Fatalf("waiver created reports: %d / %v", reports, err)
	}
}

func TestStatusChecksMidnightBeforeOneMinuteDeadline(t *testing.T) {
	svc, _, cid, sid, _, now := fixture(t)
	ctx := context.Background()
	if _, err := svc.SetPolicy(ctx, cid, sid, PolicyInput{Enabled: true, DeadlineMinutes: 1}); err != nil {
		t.Fatal(err)
	}
	*now, _ = time.Parse(time.RFC3339, "2026-12-14T23:40:00+03:30")
	status, err := svc.ForStudent(ctx, sid)
	if err != nil {
		t.Fatal(err)
	}
	expected, _ := time.Parse(time.RFC3339, "2026-12-15T00:00:00+03:30")
	if status.NextCheckAt == nil || !status.NextCheckAt.Equal(expected) {
		t.Fatalf("midnight check: %v want %v", status.NextCheckAt, expected)
	}
}

func TestRangeCannotRemoveTodaysPendingObligation(t *testing.T) {
	svc, pool, cid, sid, pid, now := fixture(t)
	ctx := context.Background()
	if _, err := svc.SetPolicy(ctx, cid, sid, PolicyInput{Enabled: true, DeadlineMinutes: 1380}); err != nil {
		t.Fatal(err)
	}
	*now, _ = time.Parse(time.RFC3339, "2026-12-14T14:00:00+03:30")
	err := txn.Run(ctx, pool, func(q *store.Queries) error {
		if _, err := LockOwnedStudent(ctx, q, cid, sid, false); err != nil {
			return err
		}
		return CheckRange(ctx, q, pid, "2026-12-15", "2026-12-20", now.In(svc.loc).Format(domain.DateLayout))
	})
	if !errors.Is(err, ErrObligationsOutsideRange) {
		t.Fatalf("pending day removed: %v", err)
	}
}

func TestPolicyOwnershipAndDeadlineValidation(t *testing.T) {
	svc, _, cid, sid, _, _ := fixture(t)
	ctx := context.Background()
	if _, err := svc.SetPolicy(ctx, cid+99, sid, PolicyInput{Enabled: true, DeadlineMinutes: 1380}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("foreign policy: %v", err)
	}
	for _, minute := range []int{0, -1, 1440} {
		_, err := svc.SetPolicy(ctx, cid, sid, PolicyInput{Enabled: true, DeadlineMinutes: minute})
		var ve *domain.ValidationError
		if !errors.As(err, &ve) || ve.Fields["deadline_minutes"] != "out_of_range" {
			t.Fatalf("minute %d: %v", minute, err)
		}
	}
}

func TestLedgerConstraintsRejectInvalidStateAndWrongReportDay(t *testing.T) {
	svc, pool, cid, sid, pid, _ := fixture(t)
	ctx := context.Background()
	if _, err := svc.SetPolicy(ctx, cid, sid, PolicyInput{Enabled: true, DeadlineMinutes: 1380}); err != nil {
		t.Fatal(err)
	}
	var rid int64
	if err := pool.QueryRow(ctx, `INSERT INTO daily_reports(plan_id,student_id,report_date) VALUES($1,$2,'2026-12-15') RETURNING id`, pid, sid).Scan(&rid); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, sql, code string
		args            []any
	}{
		{"midnight policy", `INSERT INTO student_reporting_policies(student_id,effective_date,enabled,deadline_minutes,updated_by) VALUES($1,'2026-12-15',true,0,$2)`, "23514", []any{sid, cid}},
		{"duplicate day", `INSERT INTO report_obligations(student_id,plan_id,report_date,due_at) VALUES($1,$2,'2026-12-14','2026-12-14T23:00:00+03:30')`, "23505", []any{sid, pid}},
		{"wrong report day", `UPDATE report_obligations SET state='submitted',report_id=$1,submitted_at=now() WHERE plan_id=$2 AND report_date='2026-12-14'`, "23503", []any{rid, pid}},
		{"foreign student", `UPDATE report_obligations SET student_id=$1 WHERE plan_id=$2`, "23503", []any{sid + 999, pid}},
		{"empty waiver", `UPDATE report_obligations SET state='waived',waived_at=now(),waived_by=$1,waiver_reason='' WHERE plan_id=$2`, "23514", []any{cid, pid}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := pool.Exec(ctx, tt.sql, tt.args...)
			var pe *pgconn.PgError
			if !errors.As(err, &pe) || pe.Code != tt.code {
				t.Fatalf("expected %s, got %v", tt.code, err)
			}
		})
	}
}
