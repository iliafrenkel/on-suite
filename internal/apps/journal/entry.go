package journal

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxTitleRunes = 200
	maxBodyRunes  = 100000
	shortRunes    = 400
)

// EntryInput is an entry as typed in a form: raw strings. Date is
// YYYY-MM-DD, Time is HH:MM and Tags is comma-separated.
type EntryInput struct{ Title, Body, Date, Time, Tags string }

// FieldErrors maps a form field name (title, body, date, time) to the
// message shown next to it.
type FieldErrors map[string]string

// ValidationError is ErrInvalid with a message per form field, so a
// handler can re-render the form with each message next to its field.
// It mirrors ON Focus's own ValidationError.
type ValidationError struct{ Fields FieldErrors }

func (e *ValidationError) Error() string { return "journal: invalid entry" }

func (e *ValidationError) Unwrap() error { return ErrInvalid }

// EntryFields is a validated entry: what the store writes.
type EntryFields struct {
	Title, Body string
	At          time.Time // UTC
	Date        string    // the local day of At, YYYY-MM-DD
	Tags        []string
	Words       int
}

// Normalize trims the title and body and turns \r\n into \n. The body
// keeps its inner newlines.
func (in EntryInput) Normalize() EntryInput {
	in.Title = strings.TrimSpace(in.Title)
	in.Body = strings.TrimSpace(strings.ReplaceAll(in.Body, "\r\n", "\n"))
	return in
}

// Parse normalizes and validates the input, reading Date and Time in loc.
// Empty Date or Time is an error here; handlers fill in the defaults. A
// *ValidationError lists every bad field at once.
func (in EntryInput) Parse(loc *time.Location) (EntryFields, error) {
	in = in.Normalize()
	errs := FieldErrors{}
	if n := utf8.RuneCountInString(in.Title); n > maxTitleRunes {
		errs["title"] = fmt.Sprintf("Keep the title to %d characters or fewer.", maxTitleRunes)
	}
	switch n := utf8.RuneCountInString(in.Body); {
	case n == 0:
		errs["body"] = "Write something first."
	case n > maxBodyRunes:
		errs["body"] = fmt.Sprintf("Keep the entry to %d characters or fewer.", maxBodyRunes)
	}
	if _, err := time.ParseInLocation("2006-01-02", in.Date, loc); err != nil {
		errs["date"] = "Pick a valid date."
	}
	if _, err := time.ParseInLocation("15:04", in.Time, loc); err != nil {
		errs["time"] = "Pick a valid time."
	}
	if len(errs) > 0 {
		return EntryFields{}, &ValidationError{Fields: errs}
	}
	// Both parts parsed, so this cannot fail.
	local, _ := time.ParseInLocation("2006-01-02 15:04", in.Date+" "+in.Time, loc)
	at := local.UTC()
	return EntryFields{
		Title: in.Title,
		Body:  in.Body,
		At:    at,
		Date:  entryDate(at, loc),
		Tags:  ParseTags(in.Tags),
		Words: wordCount(in.Body),
	}, nil
}

// entryDate is the day at falls on in loc, as YYYY-MM-DD.
func entryDate(at time.Time, loc *time.Location) string {
	return at.In(loc).Format("2006-01-02")
}

// wordCount counts whitespace-separated words, Markdown markers included:
// cheap, and good enough for the footer.
func wordCount(body string) int { return len(strings.Fields(body)) }

// isShort reports whether an entry shows in full on the timeline: no title
// and a body of at most 400 runes.
//
//lint:ignore U1000 first called by the timeline view (J1, Task 7)
func isShort(title, body string) bool {
	return title == "" && utf8.RuneCountInString(body) <= shortRunes
}
