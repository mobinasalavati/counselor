package domain

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// DateLayout is the only accepted date format on the API (Gregorian; Jalali is a frontend concern, spec §3-1).
const (
	DateLayout = "2006-01-02"
	MinYear    = 2000
	MaxYear    = 2100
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

func DateString(d pgtype.Date) string { return d.Time.Format(DateLayout) }

// DatePtr maps a nullable date column to a JSON-friendly pointer.
func DatePtr(d pgtype.Date) *string {
	if !d.Valid {
		return nil
	}
	s := DateString(d)
	return &s
}

// DaysInclusive counts the days from start to end including both (both are UTC midnights).
func DaysInclusive(start, end time.Time) int {
	return int(end.Sub(start).Hours()/24) + 1
}
