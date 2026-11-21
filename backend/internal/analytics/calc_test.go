package analytics

import (
	"math"
	"testing"
)

func ptr(v float64) *float64 { return &v }

func approx(got, want float64) bool { return math.Abs(got-want) < 1e-9 }

func testTask(id, subject int64, target float64, weight int32, correct, wrong, blank int64) TaskFacts {
	return TaskFacts{TaskID: id, SubjectID: subject, TaskType: "test", Target: target, Weight: weight,
		Correct: correct, Wrong: wrong, Blank: blank}
}

func studyTask(id, subject int64, target float64, weight int32, amount float64) TaskFacts {
	return TaskFacts{TaskID: id, SubjectID: subject, TaskType: "study", Target: target, Weight: weight, AmountTotal: amount}
}

func TestSpecExample_6_8(t *testing.T) {
	t1 := testTask(1, 1, 60, 2, 35, 15, 10)
	t2 := studyTask(2, 1, 5, 1, 3)
	tasks := []TaskFacts{t1, t2}

	if got := ProgressPct(t1); got != 100 {
		t.Errorf("T1 progress = %v, want 100", got)
	}
	if got := Round2(ProgressPct(t2)); got != 60 {
		t.Errorf("T2 progress = %v, want 60", got)
	}
	if s := ScorePct(t1.Correct, t1.Wrong, t1.Attempted()); s == nil || *s != 50 {
		t.Errorf("T1 score = %v, want 50", s)
	}

	rollup := SubjectRollup(tasks)
	if len(rollup) != 1 {
		t.Fatalf("rollup has %d subjects, want 1", len(rollup))
	}
	cur := rollup[0]
	if cur.CompletionPct != 86.67 {
		t.Errorf("completion = %v, want 86.67", cur.CompletionPct)
	}
	if cur.ScorePct == nil || *cur.ScorePct != 50 {
		t.Errorf("score = %v, want 50", cur.ScorePct)
	}
	if cur.AttemptedTotal != 60 {
		t.Errorf("attempted = %d, want 60", cur.AttemptedTotal)
	}
	if got := WeightedCompletion(tasks); got != 86.67 {
		t.Errorf("weighted completion = %v, want 86.67", got)
	}
	if got := AdherencePct(3, 3); got != 100 {
		t.Errorf("adherence = %v, want 100", got)
	}
	trend := Trend(cur, &PrevScore{ScorePct: ptr(38), AttemptedTotal: 40}, DefaultTrendConfig)
	if trend != TrendImproving {
		t.Errorf("trend = %q, want improving", trend)
	}
	if got := Priority(86.67, ptr(50), TrendImproving, "medium"); got != PriorityLow {
		t.Errorf("priority = %q, want low", got)
	}
}

func TestRound2_HalfAwayFromZeroAndNoNegativeZero(t *testing.T) {
	cases := []struct{ in, want float64 }{
		{86.666, 86.67}, {-33.333, -33.33}, {0.005, 0.01}, {-0.005, -0.01}, {1.004, 1}, {100, 100},
	}
	for _, c := range cases {
		if got := Round2(c.in); got != c.want {
			t.Errorf("Round2(%v) = %v, want %v", c.in, got, c.want)
		}
	}
	if got := Round2(-0.001); math.Signbit(got) {
		t.Errorf("Round2(-0.001) = negative zero, want +0")
	}
}

func TestProgressPct_EdgeCases(t *testing.T) {
	if got := ProgressPct(studyTask(1, 1, 5, 1, 0)); got != 0 {
		t.Errorf("no reports (study) = %v, want 0", got)
	}
	if got := ProgressPct(testTask(1, 1, 60, 1, 0, 0, 0)); got != 0 {
		t.Errorf("no reports (test) = %v, want 0", got)
	}
	if got := ProgressPct(studyTask(1, 1, 5, 1, 8)); got != 100 {
		t.Errorf("over target = %v, want 100", got)
	}
	if got := ProgressPct(testTask(1, 1, 50, 1, 40, 30, 10)); got != 100 {
		t.Errorf("over target (test) = %v, want 100", got)
	}
	if got := ProgressPct(studyTask(1, 1, 5, 1, 2.5)); got != 50 {
		t.Errorf("fractional amount = %v, want 50", got)
	}
}

func TestDoneSoFar_StudyUsesAmountTestUsesAttempted(t *testing.T) {
	if got := studyTask(1, 1, 5, 1, 2.5).DoneSoFar(); got != 2.5 {
		t.Errorf("study done = %v, want 2.5", got)
	}
	tt := testTask(1, 1, 60, 1, 5, 3, 2)
	if tt.Attempted() != 10 || tt.DoneSoFar() != 10 {
		t.Errorf("test attempted/done = %d/%v, want 10/10", tt.Attempted(), tt.DoneSoFar())
	}
}

func TestScorePct_NullVersusZeroAndNegative(t *testing.T) {
	if got := ScorePct(0, 0, 0); got != nil {
		t.Errorf("attempted 0 = %v, want nil", *got)
	}
	if got := ScorePct(3, 9, 12); got == nil || *got != 0 || math.Signbit(*got) {
		t.Errorf("3 correct 9 wrong = %v, want non-nil 0", got)
	}
	if got := ScorePct(0, 10, 10); got == nil || *got != -33.33 {
		t.Errorf("0 correct 10 wrong = %v, want -33.33", got)
	}
	if got := ScorePct(1, 9, 10); got == nil || *got != -20 {
		t.Errorf("1 correct 9 wrong = %v, want -20", got)
	}
}

func TestSubjectRollup_RawSumsNotAveragedPercents(t *testing.T) {
	tasks := []TaskFacts{
		testTask(1, 7, 10, 1, 10, 0, 0),
		testTask(2, 7, 300, 1, 60, 90, 150),
		studyTask(3, 2, 5, 1, 5),
	}
	rollup := SubjectRollup(tasks)
	if len(rollup) != 2 {
		t.Fatalf("rollup has %d subjects, want 2", len(rollup))
	}
	if rollup[0].SubjectID != 2 || rollup[1].SubjectID != 7 {
		t.Fatalf("subjects not ascending: %d, %d", rollup[0].SubjectID, rollup[1].SubjectID)
	}
	study := rollup[0]
	if study.ScorePct != nil || study.AttemptedTotal != 0 || study.CompletionPct != 100 {
		t.Errorf("study-only subject = %+v, want nil score, 0 attempted, 100 completion", study)
	}
	tests := rollup[1]
	// (70 - 90/3) / 310 * 100 = 12.903... -> 12.90, not mean(100, 10) = 55.
	if tests.ScorePct == nil || *tests.ScorePct != 12.9 {
		t.Errorf("score = %v, want 12.9", tests.ScorePct)
	}
	if tests.AttemptedTotal != 310 {
		t.Errorf("attempted = %d, want 310", tests.AttemptedTotal)
	}
}

func TestWeightedCompletion_UsesWeights(t *testing.T) {
	tasks := []TaskFacts{
		studyTask(1, 1, 5, 3, 5),
		studyTask(2, 1, 5, 1, 0),
	}
	if got := WeightedCompletion(tasks); got != 75 {
		t.Errorf("weights 3 and 1 = %v, want 75", got)
	}
	if got := WeightedCompletion(nil); got != 0 {
		t.Errorf("empty = %v, want 0", got)
	}
}

func TestAdherence_OneDayPlanAndZero(t *testing.T) {
	cases := []struct {
		reported, days int
		want           float64
	}{{1, 1, 100}, {0, 1, 0}, {2, 3, 66.67}, {0, 0, 0}}
	for _, c := range cases {
		if got := AdherencePct(c.reported, c.days); got != c.want {
			t.Errorf("AdherencePct(%d,%d) = %v, want %v", c.reported, c.days, got, c.want)
		}
	}
}

func TestTrend_Table(t *testing.T) {
	num := func(score *float64, attempted int64) SubjectNumbers {
		return SubjectNumbers{SubjectID: 1, ScorePct: score, AttemptedTotal: attempted}
	}
	prev := func(score *float64, attempted int64) *PrevScore {
		return &PrevScore{ScorePct: score, AttemptedTotal: attempted}
	}
	small := TrendConfig{MinAttempted: 5, DeltaThreshold: 3}
	cases := []struct {
		name string
		cur  SubjectNumbers
		prev *PrevScore
		cfg  TrendConfig
		want string
	}{
		{"no prev", num(ptr(50), 30), nil, DefaultTrendConfig, TrendBaseline},
		{"no prev and null score", num(nil, 0), nil, DefaultTrendConfig, TrendBaseline},
		{"cur score nil", num(nil, 30), prev(ptr(40), 30), DefaultTrendConfig, TrendInsufficient},
		{"prev score nil", num(ptr(50), 30), prev(nil, 30), DefaultTrendConfig, TrendInsufficient},
		{"cur attempted 19", num(ptr(60), 19), prev(ptr(40), 30), DefaultTrendConfig, TrendInsufficient},
		{"prev attempted 19", num(ptr(60), 30), prev(ptr(40), 19), DefaultTrendConfig, TrendInsufficient},
		{"delta +10 is stable", num(ptr(60), 20), prev(ptr(50), 20), DefaultTrendConfig, TrendStable},
		{"delta +10.01 improving", num(ptr(60.01), 20), prev(ptr(50), 20), DefaultTrendConfig, TrendImproving},
		{"delta -10 is stable", num(ptr(40), 20), prev(ptr(50), 20), DefaultTrendConfig, TrendStable},
		{"delta -10.01 declining", num(ptr(39.99), 20), prev(ptr(50), 20), DefaultTrendConfig, TrendDeclining},
		{"zero delta stable", num(ptr(50), 25), prev(ptr(50), 25), DefaultTrendConfig, TrendStable},
		{"custom min attempted 5", num(ptr(50), 5), prev(ptr(40), 5), small, TrendImproving},
		{"custom min attempted 4", num(ptr(50), 4), prev(ptr(40), 5), small, TrendInsufficient},
		{"custom delta +3 stable", num(ptr(53), 10), prev(ptr(50), 10), small, TrendStable},
		{"custom delta +3.01 improving", num(ptr(53.01), 10), prev(ptr(50), 10), small, TrendImproving},
		{"custom delta -3.01 declining", num(ptr(46.99), 10), prev(ptr(50), 10), small, TrendDeclining},
	}
	for _, c := range cases {
		if got := Trend(c.cur, c.prev, c.cfg); got != c.want {
			t.Errorf("%s: Trend = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestPriority_FirstMatchWins(t *testing.T) {
	cases := []struct {
		name       string
		completion float64
		score      *float64
		trend      string
		baseline   string
		want       string
	}{
		{"rule 1: score below 25", 90, ptr(24.99), TrendStable, "good", PriorityHigh},
		{"rule 2: low completion and declining", 69.99, nil, TrendDeclining, "good", PriorityHigh},
		{"rule 3: declining", 90, nil, TrendDeclining, "good", PriorityMedium},
		{"rule 4: completion below 70", 69.99, nil, TrendBaseline, "good", PriorityMedium},
		{"rule 5: completion below 85", 84.99, nil, TrendStable, "good", PriorityMedium},
		{"rule 5: weak baseline", 95, nil, TrendStable, "weak", PriorityMedium},
		{"low", 85, ptr(25), TrendStable, "good", PriorityLow},
		{"rule 1 beats the rest", 69.99, ptr(10), TrendDeclining, "weak", PriorityHigh},
		{"negative score is high", 100, ptr(-5), TrendImproving, "good", PriorityHigh},
		{"baseline never triggers rule 2", 69.99, nil, TrendBaseline, "good", PriorityMedium},
		{"insufficient never triggers rule 2", 69.99, nil, TrendInsufficient, "good", PriorityMedium},
		{"baseline never triggers rule 3", 90, nil, TrendBaseline, "good", PriorityLow},
		{"insufficient never triggers rule 3", 90, nil, TrendInsufficient, "good", PriorityLow},
		{"completion 70 declining is rule 3", 70, nil, TrendDeclining, "good", PriorityMedium},
		{"completion exactly 70 is not rule 4", 70, nil, TrendStable, "good", PriorityMedium},
	}
	for _, c := range cases {
		if got := Priority(c.completion, c.score, c.trend, c.baseline); got != c.want {
			t.Errorf("%s: Priority = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestRoundingDecidesThresholds(t *testing.T) {
	// Progress is 84.996 unrounded; the shown (and decided-on) value is 85.
	tasks := []TaskFacts{studyTask(1, 1, 1000, 1, 849.96)}
	if got := SubjectRollup(tasks)[0].CompletionPct; got != 85 {
		t.Errorf("subject completion = %v, want 85", got)
	}
	if got := WeightedCompletion(tasks); got != 85 {
		t.Errorf("weighted completion = %v, want 85", got)
	}
	if got := Priority(WeightedCompletion(tasks), nil, TrendStable, "good"); got != PriorityLow {
		t.Errorf("priority on the rounded value = %q, want low", got)
	}
	if got := Priority(84.996, nil, TrendStable, "good"); got != PriorityMedium {
		t.Errorf("priority on the unrounded value = %q, want medium (shows why rounding comes first)", got)
	}
}

func TestProgressPct_ZeroTargetIsZero(t *testing.T) {
	if got := ProgressPct(studyTask(1, 1, 0, 1, 3)); got != 0 {
		t.Errorf("zero target = %v, want 0", got)
	}
}
