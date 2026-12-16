package motivation

import (
	"testing"
	"time"
)

var testLoc = time.FixedZone("Asia/Tehran", 12600)

func at(value string) time.Time {
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		panic(err)
	}
	return t
}
func stamp(value string) *time.Time { t := at(value); return &t }
func fact(date, due, submitted string) Fact {
	f := Fact{Date: date, DueAt: at(due), State: "open", CreatedAt: at("2026-10-01T12:00:00+03:30")}
	if submitted != "" {
		f.State = "submitted"
		f.SubmittedAt = stamp(submitted)
	}
	return f
}
func TestWeekDeduplicatesPlansAndDistinguishesImmediateProgressFromDueFraction(t *testing.T) {
	enrolled := at("2026-10-03T00:00:00+03:30")
	fs := []Fact{fact("2026-10-04", "2026-10-04T23:00:00+03:30", "2026-10-04T20:00:00+03:30"), fact("2026-10-04", "2026-10-04T22:00:00+03:30", ""), fact("2026-10-05", "2026-10-05T23:00:00+03:30", "2026-10-05T20:00:00+03:30"), fact("2026-10-06", "2026-10-06T23:00:00+03:30", "")}
	w := CalculateWeek(fs, enrolled, at("2026-10-05T21:00:00+03:30"), "2026-10-03", testLoc)
	if w.Eligible != 3 || w.Progress != 2 || w.Due != 1 || w.OnTime != 1 {
		t.Fatalf("wrong week %+v", w)
	}
}
func TestWeekBoundaryAndLateWaiverDoNotRewriteClosedResult(t *testing.T) {
	f := fact("2026-10-08", "2026-10-08T23:00:00+03:30", "")
	f.State = "waived"
	f.WaivedAt = stamp("2026-10-10T09:00:00+03:30")
	w := CalculateWeek([]Fact{f}, at("2026-10-03T00:00:00+03:30"), at("2026-10-11T12:00:00+03:30"), "2026-10-03", testLoc)
	if !w.Closed || w.Eligible != 1 || w.Due != 1 || w.OnTime != 0 || w.Corrections != 1 {
		t.Fatalf("closed result %+v", w)
	}
}
func TestNoRetroactiveCreditAndExactDeadlineIsLate(t *testing.T) {
	enrollment := at("2026-10-03T10:00:00+03:30")
	prior := fact("2026-10-03", "2026-10-03T23:00:00+03:30", "2026-10-03T09:00:00+03:30")
	prior.PriorReport = true
	exact := fact("2026-10-04", "2026-10-04T23:00:00+03:30", "2026-10-04T23:00:00+03:30")
	w := CalculateWeek([]Fact{prior, exact}, enrollment, at("2026-10-05T01:00:00+03:30"), "2026-10-03", testLoc)
	if w.Eligible != 1 || w.Progress != 0 || w.OnTime != 0 {
		t.Fatalf("retro/deadline %+v", w)
	}
}
func TestWaivedCancelledAndUnknownFutureDatesDoNotInventFailures(t *testing.T) {
	waived := fact("2026-10-04", "2026-10-04T23:00:00+03:30", "")
	waived.State = "waived"
	waived.WaivedAt = stamp("2026-10-04T15:00:00+03:30")
	cancelled := fact("2026-10-05", "2026-10-05T23:00:00+03:30", "")
	cancelled.State = "cancelled"
	w := CalculateWeek([]Fact{waived, cancelled}, at("2026-10-03T00:00:00+03:30"), at("2026-10-06T12:00:00+03:30"), "2026-10-03", testLoc)
	if w.Eligible != 0 || w.Due != 0 || w.Progress != 0 {
		t.Fatalf("empty %+v", w)
	}
}
