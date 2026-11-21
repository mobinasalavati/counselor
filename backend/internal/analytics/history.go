package analytics

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"konkoor/internal/domain"
	"konkoor/internal/store"
)

// HistoryPoint is a subject's numbers in one completed plan.
type HistoryPoint struct {
	PlanID         int64    `json:"plan_id"`
	StartDate      string   `json:"start_date"`
	EndDate        string   `json:"end_date"`
	CompletionPct  float64  `json:"completion_pct"`
	ScorePct       *float64 `json:"score_pct"`
	AttemptedTotal int64    `json:"attempted_total"`
}

// SubjectHistory is a subject's progress across the student's completed plans, oldest first.
type SubjectHistory struct {
	SubjectID   int64          `json:"subject_id"`
	SubjectName string         `json:"subject_name"`
	Points      []HistoryPoint `json:"points"`
}

// SubjectHistory returns one point per completed plan of the student that has a task of the subject,
// ordered by end_date. The numbers are recomputed from the raw data (a completed plan is immutable, so
// they equal the stored ones, and a plan without a stored analysis needs no special case). A subject that
// is not the student's, or a student that is not the counselor's, is domain.ErrNotFound; an archived
// subject keeps its history.
func (s *Service) SubjectHistory(ctx context.Context, counselorID, studentID, subjectID int64) (SubjectHistory, error) {
	name, err := s.q.GetOwnedSubjectOfStudent(ctx, store.GetOwnedSubjectOfStudentParams{
		SubjectID: subjectID, StudentID: studentID, CounselorID: counselorID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return SubjectHistory{}, domain.ErrNotFound
	}
	if err != nil {
		return SubjectHistory{}, fmt.Errorf("get subject: %w", err)
	}

	completed, err := s.q.ListCompletedPlansWithSubject(ctx, store.ListCompletedPlansWithSubjectParams{
		StudentID: studentID, CounselorID: counselorID, SubjectID: subjectID,
	})
	if err != nil {
		return SubjectHistory{}, fmt.Errorf("list completed plans with subject: %w", err)
	}
	ids := make([]int64, 0, len(completed))
	for _, p := range completed {
		ids = append(ids, p.ID)
	}
	facts, _, err := LoadTaskFacts(ctx, s.q, counselorID, ids)
	if err != nil {
		return SubjectHistory{}, err
	}

	out := SubjectHistory{SubjectID: subjectID, SubjectName: name, Points: make([]HistoryPoint, 0, len(completed))}
	for _, p := range completed {
		var mine []TaskFacts
		for _, t := range facts[p.ID] {
			if t.SubjectID == subjectID {
				mine = append(mine, t)
			}
		}
		rollup := SubjectRollup(mine)
		if len(rollup) != 1 {
			return SubjectHistory{}, fmt.Errorf("analytics: plan %d has no task of subject %d", p.ID, subjectID)
		}
		out.Points = append(out.Points, HistoryPoint{
			PlanID:         p.ID,
			StartDate:      domain.DateString(p.StartDate),
			EndDate:        domain.DateString(p.EndDate),
			CompletionPct:  rollup[0].CompletionPct,
			ScorePct:       rollup[0].ScorePct,
			AttemptedTotal: rollup[0].AttemptedTotal,
		})
	}
	return out, nil
}
