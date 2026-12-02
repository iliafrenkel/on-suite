// Package journal implements ON Journal, a private daily journal. Spec:
// docs/superpowers/specs/2026-12-01-on-journal-design.md.
package journal

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"github.com/iliafrenkel/on-suite/internal/platform/db"
)

// ID is the app id: URL prefix, migration namespace, table prefix.
const ID = "journal"

//go:embed migrations/*.sql
var migrationFiles embed.FS

// Migrations is this app's schema, for the platform and for store tests.
func Migrations() fs.FS {
	sub, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		panic("journal: embedded migrations missing: " + err.Error()) // unreachable
	}
	return sub
}

var (
	// ErrNotFound is a missing row or somebody else's — indistinguishable
	// on purpose, so a handler answers 404 for both.
	ErrNotFound = errors.New("journal: not found")
	// ErrInvalid is a request the store refuses.
	ErrInvalid = errors.New("journal: invalid")
)

// Store is every SQL query ON Journal runs.
type Store struct {
	db  *sql.DB
	now func() time.Time
}

// NewStore returns a store on handle reading the real clock in UTC.
func NewStore(handle *sql.DB) *Store {
	return &Store{db: handle, now: func() time.Time { return time.Now().UTC() }}
}

// SetClock replaces the time source, for tests.
func (st *Store) SetClock(now func() time.Time) { st.now = now }

// Now is the store clock, for handlers that default a date or time: they
// never call time.Now themselves.
func (st *Store) Now() time.Time { return st.now() }

func formatTime(t time.Time) string { return db.FormatTime(t) }

func parseTime(s string) (time.Time, error) { return db.ParseTime(s) }

// Ops is the store's write API bound to a single transaction, as ON Notes'
// is (internal/apps/notes/tree.go): an entry and its tags are saved as one
// write. It holds no *Store, so code inside Do cannot reach st.db while the
// transaction holds the only connection.
type Ops struct {
	tx *sql.Tx
	// now is the store clock, copied at Do time.
	now func() time.Time
}

// Do runs fn inside one transaction, committing if it returns nil and
// rolling back otherwise. fn must reach the database only through the Ops
// it is handed: the platform opens SQLite with one connection, so a Store
// method called inside fn waits for ever.
func (st *Store) Do(ctx context.Context, fn func(*Ops) error) error {
	handle, err := st.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("journal: begin transaction: %w", err)
	}
	defer func() { _ = handle.Rollback() }() // a no-op after a successful Commit

	if err := fn(&Ops{tx: handle, now: st.now}); err != nil {
		return err
	}
	if err := handle.Commit(); err != nil {
		return fmt.Errorf("journal: commit: %w", err)
	}
	return nil
}

// Entry is one journal entry with its tags, place, mood and photos.
type Entry struct {
	ID, UserID  int64
	Title, Body string
	Mood        string
	At          time.Time // UTC
	Date        string    // the local day of At, YYYY-MM-DD
	Words       int
	Tags        []string
	Place       string
	Lat, Lng    *float64
	DeletedAt   *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
	// Photos is filled by Entry (loadEntry), in order.
	Photos []Photo
	// LeadPhoto (0 for none) and PhotoCount are filled by List.
	LeadPhoto  int64
	PhotoCount int
}

// querier is what *sql.DB and *sql.Tx share.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

const entryColumns = `id, user_id, title, body, entry_at, entry_date, word_count, location_name, latitude, longitude, deleted_at, created_at, updated_at, mood`

// scanEntry reads one entryColumns row through scan, tags left empty.
// sql.ErrNoRows passes through unwrapped.
func scanEntry(scan func(...any) error) (Entry, error) {
	var (
		e                    Entry
		at, created, updated string
		deleted              sql.NullString
		lat, lng             sql.NullFloat64
	)
	err := scan(&e.ID, &e.UserID, &e.Title, &e.Body, &at, &e.Date, &e.Words, &e.Place, &lat, &lng, &deleted, &created, &updated, &e.Mood)
	if errors.Is(err, sql.ErrNoRows) {
		return Entry{}, err
	}
	if err != nil {
		return Entry{}, fmt.Errorf("journal: read entry: %w", err)
	}
	if e.At, err = parseTime(at); err != nil {
		return Entry{}, fmt.Errorf("journal: entry_at: %w", err)
	}
	if e.CreatedAt, err = parseTime(created); err != nil {
		return Entry{}, fmt.Errorf("journal: created_at: %w", err)
	}
	if e.UpdatedAt, err = parseTime(updated); err != nil {
		return Entry{}, fmt.Errorf("journal: updated_at: %w", err)
	}
	if lat.Valid && lng.Valid {
		e.Lat, e.Lng = &lat.Float64, &lng.Float64
	}
	if deleted.Valid {
		d, err := parseTime(deleted.String)
		if err != nil {
			return Entry{}, fmt.Errorf("journal: deleted_at: %w", err)
		}
		e.DeletedAt = &d
	}
	return e, nil
}

// loadEntry reads one of userID's live entries, its tags and its photos.
func loadEntry(ctx context.Context, q querier, userID, id int64) (Entry, error) {
	e, err := scanEntry(q.QueryRowContext(ctx,
		`SELECT `+entryColumns+` FROM journal_entries WHERE id = ? AND user_id = ? AND deleted_at IS NULL`,
		id, userID).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return Entry{}, ErrNotFound
	}
	if err != nil {
		return Entry{}, err
	}

	rows, err := q.QueryContext(ctx,
		`SELECT t.name FROM journal_entry_tags et JOIN journal_tags t ON t.id = et.tag_id
		  WHERE et.entry_id = ? ORDER BY t.name`, e.ID)
	if err != nil {
		return Entry{}, fmt.Errorf("journal: read entry tags: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return Entry{}, fmt.Errorf("journal: scan entry tag: %w", err)
		}
		e.Tags = append(e.Tags, name)
	}
	if err := rows.Err(); err != nil {
		return Entry{}, fmt.Errorf("journal: read entry tags: %w", err)
	}
	_ = rows.Close()
	if e.Photos, err = loadPhotos(ctx, q, e.ID); err != nil {
		return Entry{}, err
	}
	return e, nil
}

// Entry returns one of userID's live entries; trashed, missing and other
// people's entries are ErrNotFound.
func (st *Store) Entry(ctx context.Context, userID, id int64) (Entry, error) {
	return loadEntry(ctx, st.db, userID, id)
}

// Create saves a new entry, its tags and its photos as one write.
func (o *Ops) Create(ctx context.Context, userID int64, f EntryFields) (Entry, error) {
	now := formatTime(o.now())
	res, err := o.tx.ExecContext(ctx,
		`INSERT INTO journal_entries (user_id, title, body, word_count, entry_at, entry_date, location_name, latitude, longitude, mood, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		userID, f.Title, f.Body, f.Words, formatTime(f.At), entryDate(f.At, time.Local), f.Place, f.Lat, f.Lng, f.Mood, now, now)
	if err != nil {
		return Entry{}, fmt.Errorf("journal: create entry: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Entry{}, fmt.Errorf("journal: create entry: %w", err)
	}
	if err := o.setTags(ctx, userID, id, f.Tags); err != nil {
		return Entry{}, err
	}
	if len(f.Photos) > 0 {
		if err := o.setPhotos(ctx, userID, id, f.Photos); err != nil {
			return Entry{}, err
		}
	}
	return loadEntry(ctx, o.tx, userID, id)
}

// Update rewrites one of userID's live entries, its tags and its photos:
// f.Photos is the whole list, so photos it leaves out are deleted. Missing,
// trashed and other people's entries are ErrNotFound.
func (o *Ops) Update(ctx context.Context, userID, id int64, f EntryFields) (Entry, error) {
	res, err := o.tx.ExecContext(ctx,
		`UPDATE journal_entries
		    SET title = ?, body = ?, word_count = ?, entry_at = ?, entry_date = ?,
		        location_name = ?, latitude = ?, longitude = ?, mood = ?, updated_at = ?
		  WHERE id = ? AND user_id = ? AND deleted_at IS NULL`,
		f.Title, f.Body, f.Words, formatTime(f.At), entryDate(f.At, time.Local), f.Place, f.Lat, f.Lng, f.Mood, formatTime(o.now()), id, userID)
	if err != nil {
		return Entry{}, fmt.Errorf("journal: update entry: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return Entry{}, fmt.Errorf("journal: update entry: %w", err)
	} else if n == 0 {
		return Entry{}, ErrNotFound
	}
	if err := o.setTags(ctx, userID, id, f.Tags); err != nil {
		return Entry{}, err
	}
	if err := o.pruneTags(ctx, userID); err != nil {
		return Entry{}, err
	}
	if err := o.setPhotos(ctx, userID, id, f.Photos); err != nil {
		return Entry{}, err
	}
	return loadEntry(ctx, o.tx, userID, id)
}

// Create is Ops.Create in its own transaction.
func (st *Store) Create(ctx context.Context, userID int64, f EntryFields) (Entry, error) {
	var e Entry
	err := st.Do(ctx, func(o *Ops) (err error) { e, err = o.Create(ctx, userID, f); return })
	return e, err
}

// Update is Ops.Update in its own transaction.
func (st *Store) Update(ctx context.Context, userID, id int64, f EntryFields) (Entry, error) {
	var e Entry
	err := st.Do(ctx, func(o *Ops) (err error) { e, err = o.Update(ctx, userID, id, f); return })
	return e, err
}

// pageSize is how many entries one timeline page holds.
const pageSize = 30

// ListFilter narrows the timeline. Before is an entry id: the page starts
// after that entry (0 is the first page). Limit defaults to pageSize.
type ListFilter struct {
	Q, Tag, Mood string
	// Date limits the list to one day (YYYY-MM-DD); anything else is ignored.
	Date string
	// From and To bound entry_date inclusively (YYYY-MM-DD); each is
	// ignored unless it parses.
	From, To string
	Before   int64
	Limit    int
}

// List returns one page of userID's live entries, newest first by day, then
// time, then id, and whether older ones remain. Before is read as a
// position only; an unknown or foreign id gives the first page. Tags for
// the whole page come in one extra query; LeadPhoto and PhotoCount come
// with each row, Photos stays empty.
func (st *Store) List(ctx context.Context, userID int64, f ListFilter) ([]Entry, bool, error) {
	limit := f.Limit
	if limit <= 0 {
		limit = pageSize
	}

	var (
		from  strings.Builder
		where = []string{"e.user_id = ?", "e.deleted_at IS NULL"}
		args  []any
	)
	from.WriteString(`journal_entries e`)
	if q := strings.TrimSpace(f.Q); q != "" {
		from.WriteString(` ` + searchJoin)
		where = append(where, `journal_search MATCH ?`)
		args = append(args, ftsQuery(q))
	}
	// user_id is the first placeholder in WHERE, ahead of MATCH.
	args = append([]any{userID}, args...)
	if f.Tag != "" {
		where = append(where, `EXISTS (SELECT 1 FROM journal_entry_tags et JOIN journal_tags t ON t.id = et.tag_id
		   WHERE et.entry_id = e.id AND t.user_id = e.user_id AND t.name = ?)`)
		args = append(args, f.Tag)
	}
	if f.Mood != "" && validMood(f.Mood) {
		where = append(where, `e.mood = ?`)
		args = append(args, f.Mood)
	}
	if _, err := time.Parse("2006-01-02", f.Date); err == nil {
		where = append(where, `e.entry_date = ?`)
		args = append(args, f.Date)
	}
	if _, err := time.Parse("2006-01-02", f.From); err == nil {
		where = append(where, `e.entry_date >= ?`)
		args = append(args, f.From)
	}
	if _, err := time.Parse("2006-01-02", f.To); err == nil {
		where = append(where, `e.entry_date <= ?`)
		args = append(args, f.To)
	}
	if f.Before > 0 {
		var date, at string
		err := st.db.QueryRowContext(ctx,
			`SELECT entry_date, entry_at FROM journal_entries WHERE id = ? AND user_id = ?`,
			f.Before, userID).Scan(&date, &at)
		switch {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return nil, false, fmt.Errorf("journal: read page cursor: %w", err)
		default:
			where = append(where, `(e.entry_date, e.entry_at, e.id) < (?, ?, ?)`)
			args = append(args, date, at, f.Before)
		}
	}
	args = append(args, limit+1)

	// Every column is qualified: journal_search shares title and body.
	cols := "e." + strings.ReplaceAll(entryColumns, ", ", ", e.") +
		`, (SELECT p.id FROM journal_photos p WHERE p.entry_id = e.id ORDER BY p.position, p.id LIMIT 1)` +
		`, (SELECT count(*) FROM journal_photos p WHERE p.entry_id = e.id)`
	rows, err := st.db.QueryContext(ctx,
		`SELECT `+cols+` FROM `+from.String()+` WHERE `+strings.Join(where, " AND ")+
			` ORDER BY e.entry_date DESC, e.entry_at DESC, e.id DESC LIMIT ?`, args...)
	if err != nil {
		return nil, false, fmt.Errorf("journal: list entries: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var entries []Entry
	for rows.Next() {
		var lead sql.NullInt64
		var count int
		e, err := scanEntry(func(dest ...any) error { return rows.Scan(append(dest, &lead, &count)...) })
		if err != nil {
			return nil, false, err
		}
		e.LeadPhoto, e.PhotoCount = lead.Int64, count
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("journal: list entries: %w", err)
	}
	_ = rows.Close()

	more := len(entries) > limit
	if more {
		entries = entries[:limit]
	}
	if err := st.loadTags(ctx, entries); err != nil {
		return nil, false, err
	}
	return entries, more, nil
}

// loadTags fills Tags on every entry with one query.
func (st *Store) loadTags(ctx context.Context, entries []Entry) error {
	if len(entries) == 0 {
		return nil
	}
	index := make(map[int64]*Entry, len(entries))
	marks := make([]string, len(entries))
	args := make([]any, len(entries))
	for i := range entries {
		index[entries[i].ID] = &entries[i]
		marks[i] = "?"
		args[i] = entries[i].ID
	}
	rows, err := st.db.QueryContext(ctx,
		`SELECT et.entry_id, t.name FROM journal_entry_tags et JOIN journal_tags t ON t.id = et.tag_id
		  WHERE et.entry_id IN (`+strings.Join(marks, ",")+`) ORDER BY t.name`, args...)
	if err != nil {
		return fmt.Errorf("journal: read page tags: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			id   int64
			name string
		)
		if err := rows.Scan(&id, &name); err != nil {
			return fmt.Errorf("journal: scan page tag: %w", err)
		}
		index[id].Tags = append(index[id].Tags, name)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("journal: read page tags: %w", err)
	}
	return nil
}
