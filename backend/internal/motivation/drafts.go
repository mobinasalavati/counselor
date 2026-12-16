package motivation

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"konkoor/internal/accountability"
	"konkoor/internal/domain"
	"konkoor/internal/reporting"
	"konkoor/internal/store"
	"konkoor/internal/txn"
)

// maxDraftDataBytes keeps a draft (plus its small envelope) under the 64 KiB request-body limit,
// so an oversized draft is a validation error rather than a 413. The report_drafts table allows
// 128 KiB because jsonb normalises whitespace, so the stored text can be a little longer.
const maxDraftDataBytes = 60 << 10

type DraftInput struct {
	Revision           int64           `json:"revision"`
	BaseReportRevision int64           `json:"base_report_revision"`
	TaskRevision       string          `json:"task_revision"`
	Data               json.RawMessage `json:"data"`
}
type Draft struct {
	PlanID             int64           `json:"plan_id"`
	Date               string          `json:"date"`
	Revision           int64           `json:"revision"`
	BaseReportRevision int64           `json:"base_report_revision"`
	TaskRevision       string          `json:"task_revision"`
	Data               json.RawMessage `json:"data"`
	UpdatedAt          time.Time       `json:"updated_at"`
}
type DraftEnvelope struct {
	Report         *reporting.Report `json:"report"`
	Draft          *Draft            `json:"draft"`
	Editable       bool              `json:"editable"`
	ExpiresAt      *time.Time        `json:"expires_at"`
	ReportRevision int64             `json:"report_revision"`
}

func draftView(row store.ReportDraft) *Draft {
	return &Draft{PlanID: row.PlanID, Date: domain.DateString(row.ReportDate), Revision: row.Revision, BaseReportRevision: row.BaseReportRevision, TaskRevision: row.TaskRevision, Data: json.RawMessage(row.Data), UpdatedAt: row.UpdatedAt.Time}
}
func sameJSON(a, b []byte) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	return reflect.DeepEqual(x, y)
}

// The same day lock is used by both final report writers. A delayed autosave must recheck its base.
func (s *Service) draftContext(ctx context.Context, q *store.Queries, sid, pid int64, day string, write bool) (DraftEnvelope, pgtype.Timestamptz, error) {
	var out DraftEnvelope
	var expiry pgtype.Timestamptz
	p, err := s.studentPlan(ctx, q, sid, pid)
	if err != nil {
		return out, expiry, err
	}
	obligations, err := q.ListPlanObligations(ctx, pid)
	if err != nil {
		return out, expiry, err
	}
	var duty *store.ReportObligation
	for _, o := range obligations {
		if domain.DateString(o.ReportDate) == day && o.State != "cancelled" {
			v := o
			duty = &v
			break
		}
	}
	if write && duty != nil {
		locked, err := q.LockReportObligation(ctx, store.LockReportObligationParams{ID: duty.ID, StudentID: sid})
		if err != nil {
			return out, expiry, err
		}
		duty = &locked
	}
	if write {
		if err := q.LockReportDay(ctx, store.LockReportDayParams{PlanID: pid, ReportDate: date(day)}); err != nil {
			return out, expiry, err
		}
	}
	now := s.now()
	today := now.In(s.loc).Format(dateLayout)
	earliest := parseDay(today, s.loc)
	if now.In(s.loc).Hour() < s.cutoff {
		earliest = earliest.AddDate(0, 0, -1)
	}
	out.Editable = p.Status == "active" && day >= domain.DateString(p.StartDate) && day <= domain.DateString(p.EndDate) && day <= today && day >= earliest.Format(dateLayout)
	expiry = timestamp(parseDay(day, s.loc).AddDate(0, 0, 1).Add(time.Duration(s.cutoff)*time.Hour).AddDate(0, 0, 7))
	if duty != nil {
		out.Editable = p.Status == "active" && day <= today && (duty.State == "open" || (duty.State == "submitted" && now.Before(duty.DueAt.Time)))
		if duty.State == "open" && p.Status == "active" {
			expiry = pgtype.Timestamptz{}
		} else {
			anchor := duty.DueAt.Time
			if duty.WaivedAt.Valid {
				anchor = duty.WaivedAt.Time
			}
			expiry = timestamp(anchor.AddDate(0, 0, 7))
		}
	}
	r, err := q.GetReportForDay(ctx, store.GetReportForDayParams{PlanID: pid, StudentID: sid, ReportDate: date(day)})
	if err == nil {
		out.ReportRevision = r.Revision
		out.Report, err = reporting.ReadReceipt(ctx, q, r)
		if err != nil {
			return out, expiry, err
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return out, expiry, err
	}
	if expiry.Valid {
		v := expiry.Time
		out.ExpiresAt = &v
	}
	return out, expiry, nil
}
func (s *Service) GetDraft(ctx context.Context, sid, pid int64, day string) (DraftEnvelope, error) {
	if err := validateDate(day); err != nil {
		return DraftEnvelope{}, err
	}
	var out DraftEnvelope
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		var err error
		out, _, err = s.draftContext(ctx, q, sid, pid, day, false)
		if err != nil {
			return err
		}
		row, err := q.GetReportDraft(ctx, store.GetReportDraftParams{StudentID: sid, PlanID: pid, ReportDate: date(day)})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if row.ExpiresAt.Valid {
			v := row.ExpiresAt.Time
			out.ExpiresAt = &v
		}
		if !out.Editable && out.ExpiresAt != nil && !s.now().Before(*out.ExpiresAt) {
			return q.ConsumeReportDraft(ctx, store.ConsumeReportDraftParams{StudentID: sid, PlanID: pid, ReportDate: date(day)})
		}
		if row.BaseReportRevision < out.ReportRevision {
			return nil
		}
		out.Draft = draftView(row)
		return nil
	})
	return out, err
}
func (s *Service) SaveDraft(ctx context.Context, sid, pid int64, day string, in DraftInput) (DraftEnvelope, error) {
	if err := validateDate(day); err != nil {
		return DraftEnvelope{}, err
	}
	var data struct {
		Values map[string]string `json:"values"`
		Kind   string            `json:"kind"`
	}
	if in.Revision < 0 || in.BaseReportRevision < 0 || len(in.TaskRevision) > 128 || len(in.Data) > maxDraftDataBytes || json.Unmarshal(in.Data, &data) != nil || data.Values == nil || len(data.Values) > 1000 || (data.Kind != "" && data.Kind != "tasks" && data.Kind != "no_study" && data.Kind != "unassigned") {
		return DraftEnvelope{}, &domain.ValidationError{Fields: map[string]string{"data": "invalid"}}
	}
	for _, v := range data.Values {
		if len(v) > 16384 {
			return DraftEnvelope{}, &domain.ValidationError{Fields: map[string]string{"data": "too_long"}}
		}
	}
	var out DraftEnvelope
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		var expiry pgtype.Timestamptz
		var err error
		out, expiry, err = s.draftContext(ctx, q, sid, pid, day, true)
		if err != nil {
			return err
		}
		if !out.Editable {
			return accountability.ErrReportFinalized
		}
		if out.ReportRevision != in.BaseReportRevision {
			return accountability.ErrReportRevision
		}
		row, err := q.GetReportDraft(ctx, store.GetReportDraftParams{StudentID: sid, PlanID: pid, ReportDate: date(day)})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err == nil && row.BaseReportRevision == in.BaseReportRevision && row.TaskRevision == in.TaskRevision && sameJSON(row.Data, in.Data) {
			out.Draft = draftView(row)
			return nil
		}
		if (err == nil && row.Revision != in.Revision) || (errors.Is(err, pgx.ErrNoRows) && in.Revision != 0) {
			return ErrDraftConflict
		}
		saved, err := q.SaveReportDraft(ctx, store.SaveReportDraftParams{StudentID: sid, PlanID: pid, ReportDate: date(day), BaseReportRevision: in.BaseReportRevision, TaskRevision: in.TaskRevision, Data: in.Data, AtTime: timestamp(s.now()), ExpiresAt: expiry})
		if err != nil {
			return err
		}
		out.Draft = draftView(saved)
		return nil
	})
	return out, err
}
func (s *Service) Drafts(ctx context.Context, sid int64) ([]DraftEnvelope, error) {
	if archived, err := accountability.LockStudent(ctx, s.q, sid, false); err != nil {
		return nil, err
	} else if archived {
		return nil, domain.ErrStudentArchived
	}
	rows, err := s.q.ListReportDrafts(ctx, sid)
	if err != nil {
		return nil, err
	}
	out := []DraftEnvelope{}
	for _, row := range rows {
		d, err := s.GetDraft(ctx, sid, row.PlanID, domain.DateString(row.ReportDate))
		if err != nil {
			return nil, err
		}
		if d.Draft != nil {
			out = append(out, d)
		}
	}
	return out, nil
}
