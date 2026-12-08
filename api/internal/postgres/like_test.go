package postgres

import "testing"

// patternCase is one row of TestContainsPattern.
type patternCase struct {
	name string
	in   string
	want string
}

// TestContainsPattern checks that LIKE wildcards and the escape character
// come out escaped. t is the test; it returns nothing.
func TestContainsPattern(t *testing.T) {
	tests := []patternCase{
		{"plain text", "abc", "%abc%"},
		{"empty", "", "%%"},
		{"percent is literal", "100%", `%100\%%`},
		{"underscore is literal", "a_b", `%a\_b%`},
		{"backslash is literal", `a\b`, `%a\\b%`},
		{"all three together", `\%_`, `%\\\%\_%`},
		{"thai is untouched", "ไร้สาย", "%ไร้สาย%"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) { checkPattern(t, tc) })
	}
}

// checkPattern reports, through t, containsPattern(tc.in) differing from tc.want.
func checkPattern(t *testing.T, tc patternCase) {
	if got := containsPattern(tc.in); got != tc.want {
		t.Errorf("containsPattern(%q) = %q, want %q", tc.in, got, tc.want)
	}
}
