package analytics

import (
	"context"
	"fmt"
	"math"

	"konkoor/internal/numeric"
	"konkoor/internal/store"
)

// Write stores a computed analysis: one plan_analyses row with the given ai_status ('pending' when notes are
// still to be written, 'skipped' when there will be none) and one row per subject. It
// must run in the caller's transaction when partial rows must not survive an error. Any insert that
// affects no row (the plan is not a completed plan of the counselor, or a subject is not the plan
// student's) is an internal error naming the plan or subject: the caller has built the analysis from data
// it just read, so this means the data changed under it.
func Write(ctx context.Context, q *store.Queries, counselorID int64, a PlanAnalysis, aiStatus string) error {
	overall, err := numeric.FromRounded(a.OverallCompletionPct)
	if err != nil {
		return fmt.Errorf("analytics: plan %d overall completion: %w", a.PlanID, err)
	}
	adherence, err := numeric.FromRounded(a.AdherencePct)
	if err != nil {
		return fmt.Errorf("analytics: plan %d adherence: %w", a.PlanID, err)
	}
	n, err := q.InsertPlanAnalysis(ctx, store.InsertPlanAnalysisParams{
		OverallCompletionPct: overall,
		AdherencePct:         adherence,
		ReportedDays:         int32(a.ReportedDays),
		PlanDays:             int32(a.PlanDays),
		AiStatus:             aiStatus,
		PlanID:               a.PlanID,
		CounselorID:          counselorID,
	})
	if err != nil {
		return fmt.Errorf("analytics: insert analysis of plan %d: %w", a.PlanID, err)
	}
	if n == 0 {
		return fmt.Errorf("analytics: plan %d is not a completed plan of counselor %d", a.PlanID, counselorID)
	}

	for _, s := range a.Subjects {
		if s.AttemptedTotal < 0 || s.AttemptedTotal > math.MaxInt32 {
			return fmt.Errorf("analytics: plan %d subject %d attempted total %d out of range", a.PlanID, s.SubjectID, s.AttemptedTotal)
		}
		completion, err := numeric.FromRounded(s.CompletionPct)
		if err != nil {
			return fmt.Errorf("analytics: plan %d subject %d completion: %w", a.PlanID, s.SubjectID, err)
		}
		arg := store.InsertPlanSubjectAnalysisParams{
			CompletionPct:  completion,
			AttemptedTotal: int32(s.AttemptedTotal),
			Trend:          s.Trend,
			Priority:       s.Priority,
			SubjectID:      s.SubjectID,
			PlanID:         a.PlanID,
			CounselorID:    counselorID,
		}
		if s.ScorePct != nil {
			if arg.ScorePct, err = numeric.FromRounded(*s.ScorePct); err != nil {
				return fmt.Errorf("analytics: plan %d subject %d score: %w", a.PlanID, s.SubjectID, err)
			}
		}
		n, err := q.InsertPlanSubjectAnalysis(ctx, arg)
		if err != nil {
			return fmt.Errorf("analytics: insert analysis of plan %d subject %d: %w", a.PlanID, s.SubjectID, err)
		}
		if n == 0 {
			return fmt.Errorf("analytics: subject %d is not a subject of plan %d's student", s.SubjectID, a.PlanID)
		}
	}
	return nil
}
