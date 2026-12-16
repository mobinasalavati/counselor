package motivation

import (
	"sort"
	"time"
)

const dateLayout = "2006-01-02"

// Fact is an obligation, not an active-plan projection. Receipt times are immutable.
type Fact struct {
	Date        string
	DueAt       time.Time
	State       string
	SubmittedAt *time.Time
	WaivedAt    *time.Time
	CreatedAt   time.Time
	PriorReport bool
}
type Week struct {
	Start           string `json:"start"`
	End             string `json:"end"`
	Closed          bool   `json:"closed"`
	Eligible        int    `json:"eligible"`
	Progress        int    `json:"progress"`
	Due             int    `json:"due"`
	OnTime          int    `json:"on_time"`
	RequestedTarget int    `json:"requested_target"`
	Target          int    `json:"target"`
	TargetAdjusted  bool   `json:"target_adjusted"`
	Corrections     int    `json:"corrections"`
}
type dayResult struct {
	date                    string
	latestDue               time.Time
	success                 *time.Time
	due, onTime, correction bool
}

func parseDay(value string, loc *time.Location) time.Time {
	t, _ := time.ParseInLocation(dateLayout, value, loc)
	return t
}
func WeekStart(now time.Time, loc *time.Location) string {
	t := parseDay(now.In(loc).Format(dateLayout), loc)
	offset := (int(t.Weekday()) + 1) % 7
	return t.AddDate(0, 0, -offset).Format(dateLayout)
}
func weekClose(start string, loc *time.Location) time.Time {
	return parseDay(start, loc).AddDate(0, 0, 7)
}

func periodDays(facts []Fact, enrolled, now time.Time, start, end string, loc *time.Location, freeze bool) []dayResult {
	ignored := map[string]bool{}
	for _, f := range facts {
		if f.PriorReport {
			ignored[f.Date] = true
		}
	}
	days := map[string]*dayResult{}
	for _, f := range facts {
		if f.Date < start || f.Date > end || ignored[f.Date] || f.DueAt.Before(enrolled) || f.State == "cancelled" {
			continue
		}
		cutoff := now
		if freeze {
			boundary := weekClose(WeekStart(parseDay(f.Date, loc), loc), loc)
			if cutoff.After(boundary) {
				cutoff = boundary
			}
		}
		if !f.CreatedAt.IsZero() && f.CreatedAt.After(cutoff) {
			continue
		}
		waived := f.State == "waived" && f.WaivedAt != nil && !f.WaivedAt.After(cutoff)
		if waived {
			continue
		}
		d := days[f.Date]
		if d == nil {
			d = &dayResult{date: f.Date}
			days[f.Date] = d
		}
		if f.DueAt.After(d.latestDue) {
			d.latestDue = f.DueAt
		}
		isDue := !cutoff.Before(f.DueAt)
		d.due = d.due || isDue
		success := f.SubmittedAt != nil && !f.SubmittedAt.Before(enrolled) && f.SubmittedAt.Before(f.DueAt) && !f.SubmittedAt.After(cutoff)
		if success {
			if d.success == nil || f.SubmittedAt.Before(*d.success) {
				v := *f.SubmittedAt
				d.success = &v
			}
			d.onTime = d.onTime || isDue
		}
		d.correction = d.correction || (f.State == "waived" && f.WaivedAt != nil && f.WaivedAt.After(cutoff) && !f.WaivedAt.After(now))
	}
	result := make([]dayResult, 0, len(days))
	for _, d := range days {
		result = append(result, *d)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].date < result[j].date })
	return result
}

// CalculateWeek keeps immediate goal progress separate from the due-only comparison.
func CalculateWeek(facts []Fact, enrolled, now time.Time, start string, loc *time.Location) Week {
	closeAt := weekClose(start, loc)
	w := Week{Start: start, End: closeAt.AddDate(0, 0, -1).Format(dateLayout), Closed: !now.Before(closeAt)}
	for _, d := range periodDays(facts, enrolled, now, start, w.End, loc, true) {
		w.Eligible++
		if d.success != nil {
			w.Progress++
		}
		if d.due {
			w.Due++
		}
		if d.onTime {
			w.OnTime++
		}
		if d.correction {
			w.Corrections++
		}
	}
	w.RequestedTarget = min(5, w.Eligible)
	w.Target = w.RequestedTarget
	return w
}
func applyTarget(w *Week, requested int) {
	w.RequestedTarget = requested
	w.Target = min(requested, w.Eligible)
	w.TargetAdjusted = w.Target < requested
}

type Point struct {
	Date string    `json:"date"`
	At   time.Time `json:"at"`
}

func earnedDays(facts []Fact, enrolled, now time.Time, loc *time.Location) ([]Point, int, int) {
	days := periodDays(facts, enrolled, now, enrolled.In(loc).Format(dateLayout), now.In(loc).Format(dateLayout), loc, true)
	points := []Point{}
	streak, best := 0, 0
	for _, d := range days {
		if d.success != nil {
			points = append(points, Point{Date: d.date, At: *d.success})
			streak++
			best = max(best, streak)
		} else if !now.Before(d.latestDue) {
			streak = 0
		}
	}
	return points, streak, best
}
