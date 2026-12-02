package journal

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxTemplateNameRunes = 80
	maxTemplateBodyRunes = 10000
)

// Template is one of a user's own templates.
type Template struct {
	ID, UserID           int64
	Name, Body           string
	Tags                 []string
	CreatedAt, UpdatedAt time.Time
}

// TemplateInput is a template form as posted.
type TemplateInput struct{ Name, Body, Tags string }

// TemplateFields is a validated template, ready to store.
type TemplateFields struct {
	Name, Body string
	Tags       []string
}

// Parse trims the name, normalizes the body's line endings and outer
// whitespace (inner blank lines stay) and parses the tags. A
// *ValidationError lists every bad field at once.
func (in TemplateInput) Parse() (TemplateFields, error) {
	name := strings.TrimSpace(in.Name)
	body := strings.TrimSpace(strings.ReplaceAll(in.Body, "\r\n", "\n"))
	errs := FieldErrors{}
	switch n := utf8.RuneCountInString(name); {
	case n == 0:
		errs["name"] = "Give the template a name."
	case n > maxTemplateNameRunes:
		errs["name"] = fmt.Sprintf("Keep the name to %d characters or fewer.", maxTemplateNameRunes)
	}
	switch n := utf8.RuneCountInString(body); {
	case n == 0:
		errs["body"] = "Write the template's text."
	case n > maxTemplateBodyRunes:
		errs["body"] = fmt.Sprintf("Keep the template to %d characters or fewer.", maxTemplateBodyRunes)
	}
	if len(errs) > 0 {
		return TemplateFields{}, &ValidationError{Fields: errs}
	}
	return TemplateFields{Name: name, Body: body, Tags: ParseTags(in.Tags)}, nil
}

const templateColumns = `id, user_id, name, body, default_tags, created_at, updated_at`

type rowScanner interface{ Scan(dest ...any) error }

func scanTemplate(r rowScanner) (Template, error) {
	var (
		t                  Template
		tags, created, upd string
	)
	if err := r.Scan(&t.ID, &t.UserID, &t.Name, &t.Body, &tags, &created, &upd); err != nil {
		return Template{}, err
	}
	var err error
	if t.CreatedAt, err = parseTime(created); err != nil {
		return Template{}, fmt.Errorf("journal: template %d created_at: %w", t.ID, err)
	}
	if t.UpdatedAt, err = parseTime(upd); err != nil {
		return Template{}, fmt.Errorf("journal: template %d updated_at: %w", t.ID, err)
	}
	t.Tags = ParseTags(tags)
	return t, nil
}

// ListTemplates returns userID's templates by name, case-insensitively.
func (st *Store) ListTemplates(ctx context.Context, userID int64) ([]Template, error) {
	rows, err := st.db.QueryContext(ctx, `SELECT `+templateColumns+`
		FROM journal_templates WHERE user_id = ? ORDER BY name COLLATE NOCASE, id`, userID)
	if err != nil {
		return nil, fmt.Errorf("journal: list templates: %w", err)
	}
	defer rows.Close()
	var out []Template
	for rows.Next() {
		t, err := scanTemplate(rows)
		if err != nil {
			return nil, fmt.Errorf("journal: list templates: %w", err)
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("journal: list templates: %w", err)
	}
	return out, nil
}

// Template returns one of userID's templates; ErrNotFound if it is missing
// or somebody else's.
func (st *Store) Template(ctx context.Context, userID, id int64) (Template, error) {
	t, err := scanTemplate(st.db.QueryRowContext(ctx, `SELECT `+templateColumns+`
		FROM journal_templates WHERE id = ? AND user_id = ?`, id, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return Template{}, ErrNotFound
	}
	if err != nil {
		return Template{}, fmt.Errorf("journal: template: %w", err)
	}
	return t, nil
}

// CreateTemplate stores a new template for userID and returns its id.
func (o *Ops) CreateTemplate(ctx context.Context, userID int64, f TemplateFields) (int64, error) {
	now := formatTime(o.now())
	res, err := o.tx.ExecContext(ctx, `INSERT INTO journal_templates
		(user_id, name, body, default_tags, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		userID, f.Name, f.Body, strings.Join(f.Tags, ", "), now, now)
	if err != nil {
		return 0, fmt.Errorf("journal: create template: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("journal: create template: %w", err)
	}
	return id, nil
}

// CreateTemplate is Ops.CreateTemplate in its own transaction, returning the
// stored template.
func (st *Store) CreateTemplate(ctx context.Context, userID int64, f TemplateFields) (Template, error) {
	var id int64
	err := st.Do(ctx, func(o *Ops) (err error) { id, err = o.CreateTemplate(ctx, userID, f); return })
	if err != nil {
		return Template{}, err
	}
	return st.Template(ctx, userID, id)
}

// UpdateTemplate replaces one of userID's templates' name, text and tags;
// ErrNotFound if it is missing or somebody else's.
func (st *Store) UpdateTemplate(ctx context.Context, userID, id int64, f TemplateFields) (Template, error) {
	res, err := st.db.ExecContext(ctx, `UPDATE journal_templates
		SET name = ?, body = ?, default_tags = ?, updated_at = ? WHERE id = ? AND user_id = ?`,
		f.Name, f.Body, strings.Join(f.Tags, ", "), formatTime(st.now()), id, userID)
	if err != nil {
		return Template{}, fmt.Errorf("journal: update template: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return Template{}, fmt.Errorf("journal: update template: %w", err)
	} else if n == 0 {
		return Template{}, ErrNotFound
	}
	return st.Template(ctx, userID, id)
}

// DeleteTemplate removes one of userID's templates; ErrNotFound if it is
// missing or somebody else's.
func (st *Store) DeleteTemplate(ctx context.Context, userID, id int64) error {
	res, err := st.db.ExecContext(ctx, `DELETE FROM journal_templates WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return fmt.Errorf("journal: delete template: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return fmt.Errorf("journal: delete template: %w", err)
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}
