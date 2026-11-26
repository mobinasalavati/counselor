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

func TestToGregorian(t *testing.T) {
	cases := []struct {
		jy, jm, jd int
		want       time.Time
	}{
		{1405, 9, 2, date(2026, 11, 23)},
		{1404, 1, 1, date(2025, 3, 21)},
		{1403, 12, 30, date(2025, 3, 20)},
		{1405, 7, 1, date(2026, 9, 23)},
	}
	for _, c := range cases {
		if got := ToGregorian(c.jy, c.jm, c.jd); !got.Equal(c.want) || got.Location() != time.UTC {
			t.Errorf("ToGregorian(%d, %d, %d) = %s, want %s (UTC)", c.jy, c.jm, c.jd, got, c.want.Format("2006-01-02"))
		}
	}
}

func TestToGregorian_RoundTripsEveryDayOf1403To1406(t *testing.T) {
	first, end := ToGregorian(1403, 1, 1), ToGregorian(1407, 1, 1)
	if want := date(2024, 3, 20); !first.Equal(want) {
		t.Fatalf("ToGregorian(1403, 1, 1) = %s, want 2024-03-20", first)
	}
	perYear := map[int]int{}
	py, pm, pd := 1402, 12, 29
	for g := first; g.Before(end); g = g.AddDate(0, 0, 1) {
		y, m, d := FromGregorian(g)
		if back := ToGregorian(y, m, d); !back.Equal(g) {
			t.Fatalf("ToGregorian(FromGregorian(%s)) = %s", g.Format("2006-01-02"), back.Format("2006-01-02"))
		}
		// Consecutive Gregorian days are consecutive Jalali days.
		next := d == pd+1 && m == pm && y == py
		newMonth := d == 1 && ((m == pm+1 && y == py) || (m == 1 && pm == 12 && y == py+1))
		if !next && !newMonth {
			t.Fatalf("%s is %d/%d/%d after %d/%d/%d", g.Format("2006-01-02"), y, m, d, py, pm, pd)
		}
		if ry, rm, rd := FromGregorian(ToGregorian(y, m, d)); ry != y || rm != m || rd != d {
			t.Fatalf("round trip of %d/%d/%d gave %d/%d/%d", y, m, d, ry, rm, rd)
		}
		perYear[y]++
		py, pm, pd = y, m, d
	}
	want := map[int]int{1403: 366, 1404: 365, 1405: 365, 1406: 365}
	for y, n := range want {
		if perYear[y] != n {
			t.Errorf("year %d has %d days, want %d", y, perYear[y], n)
		}
	}
}

func TestMonthBounds(t *testing.T) {
	cases := []struct {
		name        string
		in          time.Time
		first, last time.Time
		days        int
	}{
		{"azar 1405", date(2026, 11, 23), date(2026, 11, 22), date(2026, 12, 21), 30},
		{"esfand of the leap year 1403", date(2025, 3, 1), date(2025, 2, 19), date(2025, 3, 20), 30},
		{"farvardin 1405", date(2026, 4, 10), date(2026, 3, 21), date(2026, 4, 20), 31},
		{"esfand of the common year 1404", date(2026, 3, 1), date(2026, 2, 20), date(2026, 3, 20), 29},
		{"first day of a month is its own first", date(2026, 11, 22), date(2026, 11, 22), date(2026, 12, 21), 30},
		{"last day of a month", date(2026, 12, 21), date(2026, 11, 22), date(2026, 12, 21), 30},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			first, last := MonthBounds(c.in)
			if !first.Equal(c.first) || !last.Equal(c.last) {
				t.Fatalf("MonthBounds(%s) = %s..%s, want %s..%s", c.in.Format("2006-01-02"),
					first.Format("2006-01-02"), last.Format("2006-01-02"), c.first.Format("2006-01-02"), c.last.Format("2006-01-02"))
			}
			if n := int(last.Sub(first).Hours()/24) + 1; n != c.days {
				t.Errorf("month has %d days, want %d", n, c.days)
			}
		})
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
