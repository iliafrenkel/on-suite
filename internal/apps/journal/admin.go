package journal

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"

	"github.com/iliafrenkel/on-suite/internal/platform/app"
)

// Stats implements app.Stater: ON Journal's card on the admin page.
func (a *App) Stats(ctx context.Context, handle *sql.DB) ([]app.Stat, error) {
	return NewStore(handle).AdminStats(ctx)
}

// AdminStats describes ON Journal across every user: counts only, never
// titles, bodies, tags, captions or template text. Photos counts staged ones too, and its
// size is images plus thumbnails.
func (st *Store) AdminStats(ctx context.Context) ([]app.Stat, error) {
	var users, entries, trashed, words int64
	err := st.db.QueryRowContext(ctx, `
		SELECT count(DISTINCT user_id) FILTER (WHERE deleted_at IS NULL),
		       count(*) FILTER (WHERE deleted_at IS NULL),
		       count(*) FILTER (WHERE deleted_at IS NOT NULL),
		       coalesce(sum(word_count) FILTER (WHERE deleted_at IS NULL), 0)
		  FROM journal_entries`).Scan(&users, &entries, &trashed, &words)
	if err != nil {
		return nil, fmt.Errorf("journal: admin stats: %w", err)
	}
	var photos, stored int64
	err = st.db.QueryRowContext(ctx, `
		SELECT count(*), coalesce(sum(length(bytes) + length(thumb)), 0)
		  FROM journal_photos`).Scan(&photos, &stored)
	if err != nil {
		return nil, fmt.Errorf("journal: admin photo stats: %w", err)
	}
	var templates int64
	if err := st.db.QueryRowContext(ctx, `SELECT count(*) FROM journal_templates`).Scan(&templates); err != nil {
		return nil, fmt.Errorf("journal: admin template stats: %w", err)
	}
	n := func(v int64) string { return strconv.FormatInt(v, 10) }
	return []app.Stat{
		{Label: "Users writing", Value: n(users)},
		{Label: "Entries", Value: n(entries)},
		{Label: "In trash", Value: n(trashed), Hint: "deleted for good after 20 days"},
		{Label: "Words", Value: n(words)},
		{Label: "Photos", Value: n(photos), Hint: fmt.Sprintf("%.1f MB stored", float64(stored)/(1<<20))},
		{Label: "Custom templates", Value: n(templates)},
	}, nil
}
