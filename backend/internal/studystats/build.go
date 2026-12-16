package studystats

import (
	"sort"
	"time"

	"konkoor/internal/analytics"
	"konkoor/internal/domain"
)

// Day statuses (plan "Day statuses"): future is after today; no_plan is not covered by an active or
// completed plan; recorded has a report in such a plan; missing is inside a plan, not after today, with no
// report.
const (
	DayRecorded = "recorded"
	DayMissing  = "missing"
	DayNoPlan   = "no_plan"
	DayFuture   = "future"
)

const taskTypeTest = "test"

// studyUnits is the display order of study amounts; "question" belongs to test tasks and never appears.
var studyUnits = [...]string{"page", "session", "chapter", "item"}

// PlanSpan is an active or completed plan overlapping the requested range, with its tasks' targets.
// PaceEnd is planned_end_date when the plan was closed early, else End.
type PlanSpan struct {
	ID                  int64
	Start, End, PaceEnd time.Time
	Tasks               []TaskTarget
}

// TaskTarget is one task of a PlanSpan.
type TaskTarget struct {
	TaskID, SubjectID int64
	TaskType, Unit    string
	Target            float64
	Weight            int32
}

// ReportFacts is one daily report of a real plan with its progress rows.
type ReportFacts struct {
	UnknownTime bool
	Date        time.Time
	PlanID      int64
	Entries     []EntryFacts
}

// EntryFacts is one progress row. Amount is set for study tasks, the counts for test tasks; Minutes is nil
// for a legacy row recorded before study time existed.
type EntryFacts struct {
	TaskID, SubjectID                  int64
	SubjectName, Title, TaskType, Unit string
	Amount                             *float64
	Correct, Wrong, Blank, Minutes     *int32
}

// Stats is the server-computed study statistics of one range. Every slice is non-nil.
type Stats struct {
	Scale        string        `json:"scale"`
	From         string        `json:"from"`
	To           string        `json:"to"`
	Today        string        `json:"today"`
	PlanDays     int           `json:"plan_days"`
	RecordedDays int           `json:"recorded_days"`
	TimedDays    int           `json:"timed_days"`
	TotalMinutes *int          `json:"total_minutes"`
	AvgMinutes   *float64      `json:"avg_minutes"`
	Questions    int64         `json:"questions"`
	ScorePct     *float64      `json:"score_pct"`
	Amounts      []UnitAmount  `json:"amounts"`
	Days         []Day         `json:"days"`
	Subjects     []SubjectTime `json:"subjects"`
	Entries      []DayEntry    `json:"entries"`
}

// Day is one calendar day of the range. Minutes is set only for a recorded day whose time is known.
type Day struct {
	Date      string   `json:"date"`
	Status    string   `json:"status"`
	Minutes   *int     `json:"minutes"`
	Questions int64    `json:"questions"`
	ScorePct  *float64 `json:"score_pct"`
}

// SubjectTime is one subject's share of the range. Minutes is the sum over known-time days only, and nil
// when none of the subject's entries is on a known-time day (its time is unknown, never 0, spec §6-1).
// SharePct is nil when Minutes is nil or the range's known total is 0. Questions, ScorePct and Amounts
// count every recorded day.
type SubjectTime struct {
	SubjectID   int64        `json:"subject_id"`
	SubjectName string       `json:"subject_name"`
	Minutes     *int         `json:"minutes"`
	SharePct    *float64     `json:"share_pct"`
	Questions   int64        `json:"questions"`
	ScorePct    *float64     `json:"score_pct"`
	Amounts     []UnitAmount `json:"amounts"`
}

// UnitAmount is the summed study amount of one unit.
type UnitAmount struct {
	Unit   string  `json:"unit"`
	Amount float64 `json:"amount"`
}

// DayEntry is one progress row of the requested day (scale "day" only).
type DayEntry struct {
	TaskID      int64    `json:"task_id"`
	SubjectID   int64    `json:"subject_id"`
	SubjectName string   `json:"subject_name"`
	Title       string   `json:"title"`
	TaskType    string   `json:"task_type"`
	Unit        string   `json:"unit"`
	Amount      *float64 `json:"amount"`
	Correct     *int32   `json:"correct"`
	Wrong       *int32   `json:"wrong"`
	Blank       *int32   `json:"blank"`
	Minutes     *int32   `json:"minutes"`
}

// counts holds raw sums; percentages are derived from them once (never averaged).
type counts struct {
	correct, wrong, blank int64
	amounts               map[string]float64
}

func (c *counts) add(e EntryFacts) {
	if e.TaskType == taskTypeTest {
		c.correct += int64(deref(e.Correct))
		c.wrong += int64(deref(e.Wrong))
		c.blank += int64(deref(e.Blank))
		return
	}
	if e.Amount != nil {
		if c.amounts == nil {
			c.amounts = map[string]float64{}
		}
		c.amounts[e.Unit] += *e.Amount
	}
}

func (c *counts) attempted() int64 { return c.correct + c.wrong + c.blank }

func (c *counts) score() *float64 { return analytics.ScorePct(c.correct, c.wrong, c.attempted()) }

// unitAmounts lists the study units present, in studyUnits order.
func (c *counts) unitAmounts() []UnitAmount {
	out := make([]UnitAmount, 0, len(c.amounts))
	for _, u := range studyUnits {
		if v, ok := c.amounts[u]; ok {
			out = append(out, UnitAmount{Unit: u, Amount: analytics.Round2(v)})
		}
	}
	return out
}

func deref(p *int32) int32 {
	if p == nil {
		return 0
	}
	return *p
}

type subjectAcc struct {
	id      int64
	name    string
	minutes int
	timed   bool // at least one entry on a known-time day
	counts
}

// BuildStats computes the statistics of from..to (inclusive UTC midnights) as of today. plans are the
// student's active and completed plans and reports their daily reports; reports outside the range or
// after today are ignored. It applies the plan's "Day statuses" and "Known time" rules: a recorded day's
// time is known iff every progress row has minutes (a report with no rows is known time 0), and an
// unknown-time day is excluded from total and average minutes and subject minutes, while its questions
// and amounts still count.
func BuildStats(scale string, from, to, today time.Time, plans []PlanSpan, reports []ReportFacts) Stats {
	byDate := map[string][]EntryFacts{} // keyed by YYYY-MM-DD, so the zone of a time.Time never matters
	unknownDates := map[string]bool{}
	for _, r := range reports {
		if r.Date.Before(from) || r.Date.After(to) || r.Date.After(today) {
			continue
		}
		key := r.Date.Format(domain.DateLayout)
		if r.UnknownTime {
			unknownDates[key] = true
		}
		byDate[key] = append(byDate[key], r.Entries...)
	}

	out := Stats{
		Scale:    scale,
		From:     from.Format(domain.DateLayout),
		To:       to.Format(domain.DateLayout),
		Today:    today.Format(domain.DateLayout),
		Days:     []Day{},
		Subjects: []SubjectTime{},
		Entries:  []DayEntry{},
	}
	var total counts
	subjects := map[int64]*subjectAcc{}
	totalMinutes := 0

	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		day := Day{Date: d.Format(domain.DateLayout)}
		entries, reported := byDate[day.Date]
		switch {
		case d.After(today):
			day.Status = DayFuture
		case reported:
			day.Status = DayRecorded
		case covered(plans, d):
			day.Status = DayMissing
		default:
			day.Status = DayNoPlan
		}
		switch day.Status {
		case DayRecorded:
			out.PlanDays++
			out.RecordedDays++
		case DayMissing:
			out.PlanDays++
		}
		if day.Status != DayRecorded {
			out.Days = append(out.Days, day)
			continue
		}

		known, minutes := !unknownDates[day.Date], 0
		var dc counts
		for _, e := range entries {
			if e.Minutes == nil {
				known = false
			} else {
				minutes += int(*e.Minutes)
			}
			dc.add(e)
			total.add(e)
			s := subjects[e.SubjectID]
			if s == nil {
				s = &subjectAcc{id: e.SubjectID, name: e.SubjectName}
				subjects[e.SubjectID] = s
			}
			s.add(e)
		}
		if known {
			day.Minutes = &minutes
			out.TimedDays++
			totalMinutes += minutes
			for _, e := range entries {
				s := subjects[e.SubjectID]
				s.minutes += int(*e.Minutes)
				s.timed = true
			}
		}
		day.Questions = dc.attempted()
		day.ScorePct = dc.score()
		out.Days = append(out.Days, day)
	}

	if out.TimedDays > 0 {
		out.TotalMinutes = &totalMinutes
		avg := analytics.Round2(float64(totalMinutes) / float64(out.TimedDays))
		out.AvgMinutes = &avg
	}
	out.Questions = total.attempted()
	out.ScorePct = total.score()
	out.Amounts = total.unitAmounts()

	for _, s := range subjects {
		st := SubjectTime{
			SubjectID: s.id, SubjectName: s.name,
			Questions: s.attempted(), ScorePct: s.score(), Amounts: s.unitAmounts(),
		}
		if s.timed {
			m := s.minutes
			st.Minutes = &m
			if totalMinutes > 0 {
				share := analytics.Round2(float64(m) / float64(totalMinutes) * 100)
				st.SharePct = &share
			}
		}
		out.Subjects = append(out.Subjects, st)
	}
	// Most known minutes first; a subject with unknown time (nil) after every known one; then subject id.
	sortKey := func(m *int) int {
		if m == nil {
			return -1
		}
		return *m
	}
	sort.Slice(out.Subjects, func(i, j int) bool {
		a, b := out.Subjects[i], out.Subjects[j]
		if ka, kb := sortKey(a.Minutes), sortKey(b.Minutes); ka != kb {
			return ka > kb
		}
		return a.SubjectID < b.SubjectID
	})

	if scale == ScaleDay {
		for _, e := range byDate[out.From] {
			out.Entries = append(out.Entries, DayEntry{
				TaskID: e.TaskID, SubjectID: e.SubjectID, SubjectName: e.SubjectName, Title: e.Title,
				TaskType: e.TaskType, Unit: e.Unit, Amount: e.Amount,
				Correct: e.Correct, Wrong: e.Wrong, Blank: e.Blank, Minutes: e.Minutes,
			})
		}
		sort.SliceStable(out.Entries, func(i, j int) bool { return out.Entries[i].TaskID < out.Entries[j].TaskID })
	}
	return out
}

// covered reports whether an active or completed plan's start..end contains d.
func covered(plans []PlanSpan, d time.Time) bool {
	for _, p := range plans {
		if !d.Before(p.Start) && !d.After(p.End) {
			return true
		}
	}
	return false
}
