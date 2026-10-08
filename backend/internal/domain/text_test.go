package domain_test

import (
	"strings"
	"testing"

	"konkoor/internal/domain"
)

func TestCleanText(t *testing.T) {
	cases := []struct {
		name     string
		in       string
		max      int
		required bool
		want     string
		code     string
	}{
		{"trims", "  سارا  ", 10, true, "سارا", ""},
		{"required blank", "   ", 10, true, "", "required"},
		{"optional blank", "", 10, false, "", ""},
		{"counts runes not bytes", strings.Repeat("ا", 10), 10, true, strings.Repeat("ا", 10), ""},
		{"too long", strings.Repeat("ا", 11), 10, true, strings.Repeat("ا", 11), "too_long"},
		{"nul byte", "a\x00b", 10, true, "a\x00b", "invalid"},
		{"invalid utf8", "a\xffb", 10, true, "a\xffb", "invalid"},
	}
	for _, c := range cases {
		got, code := domain.CleanText(c.in, c.max, c.required)
		if got != c.want || code != c.code {
			t.Errorf("%s: got (%q, %q), want (%q, %q)", c.name, got, code, c.want, c.code)
		}
	}
}

func TestCleanOptional_EmptyBecomesNull(t *testing.T) {
	blank, spaces, text := "", "   ", " book "
	if v, code := domain.CleanOptional(nil, 10); v.Valid || code != "" {
		t.Errorf("nil: %+v %q", v, code)
	}
	for _, s := range []*string{&blank, &spaces} {
		if v, code := domain.CleanOptional(s, 10); v.Valid || code != "" {
			t.Errorf("%q: %+v %q", *s, v, code)
		}
	}
	if v, code := domain.CleanOptional(&text, 10); !v.Valid || v.String != "book" || code != "" {
		t.Errorf("text: %+v %q", v, code)
	}
	long := strings.Repeat("x", 11)
	if _, code := domain.CleanOptional(&long, 10); code != "too_long" {
		t.Errorf("long: %q", code)
	}
}
