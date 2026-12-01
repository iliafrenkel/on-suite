package journal

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Photo is one stored photo's metadata, never its bytes. EntryID is 0
// while the photo is staged: uploaded in the composer, not yet saved with
// an entry. TakenAt, Lat and Lng are the original upload's EXIF.
type Photo struct {
	ID, EntryID   int64
	Position      int
	Caption       string
	Width, Height int
	SHA256        string
	TakenAt       *time.Time
	Lat, Lng      *float64
}

// PhotoInput is one photo as the composer lists it: an id and its caption.
// The list's order is the entry's photo order.
type PhotoInput struct {
	ID      int64
	Caption string
}

const photoColumns = `id, entry_id, position, caption, width, height, sha256, exif_taken_at, exif_lat, exif_lng`

// scanPhoto reads one photoColumns row through scan. sql.ErrNoRows passes
// through unwrapped.
func scanPhoto(scan func(...any) error) (Photo, error) {
	var (
		p        Photo
		entryID  sql.NullInt64
		taken    sql.NullString
		lat, lng sql.NullFloat64
	)
	err := scan(&p.ID, &entryID, &p.Position, &p.Caption, &p.Width, &p.Height, &p.SHA256, &taken, &lat, &lng)
	if errors.Is(err, sql.ErrNoRows) {
		return Photo{}, err
	}
	if err != nil {
		return Photo{}, fmt.Errorf("journal: read photo: %w", err)
	}
	p.EntryID = entryID.Int64
	if taken.Valid {
		t, err := parseTime(taken.String)
		if err != nil {
			return Photo{}, fmt.Errorf("journal: exif_taken_at: %w", err)
		}
		p.TakenAt = &t
	}
	if lat.Valid && lng.Valid {
		p.Lat, p.Lng = &lat.Float64, &lng.Float64
	}
	return p, nil
}

// loadPhotos reads an entry's photos in their order.
func loadPhotos(ctx context.Context, q querier, entryID int64) ([]Photo, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT `+photoColumns+` FROM journal_photos WHERE entry_id = ? ORDER BY position, id`, entryID)
	if err != nil {
		return nil, fmt.Errorf("journal: read entry photos: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []Photo
	for rows.Next() {
		p, err := scanPhoto(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("journal: read entry photos: %w", err)
	}
	return out, nil
}

// AddPhoto stores a processed photo for userID. entryID 0 stages it, to be
// attached by a later Save; otherwise it goes last on that entry, which must
// be one of userID's live entries (ErrNotFound if not).
func (o *Ops) AddPhoto(ctx context.Context, userID, entryID int64, p ProcessedPhoto) (Photo, error) {
	ph := Photo{EntryID: entryID, Width: p.Width, Height: p.Height, SHA256: p.SHA256, TakenAt: p.Exif.TakenAt}
	if p.Exif.Lat != nil && p.Exif.Lng != nil {
		ph.Lat, ph.Lng = p.Exif.Lat, p.Exif.Lng
	}
	entry := sql.NullInt64{Int64: entryID, Valid: entryID != 0}
	if entry.Valid {
		err := o.tx.QueryRowContext(ctx,
			`SELECT (SELECT coalesce(max(position) + 1, 0) FROM journal_photos WHERE entry_id = e.id)
			   FROM journal_entries e WHERE e.id = ? AND e.user_id = ? AND e.deleted_at IS NULL`,
			entryID, userID).Scan(&ph.Position)
		if errors.Is(err, sql.ErrNoRows) {
			return Photo{}, ErrNotFound
		}
		if err != nil {
			return Photo{}, fmt.Errorf("journal: add photo: %w", err)
		}
	}
	var taken any
	if ph.TakenAt != nil {
		taken = formatTime(*ph.TakenAt)
	}
	res, err := o.tx.ExecContext(ctx,
		`INSERT INTO journal_photos (entry_id, user_id, position, width, height, sha256, bytes, thumb, exif_taken_at, exif_lat, exif_lng, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		entry, userID, ph.Position, ph.Width, ph.Height, ph.SHA256, p.JPEG, p.Thumb, taken, ph.Lat, ph.Lng, formatTime(o.now()))
	if err != nil {
		return Photo{}, fmt.Errorf("journal: add photo: %w", err)
	}
	if ph.ID, err = res.LastInsertId(); err != nil {
		return Photo{}, fmt.Errorf("journal: add photo: %w", err)
	}
	return ph, nil
}

// AddPhoto stages a processed photo for userID, in its own transaction.
func (st *Store) AddPhoto(ctx context.Context, userID int64, p ProcessedPhoto) (Photo, error) {
	var ph Photo
	err := st.Do(ctx, func(o *Ops) (err error) { ph, err = o.AddPhoto(ctx, userID, 0, p); return })
	return ph, err
}

// setPhotos makes in, in order, the photos of userID's entry entryID: each
// listed photo that is userID's and staged or already on this entry is
// attached with its caption and position. Any other id (somebody else's, on
// another entry, or gone) is skipped, not an error. The entry's photos not
// listed are deleted. The caller has checked the entry is userID's.
func (o *Ops) setPhotos(ctx context.Context, userID, entryID int64, in []PhotoInput) error {
	kept := make([]any, 0, len(in))
	for _, p := range in {
		res, err := o.tx.ExecContext(ctx,
			`UPDATE journal_photos SET entry_id = ?, position = ?, caption = ?
			  WHERE id = ? AND user_id = ? AND (entry_id IS NULL OR entry_id = ?)`,
			entryID, len(kept), p.Caption, p.ID, userID, entryID)
		if err != nil {
			return fmt.Errorf("journal: attach photo: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("journal: attach photo: %w", err)
		}
		if n > 0 {
			kept = append(kept, p.ID)
		}
	}

	query := `DELETE FROM journal_photos WHERE entry_id = ? AND user_id = ?`
	args := []any{entryID, userID}
	if len(kept) > 0 {
		query += ` AND id NOT IN (` + strings.TrimSuffix(strings.Repeat("?,", len(kept)), ",") + `)`
		args = append(args, kept...)
	}
	if _, err := o.tx.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("journal: remove photos: %w", err)
	}
	return nil
}

// PhotoData returns one of userID's photos as JPEG bytes (its thumbnail if
// thumb) and the stored image's sha256, whether the photo is staged or on a
// live or trashed entry. Missing and other people's photos are ErrNotFound.
func (st *Store) PhotoData(ctx context.Context, userID, id int64, thumb bool) (data []byte, sha string, err error) {
	query := `SELECT bytes, sha256 FROM journal_photos WHERE id = ? AND user_id = ?`
	if thumb {
		query = `SELECT thumb, sha256 FROM journal_photos WHERE id = ? AND user_id = ?`
	}
	err = st.db.QueryRowContext(ctx, query, id, userID).Scan(&data, &sha)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", ErrNotFound
	}
	if err != nil {
		return nil, "", fmt.Errorf("journal: read photo data: %w", err)
	}
	return data, sha, nil
}

// Attachable returns the photos among ids that userID may attach to entry
// entryID (0 for a new entry): their own, and staged or already on that
// entry. They come in the order of ids, each once; other ids are left out.
func (st *Store) Attachable(ctx context.Context, userID, entryID int64, ids []int64) ([]Photo, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	args := []any{userID, entryID}
	for _, id := range ids {
		args = append(args, id)
	}
	rows, err := st.db.QueryContext(ctx,
		`SELECT `+photoColumns+` FROM journal_photos
		  WHERE user_id = ? AND (entry_id IS NULL OR entry_id = ?)
		    AND id IN (`+strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("journal: read attachable photos: %w", err)
	}
	defer func() { _ = rows.Close() }()
	found := make(map[int64]Photo, len(ids))
	for rows.Next() {
		p, err := scanPhoto(rows.Scan)
		if err != nil {
			return nil, err
		}
		found[p.ID] = p
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("journal: read attachable photos: %w", err)
	}

	out := make([]Photo, 0, len(found))
	for _, id := range ids {
		if p, ok := found[id]; ok {
			out = append(out, p)
			delete(found, id)
		}
	}
	return out, nil
}
