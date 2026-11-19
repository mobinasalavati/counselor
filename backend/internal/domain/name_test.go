package domain_test

import (
	"testing"

	"konkoor/internal/domain"
)

// Code points are spelled as numbers on purpose: several of these characters are invisible.
const (
	zwnj     = rune(0x200c)
	zwj      = rune(0x200d)
	zwsp     = rune(0x200b)
	lrm      = rune(0x200e)
	rlm      = rune(0x200f)
	bom      = rune(0xfeff)
	arYeh    = rune(0x064a)
	arKaf    = rune(0x0643)
	alefMaks = rune(0x0649)
	faYeh    = rune(0x06cc)
	faKaf    = rune(0x06a9)
)

func s(rs ...rune) string { return string(rs) }

func TestNormalizeName(t *testing.T) {
	// Persian letters used below: fe=0x641 ze=0x632 mim=0x645 vav=0x648 sin=0x633 alef=0x627 he=0x647 khe=0x62e
	physicsAr := s(0x641, arYeh, 0x632, arYeh, arKaf)
	physicsFa := s(0x641, faYeh, 0x632, faYeh, faKaf)
	cases := []struct {
		name, in, want string
	}{
		{"arabic yeh and kaf become persian", physicsAr, physicsFa},
		{"alef maksura becomes persian yeh", s(0x645, 0x648, 0x633, alefMaks), s(0x645, 0x648, 0x633, faYeh)},
		{"persian input is unchanged", physicsFa, physicsFa},
		{"edge ZWNJ, marks and spaces are stripped", s(zwnj, lrm, ' ') + physicsFa + s(' ', rlm, zwnj), physicsFa},
		{"edge ZWJ, BOM and ZWSP are stripped", s(zwj, bom, zwsp) + "Math" + s(zwsp, bom, zwj), "Math"},
		{"inner ZWNJ is kept", s(0x645, faYeh, zwnj, 0x62e, 0x648, 0x627, 0x647, 0x645), s(0x645, faYeh, zwnj, 0x62e, 0x648, 0x627, 0x647, 0x645)},
		{"whitespace runs collapse", "  Applied \t\n  Math  ", "Applied Math"},
		{"only format characters", s(zwnj, zwnj, lrm, bom), ""},
		{"blank", "   ", ""},
		{"case is not folded", "Math", "Math"},
		{"invalid utf8 is left for validation", "a\xffb", "a\xffb"},
	}
	for _, c := range cases {
		if got := domain.NormalizeName(c.in); got != c.want {
			t.Errorf("%s: NormalizeName(%q) = %q, want %q", c.name, c.in, got, c.want)
		}
	}
}

func TestNormalizeName_IsIdempotent(t *testing.T) {
	in := s(' ', zwnj, 0x641, arYeh, 0x632, arYeh, arKaf, ' ', ' ', 0x645, arKaf, rlm, ' ')
	once := domain.NormalizeName(in)
	if twice := domain.NormalizeName(once); twice != once {
		t.Errorf("not idempotent: %q then %q", once, twice)
	}
}
