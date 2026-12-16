package reporting

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"konkoor/internal/accountability"
	"konkoor/internal/domain"
	"konkoor/internal/numeric"
	"konkoor/internal/store"
	"konkoor/internal/txn"
)

// Entry is one task's recorded progress for the day: Amount for a study task, the three counts for a
// test task; the other side is null.
type Entry struct {
	TaskID  int64    `json:"task_id"`
	Amount  *float64 `json:"amount"`
	Correct *int32   `json:"correct"`
	Wrong   *int32   `json:"wrong"`
	Blank   *int32   `json:"blank"`
	Minutes *int32   `json:"minutes"`
}

// Report is a student's daily report as the student sees it. Entries is never nil and is ordered by
// task_id. It carries neither the student id nor the report row id.
type Report struct {
	Feedback     *ReportFeedback `json:"feedback,omitempty"`
	ActivityKind string          `json:"activity_kind"`
	Revision     int64           `json:"revision"`
	PlanID       int64           `json:"plan_id"`
	ReportDate   string          `json:"report_date"`
	Note         *string         `json:"note"`
	Entries      []Entry         `json:"entries"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

type ReviewReceipt struct {
	ReportRevision int64     `json:"report_revision"`
	Reaction       string    `json:"reaction"`
	Message        string    `json:"message"`
	CounselorName  string    `json:"counselor_name"`
	ReviewedAt     time.Time `json:"reviewed_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}
type ReportFeedback struct {
	Review         *ReviewReceipt `json:"review"`
	Current        bool           `json:"current"`
	ReportRevision int64          `json:"report_revision"`
}

// ReadReceipt returns one authenticated report's accepted version for conflict review.
func ReadReceipt(ctx context.Context, q *store.Queries, r store.DailyReport) (*Report, error) {
	rows, err := q.ListProgressForReports(ctx, store.ListProgressForReportsParams{ReportIds: []int64{r.ID}, StudentID: r.StudentID})
	if err != nil {
		return nil, err
	}
	out := reportView(r, rows)
	view := &ReportFeedback{ReportRevision: r.Revision}
	review, err := q.GetReportReview(ctx, r.ID)
	if err == nil {
		view.Review = &ReviewReceipt{ReportRevision: review.ReportRevision, Reaction: review.Reaction, Message: review.Message, CounselorName: review.CounselorName, ReviewedAt: review.ReviewedAt.Time, UpdatedAt: review.UpdatedAt.Time}
		view.Current = review.ReportRevision == r.Revision
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	out.Feedback = view
	return &out, nil
}

// Upsert writes the student's report for date on their active plan, replacing that day's entries in
// full (an entry left out is deleted, so a resubmission never double counts).
//
// Order of checks: pure input (date format and window, note, entries) all at once; then, under the
// student FOR SHARE and plan FOR SHARE locks, archived/unknown student, no active plan, the plan range,
// and the entries against the plan's tasks. The plan lock is taken before the date is compared with the
// range so a concurrent date edit or cancel is either waited for or waits for this report.
func (s *Service) Upsert(ctx context.Context, studentID int64, date string, in UpsertInput) (Report, error) {
	now := s.now()
	today := tehranToday(now, s.loc)
	earliest := earliestWritable(now, s.loc, s.cutoff)
	fe := domain.FieldErrors{}
	d, ok := domain.ParseDate(date)
	if ok {
		if _, err := s.q.FindActiveReportObligation(ctx, store.FindActiveReportObligationParams{StudentID: studentID, ReportDate: domain.PgDate(d)}); err == nil {
			return Report{}, accountability.ErrUpdatedForm
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return Report{}, err
		}
	}
	if !ok {
		fe.Add("date", "invalid_date")
	} else if code := dateProblem(d, today, earliest); code != "" {
		fe.Add("date", code)
	}
	clean := cleanInput(in, fe)
	if err := fe.Err(); err != nil {
		return Report{}, err
	}

	var out Report
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		archived, err := q.LockStudentShare(ctx, studentID)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock student: %w", err)
		}
		if archived {
			return domain.ErrStudentArchived
		}

		plan, err := q.LockActivePlanShareForStudent(ctx, studentID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrPlanNotActive
		}
		if err != nil {
			return fmt.Errorf("lock active plan: %w", err)
		}
		if d.Before(plan.StartDate.Time) || d.After(plan.EndDate.Time) {
			return &domain.ValidationError{Fields: map[string]string{"date": "outside_plan_range"}}
		}
		if _, err := q.FindActiveReportObligation(ctx, store.FindActiveReportObligationParams{StudentID: studentID, ReportDate: domain.PgDate(d)}); err == nil {
			return accountability.ErrUpdatedForm
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		blocked, err := q.HasOverdueReports(ctx, store.HasOverdueReportsParams{StudentID: studentID, AtTime: pgtype.Timestamptz{Time: s.now(), Valid: true}})
		if err != nil {
			return err
		}
		if blocked {
			return accountability.ErrReportRequired
		}

		if err := checkEntries(ctx, q, plan.ID, studentID, clean.entries); err != nil {
			return err
		}
		sort.Slice(clean.entries, func(i, j int) bool { return clean.entries[i].taskID < clean.entries[j].taskID })

		if err := q.LockReportDay(ctx, store.LockReportDayParams{PlanID: plan.ID, ReportDate: domain.PgDate(d)}); err != nil {
			return err
		}
		previous, readErr := q.LockReportForDay(ctx, store.LockReportForDayParams{PlanID: plan.ID, StudentID: studentID, ReportDate: domain.PgDate(d)})
		if readErr != nil && !errors.Is(readErr, pgx.ErrNoRows) {
			return readErr
		}
		if readErr == nil {
			rows, err := q.ListProgressForReports(ctx, store.ListProgressForReportsParams{ReportIds: []int64{previous.ID}, StudentID: studentID})
			if err != nil {
				return err
			}
			saved := reportView(previous, rows)
			if reflect.DeepEqual(normalizedReceipt(saved), clean) {
				out = saved
				return q.ConsumeReportDraft(ctx, store.ConsumeReportDraftParams{StudentID: studentID, PlanID: plan.ID, ReportDate: domain.PgDate(d)})
			}
			if in.ReportRevision != nil && *in.ReportRevision != previous.Revision {
				return accountability.ErrReportRevision
			}
		} else if in.ReportRevision != nil && *in.ReportRevision != 0 {
			return accountability.ErrReportRevision
		}
		rep, err := q.UpsertDailyReport(ctx, store.UpsertDailyReportParams{
			PlanID:     plan.ID,
			StudentID:  studentID,
			ReportDate: domain.PgDate(d),
			Note:       clean.note,
			Earliest:   domain.PgDate(earliest),
			Today:      domain.PgDate(today),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			// The plan is locked and every rule was checked above: the SQL guard disagreeing is a bug.
			return fmt.Errorf("upsert daily report: the database guard refused a report the service accepted: %w", err)
		}
		if err != nil {
			return fmt.Errorf("upsert daily report: %w", err)
		}

		keep := make([]int64, 0, len(clean.entries)) // never nil: a NULL array would delete nothing
		for _, e := range clean.entries {
			n, err := q.UpsertTaskProgress(ctx, progressParams(rep.ID, plan.ID, studentID, e))
			if err != nil {
				return fmt.Errorf("upsert task progress: %w", err)
			}
			if n == 0 {
				return fmt.Errorf("upsert task progress: task %d of plan %d was checked but not written", e.taskID, plan.ID)
			}
			keep = append(keep, e.taskID)
		}
		if _, err := q.DeleteTaskProgressExcept(ctx, store.DeleteTaskProgressExceptParams{
			DailyReportID: rep.ID, PlanID: plan.ID, KeepTaskIds: keep,
		}); err != nil {
			return fmt.Errorf("delete replaced task progress: %w", err)
		}

		rows, err := q.ListProgressForReports(ctx, store.ListProgressForReportsParams{
			ReportIds: []int64{rep.ID}, StudentID: studentID,
		})
		if err != nil {
			return fmt.Errorf("list task progress: %w", err)
		}
		out = reportView(rep, rows)
		return q.ConsumeReportDraft(ctx, store.ConsumeReportDraftParams{StudentID: studentID, PlanID: plan.ID, ReportDate: domain.PgDate(d)})
	})
	if err != nil {
		return Report{}, err
	}
	return out, nil
}

// checkEntries matches every entry with a task of the plan: an id that is not one of them (another
// student's, an old plan's, a missing one: all the same to the student) is unknown_task, and a shape
// that does not fit the task's type is shape_mismatch. All entry problems are returned together.
func checkEntries(ctx context.Context, q *store.Queries, planID, studentID int64, entries []cleanedEntry) error {
	tasks, err := q.ListTaskTypesForPlan(ctx, store.ListTaskTypesForPlanParams{PlanID: planID, StudentID: studentID})
	if err != nil {
		return fmt.Errorf("list plan tasks: %w", err)
	}
	typeOf := make(map[int64]string, len(tasks))
	for _, t := range tasks {
		typeOf[t.ID] = t.TaskType
	}
	fe := domain.FieldErrors{}
	for i, e := range entries {
		key := fmt.Sprintf("entries[%d]", i)
		taskType, ok := typeOf[e.taskID]
		switch {
		case !ok:
			fe.Add(key+".task_id", "unknown_task")
		case (taskType == "study") != e.hasAmount:
			fe.Add(key, "shape_mismatch")
		}
	}
	return fe.Err()
}

func progressParams(reportID, planID, studentID int64, e cleanedEntry) store.UpsertTaskProgressParams {
	p := store.UpsertTaskProgressParams{
		DailyReportID: reportID, TaskID: e.taskID, PlanID: planID, StudentID: studentID,
		Minutes: pgtype.Int4{Int32: e.minutes, Valid: true},
	}
	if e.hasAmount {
		p.Amount = e.amount
	} else {
		p.CorrectCount = pgtype.Int4{Int32: e.correct, Valid: true}
		p.WrongCount = pgtype.Int4{Int32: e.wrong, Valid: true}
		p.BlankCount = pgtype.Int4{Int32: e.blank, Valid: true}
	}
	return p
}

// reportView builds the student's view of one report from its row and its progress rows (already
// ordered by task_id by ListProgressForReports).
func reportView(r store.DailyReport, rows []store.ListProgressForReportsRow) Report {
	out := Report{
		ActivityKind: r.ActivityKind, Revision: r.Revision,
		PlanID:     r.PlanID,
		ReportDate: domain.DateString(r.ReportDate),
		Entries:    make([]Entry, 0, len(rows)),
		CreatedAt:  r.CreatedAt.Time,
		UpdatedAt:  r.UpdatedAt.Time,
	}
	if r.Note.Valid {
		note := r.Note.String
		out.Note = &note
	}
	for _, row := range rows {
		if row.DailyReportID != r.ID {
			continue
		}
		out.Entries = append(out.Entries, entryView(row))
	}
	return out
}

func entryView(row store.ListProgressForReportsRow) Entry {
	e := Entry{TaskID: row.TaskID}
	if row.Amount.Valid {
		a := numeric.ToFloat(row.Amount)
		e.Amount = &a
	}
	e.Correct = int4Ptr(row.CorrectCount)
	e.Wrong = int4Ptr(row.WrongCount)
	e.Blank = int4Ptr(row.BlankCount)
	e.Minutes = int4Ptr(row.Minutes)
	return e
}

func int4Ptr(v pgtype.Int4) *int32 {
	if !v.Valid {
		return nil
	}
	n := v.Int32
	return &n
}
