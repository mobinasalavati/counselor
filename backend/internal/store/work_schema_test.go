package store_test

import "testing"

func TestTasks_ValidRowsAndDefaults(t *testing.T) {
	f := newFx(t)
	w := f.world()
	study := f.task(w.plan, w.student, w.subject, "study", "chapter")
	f.task(w.plan, w.student, w.subject, "test", "question")
	if n := f.count(`SELECT count(*) FROM tasks WHERE id = $1 AND weight = 1 AND source = 'counselor'`, study); n != 1 {
		t.Fatalf("task defaults must be weight=1, source='counselor'")
	}
}

func TestTasks_FieldRules(t *testing.T) {
	f := newFx(t)
	w := f.world()
	cases := []struct {
		name       string
		taskType   string
		unit       string
		source     string
		target     float64
		weight     int
		constraint string
	}{
		{"zero target", "study", "page", "counselor", 0, 1, "tasks_target_value_check"},
		{"negative target", "study", "page", "counselor", -5, 1, "tasks_target_value_check"},
		{"zero weight", "study", "page", "counselor", 10, 0, "tasks_weight_check"},
		{"negative weight", "study", "page", "counselor", 10, -1, "tasks_weight_check"},
		{"unknown unit", "study", "hour", "counselor", 10, 1, "tasks_unit_check"},
		{"unknown source", "study", "page", "bot", 10, 1, "tasks_source_check"},
		{"test task with a non-question unit", "test", "page", "counselor", 10, 1, "chk_unit_matches_type"},
		{"study task with the question unit", "study", "question", "counselor", 10, 1, "chk_unit_matches_type"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := f.exec(`INSERT INTO tasks (plan_id, student_id, subject_id, title, task_type, target_value, unit, weight, source)
			               VALUES ($1, $2, $3, 't', $4, $5::float8, $6, $7, $8)`,
				w.plan, w.student, w.subject, tc.taskType, tc.target, tc.unit, tc.weight, tc.source)
			requireViolation(t, err, checkViolation, tc.constraint)
		})
	}
}

func TestTasks_UnknownTypeIsRejected(t *testing.T) {
	f := newFx(t)
	w := f.world()
	// tasks_task_type_check and chk_unit_matches_type both reject an unknown type; Postgres
	// reports whichever sorts first, so only the SQLSTATE is asserted here.
	err := f.exec(`INSERT INTO tasks (plan_id, student_id, subject_id, title, task_type, target_value, unit)
	               VALUES ($1, $2, $3, 't', 'quiz', 10, 'page')`, w.plan, w.student, w.subject)
	requireCode(t, err, checkViolation)
}

func TestTasks_TargetValueIsRequired(t *testing.T) {
	f := newFx(t)
	w := f.world()
	err := f.exec(`INSERT INTO tasks (plan_id, student_id, subject_id, title, task_type, target_value, unit)
	               VALUES ($1, $2, $3, 't', 'study', NULL, 'page')`, w.plan, w.student, w.subject)
	requireNotNull(t, err, "target_value")
}

func TestTasks_SubjectMustBelongToThePlansStudent(t *testing.T) {
	f := newFx(t)
	w := f.world()
	other := f.student(w.counselor)
	foreignSubject := f.subject(other, "physics")
	err := f.exec(`INSERT INTO tasks (plan_id, student_id, subject_id, title, task_type, target_value, unit)
	               VALUES ($1, $2, $3, 't', 'study', 10, 'page')`, w.plan, w.student, foreignSubject)
	requireViolation(t, err, fkViolation, "tasks_subject_id_student_id_fkey")
}

func TestTasks_PlanMustBelongToTheStatedStudent(t *testing.T) {
	f := newFx(t)
	w := f.world()
	other := f.student(w.counselor)
	otherSubject := f.subject(other, "physics")
	// plan belongs to w.student but the row claims it belongs to `other`
	err := f.exec(`INSERT INTO tasks (plan_id, student_id, subject_id, title, task_type, target_value, unit)
	               VALUES ($1, $2, $3, 't', 'study', 10, 'page')`, w.plan, other, otherSubject)
	requireViolation(t, err, fkViolation, "tasks_plan_id_student_id_fkey")
}

func TestTasks_UsedSubjectCannotBeDeleted(t *testing.T) {
	f := newFx(t)
	w := f.world()
	f.task(w.plan, w.student, w.subject, "study", "page")
	err := f.exec(`DELETE FROM subjects WHERE id = $1`, w.subject)
	requireViolation(t, err, fkViolation, "tasks_subject_id_student_id_fkey")
}

func TestDailyReports_OnePerPlanPerDate(t *testing.T) {
	f := newFx(t)
	w := f.world()
	f.report(w.plan, w.student, "2026-01-02")
	f.report(w.plan, w.student, "2026-01-03") // control: another date is fine

	other := f.student(w.counselor)
	otherPlan := f.plan(other, "2026-01-01", "2026-01-14", "active")
	f.report(otherPlan, other, "2026-01-02") // control: same date in another plan is fine

	err := f.exec(`INSERT INTO daily_reports (plan_id, student_id, report_date) VALUES ($1, $2, $3)`,
		w.plan, w.student, day("2026-01-02"))
	requireViolation(t, err, uniqueViolation, "daily_reports_plan_id_report_date_key")
}

func TestDailyReports_PlanMustBelongToTheStatedStudent(t *testing.T) {
	f := newFx(t)
	w := f.world()
	other := f.student(w.counselor)
	err := f.exec(`INSERT INTO daily_reports (plan_id, student_id, report_date) VALUES ($1, $2, $3)`,
		w.plan, other, day("2026-01-02"))
	requireViolation(t, err, fkViolation, "daily_reports_plan_id_student_id_fkey")
}

func TestTaskProgress_OneRowPerTaskPerReport(t *testing.T) {
	f := newFx(t)
	w := f.world()
	task := f.task(w.plan, w.student, w.subject, "test", "question")
	r1 := f.report(w.plan, w.student, "2026-01-02")
	r2 := f.report(w.plan, w.student, "2026-01-03")
	f.testProgress(task, w.plan, r1)
	f.testProgress(task, w.plan, r2) // control: same task on another day is fine

	// Re-submitting the same day must not be able to double-count the tests (spec §5-1).
	err := f.exec(`INSERT INTO task_progress (plan_id, task_id, daily_report_id, correct_count, wrong_count, blank_count)
	               VALUES ($1, $2, $3, 1, 1, 1)`, w.plan, task, r1)
	requireViolation(t, err, uniqueViolation, "task_progress_task_id_daily_report_id_key")
}

func TestTaskProgress_ShapeRules(t *testing.T) {
	f := newFx(t)
	w := f.world()
	study := f.task(w.plan, w.student, w.subject, "study", "page")
	test := f.task(w.plan, w.student, w.subject, "test", "question")
	r := f.report(w.plan, w.student, "2026-01-02")
	insert := `INSERT INTO task_progress (plan_id, task_id, daily_report_id, amount, correct_count, wrong_count, blank_count)
	           VALUES ($1, $2, $3, $4, $5, $6, $7)`

	cases := []struct {
		name       string
		task       int64
		args       []any // amount, correct, wrong, blank
		constraint string
	}{
		{"study progress with test counters too", study, []any{1, 1, 1, 1}, "chk_progress_shape"},
		{"study progress with no amount at all", study, []any{nil, nil, nil, nil}, "chk_progress_shape"},
		{"test progress with only some counters", test, []any{nil, 5, nil, nil}, "chk_progress_shape"},
		{"negative amount", study, []any{-1, nil, nil, nil}, "chk_progress_nonneg"},
		{"negative wrong_count", test, []any{nil, 1, -1, 0}, "chk_progress_nonneg"},
		{"negative blank_count", test, []any{nil, 1, 0, -1}, "chk_progress_nonneg"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]any{w.plan, tc.task, r}, tc.args...)
			requireViolation(t, f.exec(insert, args...), checkViolation, tc.constraint)
		})
	}

	// controls: both valid shapes are accepted, zero is a legal amount
	f.must(insert, w.plan, study, r, 0, nil, nil, nil)
	f.must(insert, w.plan, test, r, nil, 0, 0, 0)
}

func TestTaskProgress_MinutesRange(t *testing.T) {
	f := newFx(t)
	w := f.world()
	study := f.task(w.plan, w.student, w.subject, "study", "page")
	r := f.report(w.plan, w.student, "2026-01-02")
	r2 := f.report(w.plan, w.student, "2026-01-03")
	r3 := f.report(w.plan, w.student, "2026-01-04")
	r4 := f.report(w.plan, w.student, "2026-01-05")
	r5 := f.report(w.plan, w.student, "2026-01-06")
	insert := `INSERT INTO task_progress (plan_id, task_id, daily_report_id, amount, minutes) VALUES ($1, $2, $3, 1, $4)`

	requireViolation(t, f.exec(insert, w.plan, study, r, -1), checkViolation, "task_progress_minutes_check")
	requireViolation(t, f.exec(insert, w.plan, study, r2, 1441), checkViolation, "task_progress_minutes_check")

	// controls: 0, 1440 and NULL are accepted (each on its own report, the task/report pair is unique)
	f.must(insert, w.plan, study, r3, 0)
	f.must(insert, w.plan, study, r4, 1440)
	f.must(insert, w.plan, study, r5, nil)
}

func TestTaskProgress_TaskAndReportMustBelongToTheSamePlan(t *testing.T) {
	f := newFx(t)
	w := f.world()
	planB := f.plan(w.student, "2025-12-01", "2025-12-14", "completed")
	taskA := f.task(w.plan, w.student, w.subject, "study", "page")
	reportB := f.report(planB, w.student, "2025-12-02")

	// progress claims plan A, but the report is plan B's
	err := f.exec(`INSERT INTO task_progress (plan_id, task_id, daily_report_id, amount) VALUES ($1, $2, $3, 1)`,
		w.plan, taskA, reportB)
	requireViolation(t, err, fkViolation, "task_progress_daily_report_id_plan_id_fkey")

	// progress claims plan B, but the task is plan A's
	err = f.exec(`INSERT INTO task_progress (plan_id, task_id, daily_report_id, amount) VALUES ($1, $2, $3, 1)`,
		planB, taskA, reportB)
	requireViolation(t, err, fkViolation, "task_progress_task_id_plan_id_fkey")
}

func TestCascades_DeletingAPlanRemovesItsWorkRows(t *testing.T) {
	f := newFx(t)
	w := f.world()
	task := f.task(w.plan, w.student, w.subject, "study", "page")
	r := f.report(w.plan, w.student, "2026-01-02")
	f.studyProgress(task, w.plan, r)

	f.must(`DELETE FROM study_plans WHERE id = $1`, w.plan)
	for _, table := range []string{"tasks", "daily_reports", "task_progress"} {
		if n := f.count("SELECT count(*) FROM " + table); n != 0 {
			t.Fatalf("%s rows after plan delete = %d, want 0 (ON DELETE CASCADE)", table, n)
		}
	}
}

func TestCascades_DeletingATaskOrReportRemovesItsProgress(t *testing.T) {
	f := newFx(t)
	w := f.world()
	t1 := f.task(w.plan, w.student, w.subject, "study", "page")
	t2 := f.task(w.plan, w.student, w.subject, "study", "chapter")
	r1 := f.report(w.plan, w.student, "2026-01-02")
	r2 := f.report(w.plan, w.student, "2026-01-03")
	f.studyProgress(t1, w.plan, r1)
	f.studyProgress(t2, w.plan, r2)

	f.must(`DELETE FROM tasks WHERE id = $1`, t1)
	f.must(`DELETE FROM daily_reports WHERE id = $1`, r2)
	if n := f.count(`SELECT count(*) FROM task_progress`); n != 0 {
		t.Fatalf("progress rows left = %d, want 0", n)
	}
}

func TestUpdatedAt_WorkTables(t *testing.T) {
	f := newFx(t)
	w := f.world()
	task := f.task(w.plan, w.student, w.subject, "study", "page")
	r := f.report(w.plan, w.student, "2026-01-02")
	p := f.studyProgress(task, w.plan, r)
	f.requireUpdatedAtTouched("tasks", task, "title = title || '!'")
	f.requireUpdatedAtTouched("daily_reports", r, "note = 'edited'")
	f.requireUpdatedAtTouched("task_progress", p, "amount = amount + 1")
}
