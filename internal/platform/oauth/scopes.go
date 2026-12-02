package oauth

// AllScopes is every scope the authorization server knows: a read and a
// write scope per app that AI access exposes. Every scope is advertised as
// scopes_supported, even before its app has tools, so nobody has to
// reconnect when that app's tools ship (spec
// 2026-11-24-ai-access-mcp-design.md, "Scopes"). The journal:* scopes were
// added later than the first eight, so a grant made before then must
// reconnect to get them. A client is never given a scope outside this list.
var AllScopes = []string{
	"books:read", "books:write",
	"notes:read", "notes:write",
	"reader:read", "reader:write",
	"later:read", "later:write",
	"journal:read", "journal:write",
}

// ReadScopes are the five read-only scopes, which the consent screen ticks by
// default (spec: "Only allow what you need").
var ReadScopes = []string{"books:read", "notes:read", "reader:read", "later:read", "journal:read"}

// ScopeGroup is one row of the consent screen: an app with its read and
// write scope labels. The scopes are App's lowercase name plus ":read" and
// ":write".
type ScopeGroup struct {
	App, ReadLabel, WriteLabel string
}

// ScopeGroups is the consent screen's copy, worded as the spec's mock-up
// has it, in the order the rows appear.
var ScopeGroups = []ScopeGroup{
	{App: "Books", ReadLabel: "Read your books", WriteLabel: "Update books"},
	{App: "Notes", ReadLabel: "Read your notes", WriteLabel: "Add notes"},
	{App: "Reader", ReadLabel: "Read articles", WriteLabel: "Mark read / star"},
	{App: "Later", ReadLabel: "Read saved pages", WriteLabel: "Save / archive"},
	{App: "Journal", ReadLabel: "Read your journal", WriteLabel: "Add entries"},
}
