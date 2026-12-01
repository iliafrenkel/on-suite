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
// titles, bodies or tags.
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
	n := func(v int64) string { return strconv.FormatInt(v, 10) }
	return []app.Stat{
		{Label: "Users writing", Value: n(users)},
		{Label: "Entries", Value: n(entries)},
		{Label: "In trash", Value: n(trashed), Hint: "deleted for good after 20 days"},
		{Label: "Words", Value: n(words)},
	}, nil
}
