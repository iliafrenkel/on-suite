package journal

import (
	"strings"
	"unicode"
)

// MaxTagRunes bounds one tag name; longer names are cut, not refused.
const MaxTagRunes = 40

// MaxTags bounds how many tags one entry keeps; the rest are dropped.
const MaxTags = 20

// ParseTags turns a comma-separated tags field into clean names, in the
// order typed: control characters become spaces, whitespace collapses,
// leading '#' go, names are lowercased and cut to MaxTagRunes, blanks and
// repeats are skipped, and at most MaxTags are kept. It mirrors ON Books'
// own ParseTags — apps never import each other, so this is an independent
// copy (PATTERNS.md "Cross-app mirroring").
func ParseTags(raw string) []string {
	var out []string
	seen := make(map[string]bool)
	for _, part := range strings.Split(raw, ",") {
		part = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return ' '
			}
			return r
		}, part)
		name := strings.ToLower(strings.Join(strings.Fields(part), " "))
		name = strings.TrimSpace(strings.TrimLeft(name, "#"))
		if r := []rune(name); len(r) > MaxTagRunes {
			name = strings.TrimSpace(string(r[:MaxTagRunes]))
		}
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
		if len(out) == MaxTags {
			break
		}
	}
	return out
}
