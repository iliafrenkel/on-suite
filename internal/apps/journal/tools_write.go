package journal

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/iliafrenkel/on-suite/internal/platform/app"
)

type createToolArgs struct {
	Body         string   `json:"body" jsonschema:"the entry, in the user's own words"`
	Title        string   `json:"title,omitempty" jsonschema:"a short title"`
	Mood         string   `json:"mood,omitempty" jsonschema:"great, good, steady, low or rough"`
	Tags         []string `json:"tags,omitempty" jsonschema:"tags for the entry"`
	LocationName string   `json:"location_name,omitempty" jsonschema:"where the entry was written"`
	EntryDate    string   `json:"entry_date,omitempty" jsonschema:"the day the entry is about, YYYY-MM-DD, today or earlier (default: now)"`
}

// createTool adds an entry for the token's user. The date rules: no
// entry_date is now; an earlier day is midday local that day; today given
// explicitly is now; a later day is refused.
func (a *App) createTool(ctx context.Context, userID int64, args json.RawMessage) (string, error) {
	var in createToolArgs
	if err := app.ParseToolArgs(args, &in); err != nil {
		return "", err
	}
	now := a.store.Now().In(time.Local)
	today := now.Format(dayLayout)
	date, clock := today, now.Format("15:04")
	future := false
	if in.EntryDate != "" {
		date = in.EntryDate
		if d, err := time.Parse(dayLayout, in.EntryDate); err == nil {
			date = d.Format(dayLayout)
			switch {
			case date > today:
				future = true
			case date < today:
				clock = "12:00"
			}
		}
		// An unparseable date stays as typed and fails Parse as the date field.
	}
	f, err := EntryInput{
		Title: in.Title, Body: in.Body, Mood: in.Mood, Place: in.LocationName,
		Date: date, Time: clock, Tags: strings.Join(in.Tags, ", "),
	}.Parse(time.Local)
	if err != nil {
		return "", createToolErr(err, in)
	}
	if future {
		return "", app.ToolError{Msg: "entry_date can't be in the future."}
	}
	e, err := a.store.Create(ctx, userID, f)
	if err != nil {
		return "", err
	}
	return app.MarshalTool(struct {
		ID    int64  `json:"id"`
		Date  string `json:"entry_date"`
		Time  string `json:"time"`
		Title string `json:"title,omitempty"`
		Words int    `json:"words"`
	}{ID: e.ID, Date: e.Date, Time: toolTime(e), Title: e.Title, Words: e.Words})
}

// createToolErr words an entry validation failure for the model: the first
// bad field in form order, with the tool's own wording for the fields the
// composer words differently.
func createToolErr(err error, in createToolArgs) error {
	field, msg := firstField(err, entryFieldOrder)
	switch field {
	case "body":
		if strings.TrimSpace(in.Body) == "" {
			msg = "body is required."
		}
	case "mood":
		msg = "mood must be one of great, good, steady, low or rough."
	case "date", "time":
		msg = "entry_date must be a date like 2026-12-01."
	case "":
		return err
	}
	return app.ToolError{Msg: msg}
}
