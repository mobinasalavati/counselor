package motivation

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"konkoor/internal/accountability"
	"konkoor/internal/domain"
	"konkoor/internal/store"
	"konkoor/internal/txn"
)

type ReviewInput struct {
	ReportRevision int64  `json:"report_revision"`
	Reaction       string `json:"reaction"`
	Message        string `json:"message"`
}
type Review struct {
	ReportRevision int64     `json:"report_revision"`
	Reaction       string    `json:"reaction"`
	Message        string    `json:"message"`
	CounselorName  string    `json:"counselor_name"`
	ReviewedAt     time.Time `json:"reviewed_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}
type ReviewView struct {
	Review         *Review `json:"review"`
	Current        bool    `json:"current"`
	ReportRevision int64   `json:"report_revision"`
}

func readReview(ctx context.Context, q *store.Queries, r store.DailyReport) (ReviewView, error) {
	out := ReviewView{ReportRevision: r.Revision}
	row, err := q.GetReportReview(ctx, r.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	out.Review = &Review{ReportRevision: row.ReportRevision, Reaction: row.Reaction, Message: row.Message, CounselorName: row.CounselorName, ReviewedAt: row.ReviewedAt.Time, UpdatedAt: row.UpdatedAt.Time}
	out.Current = row.ReportRevision == r.Revision
	return out, nil
}
func (s *Service) SaveReview(ctx context.Context, cid, pid int64, day string, in ReviewInput) (ReviewView, error) {
	if err := validateDate(day); err != nil {
		return ReviewView{}, err
	}
	fe := domain.FieldErrors{}
	message, code := domain.CleanText(in.Message, 1000, false)
	if code != "" {
		fe.Add("message", code)
	}
	if in.Reaction != "seen" && in.Reaction != "encourage" && in.Reaction != "discuss" {
		fe.Add("reaction", "invalid")
	}
	if in.ReportRevision < 1 {
		fe.Add("report_revision", "invalid")
	}
	if err := fe.Err(); err != nil {
		return ReviewView{}, err
	}
	var out ReviewView
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		p, err := s.counselorPlan(ctx, q, cid, pid)
		if err != nil {
			return err
		}
		r, err := q.LockReportForDay(ctx, store.LockReportForDayParams{PlanID: pid, StudentID: p.StudentID, ReportDate: date(day)})
		if err != nil {
			return missing(err)
		}
		if r.Revision != in.ReportRevision {
			return accountability.ErrReportRevision
		}
		err = q.SaveReportReview(ctx, store.SaveReportReviewParams{ReportID: r.ID, PlanID: pid, StudentID: p.StudentID, ReportDate: r.ReportDate, ReportRevision: r.Revision, CounselorID: cid, Reaction: in.Reaction, Message: message, AtTime: timestamp(s.now())})
		if err != nil {
			return err
		}
		out, err = readReview(ctx, q, r)
		return err
	})
	return out, err
}
func (s *Service) CounselorReview(ctx context.Context, cid, pid int64, day string) (ReviewView, error) {
	if err := validateDate(day); err != nil {
		return ReviewView{}, err
	}
	var out ReviewView
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		p, err := s.counselorPlan(ctx, q, cid, pid)
		if err != nil {
			return err
		}
		r, err := q.GetReportForDay(ctx, store.GetReportForDayParams{PlanID: pid, StudentID: p.StudentID, ReportDate: date(day)})
		if err != nil {
			return missing(err)
		}
		out, err = readReview(ctx, q, r)
		return err
	})
	return out, err
}
func (s *Service) StudentReview(ctx context.Context, sid, pid int64, day string) (ReviewView, error) {
	if err := validateDate(day); err != nil {
		return ReviewView{}, err
	}
	var out ReviewView
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		p, err := s.studentPlan(ctx, q, sid, pid)
		if err != nil {
			return err
		}
		if !p.ActivatedAt.Valid {
			return domain.ErrNotFound
		}
		r, err := q.GetReportForDay(ctx, store.GetReportForDayParams{PlanID: pid, StudentID: sid, ReportDate: date(day)})
		if err != nil {
			return missing(err)
		}
		out, err = readReview(ctx, q, r)
		return err
	})
	return out, err
}

type ExplanationInput struct {
	ContentHash string `json:"content_hash"`
	Message     string `json:"message"`
}
type Explanation struct {
	Message       string    `json:"message"`
	CounselorName string    `json:"counselor_name"`
	UpdatedAt     time.Time `json:"updated_at"`
}
type ExplanationView struct {
	Explanation *Explanation `json:"explanation"`
	ContentHash string       `json:"content_hash"`
	Current     bool         `json:"current"`
}

func readExplanation(ctx context.Context, q *store.Queries, p store.StudyPlan) (ExplanationView, error) {
	hash, err := q.PlanContentHash(ctx, store.PlanContentHashParams{PlanID: p.ID, StudentID: p.StudentID})
	if err != nil {
		return ExplanationView{}, err
	}
	out := ExplanationView{ContentHash: hash}
	row, err := q.GetPlanExplanation(ctx, store.GetPlanExplanationParams{PlanID: p.ID, StudentID: p.StudentID})
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	out.Explanation = &Explanation{Message: row.Message, CounselorName: row.CounselorName, UpdatedAt: row.UpdatedAt.Time}
	out.Current = row.ContentHash == hash
	return out, nil
}
func (s *Service) CounselorExplanation(ctx context.Context, cid, pid int64) (ExplanationView, error) {
	var out ExplanationView
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		p, err := s.counselorPlan(ctx, q, cid, pid)
		if err != nil {
			return err
		}
		out, err = readExplanation(ctx, q, p)
		return err
	})
	return out, err
}
func (s *Service) StudentExplanation(ctx context.Context, sid, pid int64) (ExplanationView, error) {
	var out ExplanationView
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		p, err := s.studentPlan(ctx, q, sid, pid)
		if err != nil {
			return err
		}
		if !p.ActivatedAt.Valid {
			return domain.ErrNotFound
		}
		out, err = readExplanation(ctx, q, p)
		return err
	})
	return out, err
}
func (s *Service) SaveExplanation(ctx context.Context, cid, pid int64, in ExplanationInput) (ExplanationView, error) {
	text, code := domain.CleanText(in.Message, 2000, true)
	if code != "" {
		return ExplanationView{}, &domain.ValidationError{Fields: map[string]string{"message": code}}
	}
	var out ExplanationView
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		p, err := s.counselorPlan(ctx, q, cid, pid)
		if err != nil {
			return err
		}
		if p.Status != "draft" && p.Status != "active" {
			return domain.Conflict("plan_not_editable", "این برنامه قابل ویرایش نیست")
		}
		archived, err := q.GetStudentArchivedState(ctx, p.StudentID)
		if err != nil {
			return err
		}
		if archived {
			return domain.ErrStudentArchived
		}
		current, err := readExplanation(ctx, q, p)
		if err != nil {
			return err
		}
		if current.ContentHash != in.ContentHash {
			return ErrPlanChanged
		}
		if err := q.SavePlanExplanation(ctx, store.SavePlanExplanationParams{PlanID: pid, StudentID: p.StudentID, CounselorID: cid, ContentHash: current.ContentHash, Message: text, AtTime: timestamp(s.now())}); err != nil {
			return err
		}
		out, err = readExplanation(ctx, q, p)
		return err
	})
	return out, err
}
