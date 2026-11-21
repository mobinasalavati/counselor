package analytics

import (
	"math"
	"time"

	"konkoor/internal/domain"
)

// Color is a plan status color; the wire values are "green", "yellow" and "red".
type Color string

const (
	ColorGreen  Color = "green"
	ColorYellow Color = "yellow"
	ColorRed    Color = "red"
)

// ElapsedDays is the number of plan days that have started: 0 before start, then today - start + 1, never
// more than the plan's length. All three times are UTC-midnight dates.
func ElapsedDays(start, end, today time.Time) int {
	if today.Before(start) {
		return 0
	}
	return min(domain.DaysInclusive(start, today), domain.DaysInclusive(start, end))
}

// ExpectedPct is the share of the plan that should be done by now, rounded.
func ExpectedPct(elapsed, planDays int) float64 {
	if planDays <= 0 {
		return 0
	}
	return Round2(float64(elapsed) / float64(planDays) * 100)
}

// RunningColor colors a running plan (spec section 6-7). It is nil when no plan day has started. Adherence
// below 50 is always red; otherwise overall is compared with expected = ExpectedPct(elapsed, planDays):
// ratio >= 0.90 green, >= 0.60 yellow, else red. The decision uses the two displayed (rounded) numbers and
// the exact ratio between them: both are taken as integer hundredths and compared by cross-multiplication,
// so the ratio itself is never rounded (12.79 against 14.29 is 0.895, yellow). overallPct and adherencePct
// must be the rounded values.
func RunningColor(overallPct float64, elapsed, planDays int, adherencePct float64) *Color {
	if elapsed <= 0 || planDays <= 0 {
		return nil
	}
	c := ColorRed
	if adherencePct >= 50 {
		o := int64(math.Round(overallPct * 100))
		e := int64(math.Round(ExpectedPct(elapsed, planDays) * 100))
		switch {
		case e <= 0 || 100*o >= 90*e: // e is positive whenever elapsed and planDays are; guard anyway
			c = ColorGreen
		case 100*o >= 60*e:
			c = ColorYellow
		}
	}
	return &c
}

// CompletedColor colors a completed plan by absolute completion: >= 85 green, >= 60 yellow, else red.
func CompletedColor(overallPct float64) Color {
	switch {
	case overallPct >= 85:
		return ColorGreen
	case overallPct >= 60:
		return ColorYellow
	}
	return ColorRed
}
