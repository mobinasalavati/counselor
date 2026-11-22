package insights

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"konkoor/internal/ai"
	"konkoor/internal/domain"
	"konkoor/internal/numeric"
	"konkoor/internal/plans"
	"konkoor/internal/store"
)

// SuggestTargets asks the model for the targets of the plan that follows the completed plan planID, for
// plans.GenerateNext: it returns the clamped target of every task the model sized (ai.ParseTargets keeps
// them inside the unit's bounds and 1.5 x the previous total of the same subject and unit; the model only
// supplies a number). Only tasks of subjects that are not archived are sent, because only those are copied.
// The request carries the anonymous plan context and the tasks by id, subject, type, unit and previous
// target: never a task title or the student's name.
//
// Everything is plain reads and one provider call; no transaction is open. The ai_generations row carries
// the source plan's id (the draft does not exist yet). The error is for database failures only: AI off, a
// plan with nothing to size, or a provider failure of any kind is a Status of "skipped" or "failed" with no
// targets, and the caller then copies every target as it is.
func (s *Service) SuggestTargets(ctx context.Context, counselorID, planID int64) (plans.TargetSuggestions, error) {
	if s.gen == nil {
		return plans.TargetSuggestions{Status: plans.SuggestionSkipped}, nil
	}
	plan, err := s.q.GetPlanForCounselor(ctx, store.GetPlanForCounselorParams{ID: planID, CounselorID: counselorID})
	if errors.Is(err, pgx.ErrNoRows) {
		return plans.TargetSuggestions{}, domain.ErrNotFound
	}
	if err != nil {
		return plans.TargetSuggestions{}, fmt.Errorf("insights: get plan: %w", err)
	}
	rows, err := s.q.ListTasksForPlan(ctx, store.ListTasksForPlanParams{PlanID: planID, CounselorID: counselorID})
	if err != nil {
		return plans.TargetSuggestions{}, fmt.Errorf("insights: list tasks: %w", err)
	}
	archivedRows, err := s.q.ListSubjectsForStudent(ctx, store.ListSubjectsForStudentParams{
		StudentID: plan.StudentID, CounselorID: counselorID, Archived: true,
	})
	if err != nil {
		return plans.TargetSuggestions{}, fmt.Errorf("insights: list archived subjects: %w", err)
	}
	archived := make(map[int64]bool, len(archivedRows))
	for _, sb := range archivedRows {
		archived[sb.ID] = true
	}

	// prev is the plan's cumulative target per subject and unit: units are not comparable across units.
	prev := map[ai.SubjectUnit]float64{}
	tasks := make([]ai.TaskContext, 0, len(rows))
	for _, r := range rows {
		target := numeric.ToFloat(r.TargetValue)
		prev[ai.SubjectUnit{SubjectID: r.SubjectID, Unit: r.Unit}] += target
		if archived[r.SubjectID] {
			continue
		}
		tasks = append(tasks, ai.TaskContext{
			TaskID: r.ID, SubjectID: r.SubjectID, TaskType: r.TaskType, Unit: r.Unit, Target: target, Weight: r.Weight,
		})
	}
	if len(tasks) == 0 {
		return plans.TargetSuggestions{Status: plans.SuggestionSkipped}, nil
	}

	pc, _, err := s.planContext(ctx, counselorID, planID)
	if err != nil {
		return plans.TargetSuggestions{}, err
	}
	var targets map[int64]float64
	_, genErr := s.gen.Generate(ctx, planID, ai.NextPlanRequest(pc, tasks, plans.NextPlanDays(plan)), func(content string) error {
		var perr error
		targets, perr = ai.ParseTargets(content, tasks, prev)
		return perr
	})
	if genErr != nil {
		return plans.TargetSuggestions{Status: plans.SuggestionFailed}, nil
	}
	return plans.TargetSuggestions{Targets: targets, Status: plans.SuggestionOK}, nil
}
