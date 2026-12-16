// Package accountability owns prospective nightly-report policies and their obligation ledger.
// Every writer locks student -> plan -> obligation/report -> task; reads never generate debts.
package accountability

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"konkoor/internal/domain"
	"konkoor/internal/store"
	"konkoor/internal/txn"
)

var (
	ErrReportRequired          = domain.Conflict("report_required", "ابتدا گزارش‌های معوق را تکمیل کنید")
	ErrUnsettled               = domain.Conflict("report_obligations_unresolved", "پیش از پایان یا جایگزینی برنامه، گزارش‌های لازم را ثبت یا با دلیل معاف کنید")
	ErrObligationsOutsideRange = domain.Conflict("report_obligations_outside_range", "پیش از تغییر بازه، روزهای خارج‌شونده را تعیین تکلیف کنید")
	ErrReportFinalized         = domain.Conflict("report_finalized", "این گزارش نهایی شده و قابل تغییر نیست")
	ErrTaskRevision            = domain.Conflict("report_tasks_changed", "تسک‌های برنامه تغییر کرده‌اند؛ ورودی‌ها را مرور کنید و دوباره بفرستید")
	ErrReportRevision          = domain.Conflict("report_changed", "گزارش در جای دیگری تغییر کرده؛ آخرین نسخه را مرور کنید")
	ErrUpdatedForm             = domain.Conflict("report_form_updated", "برای این روز از فرم گزارش شبانه استفاده کنید")
)

type Options struct {
	Location *time.Location
	Now      func() time.Time
}
type Service struct {
	pool *pgxpool.Pool
	q    *store.Queries
	loc  *time.Location
	now  func() time.Time
}

func New(pool *pgxpool.Pool, opts Options) *Service {
	if opts.Location == nil {
		panic("accountability: Location is required")
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Service{pool: pool, q: store.New(pool), loc: opts.Location, now: opts.Now}
}

type PolicyInput struct {
	Enabled         bool `json:"enabled"`
	DeadlineMinutes int  `json:"deadline_minutes"`
}
type Policy struct {
	PolicyInput
	EffectiveDate string `json:"effective_date"`
}
type Obligation struct {
	ID           int64      `json:"id"`
	PlanID       int64      `json:"plan_id"`
	ReportDate   string     `json:"report_date"`
	DueAt        time.Time  `json:"due_at"`
	State        string     `json:"state"`
	SubmittedAt  *time.Time `json:"submitted_at"`
	WaiverReason *string    `json:"waiver_reason"`
}
type Status struct {
	ServerTime    time.Time    `json:"server_time"`
	Today         string       `json:"today"`
	CurrentPolicy Policy       `json:"current_policy"`
	PendingPolicy *Policy      `json:"pending_policy"`
	Obligations   []Obligation `json:"obligations"`
	Blocked       bool         `json:"blocked"`
	OverdueCount  int          `json:"overdue_count"`
	OnTimeCount   int          `json:"on_time_count"`
	DueCount      int          `json:"due_count"`
	AdherencePct  *float64     `json:"adherence_pct"`
	Reminder      *Obligation  `json:"reminder"`
	NextCheckAt   *time.Time   `json:"next_check_at"`
}

func pgDate(day string) pgtype.Date {
	d, _ := time.Parse(domain.DateLayout, day)
	return domain.PgDate(d)
}
func pgTime(at time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: at, Valid: true} }
func policyAt(rows []store.StudentReportingPolicy, day string) Policy {
	p := Policy{PolicyInput: PolicyInput{DeadlineMinutes: 1380}}
	for _, row := range rows {
		date := domain.DateString(row.EffectiveDate)
		if date > day {
			break
		}
		p = Policy{PolicyInput: PolicyInput{Enabled: row.Enabled, DeadlineMinutes: int(row.DeadlineMinutes)}, EffectiveDate: date}
	}
	return p
}
func View(row store.ReportObligation, now time.Time) Obligation {
	o := Obligation{ID: row.ID, PlanID: row.PlanID, ReportDate: domain.DateString(row.ReportDate), DueAt: row.DueAt.Time, State: row.State}
	if row.State == "open" {
		o.State = OpenState(now, o.DueAt)
	}
	if row.SubmittedAt.Valid {
		at := row.SubmittedAt.Time
		o.SubmittedAt = &at
		o.State = "late"
		if at.Before(o.DueAt) {
			o.State = "on_time"
		}
	}
	if row.WaiverReason.Valid {
		reason := row.WaiverReason.String
		o.WaiverReason = &reason
	}
	return o
}
func (s *Service) status(ctx context.Context, q *store.Queries, sid int64) (Status, error) {
	now := s.now()
	today := now.In(s.loc).Format(domain.DateLayout)
	policies, err := q.ListReportingPolicies(ctx, sid)
	if err != nil {
		return Status{}, err
	}
	rows, err := q.ListStudentObligations(ctx, sid)
	if err != nil {
		return Status{}, err
	}
	out := Status{ServerTime: now, Today: today, CurrentPolicy: policyAt(policies, today), Obligations: []Obligation{}}
	next := func(at time.Time) {
		if at.After(now) && (out.NextCheckAt == nil || at.Before(*out.NextCheckAt)) {
			a := at
			out.NextCheckAt = &a
		}
	}
	if out.CurrentPolicy.Enabled {
		next(Deadline(now.In(s.loc).AddDate(0, 0, 1).Format(domain.DateLayout), 0, s.loc))
	}
	for _, p := range policies {
		if domain.DateString(p.EffectiveDate) > today {
			pnext := Policy{PolicyInput: PolicyInput{Enabled: p.Enabled, DeadlineMinutes: int(p.DeadlineMinutes)}, EffectiveDate: domain.DateString(p.EffectiveDate)}
			out.PendingPolicy = &pnext
			next(Deadline(pnext.EffectiveDate, 0, s.loc))
			break
		}
	}
	for _, row := range rows {
		o := View(row, now)
		out.Obligations = append(out.Obligations, o)
		if o.State == "overdue" {
			out.OverdueCount++
		}
		if o.State == "reminder" && out.Reminder == nil {
			copy := o
			out.Reminder = &copy
		}
		if row.State == "open" {
			next(o.DueAt.Add(-30 * time.Minute))
			next(o.DueAt)
		}
		if row.State == "submitted" {
			next(o.DueAt)
		}
		if (row.State == "open" || row.State == "submitted") && !now.Before(o.DueAt) {
			out.DueCount++
			if o.State == "on_time" {
				out.OnTimeCount++
			}
		}
	}
	out.Blocked = out.OverdueCount > 0
	if out.DueCount > 0 {
		pct := math.Round(float64(out.OnTimeCount)/float64(out.DueCount)*10000) / 100
		out.AdherencePct = &pct
	}
	return out, nil
}
func (s *Service) ForStudent(ctx context.Context, sid int64) (Status, error) {
	archived, err := s.q.LockStudentShare(ctx, sid)
	if errors.Is(err, pgx.ErrNoRows) {
		return Status{}, domain.ErrNotFound
	}
	if err != nil {
		return Status{}, err
	}
	if archived {
		return Status{}, domain.ErrStudentArchived
	}
	return s.status(ctx, s.q, sid)
}
func (s *Service) ForCounselor(ctx context.Context, cid, sid int64) (Status, error) {
	_, err := s.q.GetOwnedStudentState(ctx, store.GetOwnedStudentStateParams{ID: sid, CounselorID: cid})
	if errors.Is(err, pgx.ErrNoRows) {
		return Status{}, domain.ErrNotFound
	}
	if err != nil {
		return Status{}, err
	}
	return s.status(ctx, s.q, sid)
}
func (s *Service) CheckAccess(ctx context.Context, sid int64) error {
	blocked, err := s.q.HasOverdueReports(ctx, store.HasOverdueReportsParams{StudentID: sid, AtTime: pgTime(s.now())})
	if err != nil {
		return err
	}
	if blocked {
		return ErrReportRequired
	}
	return nil
}
func (s *Service) SetPolicy(ctx context.Context, cid, sid int64, in PolicyInput) (Status, error) {
	if in.DeadlineMinutes < 1 || in.DeadlineMinutes > 1439 {
		return Status{}, &domain.ValidationError{Fields: map[string]string{"deadline_minutes": "out_of_range"}}
	}
	var out Status
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		archived, err := LockOwnedStudent(ctx, q, cid, sid, true)
		if err != nil {
			return err
		}
		if archived {
			return domain.ErrStudentArchived
		}
		now := s.now()
		effective := now.In(s.loc).AddDate(0, 0, 1).Format(domain.DateLayout)
		if err := q.SetReportingPolicy(ctx, store.SetReportingPolicyParams{StudentID: sid, EffectiveDate: pgDate(effective), Enabled: in.Enabled, DeadlineMinutes: int32(in.DeadlineMinutes), UpdatedBy: cid}); err != nil {
			return err
		}
		plan, err := q.GetActivePlanForStudentSelf(ctx, sid)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err == nil {
			if _, err := q.LockPlanForCounselor(ctx, store.LockPlanForCounselorParams{ID: plan.ID, CounselorID: cid}); err != nil {
				return err
			}
			if err := SyncPlan(ctx, q, plan.ID, sid, now, s.loc); err != nil {
				return err
			}
		}
		out, err = s.status(ctx, q, sid)
		return err
	})
	return out, err
}
