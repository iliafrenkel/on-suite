-- J1: entries, tags and full-text search (spec §6, 0001_entries.sql).
--
-- entry_at is the moment the entry is about, a 30-char UTC db.FormatTime;
-- entry_date is that moment in the server's local zone, YYYY-MM-DD, computed
-- by the store whenever entry_at is written. Streaks, the calendar and On
-- This Day key on entry_date, so no query ever derives a day from entry_at.
-- deleted_at NULL is a live entry; a timestamp puts it in the trash.
CREATE TABLE journal_entries (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id       INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    title         TEXT    NOT NULL DEFAULT '',
    body          TEXT    NOT NULL,
    mood          TEXT    NOT NULL DEFAULT '' CHECK (mood IN ('', 'great', 'good', 'steady', 'low', 'rough')),
    location_name TEXT    NOT NULL DEFAULT '',
    latitude      REAL,
    longitude     REAL,
    word_count    INTEGER NOT NULL DEFAULT 0,
    entry_at      TEXT    NOT NULL,
    entry_date    TEXT    NOT NULL,
    deleted_at    TEXT,
    created_at    TEXT    NOT NULL,
    updated_at    TEXT    NOT NULL
) STRICT;

CREATE INDEX idx_journal_entries_user_date ON journal_entries (user_id, entry_date DESC, entry_at DESC) WHERE deleted_at IS NULL;
-- Month-and-day, for On This Day.
CREATE INDEX idx_journal_entries_user_md ON journal_entries (user_id, substr(entry_date, 6, 5), entry_date DESC) WHERE deleted_at IS NULL;
CREATE INDEX idx_journal_entries_trash ON journal_entries (user_id, deleted_at) WHERE deleted_at IS NOT NULL;

CREATE TABLE journal_tags (
    id      INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name    TEXT    NOT NULL,
    UNIQUE (user_id, name)
) STRICT;

CREATE TABLE journal_entry_tags (
    entry_id INTEGER NOT NULL REFERENCES journal_entries (id) ON DELETE CASCADE,
    tag_id   INTEGER NOT NULL REFERENCES journal_tags (id) ON DELETE CASCADE,
    PRIMARY KEY (entry_id, tag_id)
) STRICT;

CREATE INDEX idx_journal_entry_tags_tag ON journal_entry_tags (tag_id, entry_id);

-- Full-text search over an entry's title, body, place and tags. The spec
-- (§6) lists title, body and place only; indexing tags too is a small
-- widening so that ?q=commute finds a tagged entry.
--
-- A regular FTS5 table with its own copy of the text, as ON Books'
-- books_search is (internal/apps/books/migrations/0005_search.sql): tags
-- come from other tables, which external content can't express. rowid is
-- the entry id. Only the triggers below write to it, so every change lands
-- in the same transaction as the write that caused it. prefix='2 3 4' lets
-- a search match a word still being typed.
--
-- The index never looks at deleted_at: trashed entries stay indexed, so a
-- restore needs no reindexing, and queries filter them out.
CREATE VIRTUAL TABLE journal_search USING fts5(
    title, body, location_name, tags,
    tokenize='unicode61', prefix='2 3 4'
);

CREATE TRIGGER journal_search_ai AFTER INSERT ON journal_entries BEGIN
    INSERT INTO journal_search (rowid, title, body, location_name, tags)
    VALUES (new.id, new.title, new.body, new.location_name, '');
END;

-- Only the indexed columns: trashing, mood and touch leave the index alone.
CREATE TRIGGER journal_search_au AFTER UPDATE OF title, body, location_name ON journal_entries BEGIN
    UPDATE journal_search
       SET title = new.title, body = new.body, location_name = new.location_name
     WHERE rowid = new.id;
END;

CREATE TRIGGER journal_search_ad AFTER DELETE ON journal_entries BEGIN
    DELETE FROM journal_search WHERE rowid = old.id;
END;

-- A tag change rebuilds its entry's whole tags column.
CREATE TRIGGER journal_search_tag_ai AFTER INSERT ON journal_entry_tags BEGIN
    UPDATE journal_search SET tags = COALESCE((
        SELECT group_concat(t.name, ' ')
          FROM journal_entry_tags et JOIN journal_tags t ON t.id = et.tag_id
         WHERE et.entry_id = new.entry_id), '')
     WHERE rowid = new.entry_id;
END;

CREATE TRIGGER journal_search_tag_ad AFTER DELETE ON journal_entry_tags BEGIN
    UPDATE journal_search SET tags = COALESCE((
        SELECT group_concat(t.name, ' ')
          FROM journal_entry_tags et JOIN journal_tags t ON t.id = et.tag_id
         WHERE et.entry_id = old.entry_id), '')
     WHERE rowid = old.entry_id;
END;
