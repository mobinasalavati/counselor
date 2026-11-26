package reporting

import (
	"testing"
	"time"
)

func day(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func tehran(t *testing.T) *time.Location {
	t.Helper()
	// Iran has had no DST since 2022, so Asia/Tehran is a fixed UTC+03:30 for the dates below.
	loc := time.FixedZone("Asia/Tehran", 3*3600+30*60)
	return loc
}

func TestTehranToday(t *testing.T) {
	loc := tehran(t)
	cases := []struct {
		name string
		now  time.Time
		want time.Time
	}{
		{"just before Tehran midnight", time.Date(2026, 10, 8, 20, 29, 59, 0, time.UTC), day(2026, 10, 8)},
		{"Tehran midnight", time.Date(2026, 10, 8, 20, 30, 0, 0, time.UTC), day(2026, 10, 9)},
		{"half past Tehran midnight", time.Date(2026, 10, 8, 21, 0, 0, 0, time.UTC), day(2026, 10, 9)},
		{"new year UTC early", time.Date(2026, 1, 1, 0, 10, 0, 0, time.UTC), day(2026, 1, 1)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := tehranToday(c.now, loc)
			if !got.Equal(c.want) || got.Location() != time.UTC {
				t.Fatalf("tehranToday(%v) = %v, want UTC midnight %v", c.now, got, c.want)
			}
		})
	}
}

func TestEarliestWritable(t *testing.T) {
	loc := tehran(t)
	cases := []struct {
		name   string
		now    time.Time
		cutoff int
		want   time.Time
	}{
		{"09:59:59 Tehran keeps yesterday", time.Date(2026, 10, 9, 6, 29, 59, 0, time.UTC), 10, day(2026, 10, 8)},
		{"10:00:00 Tehran closes yesterday", time.Date(2026, 10, 9, 6, 30, 0, 0, time.UTC), 10, day(2026, 10, 9)},
		{"Tehran midnight keeps yesterday", time.Date(2026, 10, 8, 20, 30, 0, 0, time.UTC), 10, day(2026, 10, 8)},
		{"cutoff 0: only today", time.Date(2026, 10, 8, 20, 30, 0, 0, time.UTC), 0, day(2026, 10, 9)},
		{"cutoff 23 at 22:59 Tehran", time.Date(2026, 10, 9, 19, 29, 0, 0, time.UTC), 23, day(2026, 10, 8)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := earliestWritable(c.now, loc, c.cutoff)
			if !got.Equal(c.want) || got.Location() != time.UTC {
				t.Fatalf("earliestWritable = %v, want UTC midnight %v", got, c.want)
			}
		})
	}
}

func TestDateProblem(t *testing.T) {
	today := day(2026, 10, 9)
	earliest := day(2026, 10, 8)
	cases := []struct {
		date time.Time
		want string
	}{
		{day(2026, 10, 9), ""},
		{day(2026, 10, 8), ""},
		{day(2026, 10, 7), "too_old"},
		{day(2026, 10, 10), "in_the_future"},
	}
	for _, c := range cases {
		if got := dateProblem(c.date, today, earliest); got != c.want {
			t.Errorf("dateProblem(%s) = %q, want %q", c.date.Format("2006-01-02"), got, c.want)
		}
	}
}

func TestReportableRange(t *testing.T) {
	today := day(2026, 10, 9)
	cases := []struct {
		name               string
		start, end         time.Time
		earliest           time.Time
		wantEarly, wantLat time.Time
		wantOK             bool
	}{
		{"plan spans the window", day(2026, 10, 1), day(2026, 10, 31), day(2026, 10, 8), day(2026, 10, 8), day(2026, 10, 9), true},
		{"plan ended yesterday, still open", day(2026, 10, 1), day(2026, 10, 8), day(2026, 10, 8), day(2026, 10, 8), day(2026, 10, 8), true},
		{"plan ended yesterday, cutoff passed", day(2026, 10, 1), day(2026, 10, 8), day(2026, 10, 9), time.Time{}, time.Time{}, false},
		{"plan starts tomorrow", day(2026, 10, 10), day(2026, 10, 31), day(2026, 10, 8), time.Time{}, time.Time{}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			early, late, ok := reportableRange(c.start, c.end, today, c.earliest)
			if ok != c.wantOK {
				t.Fatalf("ok = %v, want %v", ok, c.wantOK)
			}
			if !ok {
				return
			}
			if !early.Equal(c.wantEarly) || !late.Equal(c.wantLat) {
				t.Fatalf("range = %s..%s, want %s..%s", early.Format("2006-01-02"), late.Format("2006-01-02"),
					c.wantEarly.Format("2006-01-02"), c.wantLat.Format("2006-01-02"))
			}
		})
	}
}
