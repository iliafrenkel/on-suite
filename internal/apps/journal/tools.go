package journal

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/iliafrenkel/on-suite/internal/platform/app"
	"github.com/iliafrenkel/on-suite/internal/platform/markdown"
)

var _ app.ToolProvider = (*App)(nil)

const (
	defaultToolLimit = 20
	maxToolLimit     = 50
	// toolExcerptRunes is how much of an entry the list, search and
	// on-this-day tools show: enough to recognise it, then journal_get.
	toolExcerptRunes = 200
)

// Tools returns ON Journal's MCP tools (spec 2026-12-01-on-journal-design.md
// §7, J5): five read-only ones and journal_create. Every call is scoped to
// the token's user, never to an argument, and trashed entries are invisible
// to all of them. There is deliberately no edit or delete tool.
func (a *App) Tools(deps app.Deps) []app.Tool {
	return []app.Tool{
		{
			Name:  "journal_list",
			Title: "List journal entries",
			Description: "List the user's journal entries, newest first, each with a short excerpt. Narrow by from_date and to_date " +
				"(YYYY-MM-DD, inclusive), tag or mood (great, good, steady, low or rough). Use journal_get for an entry's full text. " +
				"The result says whether there are more entries; narrow with from_date and to_date to reach older ones.",
			Scope: "journal:read", ReadOnly: true,
			Input: listToolArgs{},
			Call:  a.listTool,
		},
		{
			Name:  "journal_get",
			Title: "Get a journal entry",
			Description: "Get one journal entry by the id journal_list or journal_search returned: its full text, mood, tags, place " +
				"and photo captions. Use it to read what the user actually wrote.",
			Scope: "journal:read", ReadOnly: true,
			Input: getToolArgs{},
			Call:  a.getTool,
		},
		{
			Name:  "journal_search",
			Title: "Search the journal",
			Description: "Search the user's journal for words in titles, entries and places. Returns matching entries newest first, " +
				"each with a snippet. Optionally narrow by tag.",
			Scope: "journal:read", ReadOnly: true,
			Input: searchToolArgs{},
			Call:  a.searchTool,
		},
		{
			Name:  "journal_on_this_day",
			Title: "On this day",
			Description: "The user's entries from earlier years on a day (default: today), newest year first. " +
				"Use it to look back at what the user was doing a year ago.",
			Scope: "journal:read", ReadOnly: true,
			Input: onThisDayToolArgs{},
			Call:  a.onThisDayTool,
		},
		{
			Name:  "journal_stats",
			Title: "Journal stats",
			Description: "How much the user writes: the current and longest streak of days written, days written this month and " +
				"this year, total entries and words, and how many entries had each mood over the last 30 days. " +
				"The result's today is the day those counts are based on.",
			Scope: "journal:read", ReadOnly: true,
			Input: statsToolArgs{},
			Call:  a.statsTool,
		},
		{
			Name:  "journal_create",
			Title: "Add a journal entry",
			Description: "Add a new entry to the user's journal. Give the body in the user's own words; title, mood (great, good, " +
				"steady, low or rough), tags and location_name are optional. Without entry_date the entry is stamped now; a " +
				"past entry_date (YYYY-MM-DD) puts it at midday that day. Future dates are refused. Entries can't be edited or deleted this way.",
			Scope: "journal:write", ReadOnly: false, Idempotent: false,
			Input: createToolArgs{},
			Call:  a.createTool,
		},
	}
}

// Optional arguments carry omitempty so the generated schema does not list
// them as required; only journal_get's id and journal_search's query are.
type listToolArgs struct {
	FromDate string `json:"from_date,omitempty" jsonschema:"only entries on or after this day, YYYY-MM-DD"`
	ToDate   string `json:"to_date,omitempty" jsonschema:"only entries on or before this day, YYYY-MM-DD"`
	Tag      string `json:"tag,omitempty" jsonschema:"only entries with this tag"`
	Mood     string `json:"mood,omitempty" jsonschema:"only entries with this mood: great, good, steady, low or rough"`
	Limit    int    `json:"limit,omitempty" jsonschema:"most entries to return (default 20, at most 50)"`
}

type getToolArgs struct {
	ID int64 `json:"id" jsonschema:"the entry's id, from journal_list or journal_search"`
}

type searchToolArgs struct {
	Query string `json:"query" jsonschema:"words to search for in titles, entries and places"`
	Tag   string `json:"tag,omitempty" jsonschema:"only entries with this tag"`
	Limit int    `json:"limit,omitempty" jsonschema:"most entries to return (default 20, at most 50)"`
}

type onThisDayToolArgs struct {
	Date string `json:"date,omitempty" jsonschema:"the day to look back from, YYYY-MM-DD (default: today)"`
}

type statsToolArgs struct{}

// toolDay checks an optional YYYY-MM-DD argument; "" passes.
func toolDay(name, v string) error {
	if v == "" {
		return nil
	}
	if _, err := time.Parse(dayLayout, v); err != nil {
		return app.ToolError{Msg: name + " must be a date like 2026-12-01."}
	}
	return nil
}

// toolLimit is the requested page size, defaulted and capped.
func toolLimit(n int) int {
	if n <= 0 {
		return defaultToolLimit
	}
	return min(n, maxToolLimit)
}

// toolTag reads a tag argument the way the composer does: lowercased,
// without a leading '#'.
func toolTag(v string) string {
	if names := ParseTags(v); len(names) > 0 {
		return names[0]
	}
	return ""
}

// toolTime is an entry's local time of day, as the timeline shows it.
func toolTime(e Entry) string { return e.At.In(time.Local).Format("15:04") }

func toolErr(err error) error {
	if errors.Is(err, ErrNotFound) {
		return app.ToolError{Msg: "No journal entry with that id."}
	}
	return err
}

func (a *App) listTool(ctx context.Context, userID int64, args json.RawMessage) (string, error) {
	var in listToolArgs
	if err := app.ParseToolArgs(args, &in); err != nil {
		return "", err
	}
	for _, d := range []struct{ name, v string }{{"from_date", in.FromDate}, {"to_date", in.ToDate}} {
		if err := toolDay(d.name, d.v); err != nil {
			return "", err
		}
	}
	if !validMood(in.Mood) {
		return "", app.ToolError{Msg: "mood must be one of great, good, steady, low or rough."}
	}
	entries, more, err := a.store.List(ctx, userID, ListFilter{
		From: in.FromDate, To: in.ToDate, Tag: toolTag(in.Tag), Mood: in.Mood, Limit: toolLimit(in.Limit),
	})
	if err != nil {
		return "", err
	}
	type item struct {
		ID       int64    `json:"id"`
		Date     string   `json:"date"`
		Time     string   `json:"time"`
		Title    string   `json:"title,omitempty"`
		Mood     string   `json:"mood,omitempty"`
		Tags     []string `json:"tags,omitempty"`
		Location string   `json:"location,omitempty"`
		Photos   int      `json:"photos"`
		Excerpt  string   `json:"excerpt"`
	}
	out := struct {
		Entries []item `json:"entries"`
		More    bool   `json:"more"`
	}{Entries: []item{}, More: more}
	for _, e := range entries {
		out.Entries = append(out.Entries, item{
			ID: e.ID, Date: e.Date, Time: toolTime(e), Title: e.Title, Mood: e.Mood, Tags: e.Tags,
			Location: e.Place, Photos: e.PhotoCount, Excerpt: markdown.Excerpt(e.Body, toolExcerptRunes),
		})
	}
	return app.MarshalTool(out)
}

func (a *App) getTool(ctx context.Context, userID int64, args json.RawMessage) (string, error) {
	var in getToolArgs
	if err := app.ParseToolArgs(args, &in); err != nil {
		return "", err
	}
	e, err := a.store.Entry(ctx, userID, in.ID)
	if err != nil {
		return "", toolErr(err)
	}
	var captions []string
	for _, p := range e.Photos {
		if p.Caption != "" {
			captions = append(captions, p.Caption)
		}
	}
	return app.MarshalTool(struct {
		ID            int64    `json:"id"`
		Date          string   `json:"date"`
		Time          string   `json:"time"`
		Title         string   `json:"title,omitempty"`
		Body          string   `json:"body"`
		Mood          string   `json:"mood,omitempty"`
		Tags          []string `json:"tags,omitempty"`
		Location      string   `json:"location,omitempty"`
		Latitude      *float64 `json:"latitude,omitempty"`
		Longitude     *float64 `json:"longitude,omitempty"`
		Words         int      `json:"words"`
		PhotoCaptions []string `json:"photo_captions,omitempty"`
	}{
		ID: e.ID, Date: e.Date, Time: toolTime(e), Title: e.Title, Body: e.Body, Mood: e.Mood, Tags: e.Tags,
		Location: e.Place, Latitude: e.Lat, Longitude: e.Lng, Words: e.Words, PhotoCaptions: captions,
	})
}

func (a *App) searchTool(ctx context.Context, userID int64, args json.RawMessage) (string, error) {
	var in searchToolArgs
	if err := app.ParseToolArgs(args, &in); err != nil {
		return "", err
	}
	q := strings.TrimSpace(in.Query)
	if q == "" {
		return "", app.ToolError{Msg: "query is required."}
	}
	entries, _, err := a.store.List(ctx, userID, ListFilter{Q: q, Tag: toolTag(in.Tag), Limit: toolLimit(in.Limit)})
	if err != nil {
		return "", err
	}
	type item struct {
		ID      int64  `json:"id"`
		Date    string `json:"date"`
		Title   string `json:"title,omitempty"`
		Snippet string `json:"snippet"`
	}
	out := struct {
		Entries []item `json:"entries"`
	}{Entries: []item{}}
	for _, e := range entries {
		out.Entries = append(out.Entries, item{
			ID: e.ID, Date: e.Date, Title: e.Title, Snippet: markdown.Excerpt(e.Body, toolExcerptRunes),
		})
	}
	return app.MarshalTool(out)
}

func (a *App) onThisDayTool(ctx context.Context, userID int64, args json.RawMessage) (string, error) {
	var in onThisDayToolArgs
	if err := app.ParseToolArgs(args, &in); err != nil {
		return "", err
	}
	if err := toolDay("date", in.Date); err != nil {
		return "", err
	}
	date := in.Date
	if date == "" {
		date = a.today()
	}
	entries, err := a.store.OnThisDayAll(ctx, userID, date)
	if err != nil {
		return "", err
	}
	type item struct {
		ID      int64  `json:"id"`
		Date    string `json:"date"`
		Title   string `json:"title,omitempty"`
		Excerpt string `json:"excerpt"`
	}
	out := struct {
		Date    string `json:"date"`
		Entries []item `json:"entries"`
	}{Date: date, Entries: []item{}}
	for _, e := range entries {
		out.Entries = append(out.Entries, item{
			ID: e.ID, Date: e.Date, Title: e.Title, Excerpt: markdown.Excerpt(e.Body, toolExcerptRunes),
		})
	}
	return app.MarshalTool(out)
}

func (a *App) statsTool(ctx context.Context, userID int64, args json.RawMessage) (string, error) {
	var in statsToolArgs
	if err := app.ParseToolArgs(args, &in); err != nil {
		return "", err
	}
	f, err := a.loadStats(ctx, userID)
	if err != nil {
		return "", err
	}
	byMood := make(map[string]int, len(moods))
	for _, m := range moods {
		byMood[m.Value] = f.M30[m.Value]
	}
	return app.MarshalTool(struct {
		Today            string         `json:"today"`
		CurrentStreak    int            `json:"current_streak"`
		LongestStreak    int            `json:"longest_streak"`
		DaysWrittenMonth int            `json:"days_written_this_month"`
		DaysWrittenYear  int            `json:"days_written_this_year"`
		TotalEntries     int            `json:"total_entries"`
		TotalWords       int            `json:"total_words"`
		MoodsLast30Days  map[string]int `json:"moods_last_30_days"`
	}{
		Today: f.Today, CurrentStreak: CurrentStreak(f.Days, f.Today), LongestStreak: LongestStreak(f.Days),
		DaysWrittenMonth: DaysWritten(f.Days, f.MonthStart, f.Today),
		DaysWrittenYear:  DaysWritten(f.Days, f.YearStart, f.Today),
		TotalEntries:     f.Totals.Entries, TotalWords: f.Totals.Words, MoodsLast30Days: byMood,
	})
}
