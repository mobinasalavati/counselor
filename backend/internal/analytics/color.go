package analytics

import (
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
// below 50 is always red; otherwise the rounded ratio of overall to expected completion decides:
// >= 0.90 green, >= 0.60 yellow, else red. overallPct and adherencePct must be the rounded values.
func RunningColor(overallPct float64, elapsed, planDays int, adherencePct float64) *Color {
	if elapsed <= 0 || planDays <= 0 {
		return nil
	}
	c := ColorRed
	if adherencePct >= 50 {
		ratio := Round2(overallPct / ExpectedPct(elapsed, planDays))
		switch {
		case ratio >= 0.90:
			c = ColorGreen
		case ratio >= 0.60:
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
