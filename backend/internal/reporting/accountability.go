package reporting

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"konkoor/internal/accountability"
	"konkoor/internal/domain"
	"konkoor/internal/numeric"
	"konkoor/internal/store"
	"konkoor/internal/txn"
	"reflect"
	"sort"
)

type RecoveryTask struct {
	ID          int64  `json:"id"`
	SubjectID   int64  `json:"subject_id"`
	SubjectName string `json:"subject_name"`
	Title       string `json:"title"`
	TaskType    string `json:"task_type"`
	Unit        string `json:"unit"`
}
type ObligationForm struct {
	Obligation   accountability.Obligation `json:"obligation"`
	TaskRevision string                    `json:"task_revision"`
	Tasks        []RecoveryTask            `json:"tasks"`
	Report       *Report                   `json:"report"`
	Editable     bool                      `json:"editable"`
}
type ObligationInput struct {
	ActivityKind   string       `json:"activity_kind"`
	TaskRevision   string       `json:"task_revision"`
	ReportRevision int64        `json:"report_revision"`
	Note           *string      `json:"note"`
	Entries        []EntryInput `json:"entries"`
}

func recoveryTasks(ctx context.Context, q *store.Queries, pid, sid int64) ([]RecoveryTask, string, error) {
	rows, err := q.ListRecoveryTasks(ctx, store.ListRecoveryTasksParams{PlanID: pid, StudentID: sid})
	if err != nil {
		return nil, "", err
	}
	tasks := make([]RecoveryTask, 0, len(rows))
	for _, t := range rows {
		tasks = append(tasks, RecoveryTask{t.ID, t.SubjectID, t.SubjectName, t.Title, t.TaskType, t.Unit})
	}
	data, _ := json.Marshal(tasks)
	hash := sha256.Sum256(data)
	return tasks, hex.EncodeToString(hash[:]), nil
}
func obligationReceipt(ctx context.Context, q *store.Queries, row store.ReportObligation, sid int64) (*Report, error) {
	if !row.ReportID.Valid {
		return nil, nil
	}
	r, err := q.GetObligationReport(ctx, store.GetObligationReportParams{ID: row.ReportID.Int64, StudentID: sid})
	if err != nil {
		return nil, err
	}
	return ReadReceipt(ctx, q, r)
}
func (s *Service) ObligationForm(ctx context.Context, sid, id int64) (ObligationForm, error) {
	var out ObligationForm
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		archived, err := accountability.LockStudent(ctx, q, sid, false)
		if err != nil {
			return err
		}
		if archived {
			return domain.ErrStudentArchived
		}
		row, err := q.GetReportObligation(ctx, store.GetReportObligationParams{ID: id, StudentID: sid})
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrNotFound
		}
		if err != nil {
			return err
		}
		p, err := q.LockAccountabilityPlanShare(ctx, store.LockAccountabilityPlanShareParams{ID: row.PlanID, StudentID: sid})
		if err != nil {
			return err
		}
		row, err = q.LockReportObligation(ctx, store.LockReportObligationParams{ID: id, StudentID: sid})
		if err != nil {
			return err
		}
		if row.State == "cancelled" && !row.ReportID.Valid {
			return domain.ErrNotFound
		}
		now := s.now()
		out.Obligation = accountability.View(row, now)
		out.Tasks, out.TaskRevision, err = recoveryTasks(ctx, q, row.PlanID, sid)
		if err != nil {
			return err
		}
		out.Report, err = obligationReceipt(ctx, q, row, sid)
		if err != nil {
			return err
		}
		if row.State == "waived" {
			out.Tasks = []RecoveryTask{}
			out.TaskRevision = ""
		}
		if p.Status != "active" && out.Report != nil {
			needed := map[int64]bool{}
			for _, entry := range out.Report.Entries {
				needed[entry.TaskID] = true
			}
			filtered := []RecoveryTask{}
			for _, task := range out.Tasks {
				if needed[task.ID] {
					filtered = append(filtered, task)
				}
			}
			out.Tasks = filtered
		}
		today := now.In(s.loc).Format(domain.DateLayout)
		out.Editable = p.Status == "active" && out.Obligation.ReportDate <= today && (row.State == "open" || (row.State == "submitted" && now.Before(row.DueAt.Time)))
		return nil
	})
	return out, err
}
func normalizedReceipt(r Report) cleanedReport {
	in := UpsertInput{Note: r.Note, Entries: []EntryInput{}}
	for _, e := range r.Entries {
		item := EntryInput{TaskID: e.TaskID, Amount: e.Amount}
		if e.Minutes != nil {
			v := int(*e.Minutes)
			item.Minutes = &v
		}
		if e.Correct != nil {
			v := int(*e.Correct)
			item.Correct = &v
		}
		if e.Wrong != nil {
			v := int(*e.Wrong)
			item.Wrong = &v
		}
		if e.Blank != nil {
			v := int(*e.Blank)
			item.Blank = &v
		}
		in.Entries = append(in.Entries, item)
	}
	return cleanInput(in, domain.FieldErrors{})
}
func (s *Service) SubmitObligation(ctx context.Context, sid, id int64, in ObligationInput) (Report, error) {
	fe := domain.FieldErrors{}
	clean := cleanInput(UpsertInput{Note: in.Note, Entries: in.Entries}, fe)
	switch in.ActivityKind {
	case "tasks":
		positive := false
		for _, e := range clean.entries {
			if e.minutes > 0 || (e.hasAmount && numeric.ToFloat(e.amount) > 0) || e.correct+e.wrong+e.blank > 0 {
				positive = true
			}
		}
		if !positive {
			fe.Add("entries", "activity_required")
		}
	case "no_study", "unassigned":
		if !clean.note.Valid {
			fe.Add("note", "required")
		}
		if len(clean.entries) > 0 {
			fe.Add("entries", "must_be_empty")
		}
	default:
		fe.Add("activity_kind", "invalid")
	}
	if err := fe.Err(); err != nil {
		return Report{}, err
	}
	sort.Slice(clean.entries, func(i, j int) bool { return clean.entries[i].taskID < clean.entries[j].taskID })
	var out Report
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		archived, err := accountability.LockStudent(ctx, q, sid, false)
		if err != nil {
			return err
		}
		if archived {
			return domain.ErrStudentArchived
		}
		row, err := q.GetReportObligation(ctx, store.GetReportObligationParams{ID: id, StudentID: sid})
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrNotFound
		}
		if err != nil {
			return err
		}
		p, err := q.LockAccountabilityPlanShare(ctx, store.LockAccountabilityPlanShareParams{ID: row.PlanID, StudentID: sid})
		if err != nil {
			return err
		}
		row, err = q.LockReportObligation(ctx, store.LockReportObligationParams{ID: id, StudentID: sid})
		if err != nil {
			return err
		}
		if err := q.LockReportDay(ctx, store.LockReportDayParams{PlanID: row.PlanID, ReportDate: row.ReportDate}); err != nil {
			return err
		}
		saved, err := obligationReceipt(ctx, q, row, sid)
		if err != nil {
			return err
		}
		if saved != nil && saved.ActivityKind == in.ActivityKind && reflect.DeepEqual(normalizedReceipt(*saved), clean) {
			out = *saved
			return q.ConsumeReportDraft(ctx, store.ConsumeReportDraftParams{StudentID: sid, PlanID: row.PlanID, ReportDate: row.ReportDate})
		}
		now := s.now()
		if row.State == "waived" || row.State == "cancelled" || p.Status != "active" || (row.State == "submitted" && !now.Before(row.DueAt.Time)) {
			return accountability.ErrReportFinalized
		}
		if domain.DateString(row.ReportDate) > now.In(s.loc).Format(domain.DateLayout) {
			return &domain.ValidationError{Fields: map[string]string{"date": "in_the_future"}}
		}
		if saved != nil && saved.Revision != in.ReportRevision {
			return accountability.ErrReportRevision
		}
		_, revision, err := recoveryTasks(ctx, q, row.PlanID, sid)
		if err != nil {
			return err
		}
		if revision != in.TaskRevision {
			return accountability.ErrTaskRevision
		}
		if err := checkEntries(ctx, q, row.PlanID, sid, clean.entries); err != nil {
			return err
		}
		rep, err := q.SaveObligationReport(ctx, store.SaveObligationReportParams{PlanID: row.PlanID, StudentID: sid, ReportDate: row.ReportDate, Note: clean.note, ActivityKind: in.ActivityKind})
		if err != nil {
			return err
		}
		keep := make([]int64, 0, len(clean.entries))
		for _, e := range clean.entries {
			if _, err := q.UpsertTaskProgress(ctx, progressParams(rep.ID, row.PlanID, sid, e)); err != nil {
				return err
			}
			keep = append(keep, e.taskID)
		}
		if _, err := q.DeleteTaskProgressExcept(ctx, store.DeleteTaskProgressExceptParams{DailyReportID: rep.ID, PlanID: row.PlanID, KeepTaskIds: keep}); err != nil {
			return err
		}
		if row.State == "open" {
			if _, err := q.FulfillReportObligation(ctx, store.FulfillReportObligationParams{ID: id, StudentID: sid, ReportID: pgtype.Int8{Int64: rep.ID, Valid: true}, AtTime: pgtype.Timestamptz{Time: now, Valid: true}}); err != nil {
				return err
			}
		}
		entries, err := q.ListProgressForReports(ctx, store.ListProgressForReportsParams{ReportIds: []int64{rep.ID}, StudentID: sid})
		if err != nil {
			return err
		}
		out = reportView(rep, entries)
		return q.ConsumeReportDraft(ctx, store.ConsumeReportDraftParams{StudentID: sid, PlanID: row.PlanID, ReportDate: row.ReportDate})
	})
	return out, err
}
