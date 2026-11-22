package plans

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"konkoor/internal/domain"
	"konkoor/internal/numeric"
	"konkoor/internal/store"
	"konkoor/internal/txn"
)

// NextPlan is the answer of GenerateNext: the student's draft with its tasks, whether that draft was
// already there (200) rather than created by this call (201), and what the AI did for the targets of a
// draft created by this call.
type NextPlan struct {
	PlanDetail
	AlreadyExisted bool `json:"already_existed"`
	// AIStatus is "ok", "failed" or "skipped" (see SuggestionOK); null when the draft already existed.
	AIStatus *string `json:"ai_status"`
}

// NextPlanDays is the length of the draft that follows the completed plan p: the plan's planned length,
// from its start to COALESCE(planned_end_date, end_date). A plan closed early keeps the planned end date it
// was approved with, so the next plan is as long as the closed one was meant to be; a plan that ran to its
// end has no planned_end_date and its length is what it ran. It never exceeds MaxPlanDays because the
// previous plan obeyed it.
func NextPlanDays(p store.StudyPlan) int {
	end := p.EndDate.Time
	if p.PlannedEndDate.Valid {
		end = p.PlannedEndDate.Time
	}
	return domain.DaysInclusive(p.StartDate.Time, end)
}

// GenerateNext drafts the plan that follows the completed plan id (spec §8, §9 step 4).
//
// The draft gets previous_plan_id = id, start_date = max(id's end_date + 1, today), NextPlanDays days, and
// copies of id's tasks whose subject is not archived (title, task_type, unit, weight). A copied task keeps
// its target and source 'counselor', except those the suggester sized: they get the suggested (clamped)
// target and source 'ai'. The AI never adds a task, never copies an archived subject's task and never
// approves: the draft is always status 'draft'. The suggester is optional (Options.Suggester).
//
// Idempotent (spec §8-6): when the student already has a draft, whatever made it, that draft is returned
// with AlreadyExisted true and nothing is written, and the suggester is not called. Concurrent calls create
// exactly one draft: the losers of uq_one_draft_plan re-read the winner's draft and return it with
// AlreadyExisted true.
//
// Precedence: a plan that is not the counselor's is domain.ErrNotFound; a plan that is not completed is
// ErrPlanNotCompleted with Details {"status": <current status>}; an archived student is
// domain.ErrStudentArchived; an existing draft is returned; a plan that is not the student's latest real
// plan (an active or completed plan ends after it) is ErrPlanNotLatest.
//
// Order: the checks above run first, without a transaction, so a refusal or an existing draft never costs a
// provider call. Then the suggester runs, still without a transaction or any lock (it can take as long as
// the provider's timeout; archiving the student meanwhile must not wait for it). Then one transaction
// re-checks everything (the student may have been archived, a draft created, a later plan approved) and
// inserts the draft. Inside it the insert takes the student FOR SHARE (a concurrent archive waits), then
// the source plan's subjects FOR SHARE before the copy, so the archived filter cannot go stale: student ->
// subject, the global lock order. The source plan itself is terminal (completed) and needs no lock.
func (s *Service) GenerateNext(ctx context.Context, counselorID, id int64) (NextPlan, error) {
	prev, draftID, existed, err := checkNext(ctx, s.q, counselorID, id)
	if err != nil {
		return NextPlan{}, err
	}
	var aiStatus *string
	if !existed {
		sug := TargetSuggestions{Status: SuggestionSkipped}
		if s.suggester != nil {
			if sug, err = s.suggester.SuggestTargets(ctx, counselorID, id); err != nil {
				return NextPlan{}, err
			}
		}
		draftID, existed, err = s.createNext(ctx, counselorID, id, sug)
		if errors.Is(err, ErrDraftPlanExists) {
			// A concurrent call created the draft between our read and our insert: return it.
			draftID, existed, err = s.racedDraft(ctx, counselorID, prev.StudentID, err)
		}
		if err != nil {
			return NextPlan{}, err
		}
		if !existed {
			aiStatus = &sug.Status
		}
	}
	d, err := s.Detail(ctx, counselorID, draftID)
	if err != nil {
		return NextPlan{}, err
	}
	return NextPlan{PlanDetail: d, AlreadyExisted: existed, AIStatus: aiStatus}, nil
}

// checkNext applies the refusals of GenerateNext in their order. It returns the source plan and, when the
// student already has a draft, that draft's id with existed true (the caller then writes nothing). It
// reads through q, so it serves both the unlocked pre-check and the re-check inside the transaction.
func checkNext(ctx context.Context, q *store.Queries, counselorID, id int64) (prev store.StudyPlan, draftID int64, existed bool, err error) {
	prev, err = q.GetPlanForCounselor(ctx, store.GetPlanForCounselorParams{ID: id, CounselorID: counselorID})
	if errors.Is(err, pgx.ErrNoRows) {
		return prev, 0, false, domain.ErrNotFound
	}
	if err != nil {
		return prev, 0, false, fmt.Errorf("get plan: %w", err)
	}
	if prev.Status != StatusCompleted {
		return prev, 0, false, ErrPlanNotCompleted.With(map[string]any{"status": prev.Status})
	}
	archived, err := q.GetOwnedStudentState(ctx, store.GetOwnedStudentStateParams{ID: prev.StudentID, CounselorID: counselorID})
	if err != nil {
		return prev, 0, false, fmt.Errorf("check student: %w", err)
	}
	if archived {
		return prev, 0, false, domain.ErrStudentArchived
	}
	draft, err := q.GetDraftPlanForStudent(ctx, store.GetDraftPlanForStudentParams{StudentID: prev.StudentID, CounselorID: counselorID})
	if err == nil {
		return prev, draft.ID, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return prev, 0, false, fmt.Errorf("get draft: %w", err)
	}
	later, err := q.HasLaterRealPlan(ctx, store.HasLaterRealPlanParams{
		StudentID: prev.StudentID, CounselorID: counselorID, EndDate: prev.EndDate, ID: prev.ID,
	})
	if err != nil {
		return prev, 0, false, fmt.Errorf("check later plans: %w", err)
	}
	if later {
		return prev, 0, false, ErrPlanNotLatest
	}
	return prev, 0, false, nil
}

// createNext is the transaction of GenerateNext: it re-runs checkNext (a draft that appeared meanwhile is
// returned with existed true) and inserts the draft with the copied tasks, applying sug.
func (s *Service) createNext(ctx context.Context, counselorID, id int64, sug TargetSuggestions) (draftID int64, existed bool, err error) {
	err = txn.Run(ctx, s.pool, func(q *store.Queries) error {
		prev, existing, found, err := checkNext(ctx, q, counselorID, id)
		if err != nil {
			return err
		}
		if found {
			draftID, existed = existing, true
			return nil
		}

		days := NextPlanDays(prev)
		start := prev.EndDate.Time.AddDate(0, 0, 1)
		if today := s.today(); today.After(start) {
			start = today
		}
		end := start.AddDate(0, 0, days-1)
		row, err := q.CreateNextDraftForCounselor(ctx, store.CreateNextDraftForCounselorParams{
			StartDate: domain.PgDate(start), EndDate: domain.PgDate(end), PreviousPlanID: prev.ID,
			StudentID: prev.StudentID, CounselorID: counselorID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ClassifyMissingStudent(ctx, q, counselorID, prev.StudentID)
		}
		if err != nil {
			return wrap("create next draft", err)
		}

		tasks, err := q.ListTasksForPlan(ctx, store.ListTasksForPlanParams{PlanID: prev.ID, CounselorID: counselorID})
		if err != nil {
			return fmt.Errorf("list tasks: %w", err)
		}
		subjectIDs := make([]int64, 0, len(tasks))
		for _, t := range tasks {
			subjectIDs = append(subjectIDs, t.SubjectID)
		}
		if _, err := loadSubjects(ctx, q, counselorID, prev.StudentID, subjectIDs); err != nil {
			return err
		}
		taskIDs, targets := suggestionArrays(sug.Targets)
		if _, err := q.CopyTasksToPlanWithTargets(ctx, store.CopyTasksToPlanWithTargetsParams{
			ToPlanID: row.ID, FromPlanID: prev.ID, StudentID: prev.StudentID, CounselorID: counselorID,
			TaskIds: taskIDs, Targets: targets,
		}); err != nil {
			return fmt.Errorf("copy tasks: %w", err)
		}
		draftID = row.ID
		return nil
	})
	return draftID, existed, err
}

// suggestionArrays turns the suggested targets into the parallel arrays CopyTasksToPlanWithTargets takes.
// An entry that cannot be stored (not a positive number inside numeric(10,2)) is left out, so that task
// keeps its own target instead of failing the whole call.
func suggestionArrays(targets map[int64]float64) ([]int64, []pgtype.Numeric) {
	ids := make([]int64, 0, len(targets))
	values := make([]pgtype.Numeric, 0, len(targets))
	for id, v := range targets {
		n, err := numeric.FromRounded(v)
		if err != nil || numeric.ToFloat(n) <= 0 {
			continue
		}
		ids = append(ids, id)
		values = append(values, n)
	}
	return ids, values
}

// racedDraft reads the draft that won uq_one_draft_plan. If it is already gone (approved or deleted in the
// meantime), the original conflict stands.
func (s *Service) racedDraft(ctx context.Context, counselorID, studentID int64, conflict error) (int64, bool, error) {
	draft, err := s.q.GetDraftPlanForStudent(ctx, store.GetDraftPlanForStudentParams{StudentID: studentID, CounselorID: counselorID})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, conflict
	}
	if err != nil {
		return 0, false, fmt.Errorf("get draft: %w", err)
	}
	return draft.ID, true, nil
}
