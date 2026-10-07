package store_test

import "testing"

func TestTaskProgress_ShapeMustMatchTaskType(t *testing.T) {
	f := newFx(t)
	w := f.world()
	study := f.task(w.plan, w.student, w.subject, "study", "chapter")
	test := f.task(w.plan, w.student, w.subject, "test", "question")
	r1 := f.report(w.plan, w.student, "2026-01-02")
	r2 := f.report(w.plan, w.student, "2026-01-03")

	// controls: matching shapes are accepted
	f.studyProgress(study, w.plan, r1)
	f.testProgress(test, w.plan, r1)

	// a test-shaped row on a study task
	err := f.exec(`INSERT INTO task_progress (plan_id, task_id, daily_report_id, correct_count, wrong_count, blank_count)
	               VALUES ($1, $2, $3, 5, 2, 1)`, w.plan, study, r2)
	requireViolation(t, err, checkViolation, "task_progress_matches_task_type")

	// a study-shaped row on a test task
	err = f.exec(`INSERT INTO task_progress (plan_id, task_id, daily_report_id, amount)
	              VALUES ($1, $2, $3, 3)`, w.plan, test, r2)
	requireViolation(t, err, checkViolation, "task_progress_matches_task_type")

	// the UPDATE path is guarded too: flip an existing study row into a test-shaped one
	err = f.exec(`UPDATE task_progress SET amount = NULL, correct_count = 1, wrong_count = 0, blank_count = 0
	              WHERE task_id = $1`, study)
	requireViolation(t, err, checkViolation, "task_progress_matches_task_type")
}

func TestTasks_TypeCannotChangeOnceProgressExists(t *testing.T) {
	f := newFx(t)
	w := f.world()
	withProgress := f.task(w.plan, w.student, w.subject, "test", "question")
	f.testProgress(withProgress, w.plan, f.report(w.plan, w.student, "2026-01-02"))

	err := f.exec(`UPDATE tasks SET task_type = 'study', unit = 'page' WHERE id = $1`, withProgress)
	requireViolation(t, err, checkViolation, "tasks_task_type_locked")

	// control: before any progress exists the type may still be corrected
	free := f.task(w.plan, w.student, w.subject, "test", "question")
	f.must(`UPDATE tasks SET task_type = 'study', unit = 'page' WHERE id = $1`, free)

	// control: other edits on a task with progress are allowed
	f.must(`UPDATE tasks SET title = 'renamed', weight = 3 WHERE id = $1`, withProgress)
}
