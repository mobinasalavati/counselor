package reporting_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5"

	"konkoor/internal/domain"
	"konkoor/internal/numeric"
	"konkoor/internal/reporting"
	"konkoor/internal/store"
)

func studyEntry(taskID int64, amount float64) reporting.EntryInput {
	return reporting.EntryInput{TaskID: taskID, Amount: ptr(amount), Minutes: ptr(0)}
}

func testEntry(taskID int64, correct, wrong, blank int) reporting.EntryInput {
	return reporting.EntryInput{TaskID: taskID, Correct: ptr(correct), Wrong: ptr(wrong), Blank: ptr(blank), Minutes: ptr(0)}
}

// fields returns the field map of a *ValidationError, failing the test for any other error.
func fields(t *testing.T, err error) map[string]string {
	t.Helper()
	var ve *domain.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("err = %v, want a *domain.ValidationError", err)
	}
	return ve.Fields
}

func wantFields(t *testing.T, err error, want map[string]string) {
	t.Helper()
	if got := fields(t, err); !reflect.DeepEqual(got, want) {
		t.Fatalf("fields = %v, want %v", got, want)
	}
}

func TestUpsert_CreatesReportAndEntries(t *testing.T) {
	e := newEnv(t)
	f := e.activePlanWithTasks()

	r, err := e.svc.Upsert(ctx, f.sid, "2026-10-08", reporting.UpsertInput{
		Note:    ptr("  good day  "),
		Entries: []reporting.EntryInput{testEntry(f.testID, 5, 3, 2), studyEntry(f.studyID, 2.5)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if r.PlanID != f.planID || r.ReportDate != "2026-10-08" || r.Note == nil || *r.Note != "good day" {
		t.Fatalf("report = %+v", r)
	}
	if r.CreatedAt.IsZero() || r.UpdatedAt.IsZero() {
		t.Fatalf("timestamps not set: %+v", r)
	}
	if len(r.Entries) != 2 || r.Entries[0].TaskID != f.studyID || r.Entries[1].TaskID != f.testID {
		t.Fatalf("entries not ordered by task id: %+v", r.Entries)
	}
	s, ts := r.Entries[0], r.Entries[1]
	if s.Amount == nil || *s.Amount != 2.5 || s.Correct != nil || s.Wrong != nil || s.Blank != nil {
		t.Fatalf("study entry = %+v", s)
	}
	if ts.Amount != nil || ts.Correct == nil || *ts.Correct != 5 || ts.Wrong == nil || *ts.Wrong != 3 || ts.Blank == nil || *ts.Blank != 2 {
		t.Fatalf("test entry = %+v", ts)
	}
	if n := e.count(`SELECT count(*) FROM daily_reports WHERE plan_id = $1`, f.planID); n != 1 {
		t.Fatalf("daily_reports rows = %d, want 1", n)
	}
	if n := e.progressCount("2026-10-08"); n != 2 {
		t.Fatalf("task_progress rows = %d, want 2", n)
	}
}

func TestUpsert_TehranMidnightBoundary(t *testing.T) {
	e := newEnv(t)
	f := e.activePlanWithTasks()
	in := reporting.UpsertInput{Entries: []reporting.EntryInput{studyEntry(f.studyID, 1)}}

	e.setNow("2026-10-08T20:29:59Z") // 23:59:59 on the 8th in Tehran
	_, err := e.svc.Upsert(ctx, f.sid, "2026-10-09", in)
	wantFields(t, err, map[string]string{"date": "in_the_future"})

	e.setNow("2026-10-08T21:00:00Z") // 00:30 on the 9th in Tehran
	if r, err := e.svc.Upsert(ctx, f.sid, "2026-10-09", in); err != nil || r.ReportDate != "2026-10-09" {
		t.Fatalf("today in Tehran: %+v, %v", r, err)
	}
	if r, err := e.svc.Upsert(ctx, f.sid, "2026-10-08", in); err != nil || r.ReportDate != "2026-10-08" {
		t.Fatalf("yesterday in Tehran (before the cutoff): %+v, %v", r, err)
	}
}

func TestUpsert_ResubmitUpdatesInPlace_NoDoubleCounting(t *testing.T) {
	e := newEnv(t)
	f := e.activePlanWithTasks()

	first, err := e.svc.Upsert(ctx, f.sid, "2026-10-08", reporting.UpsertInput{
		Note:    ptr("first"),
		Entries: []reporting.EntryInput{studyEntry(f.studyID, 2.5), testEntry(f.testID, 5, 3, 2)},
	})
	if err != nil {
		t.Fatal(err)
	}
	in := reporting.UpsertInput{
		Note:    ptr("second"),
		Entries: []reporting.EntryInput{studyEntry(f.studyID, 4), testEntry(f.testID, 7, 1, 0)},
	}
	second, err := e.svc.Upsert(ctx, f.sid, "2026-10-08", in)
	if err != nil {
		t.Fatal(err)
	}
	if *second.Note != "second" || *second.Entries[0].Amount != 4 || *second.Entries[1].Correct != 7 ||
		*second.Entries[1].Wrong != 1 || *second.Entries[1].Blank != 0 {
		t.Fatalf("values not replaced: %+v", second)
	}
	if !second.CreatedAt.Equal(first.CreatedAt) {
		t.Fatalf("created_at changed: %v -> %v", first.CreatedAt, second.CreatedAt)
	}
	if second.UpdatedAt.Before(first.UpdatedAt) {
		t.Fatalf("updated_at went back: %v -> %v", first.UpdatedAt, second.UpdatedAt)
	}

	third, err := e.svc.Upsert(ctx, f.sid, "2026-10-08", in)
	if err != nil {
		t.Fatal(err)
	}
	if third.PlanID != second.PlanID || third.ReportDate != second.ReportDate || *third.Note != *second.Note ||
		!reflect.DeepEqual(third.Entries, second.Entries) || !third.CreatedAt.Equal(first.CreatedAt) {
		t.Fatalf("identical resubmission changed something: %+v vs %+v", third, second)
	}

	if n := e.count(`SELECT count(*) FROM daily_reports WHERE plan_id = $1`, f.planID); n != 1 {
		t.Fatalf("daily_reports rows = %d, want 1", n)
	}
	if n := e.progressCount("2026-10-08"); n != 2 {
		t.Fatalf("task_progress rows = %d, want 2", n)
	}
	var sum float64
	if err := e.pool.QueryRow(ctx, `SELECT coalesce(sum(amount), 0)::float8 FROM task_progress WHERE task_id = $1`, f.studyID).Scan(&sum); err != nil {
		t.Fatal(err)
	}
	if sum != 4 {
		t.Fatalf("sum of amounts after three submissions = %v, want 4 (the last value)", sum)
	}
	var correct int
	if err := e.pool.QueryRow(ctx, `SELECT coalesce(sum(correct_count), 0) FROM task_progress WHERE task_id = $1`, f.testID).Scan(&correct); err != nil {
		t.Fatal(err)
	}
	if correct != 7 {
		t.Fatalf("sum of correct counts = %d, want 7", correct)
	}
}

func TestUpsert_IsFullReplacement(t *testing.T) {
	e := newEnv(t)
	f := e.activePlanWithTasks()

	if _, err := e.svc.Upsert(ctx, f.sid, "2026-10-08", reporting.UpsertInput{
		Note:    ptr("n"),
		Entries: []reporting.EntryInput{studyEntry(f.studyID, 1), testEntry(f.testID, 1, 1, 1)},
	}); err != nil {
		t.Fatal(err)
	}
	r, err := e.svc.Upsert(ctx, f.sid, "2026-10-08", reporting.UpsertInput{
		Note:    ptr("n"),
		Entries: []reporting.EntryInput{studyEntry(f.studyID, 2)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Entries) != 1 || r.Entries[0].TaskID != f.studyID {
		t.Fatalf("entries = %+v, want only the study task", r.Entries)
	}
	if n := e.count(`SELECT count(*) FROM task_progress WHERE task_id = $1`, f.testID); n != 0 {
		t.Fatal("the test task's progress row survived a submission without it")
	}

	for name, entries := range map[string][]reporting.EntryInput{"empty": {}, "nil": nil} {
		// Put a row back so each variant has something to remove.
		if _, err := e.svc.Upsert(ctx, f.sid, "2026-10-08", reporting.UpsertInput{
			Note: ptr("n"), Entries: []reporting.EntryInput{studyEntry(f.studyID, 3)},
		}); err != nil {
			t.Fatal(err)
		}
		r, err := e.svc.Upsert(ctx, f.sid, "2026-10-08", reporting.UpsertInput{Entries: entries})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if r.Entries == nil || len(r.Entries) != 0 {
			t.Fatalf("%s: entries = %#v, want a non-nil empty slice", name, r.Entries)
		}
		if r.Note != nil {
			t.Fatalf("%s: note = %q, want nil (cleared)", name, *r.Note)
		}
		if n := e.progressCount("2026-10-08"); n != 0 {
			t.Fatalf("%s entries: %d progress rows left, want 0", name, n)
		}
		if n := e.count(`SELECT count(*) FROM daily_reports WHERE plan_id = $1 AND note IS NULL`, f.planID); n != 1 {
			t.Fatalf("%s: the report row must stay, with its note cleared", name)
		}
	}
}

func TestUpsert_ShapeSwapsAreImpossible(t *testing.T) {
	e := newEnv(t)
	f := e.activePlanWithTasks()

	cases := map[string]reporting.EntryInput{
		"study entry for a test task": studyEntry(f.testID, 1),
		"test entry for a study task": testEntry(f.studyID, 1, 1, 1),
	}
	for name, entry := range cases {
		_, err := e.svc.Upsert(ctx, f.sid, "2026-10-08", reporting.UpsertInput{Entries: []reporting.EntryInput{entry}})
		if got := fields(t, err); !reflect.DeepEqual(got, map[string]string{"entries[0]": "shape_mismatch"}) {
			t.Fatalf("%s: fields = %v", name, got)
		}
	}
	if n := e.count(`SELECT count(*) FROM daily_reports`); n != 0 {
		t.Fatalf("daily_reports rows = %d, want 0 (rolled back)", n)
	}
}

func TestUpsert_UnknownTaskIsTheSameForForeignAndMissing(t *testing.T) {
	e := newEnv(t)
	f := e.activePlanWithTasks()
	other := e.activePlanWithTasks()
	subj := e.subject(f.sid, "Old")
	old := e.plan(f.sid, "completed", "2026-09-01", "2026-09-20")
	oldTask := e.studyTask(old, f.sid, subj)

	for name, id := range map[string]int64{"another student's task": other.studyID, "own old plan's task": oldTask, "missing": 999999} {
		_, err := e.svc.Upsert(ctx, f.sid, "2026-10-08", reporting.UpsertInput{Entries: []reporting.EntryInput{studyEntry(id, 1)}})
		if got := fields(t, err); !reflect.DeepEqual(got, map[string]string{"entries[0].task_id": "unknown_task"}) {
			t.Fatalf("%s: fields = %v", name, got)
		}
	}
	if n := e.count(`SELECT count(*) FROM daily_reports`); n != 0 {
		t.Fatalf("daily_reports rows = %d, want 0", n)
	}
}

func TestUpsert_EntryErrorsAreCollected(t *testing.T) {
	e := newEnv(t)
	f := e.activePlanWithTasks()
	_, err := e.svc.Upsert(ctx, f.sid, "2026-10-08", reporting.UpsertInput{Entries: []reporting.EntryInput{
		studyEntry(f.studyID, 1), studyEntry(999999, 1), studyEntry(f.testID, 1),
	}})
	wantFields(t, err, map[string]string{"entries[1].task_id": "unknown_task", "entries[2]": "shape_mismatch"})
}

func TestUpsert_DateWindowAndPlanRange(t *testing.T) {
	e := newEnv(t)
	e.setNow("2026-10-08T05:00:00Z") // 08:30 Tehran on 2026-10-08: window 2026-10-07..2026-10-08
	sid := e.student(e.counselor())
	subj := e.subject(sid, "Math")
	pid := e.plan(sid, "active", "2026-10-08", "2026-10-31")
	task := e.studyTask(pid, sid, subj)
	in := reporting.UpsertInput{Entries: []reporting.EntryInput{studyEntry(task, 1)}}

	_, err := e.svc.Upsert(ctx, sid, "2026-10-07", in)
	wantFields(t, err, map[string]string{"date": "outside_plan_range"})
	if _, err := e.svc.Upsert(ctx, sid, "2026-10-08", in); err != nil {
		t.Fatalf("plan start: %v", err)
	}

	sid2 := e.student(e.counselor())
	subj2 := e.subject(sid2, "Math")
	pid2 := e.plan(sid2, "active", "2026-09-20", "2026-10-07")
	task2 := e.studyTask(pid2, sid2, subj2)
	_, err = e.svc.Upsert(ctx, sid2, "2026-10-08", reporting.UpsertInput{Entries: []reporting.EntryInput{studyEntry(task2, 1)}})
	wantFields(t, err, map[string]string{"date": "outside_plan_range"})
	if _, err := e.svc.Upsert(ctx, sid2, "2026-10-07", reporting.UpsertInput{Entries: []reporting.EntryInput{studyEntry(task2, 1)}}); err != nil {
		t.Fatalf("the plan's last day, still before the cutoff: %v", err)
	}

	before := e.count(`SELECT count(*) FROM daily_reports`)
	for _, d := range []string{"2026-10-06", "2026-09-21"} {
		_, err := e.svc.Upsert(ctx, sid2, d, reporting.UpsertInput{Entries: []reporting.EntryInput{studyEntry(task2, 1)}})
		wantFields(t, err, map[string]string{"date": "too_old"})
	}
	if n := e.count(`SELECT count(*) FROM daily_reports`); n != before {
		t.Fatalf("too_old dates wrote %d rows", n-before)
	}

	for _, d := range []string{"2026-13-45", "26-10-08", ""} {
		_, err := e.svc.Upsert(ctx, sid, d, in)
		wantFields(t, err, map[string]string{"date": "invalid_date"})
	}

	// All pure-input problems come back together.
	_, err = e.svc.Upsert(ctx, sid, "2026-10-09", reporting.UpsertInput{
		Note:    ptr("a\x00b"),
		Entries: []reporting.EntryInput{{TaskID: task, Minutes: ptr(0)}},
	})
	wantFields(t, err, map[string]string{"date": "in_the_future", "note": "invalid", "entries[0]": "empty_entry"})
}

// A day stays writable until CutoffHour (10) Tehran the next day: 09:59:59 still takes yesterday's
// report, 10:00:00 does not.
func TestUpsert_CutoffBoundary(t *testing.T) {
	e := newEnv(t)
	f := e.activePlanWithTasks()
	in := reporting.UpsertInput{Entries: []reporting.EntryInput{studyEntry(f.studyID, 1)}}

	e.setNow("2026-10-09T06:29:59Z") // 09:59:59 on the 9th in Tehran
	if r, err := e.svc.Upsert(ctx, f.sid, "2026-10-08", in); err != nil || r.ReportDate != "2026-10-08" {
		t.Fatalf("yesterday at 09:59:59: %+v, %v", r, err)
	}
	_, err := e.svc.Upsert(ctx, f.sid, "2026-10-07", in)
	wantFields(t, err, map[string]string{"date": "too_old"})

	e.setNow("2026-10-09T06:30:00Z") // 10:00:00
	_, err = e.svc.Upsert(ctx, f.sid, "2026-10-08", in)
	wantFields(t, err, map[string]string{"date": "too_old"})
	if r, err := e.svc.Upsert(ctx, f.sid, "2026-10-09", in); err != nil || r.ReportDate != "2026-10-09" {
		t.Fatalf("today at 10:00:00: %+v, %v", r, err)
	}
}

// The plan's last day is writable until the cutoff like any other day while the plan is active;
// completing the plan closes it at once.
func TestUpsert_CutoffOnThePlansLastDay(t *testing.T) {
	e := newEnv(t)
	sid := e.student(e.counselor())
	subj := e.subject(sid, "Math")
	pid := e.plan(sid, "active", "2026-10-01", "2026-10-08")
	task := e.studyTask(pid, sid, subj)
	in := reporting.UpsertInput{Entries: []reporting.EntryInput{studyEntry(task, 1)}}

	e.setNow("2026-10-09T06:29:59Z")
	if _, err := e.svc.Upsert(ctx, sid, "2026-10-08", in); err != nil {
		t.Fatalf("last day at 09:59:59: %v", err)
	}
	p, err := e.svc.ActivePlan(ctx, sid)
	if err != nil {
		t.Fatal(err)
	}
	if p.EarliestReportDate == nil || *p.EarliestReportDate != "2026-10-08" ||
		p.LatestReportDate == nil || *p.LatestReportDate != "2026-10-08" {
		t.Fatalf("09:59:59 window = %v..%v, want 2026-10-08..2026-10-08", p.EarliestReportDate, p.LatestReportDate)
	}

	e.setNow("2026-10-09T06:30:00Z")
	_, err = e.svc.Upsert(ctx, sid, "2026-10-08", in)
	wantFields(t, err, map[string]string{"date": "too_old"})
	if p, err = e.svc.ActivePlan(ctx, sid); err != nil || p.EarliestReportDate != nil || p.LatestReportDate != nil {
		t.Fatalf("10:00:00 window = %v..%v, %v; want nil..nil", p.EarliestReportDate, p.LatestReportDate, err)
	}

	e.setNow("2026-10-09T06:00:00Z")
	e.exec(`UPDATE study_plans SET status = 'completed', completed_at = now() WHERE id = $1`, pid)
	if _, err := e.svc.Upsert(ctx, sid, "2026-10-08", in); !errors.Is(err, reporting.ErrPlanNotActive) {
		t.Fatalf("completed plan before the cutoff: err = %v, want ErrPlanNotActive", err)
	}
}

func TestUpsert_NoActivePlan(t *testing.T) {
	e := newEnv(t)
	for _, status := range []string{"", "draft", "completed", "cancelled"} {
		sid := e.student(e.counselor())
		if status != "" {
			e.plan(sid, status, "2026-10-01", "2026-10-31")
		}
		_, err := e.svc.Upsert(ctx, sid, "2026-10-08", reporting.UpsertInput{})
		if !errors.Is(err, reporting.ErrPlanNotActive) {
			t.Fatalf("plan %q: err = %v, want ErrPlanNotActive", status, err)
		}
		// An input error wins over plan_not_active.
		_, err = e.svc.Upsert(ctx, sid, "2026-10-08", reporting.UpsertInput{Note: ptr("a\x00b")})
		wantFields(t, err, map[string]string{"note": "invalid"})
	}
}

func TestUpsert_ArchivedStudent(t *testing.T) {
	e := newEnv(t)
	f := e.activePlanWithTasks()
	e.exec(`UPDATE students SET is_archived = true WHERE id = $1`, f.sid)
	_, err := e.svc.Upsert(ctx, f.sid, "2026-10-08", reporting.UpsertInput{Entries: []reporting.EntryInput{studyEntry(f.studyID, 1)}})
	if !errors.Is(err, domain.ErrStudentArchived) {
		t.Fatalf("archived student: err = %v", err)
	}
	if _, err := e.svc.Upsert(ctx, 999999, "2026-10-08", reporting.UpsertInput{}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown student: err = %v", err)
	}
}

func TestUpsert_IgnoresOwnershipFromTheCaller_AndIsolatesStudents(t *testing.T) {
	e := newEnv(t)
	a := e.activePlanWithTasks()
	b := e.activePlanWithTasks()
	if _, err := e.svc.Upsert(ctx, b.sid, "2026-10-08", reporting.UpsertInput{
		Note: ptr("b"), Entries: []reporting.EntryInput{studyEntry(b.studyID, 9)},
	}); err != nil {
		t.Fatal(err)
	}

	_, err := e.svc.Upsert(ctx, a.sid, "2026-10-08", reporting.UpsertInput{Entries: []reporting.EntryInput{studyEntry(b.studyID, 1)}})
	wantFields(t, err, map[string]string{"entries[0].task_id": "unknown_task"})
	if n := e.count(`SELECT count(*) FROM task_progress WHERE task_id = $1 AND amount = 9`, b.studyID); n != 1 {
		t.Fatal("student B's progress changed")
	}
	if n := e.count(`SELECT count(*) FROM daily_reports WHERE student_id = $1 AND note = 'b'`, b.sid); n != 1 {
		t.Fatal("student B's report changed")
	}

	r, err := e.svc.Upsert(ctx, a.sid, "2026-10-08", reporting.UpsertInput{Entries: []reporting.EntryInput{studyEntry(a.studyID, 1)}})
	if err != nil || r.PlanID != a.planID {
		t.Fatalf("A's report: %+v, %v", r, err)
	}
	if n := e.count(`SELECT count(*) FROM daily_reports WHERE student_id = $1 AND plan_id = $2`, a.sid, a.planID); n != 1 {
		t.Fatal("A's report did not land on A's plan")
	}
	if n := e.count(`SELECT count(*) FROM daily_reports WHERE plan_id = $1`, b.planID); n != 1 {
		t.Fatal("B's plan gained a report")
	}
}

func TestUpsert_ArchivedSubjectTaskStillReportable(t *testing.T) {
	e := newEnv(t)
	f := e.activePlanWithTasks()
	e.exec(`UPDATE subjects SET is_archived = true WHERE student_id = $1`, f.sid)
	if _, err := e.svc.Upsert(ctx, f.sid, "2026-10-08", reporting.UpsertInput{
		Entries: []reporting.EntryInput{studyEntry(f.studyID, 1), testEntry(f.testID, 1, 2, 3)},
	}); err != nil {
		t.Fatal(err)
	}
}

// The SQL enforces the range, the backfill window, active-only and task ownership on its own, so a bug
// in the service checks cannot write a report the rules forbid.
func TestUpsert_DatabaseGuardIsIndependentOfTheServiceChecks(t *testing.T) {
	e := newEnv(t)
	q := store.New(e.pool)
	f := e.activePlanWithTasks()
	other := e.activePlanWithTasks()
	draftStudent := e.student(e.counselor())
	draft := e.plan(draftStudent, "draft", "2026-10-01", "2026-10-31")

	window := func(planID, studentID int64, date string) store.UpsertDailyReportParams {
		return store.UpsertDailyReportParams{
			PlanID: planID, StudentID: studentID, ReportDate: domain.PgDate(day(date)),
			Earliest: domain.PgDate(day("2026-10-01")), Today: domain.PgDate(day("2026-10-08")),
		}
	}
	cases := map[string]store.UpsertDailyReportParams{
		"outside the plan range": window(f.planID, f.sid, "2026-09-30"),
		"outside the window":     window(f.planID, f.sid, "2026-10-09"),
		"non-active plan":        window(draft, draftStudent, "2026-10-08"),
		"another student's plan": window(other.planID, f.sid, "2026-10-08"),
	}
	// "outside the plan range" must sit inside the window to prove the range predicate itself.
	p := cases["outside the plan range"]
	p.Earliest = domain.PgDate(day("2026-09-25"))
	cases["outside the plan range"] = p
	for name, params := range cases {
		if _, err := q.UpsertDailyReport(ctx, params); !errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("%s: err = %v, want pgx.ErrNoRows", name, err)
		}
	}
	if n := e.count(`SELECT count(*) FROM daily_reports`); n != 0 {
		t.Fatalf("daily_reports rows = %d, want 0", n)
	}

	rep, err := q.UpsertDailyReport(ctx, window(f.planID, f.sid, "2026-10-08"))
	if err != nil {
		t.Fatal(err)
	}
	amount, _ := numeric.FromFloat(1)
	n, err := q.UpsertTaskProgress(ctx, store.UpsertTaskProgressParams{
		DailyReportID: rep.ID, Amount: amount, TaskID: other.studyID, PlanID: f.planID, StudentID: f.sid,
	})
	if err != nil || n != 0 {
		t.Fatalf("another student's task: rows = %d, err = %v; want 0 rows", n, err)
	}
	n, err = q.UpsertTaskProgress(ctx, store.UpsertTaskProgressParams{
		DailyReportID: rep.ID, Amount: amount, TaskID: other.studyID, PlanID: other.planID, StudentID: f.sid,
	})
	if err != nil || n != 0 {
		t.Fatalf("another student's task through its plan: rows = %d, err = %v; want 0 rows", n, err)
	}
	if c := e.count(`SELECT count(*) FROM task_progress`); c != 0 {
		t.Fatalf("task_progress rows = %d, want 0", c)
	}
}

// Precedence: an archived student with no active plan is reported as archived (step 7b), not as
// plan_not_active (step 7c).
func TestUpsert_ArchivedStudentWithoutActivePlan_IsArchivedNotPlanNotActive(t *testing.T) {
	e := newEnv(t)
	sid := e.student(e.counselor())
	e.exec(`UPDATE students SET is_archived = true WHERE id = $1`, sid)
	_, err := e.svc.Upsert(ctx, sid, "2026-10-08", reporting.UpsertInput{})
	if !errors.Is(err, domain.ErrStudentArchived) || errors.Is(err, reporting.ErrPlanNotActive) {
		t.Fatalf("archived student without a plan: err = %v, want ErrStudentArchived", err)
	}
}

func TestUpsert_StoresMinutes(t *testing.T) {
	e := newEnv(t)
	f := e.activePlanWithTasks()

	study := reporting.EntryInput{TaskID: f.studyID, Amount: ptr(10.0), Minutes: ptr(90)}
	test := reporting.EntryInput{TaskID: f.testID, Correct: ptr(0), Wrong: ptr(0), Blank: ptr(0), Minutes: ptr(0)}
	r, err := e.svc.Upsert(ctx, f.sid, "2026-10-08", reporting.UpsertInput{Entries: []reporting.EntryInput{study, test}})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Entries) != 2 || r.Entries[0].Minutes == nil || *r.Entries[0].Minutes != 90 ||
		r.Entries[1].Minutes == nil || *r.Entries[1].Minutes != 0 {
		t.Fatalf("entries = %+v, want minutes 90 and a non-nil 0", r.Entries)
	}
	stored := func(task int64) int {
		var m int
		if err := e.pool.QueryRow(ctx, `SELECT minutes FROM task_progress WHERE task_id = $1`, task).Scan(&m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	if got := stored(f.studyID); got != 90 {
		t.Fatalf("stored study minutes = %d, want 90", got)
	}
	if got := stored(f.testID); got != 0 {
		t.Fatalf("stored test minutes = %d, want 0", got)
	}

	before := e.progressCount("2026-10-08")
	study.Minutes = ptr(45)
	r, err = e.svc.Upsert(ctx, f.sid, "2026-10-08", reporting.UpsertInput{Entries: []reporting.EntryInput{study, test}})
	if err != nil {
		t.Fatal(err)
	}
	if *r.Entries[0].Minutes != 45 || e.progressCount("2026-10-08") != before || stored(f.studyID) != 45 {
		t.Fatalf("resubmission did not update in place: %+v", r.Entries)
	}
}
