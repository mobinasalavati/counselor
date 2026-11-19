package domain

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// NormalizeName canonicalizes a name so that visually identical Persian spellings compare equal:
//   - Arabic yeh (U+064A) and alef maksura (U+0649) become Persian yeh (U+06CC), Arabic kaf (U+0643)
//     becomes Persian kaf (U+06A9);
//   - leading and trailing whitespace and invisible format characters (Unicode Cf: ZWNJ, ZWJ, ZWSP,
//     LRM/RLM, BOM) are removed;
//   - internal whitespace runs collapse to one space.
//
// Nothing else changes: an inner ZWNJ is legal Persian and stays, and case is not folded. Invalid UTF-8
// is returned untouched so that CleanText still reports it as "invalid".
func NormalizeName(s string) string {
	if !utf8.ValidString(s) {
		return s
	}
	s = strings.Map(func(r rune) rune {
		switch r {
		case 0x064A, 0x0649:
			return 0x06CC
		case 0x0643:
			return 0x06A9
		}
		return r
	}, s)
	s = strings.TrimFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) })
	return strings.Join(strings.Fields(s), " ")
}
