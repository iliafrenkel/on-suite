package journal

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// DayWords is the words written on one day.
type DayWords struct {
	Date  string
	Words int
}

// EntryTotals is the number of live entries and their words.
type EntryTotals struct{ Entries, Words int }

// DayCounts returns the number of userID's live entries per entry_date, for
// days from..to inclusive. Days without entries are absent.
func (st *Store) DayCounts(ctx context.Context, userID int64, from, to string) (map[string]int, error) {
	rows, err := st.db.QueryContext(ctx,
		`SELECT entry_date, count(*) FROM journal_entries
		 WHERE user_id = ? AND deleted_at IS NULL AND entry_date >= ? AND entry_date <= ?
		 GROUP BY entry_date`, userID, from, to)
	if err != nil {
		return nil, fmt.Errorf("journal: day counts: %w", err)
	}
	return scanCounts(rows, "day counts")
}

// DailyWords returns the words written per day, one row per day with live
// entries, oldest first.
func (st *Store) DailyWords(ctx context.Context, userID int64) ([]DayWords, error) {
	rows, err := st.db.QueryContext(ctx,
		`SELECT entry_date, sum(word_count) FROM journal_entries
		 WHERE user_id = ? AND deleted_at IS NULL
		 GROUP BY entry_date ORDER BY entry_date`, userID)
	if err != nil {
		return nil, fmt.Errorf("journal: daily words: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []DayWords
	for rows.Next() {
		var d DayWords
		if err := rows.Scan(&d.Date, &d.Words); err != nil {
			return nil, fmt.Errorf("journal: daily words: %w", err)
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("journal: daily words: %w", err)
	}
	return out, nil
}

// MoodCounts returns live entries per mood for days from..to inclusive; an
// empty from means no lower bound. Entries without a mood are left out.
func (st *Store) MoodCounts(ctx context.Context, userID int64, from, to string) (map[string]int, error) {
	rows, err := st.db.QueryContext(ctx,
		`SELECT mood, count(*) FROM journal_entries
		 WHERE user_id = ? AND deleted_at IS NULL AND mood <> '' AND (? = '' OR entry_date >= ?) AND entry_date <= ?
		 GROUP BY mood`, userID, from, from, to)
	if err != nil {
		return nil, fmt.Errorf("journal: mood counts: %w", err)
	}
	return scanCounts(rows, "mood counts")
}

// EntryTotals returns how many live entries userID has dated on or before
// today (YYYY-MM-DD) and their words; future-dated entries don't count.
func (st *Store) EntryTotals(ctx context.Context, userID int64, today string) (EntryTotals, error) {
	var t EntryTotals
	err := st.db.QueryRowContext(ctx,
		`SELECT count(*), coalesce(sum(word_count), 0) FROM journal_entries
		 WHERE user_id = ? AND deleted_at IS NULL AND entry_date <= ?`, userID, today).Scan(&t.Entries, &t.Words)
	if err != nil {
		return EntryTotals{}, fmt.Errorf("journal: entry totals: %w", err)
	}
	return t, nil
}

// OnThisDay returns one live entry from an earlier year on the same month
// and day as today (YYYY-MM-DD): the most recent such year, the latest entry
// that day. On 28 February of a non-leap year, 29 February entries match too.
// Tags are filled; photos are not.
func (st *Store) OnThisDay(ctx context.Context, userID int64, today string) (Entry, bool, error) {
	all, err := st.OnThisDayAll(ctx, userID, today)
	if err != nil || len(all) == 0 {
		return Entry{}, false, err
	}
	return all[0], true, nil
}

// OnThisDayAll returns every live entry from an earlier year on the same
// month and day as date (YYYY-MM-DD, 29 February rule as OnThisDay), newest
// year first, then latest time that day. Tags are filled; photos are not.
func (st *Store) OnThisDayAll(ctx context.Context, userID int64, date string) ([]Entry, error) {
	day, err := time.Parse("2006-01-02", date)
	if err != nil {
		return nil, fmt.Errorf("journal: on this day: %w", err)
	}
	md, md2 := date[5:], date[5:]
	if md == "02-28" && day.AddDate(0, 0, 1).Month() == time.March {
		md2 = "02-29"
	}
	rows, err := st.db.QueryContext(ctx,
		`SELECT `+entryColumns+` FROM journal_entries
		 WHERE user_id = ? AND deleted_at IS NULL AND entry_date < ? AND substr(entry_date, 6, 5) IN (?, ?)
		 ORDER BY entry_date DESC, entry_at DESC, id DESC`,
		userID, date, md, md2)
	if err != nil {
		return nil, fmt.Errorf("journal: on this day: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var list []Entry
	for rows.Next() {
		e, err := scanEntry(rows.Scan)
		if err != nil {
			return nil, err
		}
		list = append(list, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("journal: on this day: %w", err)
	}
	_ = rows.Close()
	if err := st.loadTags(ctx, list); err != nil {
		return nil, err
	}
	return list, nil
}

// scanCounts reads (key, count) rows into a map and closes rows.
func scanCounts(rows *sql.Rows, what string) (map[string]int, error) {
	defer func() { _ = rows.Close() }()
	out := map[string]int{}
	for rows.Next() {
		var k string
		var n int
		if err := rows.Scan(&k, &n); err != nil {
			return nil, fmt.Errorf("journal: %s: %w", what, err)
		}
		out[k] = n
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("journal: %s: %w", what, err)
	}
	return out, nil
}
