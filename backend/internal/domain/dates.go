package domain

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

const (
	// DateLayout is the only accepted date format on the API (Gregorian; Jalali is a frontend concern, spec §3-1).
	DateLayout = "2006-01-02"
	// MinYear and MaxYear bound the years ParseDate accepts.
	MinYear = 2000
	MaxYear = 2100
)

// ParseDate accepts exactly YYYY-MM-DD with a year in [MinYear, MaxYear] and returns UTC midnight.
func ParseDate(s string) (time.Time, bool) {
	if len(s) != len(DateLayout) {
		return time.Time{}, false
	}
	t, err := time.Parse(DateLayout, s)
	if err != nil || t.Year() < MinYear || t.Year() > MaxYear {
		return time.Time{}, false
	}
	return t, true
}

func PgDate(t time.Time) pgtype.Date { return pgtype.Date{Time: t, Valid: true} }

// DateString formats a valid date as YYYY-MM-DD; a NULL or infinite date yields "".
func DateString(d pgtype.Date) string {
	if !d.Valid || d.InfinityModifier != pgtype.Finite {
		return ""
	}
	return d.Time.Format(DateLayout)
}

// DatePtr maps a nullable date column to a JSON-friendly pointer.
func DatePtr(d pgtype.Date) *string {
	if !d.Valid {
		return nil
	}
	s := DateString(d)
	return &s
}

// TodayIn returns the calendar date of now in loc as a UTC-midnight time, the form every date in this
// codebase takes (ParseDate, pgtype.Date). With loc = Asia/Tehran it is the domain's "today".
func TodayIn(now time.Time, loc *time.Location) time.Time {
	y, m, d := now.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// DaysInclusive counts the days from start to end including both (both are UTC midnights).
// Callers must ensure end >= start; the result is not meaningful otherwise.
func DaysInclusive(start, end time.Time) int {
	return int(end.Sub(start)/(24*time.Hour)) + 1
}
