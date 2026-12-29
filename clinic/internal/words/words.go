// Package words tidies what people type, so that every form does it the same way.
package words

import (
	"strings"
	"unicode"
)

// Split cuts at spaces and at control characters. The engine refuses those.
func Split(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) })
}

// Tidy leaves one space between the words of a short text.
func Tidy(s string) string { return visible(strings.Join(Split(s), " ")) }

// Lines tidies a longer text, and keeps its lines.
func Lines(s string) string { return visible(strings.TrimSpace(plain(s))) }

// visible returns "" for a text that nobody could see. Some characters that count as
// letters or symbols are blank as well.
func visible(s string) string {
	for _, r := range s {
		if unicode.In(r, unicode.L, unicode.N, unicode.P, unicode.S) && !strings.ContainsRune("\u115f\u1160\u2800\u3164\uffa0", r) {
			return s
		}
	}
	return ""
}

// plain removes control characters, which a record can't hold, but keeps the lines.
func plain(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' {
			return -1
		}
		return r
	}, s)
}
