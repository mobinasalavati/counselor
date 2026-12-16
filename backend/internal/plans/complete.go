package plans

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"konkoor/internal/accountability"
	"konkoor/internal/analytics"
	"konkoor/internal/domain"
	"konkoor/internal/store"
	"konkoor/internal/txn"
)

// Completion is the answer of Complete: the closed plan and the analysis stored with it.
type Completion struct {
	Plan     Plan                   `json:"plan"`
	Analysis analytics.PlanAnalysis `json:"analysis"`
}

// Complete closes an active plan at today (Tehran) and stores its numeric analysis in the same
// transaction (spec §9 step 1, §6).
//
// Precedence: a plan that is not the counselor's is domain.ErrNotFound; a plan that is not active is
// ErrPlanNotCompletable (plan_not_active) with Details {"status": <current status>}; an active plan whose
// start_date is after today is ErrPlanNotStarted (it never ran: cancel it instead). An archived student's
// plan can be completed. A plan closed before its end_date stores today as end_date and the original
// end in planned_end_date (see completeLocked).
//
// The plan row is locked FOR UPDATE. Report upserts hold it FOR SHARE, so a report in flight commits first
// and is counted, and a report that arrives during the completion waits and then gets plan_not_active.
// After completion no report can be written for the plan, including today's and the day before's until the cutoff.
//
// With Options.Notes the analysis is stored with ai_status 'pending' and, once the transaction committed,
// the notes are written and the stored analysis is reloaded into the answer (always 200: the notes ending
// 'failed' does not undo the completion). Without it the analysis is stored as 'skipped'.
func (s *Service) Complete(ctx context.Context, counselorID, id int64) (Completion, error) {
	aiStatus := "skipped"
	if s.notes != nil {
		aiStatus = "pending"
	}
	var out Completion
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		p, err := lockPlan(ctx, q, counselorID, id)
		if err != nil {
			return err
		}
		if !CanTransition(p.Status, StatusCompleted) {
			return ErrPlanNotCompletable.With(map[string]any{"status": p.Status})
		}
		reference := s.now()
		cutoff := domain.TodayIn(reference, s.loc)
		if cutoff.Before(p.StartDate.Time) {
			return ErrPlanNotStarted
		}
		row, a, err := s.completeLocked(ctx, q, counselorID, p, cutoff, reference, aiStatus)
		if err != nil {
			return err
		}
		out = Completion{Plan: planView(row), Analysis: a}
		return nil
	})
	if err != nil {
		return Completion{}, err
	}
	if s.notes != nil {
		// The plan is closed and committed: the notes (a provider call of up to the AI timeout) run with
		// no lock held, and a client that gives up now must not abandon them half-way. Whatever they
		// end with (ok or failed) is the answer; a failed run never fails the completion (spec §8-7).
		bg := context.WithoutCancel(ctx)
		s.notes.WriteNotes(bg, counselorID, id)
		stored, ok, err := analytics.LoadStored(bg, s.q, counselorID, id)
		if err == nil && ok {
			out.Analysis = stored
		} else {
			// Keep the analysis stored by the transaction ('pending'): the plan is completed either way.
			// Only the plan id and the error are logged, never a prompt or a reply.
			s.log.Warn("plans: reload the analysis after the notes", "plan_id", id, "found", ok, "err", err)
		}
	}
	return out, nil
}

// completeLocked completes the active plan p, which the caller has locked FOR UPDATE in q's transaction,
// at cutoff (the last day it counts as having run): end_date = min(end_date, cutoff), and planned_end_date
// keeps the original end_date when that shortens the range (CompletePlanForCounselor). The caller has
// already refused cutoff < start_date. A report of the plan dated after cutoff makes the UPDATE match no
// row: ErrReportsOutsideRange. Then the analysis is computed on the updated row and written; the returned
// analysis is the stored one (Stored true, AIStatus aiStatus).
func (s *Service) completeLocked(ctx context.Context, q *store.Queries, counselorID int64, p store.StudyPlan, cutoff, reference time.Time, aiStatus string) (store.StudyPlan, analytics.PlanAnalysis, error) {
	today := reference.In(s.loc).Format(domain.DateLayout)
	if err := accountability.CheckClosure(ctx, q, p.ID, today); err != nil {
		return store.StudyPlan{}, analytics.PlanAnalysis{}, err
	}
	if err := accountability.CancelFuture(ctx, q, p.ID, today); err != nil {
		return store.StudyPlan{}, analytics.PlanAnalysis{}, err
	}
	row, err := q.CompletePlanForCounselor(ctx, store.CompletePlanForCounselorParams{
		Cutoff: domain.PgDate(cutoff), ID: p.ID, CounselorID: counselorID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		// p is locked, active and owned, so only the reports-after-cutoff guard can match nothing.
		return store.StudyPlan{}, analytics.PlanAnalysis{}, ErrReportsOutsideRange
	}
	if err != nil {
		return store.StudyPlan{}, analytics.PlanAnalysis{}, wrap("complete plan", err)
	}

	ref := analytics.PlanRef{
		ID: row.ID, StudentID: row.StudentID, Start: row.StartDate.Time, End: row.EndDate.Time, Status: row.Status,
	}
	if row.PlannedEndDate.Valid {
		planned := row.PlannedEndDate.Time
		ref.PlannedEnd = &planned
	}
	a, err := analytics.Compute(ctx, q, counselorID, ref, s.trend)
	if errors.Is(err, domain.ErrNotFound) {
		// An active plan always has tasks (Approve refuses an empty draft, tasks are edited only in drafts).
		return store.StudyPlan{}, analytics.PlanAnalysis{}, fmt.Errorf("plan %d has no tasks to analyse", row.ID)
	}
	if err != nil {
		return store.StudyPlan{}, analytics.PlanAnalysis{}, fmt.Errorf("compute analysis: %w", err)
	}
	if err := analytics.Write(ctx, q, counselorID, a, aiStatus); err != nil {
		return store.StudyPlan{}, analytics.PlanAnalysis{}, err
	}
	stored, ok, err := analytics.LoadStored(ctx, q, counselorID, row.ID)
	if err != nil {
		return store.StudyPlan{}, analytics.PlanAnalysis{}, err
	}
	if !ok {
		return store.StudyPlan{}, analytics.PlanAnalysis{}, fmt.Errorf("analysis of plan %d was written but not found", row.ID)
	}
	return row, stored, nil
}
