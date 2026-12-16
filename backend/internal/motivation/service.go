// Package motivation adds optional motivation without becoming a prerequisite for report submission.
package motivation

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"konkoor/internal/accountability"
	"konkoor/internal/domain"
	"konkoor/internal/store"
)

var (
	ErrDraftConflict = domain.Conflict("draft_changed", "پیش‌نویس در دستگاه دیگری تغییر کرده است؛ هر دو نسخه را مرور کنید")
	ErrPlanChanged   = domain.Conflict("plan_content_changed", "برنامه تغییر کرده است؛ نسخهٔ ذخیره‌شده را مرور کنید")
)

type Options struct {
	Location   *time.Location
	CutoffHour int
	Now        func() time.Time
}
type Service struct {
	pool   *pgxpool.Pool
	q      *store.Queries
	loc    *time.Location
	cutoff int
	now    func() time.Time
}

func New(pool *pgxpool.Pool, o Options) *Service {
	if o.Location == nil || o.CutoffHour < 0 || o.CutoffHour > 23 {
		panic("motivation: invalid location/cutoff")
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	return &Service{pool: pool, q: store.New(pool), loc: o.Location, cutoff: o.CutoffHour, now: o.Now}
}
func date(value string) pgtype.Date { t, _ := time.Parse(dateLayout, value); return domain.PgDate(t) }
func timestamp(value time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: value, Valid: true}
}
func missing(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	return err
}
func validateDate(value string) error {
	if _, ok := domain.ParseDate(value); !ok {
		return &domain.ValidationError{Fields: map[string]string{"date": "invalid_date"}}
	}
	return nil
}
func (s *Service) studentPlan(ctx context.Context, q *store.Queries, sid, pid int64) (store.StudyPlan, error) {
	archived, err := accountability.LockStudent(ctx, q, sid, false)
	if err != nil {
		return store.StudyPlan{}, err
	}
	if archived {
		return store.StudyPlan{}, domain.ErrStudentArchived
	}
	p, err := q.LockAccountabilityPlanShare(ctx, store.LockAccountabilityPlanShareParams{ID: pid, StudentID: sid})
	if err != nil {
		return p, missing(err)
	}
	// A plan that was never activated is invisible to the student, exactly like the plan detail route.
	if !p.ActivatedAt.Valid {
		return store.StudyPlan{}, domain.ErrNotFound
	}
	return p, nil
}
func (s *Service) counselorPlan(ctx context.Context, q *store.Queries, cid, pid int64) (store.StudyPlan, error) {
	p, err := q.GetPlanForCounselor(ctx, store.GetPlanForCounselorParams{ID: pid, CounselorID: cid})
	if err != nil {
		return p, missing(err)
	}
	if _, err = accountability.LockOwnedStudent(ctx, q, cid, p.StudentID, false); err != nil {
		return p, err
	}
	p, err = q.LockPlanForCounselor(ctx, store.LockPlanForCounselorParams{ID: pid, CounselorID: cid})
	return p, missing(err)
}
