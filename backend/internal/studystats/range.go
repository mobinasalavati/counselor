package studystats

import (
	"time"

	"konkoor/internal/jalali"
)

// Scales of a stats request (spec §6-4).
const (
	ScaleDay   = "day"
	ScaleWeek  = "week"
	ScaleMonth = "month"
)

// WeekStart is the Saturday on or before d (the week runs Saturday..Friday).
func WeekStart(d time.Time) time.Time {
	return d.AddDate(0, 0, -((int(d.Weekday()) + 1) % 7))
}

// RangeFor returns the inclusive date range of scale that contains anchor: the day itself, its
// Saturday..Friday week or its Jalali month. ok is false for an unknown scale.
func RangeFor(scale string, anchor time.Time) (from, to time.Time, ok bool) {
	switch scale {
	case ScaleDay:
		return anchor, anchor, true
	case ScaleWeek:
		from = WeekStart(anchor)
		return from, from.AddDate(0, 0, 6), true
	case ScaleMonth:
		from, to = jalali.MonthBounds(anchor)
		return from, to, true
	}
	return time.Time{}, time.Time{}, false
}
