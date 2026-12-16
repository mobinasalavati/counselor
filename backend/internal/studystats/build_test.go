package studystats_test

import (
	"reflect"
	"testing"

	"konkoor/internal/analytics"
	"konkoor/internal/studystats"
)

func TestUnassignedReportHasUnknownTimeInsteadOfZero(t *testing.T) {
 r:=rep("2026-11-25");r.UnknownTime=true
 s:=build("day",[]studystats.PlanSpan{fixturePlan},r)
 if s.RecordedDays!=1 || s.TimedDays!=0 || s.TotalMinutes!=nil || s.Days[0].Minutes!=nil {t.Fatalf("unknown time: %+v",s)}
}

// The pure fixture: one plan 2026-11-21..2026-12-20, today Wednesday 2026-11-25, a study task (unit page,
// subject «ریاضی») and a test task (subject «فیزیک»).
const (
	mathID    = int64(10)
	physicsID = int64(20)
	studyTask = int64(1)
	testTaskI = int64(2)
)

var fixturePlan = studystats.PlanSpan{
	ID: 7, Start: day("2026-11-21"), End: day("2026-12-20"), PaceEnd: day("2026-12-20"),
	Tasks: []studystats.TaskTarget{
		{TaskID: studyTask, SubjectID: mathID, TaskType: "study", Unit: "page", Target: 50, Weight: 1},
		{TaskID: testTaskI, SubjectID: physicsID, TaskType: "test", Unit: "question", Target: 100, Weight: 1},
	},
}

func study(minutes *int32, amount float64) studystats.EntryFacts {
	return studystats.EntryFacts{TaskID: studyTask, SubjectID: mathID, SubjectName: "ریاضی", Title: "Read",
		TaskType: "study", Unit: "page", Amount: ptr(amount), Minutes: minutes}
}

func test(minutes *int32, correct, wrong, blank int32) studystats.EntryFacts {
	return studystats.EntryFacts{TaskID: testTaskI, SubjectID: physicsID, SubjectName: "فیزیک", Title: "Tests",
		TaskType: "test", Unit: "question", Correct: ptr(correct), Wrong: ptr(wrong), Blank: ptr(blank), Minutes: minutes}
}

func rep(date string, entries ...studystats.EntryFacts) studystats.ReportFacts {
	if entries == nil {
		entries = []studystats.EntryFacts{}
	}
	return studystats.ReportFacts{Date: day(date), PlanID: fixturePlan.ID, Entries: entries}
}

func build(scale string, plans []studystats.PlanSpan, reports ...studystats.ReportFacts) studystats.Stats {
	from, to, ok := studystats.RangeFor(scale, day("2026-11-25"))
	if !ok {
		panic("bad scale")
	}
	return studystats.BuildStats(scale, from, to, day("2026-11-25"), plans, reports)
}

func statuses(s studystats.Stats) []string {
	out := make([]string, 0, len(s.Days))
	for _, d := range s.Days {
		out = append(out, d.Status)
	}
	return out
}

func eqPtr[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func show[T any](p *T) any {
	if p == nil {
		return "nil"
	}
	return *p
}

func TestBuildStats_DayStatusesAndDenominator(t *testing.T) {
	s := build(studystats.ScaleWeek, []studystats.PlanSpan{fixturePlan},
		rep("2026-11-21", study(ptr[int32](30), 5)), rep("2026-11-23", study(ptr[int32](20), 3)))
	want := []string{"recorded", "missing", "recorded", "missing", "missing", "future", "future"}
	if got := statuses(s); !reflect.DeepEqual(got, want) {
		t.Fatalf("statuses = %v, want %v", got, want)
	}
	if s.Days[0].Date != "2026-11-21" || s.Days[6].Date != "2026-11-27" {
		t.Errorf("days run %s..%s, want 2026-11-21..2026-11-27", s.Days[0].Date, s.Days[6].Date)
	}
	if s.PlanDays != 5 || s.RecordedDays != 2 {
		t.Errorf("PlanDays, RecordedDays = %d, %d, want 5, 2", s.PlanDays, s.RecordedDays)
	}
	if s.Scale != "week" || s.From != "2026-11-21" || s.To != "2026-11-27" || s.Today != "2026-11-25" {
		t.Errorf("header = %s %s..%s today %s", s.Scale, s.From, s.To, s.Today)
	}
	for _, i := range []int{1, 3, 4, 5, 6} {
		if s.Days[i].Minutes != nil {
			t.Errorf("day %s (%s) has minutes %d, want nil", s.Days[i].Date, s.Days[i].Status, *s.Days[i].Minutes)
		}
	}

	t.Run("days before the plan are no_plan and not counted", func(t *testing.T) {
		p := fixturePlan
		p.Start = day("2026-11-22")
		s := build(studystats.ScaleWeek, []studystats.PlanSpan{p}, rep("2026-11-23", study(ptr[int32](20), 3)))
		want := []string{"no_plan", "missing", "recorded", "missing", "missing", "future", "future"}
		if got := statuses(s); !reflect.DeepEqual(got, want) {
			t.Fatalf("statuses = %v, want %v", got, want)
		}
		if s.PlanDays != 4 || s.RecordedDays != 1 {
			t.Errorf("PlanDays, RecordedDays = %d, %d, want 4, 1", s.PlanDays, s.RecordedDays)
		}
	})

	t.Run("days between two plans are no_plan", func(t *testing.T) {
		first := fixturePlan
		first.End = day("2026-11-21")
		second := fixturePlan
		second.ID, second.Start = 8, day("2026-11-24")
		s := build(studystats.ScaleWeek, []studystats.PlanSpan{first, second})
		want := []string{"missing", "no_plan", "no_plan", "missing", "missing", "future", "future"}
		if got := statuses(s); !reflect.DeepEqual(got, want) {
			t.Fatalf("statuses = %v, want %v", got, want)
		}
		if s.PlanDays != 3 || s.RecordedDays != 0 {
			t.Errorf("PlanDays, RecordedDays = %d, %d, want 3, 0", s.PlanDays, s.RecordedDays)
		}
	})

	t.Run("no plan at all", func(t *testing.T) {
		s := build(studystats.ScaleWeek, nil)
		want := []string{"no_plan", "no_plan", "no_plan", "no_plan", "no_plan", "future", "future"}
		if got := statuses(s); !reflect.DeepEqual(got, want) {
			t.Fatalf("statuses = %v, want %v", got, want)
		}
		if s.PlanDays != 0 || s.TotalMinutes != nil || s.AvgMinutes != nil || s.ScorePct != nil {
			t.Errorf("empty stats = %+v", s)
		}
		if s.Days == nil || s.Subjects == nil || s.Amounts == nil || s.Entries == nil {
			t.Error("every slice must be non-nil")
		}
	})
}

func TestBuildStats_NoteOnlyDayIsRecordedWithZeroMinutes(t *testing.T) {
	s := build(studystats.ScaleWeek, []studystats.PlanSpan{fixturePlan}, rep("2026-11-22"))
	d := s.Days[1]
	if d.Status != studystats.DayRecorded || !eqPtr(d.Minutes, ptr(0)) {
		t.Fatalf("note-only day = %s minutes %v, want recorded 0", d.Status, show(d.Minutes))
	}
	if d.Questions != 0 || d.ScorePct != nil {
		t.Errorf("note-only day questions %d score %v", d.Questions, show(d.ScorePct))
	}
	if s.RecordedDays != 1 || s.TimedDays != 1 || !eqPtr(s.TotalMinutes, ptr(0)) || !eqPtr(s.AvgMinutes, ptr(0.0)) {
		t.Errorf("recorded %d timed %d total %v avg %v, want 1 1 0 0", s.RecordedDays, s.TimedDays, show(s.TotalMinutes), show(s.AvgMinutes))
	}
}

func TestBuildStats_UnknownTimeDayIsAGap(t *testing.T) {
	s := build(studystats.ScaleWeek, []studystats.PlanSpan{fixturePlan},
		rep("2026-11-21", study(ptr[int32](60), 5), test(ptr[int32](30), 8, 2, 0)),
		rep("2026-11-23", study(ptr[int32](40), 7), test(nil, 3, 3, 4)))

	sat, mon := s.Days[0], s.Days[2]
	if sat.Status != studystats.DayRecorded || !eqPtr(sat.Minutes, ptr(90)) {
		t.Errorf("Sat = %s %v, want recorded 90", sat.Status, show(sat.Minutes))
	}
	if mon.Status != studystats.DayRecorded || mon.Minutes != nil {
		t.Errorf("Mon = %s %v, want recorded with nil minutes", mon.Status, show(mon.Minutes))
	}
	if mon.Questions != 10 {
		t.Errorf("Mon questions = %d, want 10", mon.Questions)
	}
	if s.RecordedDays != 2 || s.TimedDays != 1 {
		t.Errorf("recorded %d timed %d, want 2 1", s.RecordedDays, s.TimedDays)
	}
	if !eqPtr(s.TotalMinutes, ptr(90)) || !eqPtr(s.AvgMinutes, ptr(90.0)) {
		t.Errorf("total %v avg %v, want 90 90", show(s.TotalMinutes), show(s.AvgMinutes))
	}
	// Mon's questions and amounts still count.
	if s.Questions != 20 {
		t.Errorf("questions = %d, want 20", s.Questions)
	}
	if want := analytics.ScorePct(11, 5, 20); !eqPtr(s.ScorePct, want) {
		t.Errorf("score = %v, want %v", show(s.ScorePct), show(want))
	}
	if want := []studystats.UnitAmount{{Unit: "page", Amount: 12}}; !reflect.DeepEqual(s.Amounts, want) {
		t.Errorf("amounts = %+v, want %+v", s.Amounts, want)
	}
	// Subject minutes come from Sat only.
	got := map[int64]studystats.SubjectTime{}
	for _, sub := range s.Subjects {
		got[sub.SubjectID] = sub
	}
	if !eqPtr(got[mathID].Minutes, ptr(60)) || !eqPtr(got[physicsID].Minutes, ptr(30)) {
		t.Errorf("subject minutes = math %v physics %v, want 60 30", show(got[mathID].Minutes), show(got[physicsID].Minutes))
	}
	if !eqPtr(got[mathID].SharePct, ptr(66.67)) || !eqPtr(got[physicsID].SharePct, ptr(33.33)) {
		t.Errorf("shares = %v %v, want 66.67 33.33", show(got[mathID].SharePct), show(got[physicsID].SharePct))
	}
	if got[physicsID].Questions != 20 || !reflect.DeepEqual(got[mathID].Amounts, []studystats.UnitAmount{{Unit: "page", Amount: 12}}) {
		t.Errorf("subject totals = %+v", s.Subjects)
	}
}

func TestBuildStats_NoTimedDayMeansNilTotals(t *testing.T) {
	s := build(studystats.ScaleWeek, []studystats.PlanSpan{fixturePlan},
		rep("2026-11-21", study(nil, 5), test(ptr[int32](30), 1, 1, 1)))
	if s.RecordedDays != 1 || s.TimedDays != 0 || s.TotalMinutes != nil || s.AvgMinutes != nil {
		t.Fatalf("recorded %d timed %d total %v avg %v, want 1 0 nil nil", s.RecordedDays, s.TimedDays, show(s.TotalMinutes), show(s.AvgMinutes))
	}
	if s.Days[0].Minutes != nil {
		t.Errorf("legacy day minutes = %v, want nil", show(s.Days[0].Minutes))
	}
	if len(s.Subjects) != 2 {
		t.Fatalf("subjects = %+v, want 2", s.Subjects)
	}
	for _, sub := range s.Subjects {
		if sub.SharePct != nil || sub.Minutes != nil {
			t.Errorf("subject %d minutes %v share %v, want nil nil", sub.SubjectID, show(sub.Minutes), show(sub.SharePct))
		}
	}
}

func subjectsByID(s studystats.Stats) map[int64]studystats.SubjectTime {
	out := map[int64]studystats.SubjectTime{}
	for _, sub := range s.Subjects {
		out[sub.SubjectID] = sub
	}
	return out
}

// A subject seen only on unknown-time days has unknown time: null minutes and share, never 0 (spec §6-1),
// even when another subject of the range has known time.
func TestBuildStats_SubjectOnlyOnUnknownTimeDaysHasNilMinutes(t *testing.T) {
	s := build(studystats.ScaleWeek, []studystats.PlanSpan{fixturePlan},
		rep("2026-11-21", study(ptr[int32](60), 5)),
		rep("2026-11-23", test(nil, 3, 3, 4)))
	got := subjectsByID(s)
	if !eqPtr(got[mathID].Minutes, ptr(60)) || !eqPtr(got[mathID].SharePct, ptr(100.0)) {
		t.Errorf("math minutes %v share %v, want 60 100", show(got[mathID].Minutes), show(got[mathID].SharePct))
	}
	phys, ok := got[physicsID]
	if !ok || phys.Minutes != nil || phys.SharePct != nil {
		t.Errorf("physics = %+v (minutes %v share %v), want nil nil", phys, show(phys.Minutes), show(phys.SharePct))
	}
	if phys.Questions != 10 || !eqPtr(phys.ScorePct, analytics.ScorePct(3, 3, 10)) {
		t.Errorf("physics questions %d score %v, want 10 and the raw-count score", phys.Questions, show(phys.ScorePct))
	}
	if s.Subjects[0].SubjectID != mathID || s.Subjects[1].SubjectID != physicsID {
		t.Errorf("order = %+v, want known time first", s.Subjects)
	}
	if !eqPtr(s.TotalMinutes, ptr(60)) {
		t.Errorf("total = %v, want 60", show(s.TotalMinutes))
	}
}

// A subject with a known and an unknown day sums its known days only, and its minutes are not null.
func TestBuildStats_SubjectMinutesSumKnownDaysOnly(t *testing.T) {
	s := build(studystats.ScaleWeek, []studystats.PlanSpan{fixturePlan},
		rep("2026-11-21", study(ptr[int32](45), 5), test(ptr[int32](15), 1, 0, 0)),
		rep("2026-11-22", study(ptr[int32](30), 4), test(nil, 1, 0, 0)),
		rep("2026-11-23", study(ptr[int32](0), 2)))
	got := subjectsByID(s)
	// Sat and Mon are known (45 + 0); Sun is unknown because of the physics row, so its 30 is not counted.
	if !eqPtr(got[mathID].Minutes, ptr(45)) || !eqPtr(got[physicsID].Minutes, ptr(15)) {
		t.Errorf("minutes = math %v physics %v, want 45 15", show(got[mathID].Minutes), show(got[physicsID].Minutes))
	}
	if !eqPtr(got[mathID].SharePct, ptr(75.0)) || !eqPtr(got[physicsID].SharePct, ptr(25.0)) {
		t.Errorf("shares = %v %v, want 75 25", show(got[mathID].SharePct), show(got[physicsID].SharePct))
	}
	if !eqPtr(s.TotalMinutes, ptr(60)) || s.TimedDays != 2 {
		t.Errorf("total %v timed %d, want 60 2", show(s.TotalMinutes), s.TimedDays)
	}

	t.Run("a subject with known zero minutes is 0, not null", func(t *testing.T) {
		s := build(studystats.ScaleWeek, []studystats.PlanSpan{fixturePlan},
			rep("2026-11-21", study(ptr[int32](0), 5), test(ptr[int32](20), 1, 0, 0)))
		got := subjectsByID(s)
		if !eqPtr(got[mathID].Minutes, ptr(0)) || !eqPtr(got[mathID].SharePct, ptr(0.0)) {
			t.Errorf("math minutes %v share %v, want 0 0", show(got[mathID].Minutes), show(got[mathID].SharePct))
		}
	})
}

func TestBuildStats_ScoreIsNullWithoutTests(t *testing.T) {
	s := build(studystats.ScaleWeek, []studystats.PlanSpan{fixturePlan},
		rep("2026-11-21", study(ptr[int32](30), 5)),
		rep("2026-11-22", test(ptr[int32](30), 12, 6, 2)))
	if s.Days[0].ScorePct != nil || s.Days[0].Questions != 0 {
		t.Errorf("study-only day score %v questions %d, want nil 0", show(s.Days[0].ScorePct), s.Days[0].Questions)
	}
	want := analytics.ScorePct(12, 6, 20)
	if *want != 50 {
		t.Fatalf("fixture: ScorePct(12, 6, 20) = %v, want 50", *want)
	}
	if !eqPtr(s.Days[1].ScorePct, want) || s.Days[1].Questions != 20 {
		t.Errorf("test day score %v questions %d, want 50 20", show(s.Days[1].ScorePct), s.Days[1].Questions)
	}
	if !eqPtr(s.ScorePct, want) || s.Questions != 20 {
		t.Errorf("range score %v questions %d, want 50 20", show(s.ScorePct), s.Questions)
	}
	for _, sub := range s.Subjects {
		if sub.SubjectID == mathID && (sub.ScorePct != nil || sub.Questions != 0) {
			t.Errorf("study subject score %v questions %d, want nil 0", show(sub.ScorePct), sub.Questions)
		}
		if sub.SubjectID == physicsID && !eqPtr(sub.ScorePct, want) {
			t.Errorf("test subject score %v, want 50", show(sub.ScorePct))
		}
	}

	t.Run("the range score sums raw counts, not day percentages", func(t *testing.T) {
		s := build(studystats.ScaleWeek, []studystats.PlanSpan{fixturePlan},
			rep("2026-11-21", test(ptr[int32](10), 10, 0, 0)),
			rep("2026-11-22", test(ptr[int32](10), 0, 30, 0)))
		if want := analytics.ScorePct(10, 30, 40); !eqPtr(s.ScorePct, want) {
			t.Errorf("score = %v, want %v", show(s.ScorePct), show(want))
		}
	})
}

func TestBuildStats_SubjectsShareAndOrder(t *testing.T) {
	// Subject ids are chosen so that "minutes desc" and "id asc" disagree.
	const bio, chem = int64(5), int64(3)
	session := studystats.EntryFacts{TaskID: 3, SubjectID: physicsID, SubjectName: "فیزیک", Title: "Class",
		TaskType: "study", Unit: "session", Amount: ptr(2.0), Minutes: ptr[int32](30)}
	page := studystats.EntryFacts{TaskID: 4, SubjectID: 30, SubjectName: "ریاضی", Title: "Read",
		TaskType: "study", Unit: "page", Amount: ptr(12.5), Minutes: ptr[int32](90)}
	s := build(studystats.ScaleWeek, []studystats.PlanSpan{fixturePlan}, rep("2026-11-21", session, page))
	if len(s.Subjects) != 2 {
		t.Fatalf("subjects = %+v", s.Subjects)
	}
	first, second := s.Subjects[0], s.Subjects[1]
	if first.SubjectID != 30 || first.SubjectName != "ریاضی" || !eqPtr(first.Minutes, ptr(90)) || !eqPtr(first.SharePct, ptr(75.0)) {
		t.Errorf("first = %+v share %v, want ریاضی 90 75", first, show(first.SharePct))
	}
	if second.SubjectID != physicsID || !eqPtr(second.Minutes, ptr(30)) || !eqPtr(second.SharePct, ptr(25.0)) {
		t.Errorf("second = %+v share %v, want فیزیک 30 25", second, show(second.SharePct))
	}
	if first.ScorePct != nil || first.Questions != 0 {
		t.Errorf("study-only subject score %v questions %d", show(first.ScorePct), first.Questions)
	}
	want := []studystats.UnitAmount{{Unit: "page", Amount: 12.5}, {Unit: "session", Amount: 2}}
	if !reflect.DeepEqual(s.Amounts, want) {
		t.Errorf("amounts = %+v, want %+v (page before session, no other units)", s.Amounts, want)
	}
	if !reflect.DeepEqual(first.Amounts, []studystats.UnitAmount{{Unit: "page", Amount: 12.5}}) ||
		!reflect.DeepEqual(second.Amounts, []studystats.UnitAmount{{Unit: "session", Amount: 2}}) {
		t.Errorf("subject amounts = %+v / %+v", first.Amounts, second.Amounts)
	}

	t.Run("equal minutes are ordered by subject id", func(t *testing.T) {
		a := studystats.EntryFacts{TaskID: 5, SubjectID: bio, SubjectName: "زیست", TaskType: "study", Unit: "page",
			Amount: ptr(1.0), Minutes: ptr[int32](20)}
		b := studystats.EntryFacts{TaskID: 6, SubjectID: chem, SubjectName: "شیمی", TaskType: "study", Unit: "chapter",
			Amount: ptr(1.0), Minutes: ptr[int32](20)}
		s := build(studystats.ScaleWeek, []studystats.PlanSpan{fixturePlan}, rep("2026-11-21", a, b))
		if len(s.Subjects) != 2 || s.Subjects[0].SubjectID != chem || s.Subjects[1].SubjectID != bio {
			t.Fatalf("subjects = %+v, want chem then bio", s.Subjects)
		}
		if want := []studystats.UnitAmount{{Unit: "page", Amount: 1}, {Unit: "chapter", Amount: 1}}; !reflect.DeepEqual(s.Amounts, want) {
			t.Errorf("amounts = %+v, want %+v", s.Amounts, want)
		}
		for _, sub := range s.Subjects {
			if !eqPtr(sub.SharePct, ptr(50.0)) {
				t.Errorf("share = %v, want 50", show(sub.SharePct))
			}
		}
	})
}

func TestBuildStats_EntriesOnlyForDayScale(t *testing.T) {
	// Entries arrive out of task order; the day view lists them by task id.
	reports := []studystats.ReportFacts{rep("2026-11-25", test(ptr[int32](25), 4, 1, 0), study(ptr[int32](35), 6))}
	s := studystats.BuildStats(studystats.ScaleDay, day("2026-11-25"), day("2026-11-25"), day("2026-11-25"),
		[]studystats.PlanSpan{fixturePlan}, reports)
	if len(s.Days) != 1 || s.Days[0].Status != studystats.DayRecorded || !eqPtr(s.Days[0].Minutes, ptr(60)) {
		t.Fatalf("days = %+v", s.Days)
	}
	if len(s.Entries) != 2 {
		t.Fatalf("entries = %+v, want 2", s.Entries)
	}
	e0, e1 := s.Entries[0], s.Entries[1]
	if e0.TaskID != studyTask || e0.SubjectName != "ریاضی" || e0.Title != "Read" || e0.TaskType != "study" ||
		e0.Unit != "page" || !eqPtr(e0.Amount, ptr(6.0)) || e0.Correct != nil || !eqPtr(e0.Minutes, ptr[int32](35)) {
		t.Errorf("entry 0 = %+v", e0)
	}
	if e1.TaskID != testTaskI || e1.SubjectID != physicsID || e1.Amount != nil || !eqPtr(e1.Correct, ptr[int32](4)) ||
		!eqPtr(e1.Wrong, ptr[int32](1)) || !eqPtr(e1.Blank, ptr[int32](0)) || !eqPtr(e1.Minutes, ptr[int32](25)) {
		t.Errorf("entry 1 = %+v", e1)
	}

	week := build(studystats.ScaleWeek, []studystats.PlanSpan{fixturePlan}, reports...)
	if week.Entries == nil || len(week.Entries) != 0 {
		t.Errorf("week entries = %#v, want an empty non-nil slice", week.Entries)
	}
}
