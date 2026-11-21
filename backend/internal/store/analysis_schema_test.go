package store_test

import "testing"

func (f *fx) analysis(planID int64) {
	f.t.Helper()
	f.must(`INSERT INTO plan_analyses (plan_id, overall_completion_pct, adherence_pct, reported_days, plan_days)
	        VALUES ($1, 86.67, 100.00, 3, 3)`, planID)
}

func TestPlanAnalyses_OnePerPlanWithSafeDefaults(t *testing.T) {
	f := newFx(t)
	w := f.world()
	f.analysis(w.plan)
	if n := f.count(`SELECT count(*) FROM plan_analyses
	                 WHERE plan_id = $1 AND ai_status = 'pending' AND regenerated_count = 0`, w.plan); n != 1 {
		t.Fatalf("plan_analyses defaults must be ai_status='pending', regenerated_count=0")
	}
	err := f.exec(`INSERT INTO plan_analyses (plan_id, overall_completion_pct, adherence_pct, reported_days, plan_days)
	               VALUES ($1, 50, 50, 1, 2)`, w.plan)
	requireViolation(t, err, uniqueViolation, "plan_analyses_pkey")
}

func TestPlanAnalyses_RequirePlanAndStatusMustBeKnown(t *testing.T) {
	f := newFx(t)
	w := f.world()
	err := f.exec(`INSERT INTO plan_analyses (plan_id, overall_completion_pct, adherence_pct, reported_days, plan_days)
	               VALUES (999999, 50, 50, 1, 2)`)
	requireViolation(t, err, fkViolation, "plan_analyses_plan_id_fkey")

	err = f.exec(`INSERT INTO plan_analyses (plan_id, overall_completion_pct, adherence_pct, reported_days, plan_days, ai_status)
	              VALUES ($1, 50, 50, 1, 2, 'weird')`, w.plan)
	requireViolation(t, err, checkViolation, "plan_analyses_ai_status_check")
}

func TestPlanAnalyses_NumbersAreRequired(t *testing.T) {
	f := newFx(t)
	w := f.world()
	err := f.exec(`INSERT INTO plan_analyses (plan_id, overall_completion_pct, adherence_pct, reported_days, plan_days)
	               VALUES ($1, NULL, 50, 1, 2)`, w.plan)
	requireNotNull(t, err, "overall_completion_pct")
}

func TestPlanSubjectAnalyses_RulesAndNullVersusZero(t *testing.T) {
	f := newFx(t)
	w := f.world()
	other := f.subject(w.student, "physics")
	f.analysis(w.plan)

	insert := `INSERT INTO plan_subject_analyses (plan_id, subject_id, completion_pct, score_pct, attempted_total, trend, priority)
	           VALUES ($1, $2, 80, $3::numeric, $4::int, $5, $6)`

	// controls: NULL score (no tests taken) and a negative score are both legal and are preserved as-is (spec §6-2)
	f.must(insert, w.plan, w.subject, nil, 0, "baseline", "medium")
	f.must(insert, w.plan, other, "-33.33", 3, "insufficient_data", "high")
	if n := f.count(`SELECT count(*) FROM plan_subject_analyses WHERE score_pct IS NULL`); n != 1 {
		t.Fatalf("NULL score_pct must stay NULL, not 0")
	}
	if n := f.count(`SELECT count(*) FROM plan_subject_analyses WHERE score_pct < 0`); n != 1 {
		t.Fatalf("negative score_pct must be stored unclamped")
	}

	err := f.exec(insert, w.plan, w.subject, "10", 3, "stable", "low")
	requireViolation(t, err, uniqueViolation, "plan_subject_analyses_pkey")

	third := f.subject(w.student, "chemistry")
	err = f.exec(insert, w.plan, third, "10", 3, "rising", "low")
	requireViolation(t, err, checkViolation, "plan_subject_analyses_trend_check")
	err = f.exec(insert, w.plan, third, "10", 3, "stable", "urgent")
	requireViolation(t, err, checkViolation, "plan_subject_analyses_priority_check")
}

func TestPlanSubjectAnalyses_RequireAnalysisAndSubject(t *testing.T) {
	f := newFx(t)
	w := f.world()
	insert := `INSERT INTO plan_subject_analyses (plan_id, subject_id, completion_pct, attempted_total, trend, priority)
	           VALUES ($1, $2, 80, 0, 'stable', 'low')`
	err := f.exec(insert, w.plan, w.subject) // no plan_analyses row yet
	requireViolation(t, err, fkViolation, "plan_subject_analyses_plan_id_fkey")

	f.analysis(w.plan)
	err = f.exec(insert, w.plan, 999999)
	requireViolation(t, err, fkViolation, "plan_subject_analyses_subject_id_fkey")

	f.must(insert, w.plan, w.subject)
	err = f.exec(`DELETE FROM subjects WHERE id = $1`, w.subject) // history must not lose its subject
	requireViolation(t, err, fkViolation, "plan_subject_analyses_subject_id_fkey")
}

func TestCascades_DeletingAPlanRemovesItsAnalyses(t *testing.T) {
	f := newFx(t)
	w := f.world()
	f.analysis(w.plan)
	f.must(`INSERT INTO plan_subject_analyses (plan_id, subject_id, completion_pct, attempted_total, trend, priority)
	        VALUES ($1, $2, 80, 0, 'stable', 'low')`, w.plan, w.subject)
	f.must(`DELETE FROM study_plans WHERE id = $1`, w.plan)
	for _, table := range []string{"plan_analyses", "plan_subject_analyses"} {
		if n := f.count("SELECT count(*) FROM " + table); n != 0 {
			t.Fatalf("%s rows after plan delete = %d, want 0", table, n)
		}
	}
}

func TestAIGenerations_Rules(t *testing.T) {
	f := newFx(t)
	w := f.world()
	insert := `INSERT INTO ai_generations (plan_id, purpose, model, status) VALUES ($1, $2, $3, $4)`

	f.must(insert, w.plan, "analysis_notes", "gpt-4.1-mini", "ok")
	f.must(insert, nil, "copy_message", "gpt-4.1-mini", "timeout") // plan_id is optional

	err := f.exec(insert, w.plan, "poem", "gpt-4.1-mini", "ok")
	requireViolation(t, err, checkViolation, "ai_generations_purpose_check")
	err = f.exec(insert, w.plan, "next_plan", "gpt-4.1-mini", "maybe")
	requireViolation(t, err, checkViolation, "ai_generations_status_check")
	err = f.exec(insert, w.plan, "next_plan", nil, "ok")
	requireNotNull(t, err, "model")
	err = f.exec(insert, 999999, "next_plan", "gpt-4.1-mini", "ok")
	requireViolation(t, err, fkViolation, "ai_generations_plan_id_fkey")
}

func TestAIGenerations_SurvivePlanDeletionWithNullPlan(t *testing.T) {
	f := newFx(t)
	w := f.world()
	f.must(`INSERT INTO ai_generations (plan_id, purpose, model, status) VALUES ($1, 'next_plan', 'm', 'ok')`, w.plan)
	f.must(`DELETE FROM study_plans WHERE id = $1`, w.plan)
	if n := f.count(`SELECT count(*) FROM ai_generations WHERE plan_id IS NULL`); n != 1 {
		t.Fatalf("cost-tracking rows must survive plan deletion with plan_id = NULL (ON DELETE SET NULL)")
	}
}

func TestPlanAnalyses_RangeChecks(t *testing.T) {
	insert := `INSERT INTO plan_analyses
	             (plan_id, overall_completion_pct, adherence_pct, reported_days, plan_days, regenerated_count)
	           VALUES ($1, $2::numeric, $3::numeric, $4::int, $5::int, $6::int)`

	cases := []struct {
		name        string
		overall     string
		adherence   string
		reported    int
		planDays    int
		regenerated int
		constraint  string // empty = control that must succeed
	}{
		{"overall above 100", "100.01", "50", 1, 2, 0, "plan_analyses_overall_completion_pct_range"},
		{"overall below 0", "-0.01", "50", 1, 2, 0, "plan_analyses_overall_completion_pct_range"},
		{"adherence above 100", "50", "100.01", 1, 2, 0, "plan_analyses_adherence_pct_range"},
		{"adherence below 0", "50", "-0.01", 1, 2, 0, "plan_analyses_adherence_pct_range"},
		{"plan_days zero", "50", "50", 0, 0, 0, "plan_analyses_days_check"},
		{"reported_days negative", "50", "50", -1, 3, 0, "plan_analyses_days_check"},
		{"reported_days above plan_days", "50", "50", 4, 3, 0, "plan_analyses_days_check"},
		{"regenerated_count negative", "50", "50", 1, 3, -1, "plan_analyses_regenerated_count_check"},
		{"lower bounds", "0", "0", 0, 1, 0, ""},
		{"upper bounds", "100", "100", 3, 3, 0, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFx(t)
			w := f.world()
			err := f.exec(insert, w.plan, tc.overall, tc.adherence, tc.reported, tc.planDays, tc.regenerated)
			if tc.constraint == "" {
				if err != nil {
					t.Fatalf("control must succeed: %v", err)
				}
				return
			}
			requireViolation(t, err, checkViolation, tc.constraint)
		})
	}
}

func TestPlanSubjectAnalyses_RangeChecks(t *testing.T) {
	insert := `INSERT INTO plan_subject_analyses (plan_id, subject_id, completion_pct, score_pct, attempted_total, trend, priority)
	           VALUES ($1, $2, $3::numeric, $4::numeric, $5::int, 'stable', 'low')`

	cases := []struct {
		name       string
		completion string
		score      any
		attempted  int
		constraint string // empty = control that must succeed
	}{
		{"completion above 100", "100.01", "10", 3, "plan_subject_analyses_completion_pct_range"},
		{"completion below 0", "-0.01", "10", 3, "plan_subject_analyses_completion_pct_range"},
		{"score below the true minimum", "50", "-33.35", 3, "plan_subject_analyses_score_pct_range"},
		{"score above 100", "50", "100.01", 3, "plan_subject_analyses_score_pct_range"},
		{"attempted negative", "50", "10", -1, "plan_subject_analyses_attempted_total_check"},
		{"score without attempts", "50", "10", 0, "plan_subject_analyses_score_null_iff_no_attempts"},
		{"attempts without score", "50", nil, 5, "plan_subject_analyses_score_null_iff_no_attempts"},
		{"all wrong is -33.33", "50", "-33.33", 3, ""},
		{"perfect score and full completion", "100", "100", 3, ""},
		{"no attempts and no score", "0", nil, 0, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFx(t)
			w := f.world()
			f.analysis(w.plan)
			err := f.exec(insert, w.plan, w.subject, tc.completion, tc.score, tc.attempted)
			if tc.constraint == "" {
				if err != nil {
					t.Fatalf("control must succeed: %v", err)
				}
				return
			}
			requireViolation(t, err, checkViolation, tc.constraint)
		})
	}
}

func TestPlanSubjectAnalyses_SubjectMustBelongToThePlansStudent(t *testing.T) {
	f := newFx(t)
	w := f.world()
	otherStudent := f.student(w.counselor) // same counselor, different student
	foreign := f.subject(otherStudent, "physics")
	f.analysis(w.plan)

	insert := `INSERT INTO plan_subject_analyses (plan_id, subject_id, completion_pct, attempted_total, trend, priority)
	           VALUES ($1, $2, 80, 0, 'stable', 'low')`

	err := f.exec(insert, w.plan, foreign)
	requireViolation(t, err, checkViolation, "plan_subject_analyses_same_student")

	f.must(insert, w.plan, w.subject) // control: a subject of the plan's own student
	err = f.exec(`UPDATE plan_subject_analyses SET subject_id = $1 WHERE plan_id = $2`, foreign, w.plan)
	requireViolation(t, err, checkViolation, "plan_subject_analyses_same_student")

	// controls: an UPDATE of another column, and a move to a subject of the same student, are fine
	f.must(`UPDATE plan_subject_analyses SET completion_pct = 90 WHERE plan_id = $1`, w.plan)
	own := f.subject(w.student, "chemistry")
	f.must(`UPDATE plan_subject_analyses SET subject_id = $1 WHERE plan_id = $2`, own, w.plan)
}
