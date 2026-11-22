package insights

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"

	"konkoor/internal/ai"
	"konkoor/internal/analytics"
	"konkoor/internal/store"
	"konkoor/internal/txn"
)

// WriteNotes writes the AI notes of a plan that has just been completed: it is called by the plan service
// after the completion transaction committed, with the stored analysis at ai_status 'pending'. It reports
// nothing: a provider failure is stored as ai_status 'failed' with the error code, and a database or other
// internal failure is logged with the plan id (never a prompt or a reply).
func (s *Service) WriteNotes(ctx context.Context, counselorID, planID int64) {
	if err := s.runNotes(ctx, counselorID, planID, 0); err != nil {
		s.logger.Error("insights: writing the analysis notes failed", "plan_id", planID, "error", err.Error())
	}
}

// RegenerateNotes asks the model for new notes on a completed plan's stored analysis and returns the
// analysis as it is afterwards. A success replaces the summary and every subject note; a provider failure
// keeps the old text, sets ai_status 'failed' with the error code, and is still a success of this call (the
// caller reads ai_status). regenerated_count grows by one either way. Errors: ai.ErrNotConfigured without a
// provider, domain.ErrNotFound for a plan that is not the counselor's, analytics.ErrPlanNotCompleted, and
// ErrAnalysisNotStored for a completed plan closed without an analysis.
func (s *Service) RegenerateNotes(ctx context.Context, counselorID, planID int64) (analytics.PlanAnalysis, error) {
	if err := s.runNotes(ctx, counselorID, planID, 1); err != nil {
		return analytics.PlanAnalysis{}, err
	}
	a, ok, err := analytics.LoadStored(ctx, s.q, counselorID, planID)
	if err != nil {
		return analytics.PlanAnalysis{}, err
	}
	if !ok {
		return analytics.PlanAnalysis{}, ErrAnalysisNotStored
	}
	return a, nil
}

// runNotes is the shared body of WriteNotes (attempt 0) and RegenerateNotes (attempt 1; the attempt is added
// to regenerated_count). It builds the context with plain reads, calls the provider with no transaction
// open, and then stores the outcome in one short transaction. It returns an error only when the request
// cannot be served or the outcome cannot be stored; a provider failure is stored, not returned.
func (s *Service) runNotes(ctx context.Context, counselorID, planID int64, attempt int32) error {
	if s.gen == nil {
		return ai.ErrNotConfigured
	}
	pc, _, stored, err := s.buildContext(ctx, counselorID, planID)
	if err != nil {
		return err
	}
	if !stored {
		return ErrAnalysisNotStored
	}

	subjectIDs := make([]int64, len(pc.Subjects))
	for i, sub := range pc.Subjects {
		subjectIDs[i] = sub.SubjectID
	}
	var notes ai.Notes
	_, genErr := s.gen.Generate(ctx, planID, ai.NotesRequest(pc), func(content string) error {
		var perr error
		notes, perr = ai.ParseNotes(content, subjectIDs)
		return perr
	})

	// The provider call may have been the last thing the client waited for; what it cost is recorded and
	// its outcome stored even if the client has gone by now.
	storeCtx := context.WithoutCancel(ctx)
	if genErr != nil {
		return txn.Run(storeCtx, s.pool, func(q *store.Queries) error {
			n, err := q.SetPlanAnalysisAIFailure(storeCtx, store.SetPlanAnalysisAIFailureParams{
				AiError: ai.ErrorCode(genErr), Attempt: attempt, PlanID: planID, CounselorID: counselorID,
			})
			if err != nil {
				return fmt.Errorf("insights: store the failure of plan %d: %w", planID, err)
			}
			if n == 0 {
				return fmt.Errorf("insights: plan %d has no stored analysis for the failure", planID)
			}
			return nil
		})
	}
	return txn.Run(storeCtx, s.pool, func(q *store.Queries) error {
		n, err := q.SetPlanAnalysisAIResult(storeCtx, store.SetPlanAnalysisAIResultParams{
			AiSummary: pgtype.Text{String: notes.Summary, Valid: true},
			AiStatus:  "ok",
			Attempt:   attempt,
			PlanID:    planID, CounselorID: counselorID,
		})
		if err != nil {
			return fmt.Errorf("insights: store the notes of plan %d: %w", planID, err)
		}
		if n == 0 {
			return fmt.Errorf("insights: plan %d has no stored analysis for the notes", planID)
		}
		for _, sub := range pc.Subjects {
			note, ok := notes.BySubject[sub.SubjectID]
			if _, err := q.SetPlanSubjectAINote(storeCtx, store.SetPlanSubjectAINoteParams{
				AiNotes:   pgtype.Text{String: note, Valid: ok}, // NULL when the reply had none for the subject
				PlanID:    planID,
				SubjectID: sub.SubjectID, CounselorID: counselorID,
			}); err != nil {
				return fmt.Errorf("insights: store the note of plan %d subject %d: %w", planID, sub.SubjectID, err)
			}
		}
		return nil
	})
}
