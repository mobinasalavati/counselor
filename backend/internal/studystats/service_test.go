package studystats_test

import (
	"errors"
	"reflect"
	"testing"

	"konkoor/internal/domain"
	"konkoor/internal/studystats"
)

func TestForStudent_AcrossPlansAndIgnoresCancelled(t *testing.T) {
	e := newEnv(t)
	sid := e.student(e.counselor())
	subj := e.subject(sid, "ریاضی")

	// A completed plan Sun..Mon and an active plan from Tue in the week 2026-11-21..27 (today is Wed), plus a
	// cancelled plan that overlaps the whole week and has reports on Sat and Wed.
	done := e.plan(sid, "completed", "2026-11-22", "2026-11-23")
	active := e.plan(sid, "active", "2026-11-24", "2026-12-20")
	cancelled := e.plan(sid, "cancelled", "2026-11-15", "2026-11-30")
	doneTask := e.studyTask(done, sid, subj)
	activeTask := e.testTask(active, sid, subj)
	cancelledTask := e.studyTask(cancelled, sid, subj)

	e.progress(e.report(done, sid, "2026-11-23"), doneTask, 30)
	e.testProgress(e.report(active, sid, "2026-11-24"), activeTask, 12, 6, 2, 45)
	e.progress(e.report(cancelled, sid, "2026-11-21"), cancelledTask, 100)
	e.progress(e.report(cancelled, sid, "2026-11-25"), cancelledTask, 100)

	s, err := e.svc.ForStudent(ctx, sid, "week", "")
	if err != nil {
		t.Fatal(err)
	}
	if s.From != "2026-11-21" || s.To != "2026-11-27" || s.Today != "2026-11-25" || s.Scale != "week" {
		t.Fatalf("header = %s %s..%s today %s", s.Scale, s.From, s.To, s.Today)
	}
	want := []string{"no_plan", "missing", "recorded", "recorded", "missing", "future", "future"}
	if got := statuses(s); !reflect.DeepEqual(got, want) {
		t.Fatalf("statuses = %v, want %v", got, want)
	}
	if s.PlanDays != 4 || s.RecordedDays != 2 || s.TimedDays != 2 {
		t.Errorf("plan %d recorded %d timed %d, want 4 2 2", s.PlanDays, s.RecordedDays, s.TimedDays)
	}
	if !eqPtr(s.TotalMinutes, ptr(75)) || s.Questions != 20 || !eqPtr(s.ScorePct, ptr(50.0)) {
		t.Errorf("total %v questions %d score %v, want 75 20 50", show(s.TotalMinutes), s.Questions, show(s.ScorePct))
	}
	if want := []studystats.UnitAmount{{Unit: "page", Amount: 10}}; !reflect.DeepEqual(s.Amounts, want) {
		t.Errorf("amounts = %+v, want %+v (the cancelled plan's pages excluded)", s.Amounts, want)
	}
	if len(s.Subjects) != 1 || s.Subjects[0].SubjectName != "ریاضی" || !eqPtr(s.Subjects[0].Minutes, ptr(75)) {
		t.Errorf("subjects = %+v", s.Subjects)
	}

	t.Run("another student's data never leaks in", func(t *testing.T) {
		other := e.student(e.counselor())
		s, err := e.svc.ForStudent(ctx, other, "week", "")
		if err != nil {
			t.Fatal(err)
		}
		if s.PlanDays != 0 || s.RecordedDays != 0 || len(s.Subjects) != 0 {
			t.Errorf("stats of a student without plans = %+v", s)
		}
	})

	t.Run("day scale lists the entries with legacy minutes as nil", func(t *testing.T) {
		rid := e.report(active, sid, "2026-11-25")
		e.testProgress(rid, activeTask, 1, 0, 0, nil)
		s, err := e.svc.ForStudent(ctx, sid, "day", "2026-11-25")
		if err != nil {
			t.Fatal(err)
		}
		if len(s.Days) != 1 || s.Days[0].Status != studystats.DayRecorded || s.Days[0].Minutes != nil {
			t.Fatalf("days = %+v", s.Days)
		}
		if len(s.Entries) != 1 || s.Entries[0].TaskID != activeTask || s.Entries[0].Minutes != nil ||
			!eqPtr(s.Entries[0].Correct, ptr[int32](1)) || s.Entries[0].SubjectName != "ریاضی" {
			t.Errorf("entries = %+v", s.Entries)
		}
		if s.TotalMinutes != nil {
			t.Errorf("total minutes = %v, want nil", show(s.TotalMinutes))
		}
	})
}

func TestForStudent_Validation(t *testing.T) {
	e := newEnv(t)
	sid := e.student(e.counselor())

	cases := []struct {
		name, scale, date string
		want              map[string]string
	}{
		{"unknown scale", "year", "", map[string]string{"scale": "invalid_scale"}},
		{"bad date", "week", "2026-13-01", map[string]string{"date": "invalid_date"}},
		{"future date", "day", "2026-11-26", map[string]string{"date": "in_the_future"}},
		{"both", "year", "nope", map[string]string{"scale": "invalid_scale", "date": "invalid_date"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := e.svc.ForStudent(ctx, sid, c.scale, c.date)
			var ve *domain.ValidationError
			if !errors.As(err, &ve) || !reflect.DeepEqual(ve.Fields, c.want) {
				t.Fatalf("err = %v, want fields %v", err, c.want)
			}
		})
	}

	t.Run("empty scale and date are the week of today", func(t *testing.T) {
		s, err := e.svc.ForStudent(ctx, sid, "", "")
		if err != nil {
			t.Fatal(err)
		}
		if s.Scale != "week" || s.From != "2026-11-21" || s.To != "2026-11-27" || len(s.Days) != 7 {
			t.Errorf("default = %s %s..%s (%d days)", s.Scale, s.From, s.To, len(s.Days))
		}
	})

	t.Run("today is decided in Tehran", func(t *testing.T) {
		// 2026-11-25T21:00Z is 00:30 on 2026-11-26 in Tehran.
		e.setNow("2026-11-25T21:00:00Z")
		defer e.setNow("2026-11-25T09:00:00Z")
		s, err := e.svc.ForStudent(ctx, sid, "day", "2026-11-26")
		if err != nil {
			t.Fatal(err)
		}
		if s.Today != "2026-11-26" {
			t.Errorf("today = %s, want 2026-11-26", s.Today)
		}
	})
}

func TestForCounselor_OwnershipAndArchived(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	pid := e.plan(sid, "active", "2026-11-21", "2026-12-20")
	task := e.studyTask(pid, sid, e.subject(sid, "ریاضی"))
	e.progress(e.report(pid, sid, "2026-11-22"), task, 50)

	if _, err := e.svc.ForCounselor(ctx, e.counselor(), sid, "week", ""); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("another counselor's student: err = %v, want ErrNotFound", err)
	}
	if _, err := e.svc.ForCounselor(ctx, cid, 999999, "week", ""); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("missing student: err = %v, want ErrNotFound", err)
	}

	e.exec(`UPDATE students SET is_archived = true WHERE id = $1`, sid)
	s, err := e.svc.ForCounselor(ctx, cid, sid, "week", "")
	if err != nil {
		t.Fatalf("archived student of the counselor: %v", err)
	}
	if s.RecordedDays != 1 || !eqPtr(s.TotalMinutes, ptr(50)) {
		t.Errorf("recorded %d total %v, want 1 50", s.RecordedDays, show(s.TotalMinutes))
	}

	_, err = e.svc.ForCounselor(ctx, cid, sid, "year", "")
	var ve *domain.ValidationError
	if !errors.As(err, &ve) || ve.Fields["scale"] != "invalid_scale" {
		t.Errorf("err = %v, want invalid_scale", err)
	}
}

func TestLoad_AttachesTasksAndPaceEnd(t *testing.T) {
	e := newEnv(t)
	sid := e.student(e.counselor())
	subj := e.subject(sid, "ریاضی")
	early := e.plan(sid, "completed", "2026-11-01", "2026-11-10")
	e.exec(`UPDATE study_plans SET planned_end_date = '2026-11-20' WHERE id = $1`, early)
	active := e.plan(sid, "active", "2026-11-11", "2026-12-20")
	e.plan(sid, "cancelled", "2026-11-01", "2026-11-30")
	earlyTask := e.studyTask(early, sid, subj)
	activeStudy := e.studyTask(active, sid, subj)
	activeTest := e.testTask(active, sid, subj)
	rid := e.report(active, sid, "2026-11-12")
	e.progress(rid, activeStudy, nil)
	e.testProgress(rid, activeTest, 5, 1, 0, 20)

	plans, reports, err := studystats.Load(e.svc, ctx, sid, day("2026-11-05"), day("2026-11-12"))
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) != 2 || plans[0].ID != early || plans[1].ID != active {
		t.Fatalf("plans = %+v", plans)
	}
	if !plans[0].PaceEnd.Equal(day("2026-11-20")) || !plans[0].End.Equal(day("2026-11-10")) ||
		!plans[1].PaceEnd.Equal(day("2026-12-20")) || !plans[1].Start.Equal(day("2026-11-11")) {
		t.Errorf("spans = %+v", plans)
	}
	wantEarly := []studystats.TaskTarget{{TaskID: earlyTask, SubjectID: subj, TaskType: "study", Unit: "page", Target: 50, Weight: 1}}
	if !reflect.DeepEqual(plans[0].Tasks, wantEarly) {
		t.Errorf("early tasks = %+v, want %+v", plans[0].Tasks, wantEarly)
	}
	if len(plans[1].Tasks) != 2 || plans[1].Tasks[0].TaskID != activeStudy || plans[1].Tasks[1].TaskID != activeTest ||
		plans[1].Tasks[1].Unit != "question" || plans[1].Tasks[1].Target != 100 {
		t.Errorf("active tasks = %+v", plans[1].Tasks)
	}
	if len(reports) != 1 || reports[0].PlanID != active || !reports[0].Date.Equal(day("2026-11-12")) || len(reports[0].Entries) != 2 {
		t.Fatalf("reports = %+v", reports)
	}
	st, ts := reports[0].Entries[0], reports[0].Entries[1]
	if st.TaskID != activeStudy || !eqPtr(st.Amount, ptr(10.0)) || st.Minutes != nil || st.Correct != nil || st.Title != "Read" {
		t.Errorf("study entry = %+v", st)
	}
	if ts.TaskID != activeTest || ts.Amount != nil || !eqPtr(ts.Correct, ptr[int32](5)) || !eqPtr(ts.Wrong, ptr[int32](1)) ||
		!eqPtr(ts.Blank, ptr[int32](0)) || !eqPtr(ts.Minutes, ptr[int32](20)) || ts.SubjectName != "ریاضی" || ts.TaskType != "test" {
		t.Errorf("test entry = %+v", ts)
	}

	t.Run("a report with no rows has an empty, non-nil entry list", func(t *testing.T) {
		e.report(active, sid, "2026-11-13")
		_, reports, err := studystats.Load(e.svc, ctx, sid, day("2026-11-13"), day("2026-11-13"))
		if err != nil {
			t.Fatal(err)
		}
		if len(reports) != 1 || reports[0].Entries == nil || len(reports[0].Entries) != 0 {
			t.Errorf("reports = %#v", reports)
		}
	})
}

func TestForStudent_MonthIsJalali(t *testing.T) {
	e := newEnv(t)
	sid := e.student(e.counselor())
	s, err := e.svc.ForStudent(ctx, sid, "month", "2026-11-23")
	if err != nil {
		t.Fatal(err)
	}
	if s.From != "2026-11-22" || s.To != "2026-12-21" || len(s.Days) != 30 {
		t.Errorf("month = %s..%s (%d days), want 2026-11-22..2026-12-21 (30)", s.From, s.To, len(s.Days))
	}
	if s.Days[0].Date != "2026-11-22" || s.Days[29].Date != "2026-12-21" || s.Days[29].Status != studystats.DayFuture {
		t.Errorf("first %+v last %+v", s.Days[0], s.Days[29])
	}
}
