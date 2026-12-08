package validation

import "unicode/utf8"

// Clip shortens s to at most n bytes without splitting a UTF-8 character,
// so the result is still valid text for PostgreSQL.
func Clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
