package postgres

import "testing"

func TestContainsPattern(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain text", "abc", "%abc%"},
		{"empty", "", "%%"},
		{"percent is literal", "100%", `%100\%%`},
		{"underscore is literal", "a_b", `%a\_b%`},
		{"backslash is literal", `a\b`, `%a\\b%`},
		{"all three together", `\%_`, `%\\\%\_%`},
		{"thai is untouched", "ไร้สาย", "%ไร้สาย%"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := containsPattern(tc.in); got != tc.want {
				t.Errorf("containsPattern(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
