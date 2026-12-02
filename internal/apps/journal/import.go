package journal

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Import messages, shown to the user as they are.
const (
	importNotArchive = "That file isn't a Journal archive."
	importNewer      = "This archive was made by a newer version of ON Journal."
)

// ImportError is an archive the journal refuses as a whole; Message is shown
// to the user.
type ImportError struct{ Message string }

func (e *ImportError) Error() string { return "journal: import: " + e.Message }

// Unwrap makes an ImportError an ErrInvalid.
func (e *ImportError) Unwrap() error { return ErrInvalid }

func importErr(msg string) error { return &ImportError{Message: msg} }

// importPhoto is one photo of an imported entry, checked and with a fresh
// thumbnail.
type importPhoto struct {
	Photo   ProcessedPhoto
	Caption string
}

// importEntry is one archive entry, validated: Fields as the form would
// save them (Photos left empty) and its photos in order.
type importEntry struct {
	Fields EntryFields
	Photos []importPhoto
}

// ArchiveImport is a whole archive, validated and ready to write.
type ArchiveImport struct {
	Entries   []importEntry
	Templates []TemplateFields
}

// ImportResult counts what an import created and what it skipped as
// already there, entries and templates together.
type ImportResult struct{ Entries, Templates, Skipped int }

// entryFieldOrder is the order of the entry form's fields: when several are
// wrong, the first in this order is the one reported.
var entryFieldOrder = []string{"title", "body", "mood", "date", "time", "place", "coords", "tags", "photos"}

// templateFieldOrder is entryFieldOrder for templates.
var templateFieldOrder = []string{"name", "body", "tags"}

// firstFieldMessage is the message of the first bad field in order, or
// err's own text if it isn't a *ValidationError.
func firstFieldMessage(err error, order []string) string {
	_, msg := firstField(err, order)
	return msg
}

// firstField is the first bad field in order and its message; the field is
// "" when err isn't a *ValidationError.
func firstField(err error, order []string) (field, msg string) {
	var ve *ValidationError
	if !errors.As(err, &ve) {
		return "", err.Error()
	}
	for _, f := range order {
		if msg, ok := ve.Fields[f]; ok {
			return f, msg
		}
	}
	for f, msg := range ve.Fields { // a field not in order; never expected
		return f, msg
	}
	return "", err.Error()
}

// validateEntry checks one archive entry as the composer would check it,
// returning the user-facing reason when it fails. entry_at is kept to the
// second; the day and word count are worked out again here.
func validateEntry(e ExportEntry) (EntryFields, string) {
	if e.EntryAt.IsZero() {
		return EntryFields{}, "Pick a valid date."
	}
	local := e.EntryAt.In(time.Local)
	in := EntryInput{
		Title: e.Title, Body: e.Body, Mood: e.Mood,
		Date: local.Format("2006-01-02"), Time: local.Format("15:04"),
		Place: e.Location,
		Tags:  strings.Join(e.Tags, ","),
	}
	if e.Latitude != nil {
		in.Lat = strconv.FormatFloat(*e.Latitude, 'f', -1, 64)
	}
	if e.Longitude != nil {
		in.Lng = strconv.FormatFloat(*e.Longitude, 'f', -1, 64)
	}
	for _, p := range e.Photos {
		in.Photos = append(in.Photos, PhotoInput{Caption: p.Caption})
	}
	f, err := in.Parse(time.Local)
	if err != nil {
		return EntryFields{}, firstFieldMessage(err, entryFieldOrder)
	}
	f.At = e.EntryAt.UTC()
	f.Date = entryDate(f.At, time.Local)
	f.Photos = nil
	return f, ""
}

// validateTemplate checks one archive template as the template form would.
func validateTemplate(t ExportTemplate) (TemplateFields, string) {
	f, err := TemplateInput{Name: t.Name, Body: t.Body, Tags: strings.Join(t.Tags, ",")}.Parse()
	if err != nil {
		return TemplateFields{}, firstFieldMessage(err, templateFieldOrder)
	}
	return f, ""
}

// ImportArchive writes a validated archive for userID in one transaction.
// An entry whose entry_at, title and body match one of userID's live
// entries is skipped with its photos; a template whose name and body match
// one of theirs is skipped. Everything else is created new.
func (st *Store) ImportArchive(ctx context.Context, userID int64, in ArchiveImport) (ImportResult, error) {
	var res ImportResult
	err := st.Do(ctx, func(o *Ops) error {
		res = ImportResult{}
		for _, e := range in.Entries {
			dup, err := o.exists(ctx, `SELECT 1 FROM journal_entries
				WHERE user_id = ? AND deleted_at IS NULL AND entry_at = ? AND title = ? AND body = ?`,
				userID, formatTime(e.Fields.At), e.Fields.Title, e.Fields.Body)
			if err != nil {
				return err
			}
			if dup {
				res.Skipped++
				continue
			}
			f := e.Fields
			f.Photos = make([]PhotoInput, 0, len(e.Photos))
			for _, p := range e.Photos {
				ph, err := o.AddPhoto(ctx, userID, 0, p.Photo)
				if err != nil {
					return err
				}
				f.Photos = append(f.Photos, PhotoInput{ID: ph.ID, Caption: p.Caption})
			}
			if _, err := o.Create(ctx, userID, f); err != nil {
				return err
			}
			res.Entries++
		}
		for _, t := range in.Templates {
			dup, err := o.exists(ctx, `SELECT 1 FROM journal_templates WHERE user_id = ? AND name = ? AND body = ?`,
				userID, t.Name, t.Body)
			if err != nil {
				return err
			}
			if dup {
				res.Skipped++
				continue
			}
			if _, err := o.CreateTemplate(ctx, userID, t); err != nil {
				return err
			}
			res.Templates++
		}
		return nil
	})
	if err != nil {
		return ImportResult{}, err
	}
	return res, nil
}

// exists reports whether query, a SELECT 1, finds a row.
func (o *Ops) exists(ctx context.Context, query string, args ...any) (bool, error) {
	var one int
	err := o.tx.QueryRowContext(ctx, query, args...).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("journal: import duplicate check: %w", err)
	}
	return true, nil
}
