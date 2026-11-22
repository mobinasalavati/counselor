package analytics

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"konkoor/internal/domain"
	"konkoor/internal/numeric"
	"konkoor/internal/store"
)

// Everything in this file and in write.go runs on the caller's *store.Queries, so a caller that owns a
// transaction (the plan completion routine) gets its own snapshot and its own rollback. Ownership is part
// of every query: another counselor's data is absent, never forbidden.

// PlanRef identifies the plan an analysis is for and its final range. PlannedEnd is the original last day
// of a plan that was closed early (study_plans.planned_end_date), nil otherwise.
type PlanRef struct {
	ID, StudentID int64
	Start, End    time.Time
	PlannedEnd    *time.Time
	Status        string
}

// SubjectAnalysis is one subject's numbers in a plan. AINotes is the model's note on it, nil until notes are written.
type SubjectAnalysis struct {
	SubjectID      int64    `json:"subject_id"`
	SubjectName    string   `json:"subject_name"`
	BaselineLevel  string   `json:"baseline_level"`
	CompletionPct  float64  `json:"completion_pct"`
	ScorePct       *float64 `json:"score_pct"`
	AttemptedTotal int64    `json:"attempted_total"`
	Trend          string   `json:"trend"`
	Priority       string   `json:"priority"`
	AINotes        *string  `json:"ai_notes"`
}

// PlanAnalysis is the deterministic analysis of a completed plan. It never contains the student's name
// (it is the input Phase 9 sends to the LLM) and does not expose ai_error. PlannedEndDate comes from
// study_plans, is nil unless the plan was closed early, and is never written to plan_analyses; PlanDays
// always counts the actual run.
type PlanAnalysis struct {
	PlanID               int64             `json:"plan_id"`
	OverallCompletionPct float64           `json:"overall_completion_pct"`
	AdherencePct         float64           `json:"adherence_pct"`
	ReportedDays         int               `json:"reported_days"`
	PlanDays             int               `json:"plan_days"`
	PlannedEndDate       *string           `json:"planned_end_date"`
	StatusColor          Color             `json:"status_color"`
	AIStatus             *string           `json:"ai_status"`
	AISummary            *string           `json:"ai_summary"`
	GeneratedAt          *time.Time        `json:"generated_at"`
	RegeneratedCount     int               `json:"regenerated_count"`
	Stored               bool              `json:"stored"`
	Subjects             []SubjectAnalysis `json:"subjects"`
}

// SubjectInfo is the static part of a subject the analysis shows.
type SubjectInfo struct {
	Name, BaselineLevel string
}

// LoadTaskFacts returns, per plan, its tasks with the raw sums of their reports (ordered by task id), and
// the name and baseline level of every subject they use (archived subjects included). Plans that are not
// the counselor's, or have no tasks, are absent from the first map.
func LoadTaskFacts(ctx context.Context, q *store.Queries, counselorID int64, planIDs []int64) (map[int64][]TaskFacts, map[int64]SubjectInfo, error) {
	rows, err := q.ListTaskFactsForPlans(ctx, store.ListTaskFactsForPlansParams{
		PlanIds: nonNil(planIDs), CounselorID: counselorID,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("list task facts: %w", err)
	}
	facts := make(map[int64][]TaskFacts)
	subjects := make(map[int64]SubjectInfo)
	for _, r := range rows {
		// The query returns zeros for the totals a task type does not report (a study task has no
		// correct/wrong/blank, a test task has no amount), so the sums can be copied as they are.
		facts[r.PlanID] = append(facts[r.PlanID], TaskFacts{
			TaskID:      r.ID,
			SubjectID:   r.SubjectID,
			TaskType:    r.TaskType,
			Target:      numeric.ToFloat(r.TargetValue),
			Weight:      r.Weight,
			AmountTotal: numeric.ToFloat(r.AmountTotal),
			Correct:     r.CorrectTotal,
			Wrong:       r.WrongTotal,
			Blank:       r.BlankTotal,
		})
		subjects[r.SubjectID] = SubjectInfo{Name: r.SubjectName, BaselineLevel: r.BaselineLevel}
	}
	return facts, subjects, nil
}

// Compute builds the analysis of a plan whose range is final (a completed plan) from its raw data:
// plan_days spans p.Start..p.End, reported_days is counted up to p.End, the color is the completed-plan
// color, and each subject's trend compares with the student's previous completed plan that ended before
// p.Start. The result is not stored (Stored false, AIStatus nil). It returns domain.ErrNotFound when the
// counselor has no tasks of that plan (the plan is not theirs, or has none).
func Compute(ctx context.Context, q *store.Queries, counselorID int64, p PlanRef, cfg TrendConfig) (PlanAnalysis, error) {
	factsByPlan, subjects, err := LoadTaskFacts(ctx, q, counselorID, []int64{p.ID})
	if err != nil {
		return PlanAnalysis{}, err
	}
	tasks := factsByPlan[p.ID]
	if len(tasks) == 0 {
		return PlanAnalysis{}, domain.ErrNotFound
	}

	reported, err := q.CountReportedDaysForPlans(ctx, store.CountReportedDaysForPlansParams{
		PlanIds: []int64{p.ID}, CounselorID: counselorID, UpTo: domain.PgDate(p.End),
	})
	if err != nil {
		return PlanAnalysis{}, fmt.Errorf("count reported days: %w", err)
	}
	reportedDays := 0
	for _, r := range reported {
		if r.PlanID == p.ID {
			reportedDays = int(r.ReportedDays)
		}
	}

	rollup := SubjectRollup(tasks)
	subjectIDs := make([]int64, 0, len(rollup))
	for _, s := range rollup {
		subjectIDs = append(subjectIDs, s.SubjectID)
	}
	previous, err := previousScores(ctx, q, counselorID, p, subjectIDs)
	if err != nil {
		return PlanAnalysis{}, err
	}

	overall := WeightedCompletion(tasks)
	planDays := domain.DaysInclusive(p.Start, p.End)
	out := PlanAnalysis{
		PlanID:               p.ID,
		OverallCompletionPct: overall,
		AdherencePct:         AdherencePct(reportedDays, planDays),
		ReportedDays:         reportedDays,
		PlanDays:             planDays,
		StatusColor:          CompletedColor(overall),
		Subjects:             make([]SubjectAnalysis, 0, len(rollup)),
	}
	if p.PlannedEnd != nil {
		s := p.PlannedEnd.Format(domain.DateLayout)
		out.PlannedEndDate = &s
	}
	for _, s := range rollup {
		info := subjects[s.SubjectID]
		trend := Trend(s, previous[s.SubjectID], cfg)
		out.Subjects = append(out.Subjects, SubjectAnalysis{
			SubjectID:      s.SubjectID,
			SubjectName:    info.Name,
			BaselineLevel:  info.BaselineLevel,
			CompletionPct:  s.CompletionPct,
			ScorePct:       s.ScorePct,
			AttemptedTotal: s.AttemptedTotal,
			Trend:          trend,
			Priority:       Priority(s.CompletionPct, s.ScorePct, trend, info.BaselineLevel),
		})
	}
	return out, nil
}

// previousScores maps each subject that has a previous completed plan to that plan's numbers, recomputed
// from raw data (a completed plan's tasks and reports are immutable, so this equals what was stored).
func previousScores(ctx context.Context, q *store.Queries, counselorID int64, p PlanRef, subjectIDs []int64) (map[int64]*PrevScore, error) {
	rows, err := q.ListPreviousSubjectSums(ctx, store.ListPreviousSubjectSumsParams{
		StudentID: p.StudentID, CounselorID: counselorID, Before: domain.PgDate(p.Start), SubjectIds: nonNil(subjectIDs),
	})
	if err != nil {
		return nil, fmt.Errorf("list previous subject sums: %w", err)
	}
	out := make(map[int64]*PrevScore, len(rows))
	for _, r := range rows {
		attempted := r.Correct + r.Wrong + r.Blank
		out[r.SubjectID] = &PrevScore{ScorePct: ScorePct(r.Correct, r.Wrong, attempted), AttemptedTotal: attempted}
	}
	return out, nil
}

// LoadStored returns the stored analysis of a plan of the counselor, or false when the plan has none (or
// is not theirs). The status color is recomputed from the stored overall completion.
func LoadStored(ctx context.Context, q *store.Queries, counselorID, planID int64) (PlanAnalysis, bool, error) {
	row, err := q.GetPlanAnalysisForCounselor(ctx, store.GetPlanAnalysisForCounselorParams{
		PlanID: planID, CounselorID: counselorID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return PlanAnalysis{}, false, nil
	}
	if err != nil {
		return PlanAnalysis{}, false, fmt.Errorf("get plan analysis: %w", err)
	}
	subjectRows, err := q.ListPlanSubjectAnalysesForCounselor(ctx, store.ListPlanSubjectAnalysesForCounselorParams{
		PlanID: planID, CounselorID: counselorID,
	})
	if err != nil {
		return PlanAnalysis{}, false, fmt.Errorf("list plan subject analyses: %w", err)
	}

	overall := numeric.ToFloat(row.OverallCompletionPct)
	status := row.AiStatus
	out := PlanAnalysis{
		PlanID:               row.PlanID,
		OverallCompletionPct: overall,
		AdherencePct:         numeric.ToFloat(row.AdherencePct),
		ReportedDays:         int(row.ReportedDays),
		PlanDays:             int(row.PlanDays),
		PlannedEndDate:       domain.DatePtr(row.PlannedEndDate),
		StatusColor:          CompletedColor(overall),
		AIStatus:             &status,
		RegeneratedCount:     int(row.RegeneratedCount),
		Stored:               true,
		Subjects:             make([]SubjectAnalysis, 0, len(subjectRows)),
	}
	if row.AiSummary.Valid {
		out.AISummary = &row.AiSummary.String
	}
	if row.GeneratedAt.Valid {
		at := row.GeneratedAt.Time
		out.GeneratedAt = &at
	}
	for _, s := range subjectRows {
		sa := SubjectAnalysis{
			SubjectID:      s.SubjectID,
			SubjectName:    s.SubjectName,
			BaselineLevel:  s.BaselineLevel,
			CompletionPct:  numeric.ToFloat(s.CompletionPct),
			AttemptedTotal: int64(s.AttemptedTotal),
			Trend:          s.Trend,
			Priority:       s.Priority,
		}
		if s.ScorePct.Valid {
			score := numeric.ToFloat(s.ScorePct)
			sa.ScorePct = &score
		}
		if s.AiNotes.Valid {
			sa.AINotes = &s.AiNotes.String
		}
		out.Subjects = append(out.Subjects, sa)
	}
	return out, true, nil
}

// nonNil turns a nil slice into an empty one: a NULL array would make the SQL predicate NULL.
func nonNil(ids []int64) []int64 {
	if ids == nil {
		return []int64{}
	}
	return ids
}
