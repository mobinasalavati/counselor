package store_test

import (
	"strings"
	"testing"
	"time"
)

// Schema rules of migrations 00012 (nightly reporting) and 00013 (report motivation).
// Constraint names are part of the contract: update the matching assertion when renaming one.

// obligationDue is noon UTC on 2026-01-05, which is the same calendar day in Asia/Tehran.
var obligationDue = time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)

func (f *fx) openObligation(planID, studentID int64, date string) error {
	return f.exec(
		`INSERT INTO report_obligations (student_id, plan_id, report_date, due_at) VALUES ($1, $2, $3, $4)`,
		studentID, planID, day(date), obligationDue)
}

func TestDailyReports_ActivityKindAndRevision(t *testing.T) {
	f := newFx(t)
	w := f.world()
	id := f.report(w.plan, w.student, "2026-01-05")
	if n := f.count(`SELECT count(*) FROM daily_reports WHERE id = $1 AND activity_kind = 'legacy' AND revision = 1`, id); n != 1 {
		t.Fatal("a new report must default to activity_kind 'legacy' and revision 1")
	}
	requireViolation(t,
		f.exec(`UPDATE daily_reports SET activity_kind = 'sleeping' WHERE id = $1`, id),
		checkViolation, "daily_reports_activity_kind_check")
	requireViolation(t,
		f.exec(`UPDATE daily_reports SET revision = 0 WHERE id = $1`, id),
		checkViolation, "daily_reports_revision_check")
	for _, kind := range []string{"tasks", "no_study", "unassigned"} {
		f.must(`UPDATE daily_reports SET activity_kind = $2 WHERE id = $1`, id, kind)
	}
}

func TestReportingPolicies_DeadlineRange(t *testing.T) {
	f := newFx(t)
	w := f.world()
	for _, minutes := range []int{0, 1440, -5} {
		err := f.exec(
			`INSERT INTO student_reporting_policies (student_id, effective_date, enabled, deadline_minutes, updated_by)
			 VALUES ($1, '2026-01-01', true, $2, $3)`, w.student, minutes, w.counselor)
		requireViolation(t, err, checkViolation, "student_reporting_policies_deadline_minutes_check")
	}
	f.must(`INSERT INTO student_reporting_policies (student_id, effective_date, enabled, deadline_minutes, updated_by)
	        VALUES ($1, '2026-01-01', true, 1439, $2)`, w.student, w.counselor)
	err := f.exec(`INSERT INTO student_reporting_policies (student_id, effective_date, enabled, deadline_minutes, updated_by)
	               VALUES ($1, '2026-01-01', false, 600, $2)`, w.student, w.counselor)
	requireViolation(t, err, uniqueViolation, "student_reporting_policies_pkey")
}

func TestReportObligations_OnePerPlanDay(t *testing.T) {
	f := newFx(t)
	w := f.world()
	if err := f.openObligation(w.plan, w.student, "2026-01-05"); err != nil {
		t.Fatal(err)
	}
	requireViolation(t, f.openObligation(w.plan, w.student, "2026-01-05"),
		uniqueViolation, "report_obligations_plan_day_key")
}

func TestReportObligations_PlanMustBelongToStudent(t *testing.T) {
	f := newFx(t)
	w := f.world()
	other := f.student(w.counselor)
	requireViolation(t, f.openObligation(w.plan, other, "2026-01-05"),
		fkViolation, "report_obligations_plan_student_fkey")
}

func TestReportObligations_DueDayMatchesTehranDate(t *testing.T) {
	f := newFx(t)
	w := f.world()
	// 21:00 UTC on Jan 5 is 00:30 on Jan 6 in Asia/Tehran, so it is not Jan 5's deadline.
	err := f.exec(
		`INSERT INTO report_obligations (student_id, plan_id, report_date, due_at) VALUES ($1, $2, '2026-01-05', '2026-01-05T21:00:00Z')`,
		w.student, w.plan)
	requireViolation(t, err, checkViolation, "report_obligations_due_day_check")
}

func TestReportObligations_SubmissionColumnsMatchState(t *testing.T) {
	f := newFx(t)
	w := f.world()
	report := f.report(w.plan, w.student, "2026-01-05")
	if err := f.openObligation(w.plan, w.student, "2026-01-05"); err != nil {
		t.Fatal(err)
	}

	// submitted needs both report_id and submitted_at
	requireViolation(t,
		f.exec(`UPDATE report_obligations SET state = 'submitted' WHERE plan_id = $1`, w.plan),
		checkViolation, "report_obligations_submission_check")
	requireViolation(t,
		f.exec(`UPDATE report_obligations SET state = 'submitted', report_id = $2 WHERE plan_id = $1`, w.plan, report),
		checkViolation, "report_obligations_submission_check")
	// a non-submitted state may not carry a report
	requireViolation(t,
		f.exec(`UPDATE report_obligations SET report_id = $2, submitted_at = now() WHERE plan_id = $1`, w.plan, report),
		checkViolation, "report_obligations_submission_check")

	f.must(`UPDATE report_obligations SET state = 'submitted', report_id = $2, submitted_at = now() WHERE plan_id = $1`,
		w.plan, report)
}

func TestReportObligations_ReportMustBeThatDayOfThatPlan(t *testing.T) {
	f := newFx(t)
	w := f.world()
	otherDay := f.report(w.plan, w.student, "2026-01-06")
	if err := f.openObligation(w.plan, w.student, "2026-01-05"); err != nil {
		t.Fatal(err)
	}
	err := f.exec(
		`UPDATE report_obligations SET state = 'submitted', report_id = $2, submitted_at = now() WHERE plan_id = $1`,
		w.plan, otherDay)
	requireViolation(t, err, fkViolation, "report_obligations_report_day_fkey")
}

func TestReportObligations_WaiverNeedsActorTimeAndReason(t *testing.T) {
	f := newFx(t)
	w := f.world()
	if err := f.openObligation(w.plan, w.student, "2026-01-05"); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		sql  string
		args []any
	}{
		{"no reason", `UPDATE report_obligations SET state = 'waived', waived_at = now(), waived_by = $2 WHERE plan_id = $1`, []any{w.plan, w.counselor}},
		{"blank reason", `UPDATE report_obligations SET state = 'waived', waived_at = now(), waived_by = $2, waiver_reason = '   ' WHERE plan_id = $1`, []any{w.plan, w.counselor}},
		{"reason too long", `UPDATE report_obligations SET state = 'waived', waived_at = now(), waived_by = $2, waiver_reason = repeat('x', 1001) WHERE plan_id = $1`, []any{w.plan, w.counselor}},
		{"no actor", `UPDATE report_obligations SET state = 'waived', waived_at = now(), waiver_reason = 'sick' WHERE plan_id = $1`, []any{w.plan}},
		{"reason on an open obligation", `UPDATE report_obligations SET waiver_reason = 'sick' WHERE plan_id = $1`, []any{w.plan}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			requireViolation(t, f.exec(tc.sql, tc.args...), checkViolation, "report_obligations_waiver_check")
		})
	}
	f.must(`UPDATE report_obligations SET state = 'waived', waived_at = now(), waived_by = $2, waiver_reason = 'sick' WHERE plan_id = $1`,
		w.plan, w.counselor)
}

func TestReportObligations_UnknownState(t *testing.T) {
	f := newFx(t)
	w := f.world()
	err := f.exec(
		`INSERT INTO report_obligations (student_id, plan_id, report_date, due_at, state) VALUES ($1, $2, '2026-01-05', $3, 'late')`,
		w.student, w.plan, obligationDue)
	requireViolation(t, err, checkViolation, "report_obligations_state_check")
}

func TestReportDrafts_Rules(t *testing.T) {
	f := newFx(t)
	w := f.world()
	insert := func(date, data string, revision int, taskRevision string) error {
		return f.exec(
			`INSERT INTO report_drafts (student_id, plan_id, report_date, data, revision, task_revision)
			 VALUES ($1, $2, $3, $4::jsonb, $5, $6)`, w.student, w.plan, day(date), data, revision, taskRevision)
	}
	requireViolation(t, insert("2026-01-05", `[]`, 1, ""), checkViolation, "report_drafts_data_check")
	requireViolation(t, insert("2026-01-05", `{}`, 0, ""), checkViolation, "report_drafts_revision_check")
	requireViolation(t, f.exec(
		`INSERT INTO report_drafts (student_id, plan_id, report_date, data) VALUES ($1, $2, '2026-01-05', jsonb_build_object('n', repeat('x', 140000)))`,
		w.student, w.plan), checkViolation, "report_drafts_data_check")
	requireViolation(t, f.exec(
		`INSERT INTO report_drafts (student_id, plan_id, report_date, data, task_revision) VALUES ($1, $2, '2026-01-05', '{}', repeat('x', 129))`,
		w.student, w.plan), checkViolation, "report_drafts_task_revision_check")

	if err := insert("2026-01-05", `{}`, 1, ""); err != nil {
		t.Fatal(err)
	}
	requireViolation(t, insert("2026-01-05", `{}`, 1, ""), uniqueViolation, "report_drafts_pkey")

	other := f.student(w.counselor)
	err := f.exec(`INSERT INTO report_drafts (student_id, plan_id, report_date, data) VALUES ($1, $2, '2026-01-06', '{}')`, other, w.plan)
	requireViolation(t, err, fkViolation, "report_drafts_plan_id_student_id_fkey")
}

func TestReportReviews_Rules(t *testing.T) {
	f := newFx(t)
	w := f.world()
	report := f.report(w.plan, w.student, "2026-01-05")
	insert := func(reaction, message string, revision int) error {
		return f.exec(
			`INSERT INTO report_reviews (report_id, plan_id, student_id, report_date, report_revision, counselor_id, reaction, message, reviewed_at, updated_at)
			 VALUES ($1, $2, $3, '2026-01-05', $4, $5, $6, $7, now(), now())`,
			report, w.plan, w.student, revision, w.counselor, reaction, message)
	}
	requireViolation(t, insert("clap", "", 1), checkViolation, "report_reviews_reaction_check")
	requireViolation(t, insert("seen", "", 0), checkViolation, "report_reviews_report_revision_check")
	requireViolation(t, insert("seen", strings.Repeat("x", 1001), 1), checkViolation, "report_reviews_message_check")

	if err := insert("encourage", "bravo", 1); err != nil {
		t.Fatal(err)
	}
	requireViolation(t, insert("seen", "", 1), uniqueViolation, "report_reviews_pkey")

	// a review follows its report: deleting the report removes it
	f.must(`DELETE FROM daily_reports WHERE id = $1`, report)
	if n := f.count(`SELECT count(*) FROM report_reviews`); n != 0 {
		t.Fatalf("review survived its report: %d rows", n)
	}
}

func TestReportReviews_ReportIdentityMustMatch(t *testing.T) {
	f := newFx(t)
	w := f.world()
	report := f.report(w.plan, w.student, "2026-01-05")
	err := f.exec(
		`INSERT INTO report_reviews (report_id, plan_id, student_id, report_date, report_revision, counselor_id, reaction, reviewed_at, updated_at)
		 VALUES ($1, $2, $3, '2026-01-06', 1, $4, 'seen', now(), now())`,
		report, w.plan, w.student, w.counselor)
	requireViolation(t, err, fkViolation, "report_reviews_report_id_plan_id_student_id_report_date_fkey")
}

func TestPlanExplanations_Rules(t *testing.T) {
	f := newFx(t)
	w := f.world()
	hash := "0123456789abcdef0123456789abcdef"
	insert := func(hash, message string) error {
		return f.exec(
			`INSERT INTO plan_explanations (plan_id, student_id, counselor_id, content_hash, message, updated_at)
			 VALUES ($1, $2, $3, $4, $5, now())`, w.plan, w.student, w.counselor, hash, message)
	}
	requireViolation(t, insert("short", "hello"), checkViolation, "plan_explanations_content_hash_check")
	requireViolation(t, insert(hash, ""), checkViolation, "plan_explanations_message_check")
	requireViolation(t, insert(hash, strings.Repeat("x", 2001)), checkViolation, "plan_explanations_message_check")
	if err := insert(hash, "hello"); err != nil {
		t.Fatal(err)
	}
	requireViolation(t, insert(hash, "again"), uniqueViolation, "plan_explanations_pkey")
}

func TestMotivationTables_Rules(t *testing.T) {
	f := newFx(t)
	w := f.world()

	requireViolation(t, f.exec(`INSERT INTO motivation_config (id) VALUES (false)`), checkViolation, "motivation_config_id_check")
	requireViolation(t, f.exec(`INSERT INTO motivation_config (id) VALUES (true)`), uniqueViolation, "motivation_config_pkey")

	requireViolation(t, f.exec(
		`INSERT INTO motivation_enrollments (student_id, enrolled_at, rule_version) VALUES ($1, now(), 2)`, w.student),
		checkViolation, "motivation_enrollments_rule_version_check")

	for _, target := range []int{0, 8} {
		requireViolation(t, f.exec(
			`INSERT INTO motivation_goals (student_id, week_start, requested_target, updated_at) VALUES ($1, '2026-01-03', $2, now())`,
			w.student, target), checkViolation, "motivation_goals_requested_target_check")
	}
	f.must(`INSERT INTO motivation_goals (student_id, week_start, requested_target, updated_at) VALUES ($1, '2026-01-03', 7, now())`, w.student)

	requireViolation(t, f.exec(
		`INSERT INTO motivation_badges (student_id, code, earned_at) VALUES ($1, 'gold_star', now())`, w.student),
		checkViolation, "motivation_badges_code_check")
	f.must(`INSERT INTO motivation_badges (student_id, code, earned_at) VALUES ($1, 'first_report', now())`, w.student)
	requireViolation(t, f.exec(
		`INSERT INTO motivation_badges (student_id, code, earned_at) VALUES ($1, 'first_report', now())`, w.student),
		uniqueViolation, "motivation_badges_pkey")

	f.must(`INSERT INTO motivation_points (student_id, report_date, earned_at) VALUES ($1, '2026-01-05', now())`, w.student)
	requireViolation(t, f.exec(
		`INSERT INTO motivation_points (student_id, report_date, earned_at) VALUES ($1, '2026-01-05', now())`, w.student),
		uniqueViolation, "motivation_points_pkey")

	requireViolation(t, f.exec(
		`INSERT INTO motivation_weeks (student_id, week_start, result) VALUES ($1, '2026-01-03', '[]')`, w.student),
		checkViolation, "motivation_weeks_result_check")
}

// Draft retention: a draft whose plan is closed, or whose obligation is waived or cancelled,
// expires within 7 days; reopening the obligation makes it permanent again.
func TestReportDrafts_ExpireWhenPlanOrObligationIsSettled(t *testing.T) {
	f := newFx(t)
	w := f.world()
	f.must(`INSERT INTO report_drafts (student_id, plan_id, report_date, data) VALUES ($1, $2, '2026-01-05', '{}')`, w.student, w.plan)
	f.must(`INSERT INTO report_drafts (student_id, plan_id, report_date, data) VALUES ($1, $2, '2026-01-06', '{}')`, w.student, w.plan)
	if n := f.count(`SELECT count(*) FROM report_drafts WHERE expires_at IS NULL`); n != 2 {
		t.Fatalf("a fresh draft must not expire, got %d without expires_at", n)
	}

	// obligation trigger: waive -> expires in at most 7 days, reopen -> never expires
	if err := f.openObligation(w.plan, w.student, "2026-01-05"); err != nil {
		t.Fatal(err)
	}
	f.must(`UPDATE report_obligations SET state = 'waived', waived_at = now(), waived_by = $2, waiver_reason = 'sick' WHERE plan_id = $1`,
		w.plan, w.counselor)
	if n := f.count(`SELECT count(*) FROM report_drafts WHERE report_date = '2026-01-05'
	                 AND expires_at IS NOT NULL AND expires_at <= now() + interval '7 days 1 minute'`); n != 1 {
		t.Fatal("waiving an obligation must give its draft an expiry within 7 days")
	}
	if n := f.count(`SELECT count(*) FROM report_drafts WHERE report_date = '2026-01-06' AND expires_at IS NULL`); n != 1 {
		t.Fatal("another day's draft must be untouched")
	}
	f.must(`UPDATE report_obligations SET state = 'open', waived_at = NULL, waived_by = NULL, waiver_reason = NULL WHERE plan_id = $1`, w.plan)
	if n := f.count(`SELECT count(*) FROM report_drafts WHERE report_date = '2026-01-05' AND expires_at IS NULL`); n != 1 {
		t.Fatal("reopening an obligation must make its draft permanent again")
	}

	// plan trigger: completing the plan gives every remaining draft an expiry
	f.must(`UPDATE study_plans SET status = 'completed', completed_at = now() WHERE id = $1`, w.plan)
	if n := f.count(`SELECT count(*) FROM report_drafts WHERE plan_id = $1 AND expires_at IS NOT NULL
	                 AND expires_at <= now() + interval '7 days 1 minute'`, w.plan); n != 2 {
		t.Fatalf("closing a plan must give all its drafts an expiry within 7 days, got %d of 2", n)
	}
}
