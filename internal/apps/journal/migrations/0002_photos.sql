-- J2: photos (spec §6, 0002_photos.sql).
--
-- A photo is uploaded as soon as it is picked in the composer, before its
-- entry is saved, so entry_id is nullable: NULL is a staged upload waiting
-- for its Save (a deviation from the spec's NOT NULL). Save attaches it;
-- the daily "purge unsaved journal photos" job deletes staged rows a day
-- after created_at. Deleting an entry takes its photos with it.
--
-- bytes is always a JPEG (long edge <= 2048 px, <= 1 MB, no EXIF), so there
-- is no content type column; width and height are of bytes, after
-- orientation. exif_* is what the original upload carried, for the
-- composer's "Photo has date & place" offer; exif_taken_at is a
-- db.FormatTime, and exif_lat/exif_lng are both set or both NULL.
CREATE TABLE journal_photos (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    entry_id      INTEGER REFERENCES journal_entries (id) ON DELETE CASCADE,
    user_id       INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    position      INTEGER NOT NULL DEFAULT 0,
    caption       TEXT    NOT NULL DEFAULT '',
    width         INTEGER NOT NULL,
    height        INTEGER NOT NULL,
    sha256        TEXT    NOT NULL, -- hex, of bytes
    bytes         BLOB    NOT NULL,
    thumb         BLOB    NOT NULL, -- JPEG, long edge <= 640 px
    exif_taken_at TEXT,
    exif_lat      REAL,
    exif_lng      REAL,
    created_at    TEXT    NOT NULL
) STRICT;

CREATE INDEX idx_journal_photos_entry ON journal_photos (entry_id, position, id);
-- For the staged-photo purge.
CREATE INDEX idx_journal_photos_staged ON journal_photos (created_at) WHERE entry_id IS NULL;
