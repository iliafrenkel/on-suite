package journal

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/iliafrenkel/on-suite/internal/platform/app"
)

// trashKeep is how long a trashed entry waits before the daily job deletes it.
const trashKeep = 20 * 24 * time.Hour

// stagedKeep is how long a staged photo (uploaded in the composer, never
// saved with an entry) waits before the daily job deletes it.
const stagedKeep = 24 * time.Hour

// Trash moves one of userID's live entries to the trash. Missing, already
// trashed and other people's entries are ErrNotFound.
func (st *Store) Trash(ctx context.Context, userID, id int64) error {
	now := formatTime(st.now())
	res, err := st.db.ExecContext(ctx,
		`UPDATE journal_entries SET deleted_at = ?, updated_at = ?
		  WHERE id = ? AND user_id = ? AND deleted_at IS NULL`, now, now, id, userID)
	return oneRow(res, err, "trash entry")
}

// Restore takes one of userID's trashed entries out of the trash.
func (st *Store) Restore(ctx context.Context, userID, id int64) error {
	res, err := st.db.ExecContext(ctx,
		`UPDATE journal_entries SET deleted_at = NULL, updated_at = ?
		  WHERE id = ? AND user_id = ? AND deleted_at IS NOT NULL`, formatTime(st.now()), id, userID)
	return oneRow(res, err, "restore entry")
}

// DeleteForever removes one of userID's trashed entries for good; a live
// entry is ErrNotFound. Tags nothing uses any more go with it.
func (st *Store) DeleteForever(ctx context.Context, userID, id int64) error {
	return st.Do(ctx, func(o *Ops) error {
		res, err := o.tx.ExecContext(ctx,
			`DELETE FROM journal_entries WHERE id = ? AND user_id = ? AND deleted_at IS NOT NULL`, id, userID)
		if err := oneRow(res, err, "delete entry"); err != nil {
			return err
		}
		return o.pruneTags(ctx, userID)
	})
}

// EmptyTrash deletes all of userID's trashed entries and returns how many.
func (st *Store) EmptyTrash(ctx context.Context, userID int64) (int, error) {
	var n int
	err := st.Do(ctx, func(o *Ops) error {
		res, err := o.tx.ExecContext(ctx,
			`DELETE FROM journal_entries WHERE user_id = ? AND deleted_at IS NOT NULL`, userID)
		if err != nil {
			return fmt.Errorf("journal: empty trash: %w", err)
		}
		c, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("journal: empty trash: %w", err)
		}
		n = int(c)
		return o.pruneTags(ctx, userID)
	})
	return n, err
}

func oneRow(res sql.Result, err error, what string) error {
	if err != nil {
		return fmt.Errorf("journal: %s: %w", what, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("journal: %s: %w", what, err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// TrashedEntry is a trashed entry and the days it has left.
type TrashedEntry struct {
	Entry
	DaysLeft int
}

// ListTrash returns userID's trashed entries, most recently trashed first.
func (st *Store) ListTrash(ctx context.Context, userID int64) ([]TrashedEntry, error) {
	rows, err := st.db.QueryContext(ctx,
		`SELECT `+entryColumns+` FROM journal_entries
		  WHERE user_id = ? AND deleted_at IS NOT NULL
		  ORDER BY deleted_at DESC, id DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("journal: list trash: %w", err)
	}
	defer func() { _ = rows.Close() }()

	now := st.now()
	var out []TrashedEntry
	for rows.Next() {
		e, err := scanEntry(rows.Scan)
		if err != nil {
			return nil, err
		}
		left := e.DeletedAt.Add(trashKeep).Sub(now)
		days := int((left + 24*time.Hour - 1) / (24 * time.Hour))
		if left <= 0 {
			days = 0
		}
		out = append(out, TrashedEntry{Entry: e, DaysLeft: days})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("journal: list trash: %w", err)
	}
	return out, nil
}

// TrashedEntry returns one of userID's trashed entries, for the Undo notice.
func (st *Store) TrashedEntry(ctx context.Context, userID, id int64) (Entry, error) {
	e, err := scanEntry(st.db.QueryRowContext(ctx,
		`SELECT `+entryColumns+` FROM journal_entries
		  WHERE id = ? AND user_id = ? AND deleted_at IS NOT NULL`, id, userID).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return Entry{}, ErrNotFound
	}
	return e, err
}

// PurgeTrash deletes every user's entries trashed more than trashKeep ago,
// then the tags nothing uses, in one transaction. It returns the entries
// deleted.
func (st *Store) PurgeTrash(ctx context.Context) (int, error) {
	var n int
	err := st.Do(ctx, func(o *Ops) error {
		res, err := o.tx.ExecContext(ctx,
			`DELETE FROM journal_entries WHERE deleted_at IS NOT NULL AND deleted_at < ?`,
			formatTime(o.now().Add(-trashKeep)))
		if err != nil {
			return fmt.Errorf("journal: purge trash: %w", err)
		}
		c, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("journal: purge trash: %w", err)
		}
		n = int(c)
		if _, err := o.tx.ExecContext(ctx,
			`DELETE FROM journal_tags WHERE id NOT IN (SELECT tag_id FROM journal_entry_tags)`); err != nil {
			return fmt.Errorf("journal: purge orphan tags: %w", err)
		}
		return nil
	})
	return n, err
}

// PurgeStagedPhotos deletes every user's staged photos added more than
// stagedKeep ago and returns how many. Photos on entries are left alone;
// they go with their entry.
func (st *Store) PurgeStagedPhotos(ctx context.Context) (int, error) {
	res, err := st.db.ExecContext(ctx,
		`DELETE FROM journal_photos WHERE entry_id IS NULL AND created_at < ?`,
		formatTime(st.now().Add(-stagedKeep)))
	if err != nil {
		return 0, fmt.Errorf("journal: purge staged photos: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("journal: purge staged photos: %w", err)
	}
	return int(n), nil
}

// Jobs implements app.Scheduler. RegisterJobs runs after Mount, so a.store
// is built by the time the job first runs.
func (a *App) Jobs(deps app.Deps) []app.Job {
	return []app.Job{{
		Name:        "purge journal trash",
		Description: "Permanently deletes journal entries that have been in the trash for more than 20 days.",
		Every:       24 * time.Hour,
		Run: func(ctx context.Context) error {
			n, err := a.store.PurgeTrash(ctx)
			if err != nil {
				return err
			}
			if n > 0 {
				a.log().Info("journal purged trash", "entries", n)
			}
			return nil
		},
	}, {
		Name:        "purge unsaved journal photos",
		Description: "Deletes photos added in the journal composer but never saved with an entry, a day after they were added.",
		Every:       24 * time.Hour,
		Run: func(ctx context.Context) error {
			n, err := a.store.PurgeStagedPhotos(ctx)
			if err != nil {
				return err
			}
			if n > 0 {
				a.log().Info("journal purged unsaved photos", "photos", n)
			}
			return nil
		},
	}}
}

func (a *App) log() *slog.Logger {
	if a.deps.Log != nil {
		return a.deps.Log
	}
	return slog.Default()
}
