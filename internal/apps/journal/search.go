package journal

import "strings"

// ftsQuery turns free text into an FTS5 MATCH expression that can never be
// a syntax error.
//
// Mirrors ON Books' ftsQuery (internal/apps/books/search.go), itself a
// copy of ON Later's, ON Reader's and ON Notes' — copied rather than shared
// because apps never import each other; see "Cross-app mirroring" in
// PATTERNS.md.
//
// Each word becomes its own quoted phrase, doubling any embedded quote, so
// anything a person types — an operator like AND, a bare quote, a
// parenthesis — lands inside the quotes as inert phrase text instead of
// breaking the query. The trailing * is FTS5's prefix operator, which is
// what makes the filter match while a word is still being typed.
func ftsQuery(q string) string {
	words := strings.Fields(q)
	quoted := make([]string, len(words))
	for i, w := range words {
		quoted[i] = `"` + strings.ReplaceAll(w, `"`, `""`) + `"*`
	}
	return strings.Join(quoted, " ")
}

// searchJoin attaches the index to a list query. journal_search is named,
// never aliased: the driver resolves MATCH against the real name.
const searchJoin = `JOIN journal_search ON journal_search.rowid = e.id`
