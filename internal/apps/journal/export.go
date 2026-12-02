package journal

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"time"
)

// exportVersion is the archive format version; it bumps when the payload's
// meaning changes, so an import can refuse a newer file.
const exportVersion = 1

// ExportPhoto is one photo of an exported entry. File is the photo's path
// inside the archive ZIP; the bytes themselves are not part of the JSON.
type ExportPhoto struct {
	ID       int64  `json:"id"`
	File     string `json:"file"`
	Caption  string `json:"caption"`
	Position int    `json:"position"`
}

// ExportEntry is one live entry in the backup, declared apart from the
// store's types so the format changes only when this file does.
type ExportEntry struct {
	ID        int64         `json:"id"`
	Title     string        `json:"title"`
	Body      string        `json:"body"`
	Mood      string        `json:"mood"`
	EntryAt   time.Time     `json:"entry_at"`
	EntryDate string        `json:"entry_date"`
	Location  string        `json:"location_name"`
	Latitude  *float64      `json:"latitude,omitempty"`
	Longitude *float64      `json:"longitude,omitempty"`
	Tags      []string      `json:"tags"`
	Photos    []ExportPhoto `json:"photos"`
	CreatedAt time.Time     `json:"created_at"`
	UpdatedAt time.Time     `json:"updated_at"`
}

// ExportTemplate is one of the user's own templates (not the built-in
// starters).
type ExportTemplate struct {
	Name string   `json:"name"`
	Body string   `json:"body"`
	Tags []string `json:"tags"`
}

// ExportPayload is everything `onsuite export` and the archive ZIP carry
// for one user.
type ExportPayload struct {
	Version    int              `json:"version"`
	ExportedAt time.Time        `json:"exported_at"`
	Entries    []ExportEntry    `json:"entries"`   // oldest first
	Templates  []ExportTemplate `json:"templates"` // by name
}

// Export reads userID's live entries, oldest entry_at first, with their tags
// and photos, plus their templates by name. It runs one query per table so
// the cost does not grow with the number of entries.
func (st *Store) Export(ctx context.Context, userID int64) (ExportPayload, error) {
	out := ExportPayload{
		Version:    exportVersion,
		ExportedAt: st.now(),
		Entries:    []ExportEntry{},
		Templates:  []ExportTemplate{},
	}
	byID := map[int64]*ExportEntry{}

	rows, err := st.db.QueryContext(ctx,
		`SELECT id, title, body, mood, entry_at, entry_date, location_name, latitude, longitude, created_at, updated_at
		   FROM journal_entries WHERE user_id = ? AND deleted_at IS NULL ORDER BY entry_at, id`, userID)
	if err != nil {
		return ExportPayload{}, fmt.Errorf("journal: export entries: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			e                ExportEntry
			at, created, upd string
			lat, lng         sql.NullFloat64
		)
		if err := rows.Scan(&e.ID, &e.Title, &e.Body, &e.Mood, &at, &e.EntryDate, &e.Location, &lat, &lng, &created, &upd); err != nil {
			return ExportPayload{}, fmt.Errorf("journal: export entries: %w", err)
		}
		if e.EntryAt, err = parseTime(at); err != nil {
			return ExportPayload{}, fmt.Errorf("journal: entry %d entry_at: %w", e.ID, err)
		}
		if e.CreatedAt, err = parseTime(created); err != nil {
			return ExportPayload{}, fmt.Errorf("journal: entry %d created_at: %w", e.ID, err)
		}
		if e.UpdatedAt, err = parseTime(upd); err != nil {
			return ExportPayload{}, fmt.Errorf("journal: entry %d updated_at: %w", e.ID, err)
		}
		if lat.Valid && lng.Valid {
			e.Latitude, e.Longitude = &lat.Float64, &lng.Float64
		}
		e.Tags, e.Photos = []string{}, []ExportPhoto{}
		out.Entries = append(out.Entries, e)
	}
	if err := rows.Err(); err != nil {
		return ExportPayload{}, fmt.Errorf("journal: export entries: %w", err)
	}
	_ = rows.Close()
	// Index after the slice stops growing, so the pointers stay valid.
	for i := range out.Entries {
		byID[out.Entries[i].ID] = &out.Entries[i]
	}

	trows, err := st.db.QueryContext(ctx,
		`SELECT et.entry_id, t.name FROM journal_entry_tags et
		   JOIN journal_tags t ON t.id = et.tag_id
		   JOIN journal_entries e ON e.id = et.entry_id
		  WHERE e.user_id = ? AND e.deleted_at IS NULL ORDER BY et.entry_id, t.name`, userID)
	if err != nil {
		return ExportPayload{}, fmt.Errorf("journal: export tags: %w", err)
	}
	defer func() { _ = trows.Close() }()
	for trows.Next() {
		var id int64
		var name string
		if err := trows.Scan(&id, &name); err != nil {
			return ExportPayload{}, fmt.Errorf("journal: export tags: %w", err)
		}
		if e := byID[id]; e != nil {
			e.Tags = append(e.Tags, name)
		}
	}
	if err := trows.Err(); err != nil {
		return ExportPayload{}, fmt.Errorf("journal: export tags: %w", err)
	}
	_ = trows.Close()

	prows, err := st.db.QueryContext(ctx,
		`SELECT p.id, p.entry_id, p.caption, p.position FROM journal_photos p
		   JOIN journal_entries e ON e.id = p.entry_id
		  WHERE e.user_id = ? AND e.deleted_at IS NULL ORDER BY p.entry_id, p.position, p.id`, userID)
	if err != nil {
		return ExportPayload{}, fmt.Errorf("journal: export photos: %w", err)
	}
	defer func() { _ = prows.Close() }()
	for prows.Next() {
		var (
			p       ExportPhoto
			entryID int64
		)
		if err := prows.Scan(&p.ID, &entryID, &p.Caption, &p.Position); err != nil {
			return ExportPayload{}, fmt.Errorf("journal: export photos: %w", err)
		}
		p.File = "photos/" + strconv.FormatInt(p.ID, 10) + ".jpg"
		if e := byID[entryID]; e != nil {
			e.Photos = append(e.Photos, p)
		}
	}
	if err := prows.Err(); err != nil {
		return ExportPayload{}, fmt.Errorf("journal: export photos: %w", err)
	}
	_ = prows.Close()

	tpls, err := st.ListTemplates(ctx, userID)
	if err != nil {
		return ExportPayload{}, err
	}
	for _, t := range tpls {
		tags := t.Tags
		if tags == nil {
			tags = []string{}
		}
		out.Templates = append(out.Templates, ExportTemplate{Name: t.Name, Body: t.Body, Tags: tags})
	}
	return out, nil
}

// Export implements app.Exporter, joining ON Journal to onsuite export's
// whole-account JSON backup.
func (a *App) Export(ctx context.Context, handle *sql.DB, userID int64) (any, error) {
	return NewStore(handle).Export(ctx, userID)
}
