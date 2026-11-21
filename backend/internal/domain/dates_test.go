package domain_test

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"konkoor/internal/domain"
)

func TestParseDate_StrictFormatAndRange(t *testing.T) {
	good := []string{"2026-10-08", "2000-01-01", "2100-12-31", "2028-02-29"}
	for _, s := range good {
		if _, ok := domain.ParseDate(s); !ok {
			t.Errorf("%q should parse", s)
		}
	}
	bad := []string{"", "2026-1-8", "2026-13-01", "2026-02-30", "1999-12-31", "2101-01-01",
		" 2026-10-08", "2026-10-08T00:00:00Z", "08-10-2026", "2026/10/08", "2026-10-08\x00"}
	for _, s := range bad {
		if _, ok := domain.ParseDate(s); ok {
			t.Errorf("%q should be rejected", s)
		}
	}
}

func TestDates_RoundTripAndNull(t *testing.T) {
	d, _ := domain.ParseDate("2026-10-08")
	pg := domain.PgDate(d)
	if !pg.Valid || domain.DateString(pg) != "2026-10-08" {
		t.Fatalf("round trip: %+v", pg)
	}
	if p := domain.DatePtr(pg); p == nil || *p != "2026-10-08" {
		t.Fatalf("DatePtr = %v", p)
	}
	if domain.DatePtr(pgtype.Date{}) != nil {
		t.Fatal("a NULL date must map to nil")
	}
}

func TestDaysInclusive(t *testing.T) {
	a := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	if n := domain.DaysInclusive(a, a); n != 1 {
		t.Errorf("same day = %d", n)
	}
	if n := domain.DaysInclusive(a, a.AddDate(0, 0, 13)); n != 14 {
		t.Errorf("two weeks = %d", n)
	}
}

func TestDaysInclusive_LeapYearAndLongRanges(t *testing.T) {
	a := time.Date(2028, 2, 28, 0, 0, 0, 0, time.UTC)
	if n := domain.DaysInclusive(a, time.Date(2028, 3, 1, 0, 0, 0, 0, time.UTC)); n != 3 {
		t.Errorf("2028-02-28..2028-03-01 = %d, want 3", n)
	}
	s := time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC)
	if n := domain.DaysInclusive(s, s.AddDate(0, 0, 365)); n != 366 {
		t.Errorf("366-day range = %d", n)
	}
}

func TestDateString_InvalidOrInfiniteIsEmpty(t *testing.T) {
	if s := domain.DateString(pgtype.Date{}); s != "" {
		t.Errorf("NULL date = %q, want empty", s)
	}
	if s := domain.DateString(pgtype.Date{Valid: true, InfinityModifier: pgtype.Infinity}); s != "" {
		t.Errorf("infinity = %q, want empty", s)
	}
}

func TestTodayIn(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ now, want string }{
		{"2026-10-08T20:30:00Z", "2026-10-09"},
		{"2026-10-08T20:29:59Z", "2026-10-08"},
	}
	for _, c := range cases {
		now, err := time.Parse(time.RFC3339, c.now)
		if err != nil {
			t.Fatal(err)
		}
		got := domain.TodayIn(now, loc)
		want, _ := domain.ParseDate(c.want)
		if !got.Equal(want) || got.Location() != time.UTC {
			t.Errorf("TodayIn(%s) = %v, want %v UTC midnight", c.now, got, want)
		}
	}
}
