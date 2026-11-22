package insights

import (
	"context"
	"fmt"
	"sort"

	"konkoor/internal/ai"
	"konkoor/internal/domain"
	"konkoor/internal/numeric"
	"konkoor/internal/store"
)

// planContext builds the prompt input of a completed plan of the counselor with plain reads (completed
// plans are immutable, so no transaction is needed), and returns the student's name next to it for the
// caller to redact free text with: the name is never part of the context. The numbers are the stored
// analysis, or the ones computed on the fly for a plan that has none. A plan that is not the counselor's is
// domain.ErrNotFound; one that is not completed is analytics.ErrPlanNotCompleted.
func (s *Service) planContext(ctx context.Context, counselorID, planID int64) (ai.PlanContext, string, error) {
	pc, name, _, err := s.buildContext(ctx, counselorID, planID)
	return pc, name, err
}

// buildContext is planContext that also says whether the analysis it used is stored.
func (s *Service) buildContext(ctx context.Context, counselorID, planID int64) (pc ai.PlanContext, name string, stored bool, err error) {
	a, err := s.analytics.Analysis(ctx, counselorID, planID)
	if err != nil {
		return ai.PlanContext{}, "", false, err
	}
	facts, err := s.q.GetStudentPromptFacts(ctx, store.GetStudentPromptFactsParams{PlanID: planID, CounselorID: counselorID})
	if err != nil {
		return ai.PlanContext{}, "", false, fmt.Errorf("insights: get student facts: %w", err)
	}
	tasks, err := s.q.ListTasksForPlan(ctx, store.ListTasksForPlanParams{PlanID: planID, CounselorID: counselorID})
	if err != nil {
		return ai.PlanContext{}, "", false, fmt.Errorf("insights: list tasks: %w", err)
	}
	noteRows, err := s.q.ListReportNotesForPlan(ctx, store.ListReportNotesForPlanParams{PlanID: planID, CounselorID: counselorID})
	if err != nil {
		return ai.PlanContext{}, "", false, fmt.Errorf("insights: list report notes: %w", err)
	}

	pc = ai.PlanContext{
		Track:                facts.Track,
		Grade:                facts.Grade,
		OverallCompletionPct: a.OverallCompletionPct,
		AdherencePct:         a.AdherencePct,
		ReportedDays:         a.ReportedDays,
		PlanDays:             a.PlanDays,
		Subjects:             make([]ai.SubjectContext, 0, len(a.Subjects)),
	}
	if facts.TargetRank.Valid {
		rank := int(facts.TargetRank.Int32)
		pc.TargetRank = &rank
	}
	if facts.ExamDate.Valid {
		days := max(0, domain.DaysInclusive(s.today(), facts.ExamDate.Time)-1)
		pc.DaysToExam = &days
	}

	// The plan's cumulative target per subject and unit, units in alphabetical order.
	totals := map[int64]map[string]float64{}
	for _, t := range tasks {
		if totals[t.SubjectID] == nil {
			totals[t.SubjectID] = map[string]float64{}
		}
		totals[t.SubjectID][t.Unit] += numeric.ToFloat(t.TargetValue)
	}
	for _, sa := range a.Subjects {
		units := make([]string, 0, len(totals[sa.SubjectID]))
		for unit := range totals[sa.SubjectID] {
			units = append(units, unit)
		}
		sort.Strings(units)
		prev := make([]ai.UnitTarget, 0, len(units))
		for _, unit := range units {
			prev = append(prev, ai.UnitTarget{Unit: unit, Total: totals[sa.SubjectID][unit]})
		}
		pc.Subjects = append(pc.Subjects, ai.SubjectContext{
			SubjectID:      sa.SubjectID,
			Name:           sa.SubjectName,
			BaselineLevel:  sa.BaselineLevel,
			CompletionPct:  sa.CompletionPct,
			ScorePct:       sa.ScorePct,
			AttemptedTotal: sa.AttemptedTotal,
			Trend:          sa.Trend,
			Priority:       sa.Priority,
			PrevTargets:    prev,
		})
	}

	// The query is newest first; ai.NotesBlock wants oldest first. The student's own name is redacted
	// from what they wrote.
	pc.Notes = make([]ai.DatedNote, 0, len(noteRows))
	for i := len(noteRows) - 1; i >= 0; i-- {
		r := noteRows[i]
		pc.Notes = append(pc.Notes, ai.DatedNote{
			Date: r.ReportDate.Time.Format(domain.DateLayout),
			Text: ai.RedactName(r.Note, facts.Name),
		})
	}
	return pc, facts.Name, a.Stored, nil
}
