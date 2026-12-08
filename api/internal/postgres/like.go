package postgres

import "strings"

// likeEscaper escapes the three characters that have a special meaning inside
// a LIKE / ILIKE pattern when the ESCAPE character is a backslash.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// containsPattern turns user text into an ILIKE pattern meaning "contains this
// text, literally". Without the escaping a user who searches for "%" or "_"
// would get every row (wildcards), while MemoryRepository treats them as
// ordinary characters. This is not an SQL injection issue (the value always
// travels as a bound parameter) but it is a behaviour difference and an easy
// way for a caller to force expensive full scans.
//
// It returns text with \, % and _ escaped, wrapped in % on both sides.
func containsPattern(text string) string {
	return "%" + likeEscaper.Replace(text) + "%"
}
