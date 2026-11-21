package analytics

import (
	"testing"
	"time"

	"konkoor/internal/domain"
)

func day(t *testing.T, s string) time.Time {
	t.Helper()
	d, ok := domain.ParseDate(s)
	if !ok {
		t.Fatalf("bad date %q", s)
	}
	return d
}

func TestElapsedDays(t *testing.T) {
	start, end := day(t, "2026-10-01"), day(t, "2026-10-14")
	cases := []struct {
		today string
		want  int
	}{{"2026-09-30", 0}, {"2026-10-01", 1}, {"2026-10-14", 14}, {"2026-10-20", 14}}
	for _, c := range cases {
		if got := ElapsedDays(start, end, day(t, c.today)); got != c.want {
			t.Errorf("today %s: elapsed = %d, want %d", c.today, got, c.want)
		}
	}
}

func TestExpectedPct(t *testing.T) {
	if got := ExpectedPct(2, 14); got != 14.29 {
		t.Errorf("ExpectedPct(2,14) = %v, want 14.29", got)
	}
	if got := ExpectedPct(14, 14); got != 100 {
		t.Errorf("ExpectedPct(14,14) = %v, want 100", got)
	}
}

func colorName(c *Color) string {
	if c == nil {
		return "<nil>"
	}
	return string(*c)
}

func TestRunningColor(t *testing.T) {
	cases := []struct {
		name      string
		overall   float64
		elapsed   int
		planDays  int
		adherence float64
		want      Color
	}{
		{"day 2 of 14, overall 10: ratio 0.70", 10, 2, 14, 100, ColorYellow},
		{"day 2 of 14, overall 13: ratio 0.91", 13, 2, 14, 100, ColorGreen},
		{"day 2 of 14, overall 8: ratio 0.56", 8, 2, 14, 100, ColorRed},
		{"ratio exactly 0.90", 45, 5, 10, 100, ColorGreen},
		{"ratio exactly 0.60", 30, 5, 10, 100, ColorYellow},
		{"ratio 0.5990 rounds to 0.60", 29.95, 5, 10, 100, ColorYellow},
		{"ratio 0.5900 is red", 29.5, 5, 10, 100, ColorRed},
		{"ratio 0.89503 rounds up to 0.90", 12.79, 2, 14, 100, ColorGreen},
		{"ratio 0.89433 rounds to 0.89", 12.78, 2, 14, 100, ColorYellow},
		{"ratio 0.59552 rounds up to 0.60", 8.51, 2, 14, 100, ColorYellow},
		{"ratio 0.59482 rounds to 0.59", 8.5, 2, 14, 100, ColorRed},
		{"adherence 49.99 is always red", 100, 5, 10, 49.99, ColorRed},
		{"adherence 50 is not forced red", 100, 5, 10, 50, ColorGreen},
		{"overall above expected", 80, 1, 10, 100, ColorGreen},
	}
	for _, c := range cases {
		got := RunningColor(c.overall, c.elapsed, c.planDays, c.adherence)
		if got == nil || *got != c.want {
			t.Errorf("%s: RunningColor = %s, want %s", c.name, colorName(got), c.want)
		}
	}
	if got := RunningColor(0, 0, 14, 0); got != nil {
		t.Errorf("elapsed 0 = %s, want nil", colorName(got))
	}
}

func TestCompletedColor(t *testing.T) {
	cases := []struct {
		overall float64
		want    Color
	}{{100, ColorGreen}, {85, ColorGreen}, {84.99, ColorYellow}, {60, ColorYellow}, {59.99, ColorRed}, {0, ColorRed}}
	for _, c := range cases {
		if got := CompletedColor(c.overall); got != c.want {
			t.Errorf("CompletedColor(%v) = %s, want %s", c.overall, got, c.want)
		}
	}
}
