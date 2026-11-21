package store_test

import "testing"

func TestStudyPlans_EndDateMustNotPrecedeStart(t *testing.T) {
	f := newFx(t)
	s := f.student(f.counselor())
	f.plan(s, "2026-01-05", "2026-01-05", "draft") // control: a one-day plan is valid
	err := f.tryPlan(s, "2026-01-10", "2026-01-09", "cancelled")
	requireViolation(t, err, checkViolation, "chk_plan_dates")
}

func TestStudyPlans_StatusMustBeKnown(t *testing.T) {
	f := newFx(t)
	s := f.student(f.counselor())
	err := f.tryPlan(s, "2026-01-01", "2026-01-14", "paused")
	requireViolation(t, err, checkViolation, "study_plans_status_check")
}

func TestStudyPlans_AtMostOneActivePerStudent(t *testing.T) {
	f := newFx(t)
	c := f.counselor()
	a, b := f.student(c), f.student(c)
	f.plan(a, "2026-01-01", "2026-01-14", "active")
	f.plan(b, "2026-01-01", "2026-01-14", "active") // control: another student may have one
	f.plan(a, "2025-11-01", "2025-11-14", "completed")
	err := f.tryPlan(a, "2026-02-01", "2026-02-14", "active") // not overlapping, so only the index can object
	requireViolation(t, err, uniqueViolation, "uq_one_active_plan")
}

func TestStudyPlans_AtMostOneDraftPerStudent(t *testing.T) {
	f := newFx(t)
	s := f.student(f.counselor())
	f.plan(s, "2026-01-01", "2026-01-14", "draft")
	f.plan(s, "2026-02-01", "2026-02-14", "cancelled") // control: cancelled plans are not limited
	f.plan(s, "2026-03-01", "2026-03-14", "cancelled")
	err := f.tryPlan(s, "2026-04-01", "2026-04-14", "draft")
	requireViolation(t, err, uniqueViolation, "uq_one_draft_plan")
}

func TestStudyPlans_NoOverlapForRealPlans(t *testing.T) {
	cases := []struct {
		name       string
		existing   string // status of the existing 2026-01-01..2026-01-14 plan
		newStatus  string
		start, end string
		wantReject bool
	}{
		{"active vs completed overlap", "active", "completed", "2026-01-10", "2026-01-20", true},
		{"completed vs completed overlap", "completed", "completed", "2026-01-10", "2026-01-20", true},
		{"completed vs active overlap", "completed", "active", "2026-01-10", "2026-01-20", true},
		{"shared boundary day (range is inclusive)", "completed", "active", "2026-01-14", "2026-01-20", true},
		{"fully contained", "completed", "completed", "2026-01-03", "2026-01-04", true},
		{"adjacent day is fine", "completed", "active", "2026-01-15", "2026-01-20", false},
		{"overlapping draft is fine", "active", "draft", "2026-01-10", "2026-01-20", false},
		{"overlapping cancelled is fine", "completed", "cancelled", "2026-01-10", "2026-01-20", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFx(t)
			s := f.student(f.counselor())
			f.plan(s, "2026-01-01", "2026-01-14", tc.existing)
			err := f.tryPlan(s, tc.start, tc.end, tc.newStatus)
			if tc.wantReject {
				requireViolation(t, err, exclusionViolation, "no_plan_overlap")
			} else if err != nil {
				t.Fatalf("expected insert to succeed, got %v", err)
			}
		})
	}
}

func TestStudyPlans_OverlapIsPerStudent(t *testing.T) {
	f := newFx(t)
	c := f.counselor()
	f.plan(f.student(c), "2026-01-01", "2026-01-14", "active")
	f.plan(f.student(c), "2026-01-01", "2026-01-14", "active") // same dates, different student: fine
}

func TestStudyPlans_ApprovingAnOverlappingDraftIsRejected(t *testing.T) {
	f := newFx(t)
	s := f.student(f.counselor())
	f.plan(s, "2026-01-01", "2026-01-14", "completed")
	draft := f.plan(s, "2026-01-10", "2026-01-20", "draft") // a draft may overlap...
	err := f.exec(`UPDATE study_plans SET status = 'active', activated_at = now() WHERE id = $1`, draft)
	requireViolation(t, err, exclusionViolation, "no_plan_overlap") // ...but approve (spec §9 step 3) may not
}

func TestStudyPlans_PreviousPlanMustBelongToSameStudent(t *testing.T) {
	f := newFx(t)
	c := f.counselor()
	a, b := f.student(c), f.student(c)
	prev := f.plan(a, "2026-01-01", "2026-01-14", "completed")

	f.must(`INSERT INTO study_plans (student_id, start_date, end_date, status, previous_plan_id)
	        VALUES ($1, $2, $3, 'draft', $4)`, a, day("2026-01-15"), day("2026-01-28"), prev) // control: same student

	err := f.exec(`INSERT INTO study_plans (student_id, start_date, end_date, status, previous_plan_id)
	               VALUES ($1, $2, $3, 'cancelled', $4)`, b, day("2026-01-15"), day("2026-01-28"), prev)
	requireViolation(t, err, fkViolation, "study_plans_previous_plan_same_student_fkey")

	err = f.exec(`INSERT INTO study_plans (student_id, start_date, end_date, status, previous_plan_id)
	              VALUES ($1, $2, $3, 'cancelled', 999999)`, a, day("2026-01-15"), day("2026-01-28"))
	requireViolation(t, err, fkViolation, "study_plans_previous_plan_same_student_fkey")

	err = f.exec(`DELETE FROM study_plans WHERE id = $1`, prev) // history is never silently cut
	requireViolation(t, err, fkViolation, "study_plans_previous_plan_same_student_fkey")
}

func TestStudyPlans_RequireStudentAndBlockStudentDelete(t *testing.T) {
	f := newFx(t)
	err := f.tryPlan(999999, "2026-01-01", "2026-01-14", "draft")
	requireViolation(t, err, fkViolation, "study_plans_student_id_fkey")

	s := f.student(f.counselor())
	f.plan(s, "2026-01-01", "2026-01-14", "draft")
	err = f.exec(`DELETE FROM students WHERE id = $1`, s)
	requireViolation(t, err, fkViolation, "study_plans_student_id_fkey")
}

func TestUpdatedAt_StudyPlans(t *testing.T) {
	f := newFx(t)
	p := f.plan(f.student(f.counselor()), "2026-01-01", "2026-01-14", "draft")
	f.requireUpdatedAtTouched("study_plans", p, "status = status")
}

func TestStudyPlans_PlannedEndDateRules(t *testing.T) {
	f := newFx(t)
	s := f.student(f.counselor())

	draft := f.plan(s, "2026-03-01", "2026-03-14", "draft")
	var isNull bool
	f.scan(&isNull, `SELECT planned_end_date IS NULL FROM study_plans WHERE id = $1`, draft)
	if !isNull {
		t.Fatalf("a new plan must have planned_end_date NULL")
	}

	set := `UPDATE study_plans SET planned_end_date = $1 WHERE id = $2`
	err := f.exec(set, day("2026-03-20"), draft)
	requireViolation(t, err, checkViolation, "study_plans_planned_end_date_check")

	active := f.plan(s, "2026-02-01", "2026-02-14", "active")
	err = f.exec(set, day("2026-02-20"), active)
	requireViolation(t, err, checkViolation, "study_plans_planned_end_date_check")

	completed := f.plan(s, "2026-01-01", "2026-01-14", "completed")
	err = f.exec(set, day("2026-01-14"), completed) // equal to end_date
	requireViolation(t, err, checkViolation, "study_plans_planned_end_date_check")
	err = f.exec(set, day("2026-01-10"), completed) // earlier than end_date
	requireViolation(t, err, checkViolation, "study_plans_planned_end_date_check")
	f.must(set, day("2026-01-20"), completed) // control: later than end_date

	// cancelling a plan whose planned_end_date is NULL is unaffected
	f.must(`UPDATE study_plans SET status = 'cancelled' WHERE id = $1`, active)
}
