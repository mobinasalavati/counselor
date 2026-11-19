package plans

import (
	"time"

	"konkoor/internal/domain"
)

// parseRange validates a plan's date range (spec: any length from 1 day; MaxPlanDays is a sanity cap).
// Problems are recorded in fe; ok is false when the range is unusable.
func parseRange(start, end string, fe domain.FieldErrors) (s, e time.Time, ok bool) {
	s, okStart := domain.ParseDate(start)
	if !okStart {
		fe.Add("start_date", "invalid_date")
	}
	e, okEnd := domain.ParseDate(end)
	if !okEnd {
		fe.Add("end_date", "invalid_date")
	}
	if !okStart || !okEnd {
		return s, e, false
	}
	if e.Before(s) {
		fe.Add("end_date", "before_start")
		return s, e, false
	}
	if domain.DaysInclusive(s, e) > MaxPlanDays {
		fe.Add("end_date", "too_long")
		return s, e, false
	}
	return s, e, true
}
