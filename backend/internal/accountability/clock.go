package accountability

import "time"

func Deadline(day string, minute int, loc *time.Location) time.Time {
	d, err := time.ParseInLocation("2006-01-02", day, loc)
	if err != nil {
		return time.Time{}
	}
	return d.Add(time.Duration(minute) * time.Minute)
}

func OpenState(now, due time.Time) string {
	if !now.Before(due) {
		return "overdue"
	}
	if !now.Before(due.Add(-30 * time.Minute)) {
		return "reminder"
	}
	return "pending"
}

func EligibleNewDay(day string, due, now time.Time, loc *time.Location) bool {
	today := now.In(loc).Format("2006-01-02")
	return day > today || day == today && !due.Before(now.Add(30*time.Minute))
}
