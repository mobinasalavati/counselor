package studystats_test

import (
	"testing"

	"konkoor/internal/studystats"
)

func TestWeekStart(t *testing.T) {
	cases := []struct{ in, want string }{
		{"2026-11-23", "2026-11-21"}, // Monday
		{"2026-11-21", "2026-11-21"}, // Saturday is its own week start
		{"2026-11-27", "2026-11-21"}, // Friday ends the week
		{"2026-11-22", "2026-11-21"}, // Sunday
		{"2026-11-28", "2026-11-28"}, // next Saturday
	}
	for _, c := range cases {
		if got := studystats.WeekStart(day(c.in)); !got.Equal(day(c.want)) {
			t.Errorf("WeekStart(%s) = %s, want %s", c.in, got.Format("2006-01-02"), c.want)
		}
	}
}

func TestRangeFor(t *testing.T) {
	cases := []struct {
		scale, anchor, from, to string
	}{
		{studystats.ScaleDay, "2026-11-23", "2026-11-23", "2026-11-23"},
		{studystats.ScaleWeek, "2026-11-23", "2026-11-21", "2026-11-27"},
		{studystats.ScaleWeek, "2026-11-27", "2026-11-21", "2026-11-27"},
		{studystats.ScaleMonth, "2026-11-23", "2026-11-22", "2026-12-21"},
	}
	for _, c := range cases {
		from, to, ok := studystats.RangeFor(c.scale, day(c.anchor))
		if !ok || !from.Equal(day(c.from)) || !to.Equal(day(c.to)) {
			t.Errorf("RangeFor(%q, %s) = %s..%s ok=%v, want %s..%s", c.scale, c.anchor,
				from.Format("2006-01-02"), to.Format("2006-01-02"), ok, c.from, c.to)
		}
	}
	for _, bad := range []string{"year", "", "Week"} {
		if _, _, ok := studystats.RangeFor(bad, day("2026-11-23")); ok {
			t.Errorf("RangeFor(%q) ok = true, want false", bad)
		}
	}
}
