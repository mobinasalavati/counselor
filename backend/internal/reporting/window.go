package reporting

import "time"

// tehranToday returns the calendar date of now in loc as a UTC-midnight time, the form every date in
// this codebase takes (domain.ParseDate, pgtype.Date).
func tehranToday(now time.Time, loc *time.Location) time.Time {
	y, m, d := now.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// earliestWritable is the oldest date a report may still be written for at now: today, or yesterday
// while the wall clock in loc is before cutoffHour. The result is a UTC midnight.
func earliestWritable(now time.Time, loc *time.Location, cutoffHour int) time.Time {
	today := tehranToday(now, loc)
	if now.In(loc).Hour() < cutoffHour {
		return today.AddDate(0, 0, -1)
	}
	return today
}

// dateProblem checks a report date against the writable window [earliest, today]. It returns "" when
// the date is reportable, "in_the_future" or "too_old" otherwise. All times are UTC midnights.
func dateProblem(date, today, earliest time.Time) string {
	switch {
	case date.After(today):
		return "in_the_future"
	case date.Before(earliest):
		return "too_old"
	}
	return ""
}

// reportableRange intersects a plan's dates with the writable window: the first date is the later of
// the plan start and earliest, the second the earlier of the plan end and today. ok is false when the
// plan has no reportable day.
func reportableRange(planStart, planEnd, today, earliest time.Time) (first, latest time.Time, ok bool) {
	first = earliest
	if planStart.After(first) {
		first = planStart
	}
	latest = today
	if planEnd.Before(latest) {
		latest = planEnd
	}
	return first, latest, !first.After(latest)
}
