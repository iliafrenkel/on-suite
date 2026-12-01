-- J3: templates (spec §6, 0003_templates.sql).
--
-- A user's own starting points for a new entry. The four built-in starters
-- live in code (prompts.go) and are never stored here. body is the text the
-- composer is filled with; default_tags is the parsed tags joined with ", ",
-- split back with ParseTags when read. created_at and updated_at are
-- db.FormatTime values. Names need not be unique. Deleting a user takes
-- their templates with them.
CREATE TABLE journal_templates (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id      INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name         TEXT    NOT NULL,
    body         TEXT    NOT NULL,
    default_tags TEXT    NOT NULL DEFAULT '',
    created_at   TEXT    NOT NULL,
    updated_at   TEXT    NOT NULL
) STRICT;

CREATE INDEX idx_journal_templates_user ON journal_templates (user_id, name);
