package domain

import (
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"
)

// CleanText trims s and returns a field code ("" when valid). Length is counted in runes. NUL bytes
// and invalid UTF-8 are refused because PostgreSQL would reject them with an error that would
// otherwise surface as a 500.
func CleanText(s string, maxRunes int, required bool) (string, string) {
	s = strings.TrimSpace(s)
	switch {
	case !utf8.ValidString(s) || strings.ContainsRune(s, 0):
		return s, "invalid"
	case s == "":
		if required {
			return s, "required"
		}
		return s, ""
	case utf8.RuneCountInString(s) > maxRunes:
		return s, "too_long"
	}
	return s, ""
}

// CleanOptional is CleanText for nullable columns: nil or blank input becomes SQL NULL.
func CleanOptional(s *string, maxRunes int) (pgtype.Text, string) {
	if s == nil {
		return pgtype.Text{}, ""
	}
	v, code := CleanText(*s, maxRunes, false)
	if code != "" || v == "" {
		return pgtype.Text{}, code
	}
	return pgtype.Text{String: v, Valid: true}, ""
}

// TextPtr maps a nullable text column to a JSON-friendly pointer.
func TextPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	s := t.String
	return &s
}
