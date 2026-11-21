// Package analytics holds the deterministic formulas of spec section 6 as pure functions (no database, no
// clock). Two rules govern every function here:
//
//   - Golden aggregation rule: always sum raw data, never average percentages. A subject's score comes from
//     the raw correct/wrong/attempted sums of its test tasks; completion is the weight-weighted mean of the
//     per-task progress.
//   - Rounding rule: compute in float64 from raw values and round once to 2 decimals (half away from zero).
//     Every threshold decision (trend, priority, status color) is taken on the rounded value, so a number
//     shown to the user never contradicts the label next to it. Callers must therefore pass the rounded
//     results of this package into Trend, Priority and the color functions.
package analytics

import (
	"math"
	"sort"
)

const taskTypeTest = "test"

// Round2 rounds v to 2 decimals, half away from zero, and never returns negative zero.
func Round2(v float64) float64 {
	r := math.Round(v*100) / 100
	if r == 0 {
		return 0
	}
	return r
}

// TrendConfig carries the spec section 11-1 knobs TREND_MIN_ATTEMPTED and TREND_DELTA_THRESHOLD.
type TrendConfig struct {
	MinAttempted   int
	DeltaThreshold float64
}

// DefaultTrendConfig holds the spec defaults.
var DefaultTrendConfig = TrendConfig{MinAttempted: 20, DeltaThreshold: 10}

// TaskFacts is one plan task together with the raw sums of its daily-report entries.
type TaskFacts struct {
	TaskID      int64
	SubjectID   int64
	TaskType    string // "study" or "test"
	Target      float64
	Weight      int32
	AmountTotal float64 // study: sum of reported amounts
	Correct     int64   // test: sums of reported counts
	Wrong       int64
	Blank       int64
}

// Attempted is correct + wrong + blank (zero for a study task, which reports none).
func (t TaskFacts) Attempted() int64 { return t.Correct + t.Wrong + t.Blank }

// DoneSoFar is the summed amount of a study task or the summed attempted questions of a test task.
func (t TaskFacts) DoneSoFar() float64 {
	if t.TaskType == taskTypeTest {
		return float64(t.Attempted())
	}
	return t.AmountTotal
}

// ProgressPct is min(done / target, 1) * 100, unrounded; a non-positive target yields 0.
func ProgressPct(t TaskFacts) float64 {
	if t.Target <= 0 {
		return 0
	}
	return math.Min(t.DoneSoFar()/t.Target, 1) * 100
}

// ScorePct is (correct - wrong/3) / attempted * 100, rounded, never clamped (it can be negative). It is
// nil, not 0, when nothing was attempted.
func ScorePct(correct, wrong, attempted int64) *float64 {
	if attempted == 0 {
		return nil
	}
	v := Round2(float64(3*correct-wrong) / float64(3*attempted) * 100)
	return &v
}

// WeightedCompletion is the weight-weighted mean of the unrounded per-task progress, rounded once; 0 for
// no tasks (or no weight).
func WeightedCompletion(tasks []TaskFacts) float64 {
	var weighted, weights float64
	for _, t := range tasks {
		weighted += float64(t.Weight) * ProgressPct(t)
		weights += float64(t.Weight)
	}
	if weights == 0 {
		return 0
	}
	return Round2(weighted / weights)
}

// SubjectNumbers are the per-subject results of one plan.
type SubjectNumbers struct {
	SubjectID      int64
	CompletionPct  float64
	ScorePct       *float64
	AttemptedTotal int64
}

// SubjectRollup groups tasks by subject (ascending subject id) and computes each subject's completion from
// its tasks and its score from the raw sums of its tasks' answers, never from the tasks' own scores.
func SubjectRollup(tasks []TaskFacts) []SubjectNumbers {
	bySubject := map[int64][]TaskFacts{}
	for _, t := range tasks {
		bySubject[t.SubjectID] = append(bySubject[t.SubjectID], t)
	}
	ids := make([]int64, 0, len(bySubject))
	for id := range bySubject {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	out := make([]SubjectNumbers, 0, len(ids))
	for _, id := range ids {
		group := bySubject[id]
		var correct, wrong, attempted int64
		for _, t := range group {
			correct += t.Correct
			wrong += t.Wrong
			attempted += t.Attempted()
		}
		out = append(out, SubjectNumbers{
			SubjectID:      id,
			CompletionPct:  WeightedCompletion(group),
			ScorePct:       ScorePct(correct, wrong, attempted),
			AttemptedTotal: attempted,
		})
	}
	return out
}

// AdherencePct is reportedDays / days * 100, rounded; 0 when days is 0.
func AdherencePct(reportedDays, days int) float64 {
	if days == 0 {
		return 0
	}
	return Round2(float64(reportedDays) / float64(days) * 100)
}

// Trend values (spec section 6-5).
const (
	TrendImproving    = "improving"
	TrendDeclining    = "declining"
	TrendStable       = "stable"
	TrendBaseline     = "baseline"
	TrendInsufficient = "insufficient_data"
)

// PrevScore is a subject's numbers in the previous completed plan.
type PrevScore struct {
	ScorePct       *float64
	AttemptedTotal int64
}

// Trend compares the current score with the previous plan's. A nil prev means there is no earlier plan for
// the subject (baseline). Scores are expected to be already rounded; the delta is rounded again so float
// noise cannot move a value across the strict threshold.
func Trend(cur SubjectNumbers, prev *PrevScore, cfg TrendConfig) string {
	if prev == nil {
		return TrendBaseline
	}
	if cur.ScorePct == nil || prev.ScorePct == nil ||
		cur.AttemptedTotal < int64(cfg.MinAttempted) || prev.AttemptedTotal < int64(cfg.MinAttempted) {
		return TrendInsufficient
	}
	delta := Round2(*cur.ScorePct - *prev.ScorePct)
	switch {
	case delta > cfg.DeltaThreshold:
		return TrendImproving
	case delta < -cfg.DeltaThreshold:
		return TrendDeclining
	}
	return TrendStable
}

// Priority values (spec section 6-6).
const (
	PriorityHigh   = "high"
	PriorityMedium = "medium"
	PriorityLow    = "low"
)

// Priority applies the spec section 6-6 rules, first match wins. completionPct and scorePct must be the
// rounded values.
func Priority(completionPct float64, scorePct *float64, trend, baselineLevel string) string {
	switch {
	case scorePct != nil && *scorePct < 25:
		return PriorityHigh
	case completionPct < 70 && trend == TrendDeclining:
		return PriorityHigh
	case trend == TrendDeclining:
		return PriorityMedium
	case completionPct < 70:
		return PriorityMedium
	case completionPct < 85 || baselineLevel == "weak":
		return PriorityMedium
	}
	return PriorityLow
}
