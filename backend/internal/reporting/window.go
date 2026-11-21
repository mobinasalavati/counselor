package reporting

import "time"

// tehranToday returns the calendar date of now in loc as a UTC-midnight time, the form every date in
// this codebase takes (domain.ParseDate, pgtype.Date).
func tehranToday(now time.Time, loc *time.Location) time.Time {
	y, m, d := now.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// dateProblem checks a report date against the reporting window [today-backfillDays, today]. It returns
// "" when the date is reportable, "in_the_future" or "too_old" otherwise. All times are UTC midnights.
func dateProblem(date, today time.Time, backfillDays int) string {
	switch {
	case date.After(today):
		return "in_the_future"
	case date.Before(today.AddDate(0, 0, -backfillDays)):
		return "too_old"
	}
	return ""
}

// reportableRange intersects a plan's dates with the reporting window: earliest is the later of the
// plan start and today-backfillDays, latest the earlier of the plan end and today. ok is false when the
// plan has no reportable day (earliest > latest).
func reportableRange(planStart, planEnd, today time.Time, backfillDays int) (earliest, latest time.Time, ok bool) {
	earliest = today.AddDate(0, 0, -backfillDays)
	if planStart.After(earliest) {
		earliest = planStart
	}
	latest = today
	if planEnd.Before(latest) {
		latest = planEnd
	}
	return earliest, latest, !earliest.After(latest)
}
