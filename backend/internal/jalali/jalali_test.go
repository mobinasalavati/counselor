package jalali

import (
	"math"
	"testing"
	"time"
)

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func TestFromGregorian(t *testing.T) {
	cases := []struct {
		name       string
		in         time.Time
		wy, wm, wd int
	}{
		{"nowruz 1405", date(2026, 3, 21), 1405, 1, 1},
		{"last day of 1404", date(2026, 3, 20), 1404, 12, 29},
		{"a date in the plan range", date(2026, 10, 8), 1405, 7, 16},
		{"last day of the leap year 1403", date(2025, 3, 20), 1403, 12, 30},
		{"nowruz 1404", date(2025, 3, 21), 1404, 1, 1},
		{"last day of the first half", date(2026, 9, 22), 1405, 6, 31},
		{"first day of the second half", date(2026, 9, 23), 1405, 7, 1},
		{"nowruz 1400", date(2021, 3, 21), 1400, 1, 1},
		{"1979 revolution day", date(1979, 2, 11), 1357, 11, 22},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			y, m, d := FromGregorian(c.in)
			if y != c.wy || m != c.wm || d != c.wd {
				t.Errorf("FromGregorian(%s) = %d/%d/%d, want %d/%d/%d", c.in.Format("2006-01-02"), y, m, d, c.wy, c.wm, c.wd)
			}
		})
	}
}

func TestFormatDate(t *testing.T) {
	if got, want := FormatDate(date(2026, 10, 8)), "۱۴۰۵/۰۷/۱۶"; got != want {
		t.Errorf("FormatDate = %q, want %q", got, want)
	}
	if got, want := FormatDate(date(2025, 3, 20)), "۱۴۰۳/۱۲/۳۰"; got != want {
		t.Errorf("FormatDate = %q, want %q", got, want)
	}
}

func TestPersianDigits(t *testing.T) {
	if got, want := PersianDigits("Ab 0123456789 /x"), "Ab ۰۱۲۳۴۵۶۷۸۹ /x"; got != want {
		t.Errorf("PersianDigits = %q, want %q", got, want)
	}
}

func TestFormatNumber(t *testing.T) {
	cases := []struct {
		in   float64
		want string
	}{
		{150, "۱۵۰"},
		{12.5, "۱۲٫۵"},
		{0, "۰"},
		{1234567, "۱۲۳۴۵۶۷"}, // no thousands separator
		{2.345, "۲٫۳۵"},      // at most 2 decimals
		{2.001, "۲"},         // trailing zeros are dropped
		{0.1, "۰٫۱"},
		{math.NaN(), "۰"},
		{math.Inf(1), "۰"},
	}
	for _, c := range cases {
		if got := FormatNumber(c.in); got != c.want {
			t.Errorf("FormatNumber(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}
