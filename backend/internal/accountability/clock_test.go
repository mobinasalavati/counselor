package accountability

import (
	"testing"
	"time"
)

func TestDeadlineAndReminderBoundaries(t *testing.T) {
	loc := time.FixedZone("Asia/Tehran", 12600)
	due := Deadline("2026-12-13", 23*60, loc)
	if due.Format(time.RFC3339) != "2026-12-13T23:00:00+03:30" {
		t.Fatalf("deadline = %s", due)
	}
	for _, tt := range []struct{ at, want string }{
		{"2026-12-13T22:29:00+03:30", "pending"},
		{"2026-12-13T22:30:00+03:30", "reminder"},
		{"2026-12-13T23:00:00+03:30", "overdue"},
	} {
		now, _ := time.Parse(time.RFC3339, tt.at)
		if got := OpenState(now, due); got != tt.want {
			t.Errorf("%s: %s, want %s", tt.at, got, tt.want)
		}
	}
}

func TestNewTodayNeedsThirtyMinutesAndNeverCreatesPastDebt(t *testing.T) {
	loc := time.FixedZone("Asia/Tehran", 12600)
	for _, tt := range []struct {
		day, at string
		want    bool
	}{
		{"2026-12-12", "2026-12-13T20:00:00+03:30", false},
		{"2026-12-13", "2026-12-13T22:30:00+03:30", true},
		{"2026-12-13", "2026-12-13T22:31:00+03:30", false},
		{"2026-12-14", "2026-12-13T23:30:00+03:30", true},
	} {
		now, _ := time.Parse(time.RFC3339, tt.at)
		if got := EligibleNewDay(tt.day, Deadline(tt.day, 1380, loc), now, loc); got != tt.want {
			t.Errorf("%s / %s: %v, want %v", tt.day, tt.at, got, tt.want)
		}
	}
}
