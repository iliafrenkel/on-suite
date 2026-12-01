package journal

import (
	"context"
	"fmt"
	"strings"
	"unicode"
)

// MaxTagRunes bounds one tag name; longer names are cut, not refused.
const MaxTagRunes = 40

// MaxTags bounds how many tags one entry keeps; the rest are dropped.
const MaxTags = 20

// ParseTags turns a comma-separated tags field into clean names, in the
// order typed: control characters become spaces, whitespace collapses,
// leading '#' go, names are lowercased and cut to MaxTagRunes, blanks and
// repeats are skipped, and at most MaxTags are kept. It mirrors ON Books'
// own ParseTags — apps never import each other, so this is an independent
// copy (PATTERNS.md "Cross-app mirroring").
func ParseTags(raw string) []string {
	var out []string
	seen := make(map[string]bool)
	for _, part := range strings.Split(raw, ",") {
		part = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return ' '
			}
			return r
		}, part)
		name := strings.ToLower(strings.Join(strings.Fields(part), " "))
		name = strings.TrimSpace(strings.TrimLeft(name, "#"))
		if r := []rune(name); len(r) > MaxTagRunes {
			name = strings.TrimSpace(string(r[:MaxTagRunes]))
		}
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
		if len(out) == MaxTags {
			break
		}
	}
	return out
}

// setTags makes names the whole tag set of one of userID's entries,
// creating tags as needed. The caller has already checked the entry is
// userID's.
func (o *Ops) setTags(ctx context.Context, userID, entryID int64, names []string) error {
	if _, err := o.tx.ExecContext(ctx, `DELETE FROM journal_entry_tags WHERE entry_id = ?`, entryID); err != nil {
		return fmt.Errorf("journal: clear entry tags: %w", err)
	}
	for _, name := range names {
		if _, err := o.tx.ExecContext(ctx,
			`INSERT INTO journal_tags (user_id, name) VALUES (?, ?) ON CONFLICT (user_id, name) DO NOTHING`,
			userID, name); err != nil {
			return fmt.Errorf("journal: create tag: %w", err)
		}
		if _, err := o.tx.ExecContext(ctx,
			`INSERT INTO journal_entry_tags (entry_id, tag_id)
			 SELECT ?, id FROM journal_tags WHERE user_id = ? AND name = ?`,
			entryID, userID, name); err != nil {
			return fmt.Errorf("journal: tag entry: %w", err)
		}
	}
	return nil
}

// pruneTags deletes userID's tags that no entry references, live or
// trashed: a trashed entry keeps its tags for Restore.
func (o *Ops) pruneTags(ctx context.Context, userID int64) error {
	if _, err := o.tx.ExecContext(ctx,
		`DELETE FROM journal_tags WHERE user_id = ?
		   AND id NOT IN (SELECT tag_id FROM journal_entry_tags)`, userID); err != nil {
		return fmt.Errorf("journal: prune tags: %w", err)
	}
	return nil
}

// Tags lists the names used by at least one of userID's live entries,
// sorted.
func (st *Store) Tags(ctx context.Context, userID int64) ([]string, error) {
	rows, err := st.db.QueryContext(ctx,
		`SELECT t.name FROM journal_tags t
		  WHERE t.user_id = ? AND EXISTS (
		        SELECT 1 FROM journal_entry_tags et JOIN journal_entries e ON e.id = et.entry_id
		         WHERE et.tag_id = t.id AND e.deleted_at IS NULL)
		  ORDER BY t.name`, userID)
	if err != nil {
		return nil, fmt.Errorf("journal: list tags: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("journal: scan tag: %w", err)
		}
		out = append(out, name)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("journal: list tags: %w", err)
	}
	return out, nil
}
