# ON Journal — Design Specification

- **Date:** 2026-12-01
- **Status:** Draft for review (revision 2)
- **App ID / Name:** `journal` / `ON Journal`
- **Summary:** A private daily journal with calm editorial presentation, prompts, photos, and habit stats.
- **Mockups:** [2026-12-01-on-journal-mockups.html](2026-12-01-on-journal-mockups.html)

---

## 1. Purpose & Design Intent

**Why we're building ON Journal:**
ON Journal is a strictly private, self-hosted personal journal designed to make daily journaling effortless and genuinely rewarding. Paper notebooks feel wonderful, but they aren't always within reach — and most digital journaling apps feel clinical or utilitarian. ON Journal brings the warmth, calm typography, and tactile pleasure of a favourite paper notebook to the web, removing friction so you can capture a two-line moment from your phone or settle into a long-form essay, and making it a joy to read back over time.

**Core principles:**
- **Presentation first:** Reading and writing must feel calm, generous, and editorial — never like a database form.
- **Low friction daily habit:** Capturing a short moment takes seconds; gentle habit cues (calendar, streaks, On This Day, prompts, mood check-ins) encourage consistency without guilt.
- **Words first, photos illustrate:** A photo is an illustration for an entry, not an archive. Photos are downscaled on upload and originals are not kept — ON Journal is not photo storage.
- **Strictly private and portable:** Per-user private storage with zero sharing or public links, paired with a clean Markdown + JSON archive that ON Journal can import back.
- **Native to ON Suite:** Single Go binary, single SQLite file, zero Node/npm build step, strict CSP, HTMX + small vanilla JS, and full alignment with the Braun Folio visual system.

---

## 2. Scope & Milestones

The app is built in six milestones, each one PR with its own plan (the pattern that worked for Books B1–B5, Later L0–L4 and Focus F1–F4). Each milestone leaves the app usable.

| Milestone | Delivers |
|---|---|
| **J1 — Write & read** | App skeleton, migrations, identity colour + icon, shared Markdown renderer, timeline, quick-capture, composer (title, date/time, tags, draft autosave, preview), reading view, tags + FTS5 search, trash + purge job, admin stats, user guide |
| **J2 — Photos & place** | Photo upload with downscaling, EXIF date/GPS/orientation, hero/grid/lightbox, photo management, location capture (manual, browser geolocation, photo GPS) |
| **J3 — Blank page** | Rotating prompts, built-in + custom templates, mood check-in |
| **J4 — Look back** | Calendar, Stats (streaks, heatmap, mood breakdown), On This Day |
| **J5 — Archive & assistant** | Journal archive ZIP export + import, `app.Exporter`, MCP tools and scopes |
| **J6 — Map** | Interactive map of geolocated entries (see below) |

### Deferred to J6
- **Interactive Map View (`/journal/map`):** Browsing geolocated entries on an OpenStreetMap slippy map (vendored Leaflet + configurable tile URL + CSP allowance for tile hosts). J2 already captures and stores coordinates, so entries are map-ready when J6 lands. J6 gets its own short spec once J1–J5 have shipped.

### Non-Goals
- No household sharing, collaborative journals, or public share links.
- No audio, video, PDF, or arbitrary file attachments (images only).
- No keeping original photos — only the downscaled copy is stored.
- No third-party journal importers (Day One / Apple Journal). ON Journal imports only its own archive.
- No reverse-geocoding API calls (coordinates and manual place names are stored independently).
- No built-in LLM features (AI reflection happens through MCP with the user's own assistant).
- No MCP edit or delete tools.
- No dedicated Hebrew/right-to-left font. Hebrew text falls back to the system font; direction is handled with `dir="auto"` (§4.2).

---

## 3. Visual Direction, Navigation & Views

All views are drawn in the [mockups](2026-12-01-on-journal-mockups.html). The mockups show layout and hierarchy; `app.css` tokens are authoritative for colour.

### 3.1 Braun Folio Editorial Identity
ON Journal sits on the **editorial print** pole of Braun Folio:
- **Surfaces & Ink:** Inherits Braun Folio Alabaster Stone (`--c-bg` `#f4f1ea` / `--c-bg-subtle` `#fbf9f5`) in Light mode and Warm Obsidian (`#151412` / `#1d1b18`) in Dark mode.
- **Typography:**
  - `IBM Plex Serif` (`--font-display`) for page headings, entry titles, and date headers.
  - `Source Serif 4` (`--font-body`) for entry prose and the distraction-free composer (`--measure`, generous line-height).
  - `IBM Plex Sans` (`--font-ui`) for controls, sub-navigation, forms, and tag chips.
  - `IBM Plex Mono` (`--font-mono`) for month/day kickers, timestamps, coordinates, and tabular stats.
- **App Identity Colour:** All eight existing swatches are taken (`notes` amber, `paste` blue, `reader` coral, `later` purple, `books` green, `flash` pink, `focus` teal, `admin` gray — `internal/ui/icons.go` `appColors`). Journal adds a ninth shared swatch class, **`swatch-c-wine`** (Deep Burgundy / Oxblood, around `#8c3348`; dark-theme `--swatch-line` around `#d97c91`), following the identity-colour rules in `2026-10-13-app-identity-colours-design.md` §6: `--swatch-line` must reach 3:1 on `--swatch-soft` and on the page/sidebar surfaces in both themes. Exact values are settled in J1 with the same contrast audit as #556. Map `"journal": "wine"` in `appColors` and add a `journal` icon (an open notebook with a ribbon) to `icons.go`.
- **Primary CTA:** Chamfered Signal Vermilion **New entry** button in the header (`--c-accent-attention`).

### 3.2 Sub-Navigation
A clean hairline sub-nav bar inside `/journal/`:
- **Journal** (`/journal/`) — Editorial timeline (default)
- **Calendar** (`/journal/calendar`) — Monthly calendar & day view (J4)
- **Stats** (`/journal/stats`) — Streaks, heatmap, totals, mood breakdown (J4)
- **Templates** (`/journal/templates`) — Built-in & custom templates (J3)
- Right-aligned utility controls: compact **Search** input, **Tag** filter selector, and a **⋯** menu with **Trash** (`/journal/trash`) and **Export / Import** (`/journal/archive`).

Tabs appear as their milestone lands; there are no "coming soon" placeholders.

### 3.3 Views
1. **Editorial Timeline (`/journal/`):**
   - **On This Day strip (J4):** Shown quietly at the top when entries exist for today's month/day in **earlier years**. Hidden entirely when there are none — there is no fallback to earlier months, so a journal younger than a year simply has no strip. Dismissible for the session.
   - **Quick-capture bar:** A lightweight inline box (*"Write a moment…"*) directly above the stream with optional mood chips (J3), a photo attach button (J2), submit button, and an *"Open full editor →"* link. Submits via HTMX (with full progressive enhancement fallback) and prepends the new entry cleanly.
   - **Date-grouped stream:** Entries ordered newest-first (`entry_date DESC, entry_at DESC`), grouped under monospaced month kickers (`DECEMBER 2026`) and day markers (`TUE 01`).
     - **Short entries** (no title and ≤ 400 characters) render *in full* directly in the timeline so scrolling reads like a real diary page.
     - **Long-form entries** (titled or > 400 characters) display their title, metadata (time, mood, location, tags), lead photo thumbnail (if any), and a clean excerpt with a **"Read entry →"** link to `/journal/{id}`.
   - Supports filtering by `?q=` (FTS5 search), `?tag=`, `?mood=`, `?date=YYYY-MM-DD` (all combinable), and cursor pagination (*"Older entries"*).

2. **Entry Reading View (`/journal/{id}`):**
   - Centered `--measure` editorial column in `Source Serif 4`.
   - Top metadata kicker: formatted date, time, mood pill (if set), and location (if set).
   - Photo presentation: 1 photo renders as a full-width editorial hero with caption; 2+ photos render in a crisp `1px` hairline grid of thumbnails. Clicking any photo opens a lightweight built-in `<dialog>` lightbox showing the full (downscaled) image.
   - Quiet footer with clickable tag pills (filtering the timeline), word count, and two **icon-only** buttons at the right: **Edit** (the suite's `edit` pencil icon) and **Move to trash** (`trash` icon). They stay faint (`--c-text-faint`) until hovered or focused, so they keep out of the way of the reading; each has an `aria-label` and a `title` tooltip. Moving to trash needs no confirmation (it is undoable); the notice offers **Undo**.

3. **Calendar (`/journal/calendar?month=YYYY-MM`) — J4:**
   - Month navigation (`← Prev` / `Today` / `Next →`) and a `1px` hairline 7-column calendar grid (weeks start Monday, as in Focus).
   - Days with entries show an entry-count indicator and subtle burgundy highlight; clicking a day loads that day's entries directly below the calendar (via HTMX swap or query param `?date=YYYY-MM-DD`).

4. **Stats (`/journal/stats`) — J4:**
   - Tabular `IBM Plex Mono` summary cards: **Current streak** (days), **Longest streak** (days), **Days written this month**, **Total entries**, and **Total words**.
   - **Activity heatmap:** a week × weekday hairline grid rendered in pure HTML/CSS (no charting library), shaded by daily writing activity, with accessible labels. 52 weeks on wide screens; below 640px it shows the last 26 weeks so it fits a phone without horizontal scrolling.
   - **Mood breakdown:** Horizontal hairline bars showing mood distribution over the last 30 days and all-time.
   - Tone is warm and encouraging — celebrating consistency and days written rather than punishing missed days.

5. **Trash (`/journal/trash`):**
   - Lists trashed entries newest-trashed first, each with date, title or excerpt, and *"Deleted forever in N days"*.
   - Per-entry **Restore** and **Delete forever** (confirmation), plus **Empty trash** (confirmation).
   - A quiet note explains that entries in the trash are deleted forever after 20 days.

---

## 4. Writing Experience, Simple Markdown & Blank-Page Helpers

### 4.1 Distraction-Free Composer (`/journal/new` & `/journal/{id}/edit`)
The composer is a sheet of paper: the title and the words are visible, everything else is out of sight until asked for. See mockups §3 for its three states.

- **Paper canvas:** a centred `--measure` column on `--c-bg-subtle`. The title and the body are **borderless** — no boxed inputs — set in `IBM Plex Serif` and `Source Serif 4` (17px, generous line-height). The body is an auto-growing `<textarea>` styled to look like the page itself.
- **Optional title:** placeholder *"Title, if you like"*. Never required.
- **Meta line:** under the title, one quiet mono line with the entry's date and time (*"TUE 1 DEC 2026 · 21:12"*) and a **Details ▸** toggle. When the panel is closed and something is set, the toggle shows a summary instead (*"Steady · 2 tags · 1 photo"*). A restored draft adds *"Draft restored · Discard"* to the same line rather than a banner.
- **Details panel** (collapsed by default; a `<details>` element, so it works without JS): one hairline-bounded label/value grid holding
  - **When** — editable date (`YYYY-MM-DD`) and time (`HH:MM`), defaulting to now in server local time (§6, Days). Changing them backdates the entry.
  - **Mood** — the five mood chips (J3).
  - **Tags** — comma-separated or chip-assisted input with `<datalist>` suggestions.
  - **Place** — place name plus an icon-only **Use current location** (pin) button (J2).
  - **Template** — the template picker (J3).
  - **Photos** — thumbnails, an add tile, and the EXIF *"Photo has date & place — Apply"* chip (J2).
  The panel opens by itself when a validation error is inside it. On `/journal/{id}/edit` it starts closed too; the summary tells you what is set.
- **Formatting bar on demand:** hidden at rest. It fades in at the top of the page while the body textarea has focus and fades out when focus leaves the composer (`prefers-reduced-motion`: no fade, just show/hide). On phones it sits just above the on-screen keyboard. Keyboard shortcuts work whether or not it is visible. Without JS the bar is simply not shown — Markdown is typed directly.
- **Bottom line:** icon-only **Add photo** and **Preview** (eye) buttons on the left; **Cancel** (a quiet link) and the Vermilion **Save entry** on the right. In full-screen mode the left side shows a live word count and when the draft was last saved instead.
- **Full-screen writing mode:** an icon-only **Full screen** button (the suite's `expand` icon) at the top right. It hides the suite sidebar, header and footer (a class on `<body>`, the same technique as the Focus runner and the Later reader) and leaves only the page. **Esc** or the **Leave full screen** icon returns. The choice is remembered per browser in `localStorage` (`journal:fullscreen`) and is purely presentational — not the browser Fullscreen API, so no permission prompt and nothing breaks on iOS.
- **Local draft autosave:** `journal.js` saves unsaved composer fields to `localStorage` keyed by `journal:draft:new` or `journal:draft:<id>`. Saving or discarding clears the draft.

### 4.2 Simple Markdown
- **Supported syntax:** Headings (`#`, `##`, `###`), **bold**, *italic*, unordered & ordered lists, blockquotes (`>`), inline code, links (`[text](url)`), and horizontal rules (`---`). Raw HTML in input is stripped.
- **Editing ergonomics:**
  - On-demand formatting bar (§4.1: `B`, `I`, `H`, `Quote`, `List`, `Numbered list`, `Link`) that wraps/inserts Markdown at the textarea selection.
  - Keyboard shortcuts: `Ctrl/Cmd+B` (bold), `Ctrl/Cmd+I` (italic), `Ctrl/Cmd+K` (link).
  - **Preview:** the icon-only **Preview** (eye) button posts the raw Markdown via HTMX to `POST /journal/preview` and swaps in the exact server-rendered HTML used by the reading view; pressing it again returns to writing.
- **Text direction:** The title input, body textarea, and every rendered block element (`p`, `li`, `blockquote`, headings) carry `dir="auto"`, so a Hebrew paragraph reads right-to-left inside an otherwise English entry. No Hebrew webfont is added; Hebrew uses the system serif fallback.
- **Backend renderer (`internal/platform/markdown`):** see §8.2. This is a deliberate widening of the goldmark containment rule, recorded here:
  - **Why goldmark, not the Notes renderer:** Notes' hand-written renderer (`internal/apps/notes/markdown.go`) is inline-only — it renders single outline lines. Journal needs block structure (headings, lists, blockquotes, rules) across multi-paragraph essays, which is exactly what goldmark does well. goldmark is already a vetted dependency (`go.mod`, #309). Notes keeps its own renderer; moving Notes over is not part of this work.
  - `TestGoldmarkIsContained` is updated to allow exactly `internal/platform/help/pages.go` and `internal/platform/markdown/markdown.go`. Help keeps its own goldmark use (it needs heading IDs for its table of contents).
  - bluemonday is already used by `internal/platform/article/sanitize.go`; the new package uses its own strict policy (§8.2).

### 4.3 Blank-Page Helpers (J3)
1. **Quiet Rotating Prompt:**
   - Curated built-in list of ~60 grounded journaling prompts in `prompts.go` (grouped across observation, reflection, gratitude, memory, and perspective).
   - Opening `/journal/new` shows one prompt above the title as a single **borderless** italic line in `--c-text-dim` — no card, no box. Beside it, three faint **icon-only** buttons, each with an `aria-label` and tooltip: **Use this prompt** (`plus` — inserts the prompt as a `> ` blockquote at the top of the body), **Another prompt** (`shuffle` — `GET /journal/prompt?exclude=...` via HTMX), and **Dismiss prompt** (`close`).
2. **Reusable Templates (`/journal/templates`):**
   - 4 built-in starter templates (immutable defaults always available in the picker):
     - *Evening Check-in* (What went well / What challenged me / One thing for tomorrow)
     - *Morning Pages* (What's on my mind / Top focus for today)
     - *Three Good Things* (3 numbered prompts for gratitude)
     - *Weekly Reflection* (Highlights / Lessons / Looking ahead)
   - Users can create, edit, and delete their own custom templates (`name`, `body`, `default_tags`) under `/journal/templates`.
   - The composer includes a compact **Template** selector; applying a template fills the body (and appends `default_tags`), confirming first if the body already has text.
3. **Quick Mood Check-in:**
   - Optional 5-state selector: `great` (*Great*), `good` (*Good*), `steady` (*Steady*), `low` (*Low*), `rough` (*Rough*).
   - Rendered as calm, restrained typographic chips (radio inputs styled as pills, toggleable back to unset) in both the quick-capture bar and the full composer.

---

## 5. Photos, Location, Trash & Archive

### 5.1 Photo Attachments (J2)
Photos illustrate an entry; they are not an archive. Every upload is downscaled and re-encoded, and the original is discarded.

- **Accepted input:** `image/jpeg`, `image/png`, `image/webp`, and `image/gif`, verified by magic-byte sniffing (`http.DetectContentType`). The upload request is capped at **20 MB per photo** — enough for a phone camera original — and rejected with `422` above that. Maximum **10 photos per entry**.
- **Processing (`photo.go`), in order:**
  1. Read EXIF from JPEG input (§ below): `DateTimeOriginal`, GPS, and `Orientation`.
  2. Decode (stdlib `image/jpeg`, `image/png`, `image/gif` — first frame only, so animated GIFs become still — and `golang.org/x/image/webp`).
  3. Apply the EXIF orientation (rotate/flip), so phone photos are upright once EXIF is gone.
  4. Flatten any transparency onto the paper colour (`#fbf9f5`).
  5. Scale so the long edge is at most **2048 px** (never upscale), using `golang.org/x/image/draw` CatmullRom.
  6. Encode as **JPEG**, starting at quality 85 and stepping down (85 → 75 → 65), then at 1600 px if still needed, until the result is **≤ 1 MB**. If it can't get under 1 MB, reject with `422` (in practice this doesn't happen for photos).
  7. Make a **thumbnail**: long edge 640 px, JPEG quality 80 (typically 40–80 KB), used by the timeline and photo grids.
  - The stored JPEG carries **no EXIF**: location, camera and time metadata are never stored inside the image. What the user chooses to keep goes onto the entry (location chip below).
  - **Dependency:** `golang.org/x/image` (Go project, `draw` + `webp`) is new to `go.mod`. It is contained to `internal/apps/journal/photo.go` by a new `TestXImageIsContained` arch test, the same way go-fsrs and go-readability are.
- **Storage:** `journal_photos` stores `bytes` (≤ 1 MB JPEG) and `thumb` as `BLOB`s, linked to `entry_id` (`ON DELETE CASCADE`) and `user_id`. Photos are included automatically in `onsuite backup`. Ten photos is at most ~10.8 MB per entry; a typical illustrated entry adds 300–700 KB.
- **Serving (`GET /journal/photos/{id}` and `GET /journal/photos/{id}/thumb`):**
  - Verifies the photo exists **and** belongs to the signed-in user; otherwise returns `404` (never confirms another user's photo ID). Photos of trashed entries are still served to their owner (the trash view and restore need them).
  - Sets `Content-Type: image/jpeg`, `ETag` (SHA-256 hex of the stored bytes), `Cache-Control: private, max-age=86400`, `X-Content-Type-Options: nosniff`, and honours `If-None-Match` with `304 Not Modified`.
- **Management:** Photos can be attached during entry creation or edited later (add, update caption, reorder, remove).
- **Pure-Go EXIF Extraction (`exif.go`):**
  - Zero-dependency JPEG APP1 EXIF parser reading `Orientation` (tag `0x0112`), `DateTimeOriginal` (tag `0x9003`) and GPS latitude/longitude (`GPSLatitude`, `GPSLatitudeRef`, `GPSLongitude`, `GPSLongitudeRef`) when present. Malformed EXIF is ignored, never an upload error.
  - Date and GPS are kept on `journal_photos` (`exif_taken_at`, `exif_lat`, `exif_lng`) only so the composer can offer them.
  - When an uploaded photo has EXIF date or GPS, the composer shows a non-intrusive one-click chip (*"Photo has date & location — apply to entry?"*) so the user opts in explicitly.

### 5.2 Location Capture (J2)
- Each entry stores optional `location_name` (up to 120 chars), `latitude` (`-90..90`), and `longitude` (`-180..180`).
- **Capture paths:**
  1. Manual place name input (e.g. *"Home"*, *"Melbourne"*, *"Kyoto"*).
  2. **"Use current location"** button calling `navigator.geolocation.getCurrentPosition`, populating hidden/editable lat/lng inputs with clear status feedback on permission denial or error.
  3. One-click apply from photo EXIF GPS.
- Coordinates can be cleared at any time with a *"Clear coordinates"* control.

### 5.3 Trash (J1)
- **Move to trash** sets `deleted_at` on the entry; nothing is removed. The notice after trashing offers **Undo**.
- A trashed entry is excluded from **everything** except the Trash view: timeline, reading view (`404`), search, tag counts and suggestions, calendar, stats and streaks, On This Day, MCP tools, and the archive export.
- **Restore** clears `deleted_at`. **Delete forever** and **Empty trash** remove rows immediately (photos cascade; tags left unused are pruned).
- **Purge job:** Journal implements `app.Scheduler` with one daily job, *"purge journal trash"* — *"Permanently deletes journal entries that have been in the trash for more than 20 days."* — which deletes entries with `deleted_at` older than 20 days and prunes orphan tags in the same transaction. It appears on `/admin/jobs` with **Run now** like the other jobs. Deleting forever is the only path to permanent removal besides account deletion.

### 5.4 Privacy, Export & Import (J5)
- **Strictly private:** Every route is mounted with `Router.Handle` (zero `Router.Public` routes). Every store query filters explicitly by `user_id`.
- **Admin stats:** `Stats()` reports counts only — users with a journal, entries, photos, and photo storage in MB. Never titles, bodies, tags, or places.
- **Platform export (`app.Exporter`):** `Export(ctx, db, userID)` returns the user's entries (with tags, mood, location, and photo metadata) and custom templates as JSON for `onsuite export`. Photo bytes are not included (as with other apps' platform exports); the in-app archive carries them.
- **Journal archive (`GET /journal/archive/export`):** one download, `journal-export.zip` (a generic name, never derived from titles), containing:
  - `journal.json` — the complete structured export: entries (with tags, mood, location, coordinates, photo list with captions and positions), custom templates, and a format `version`.
  - `entries/YYYY-MM-DD-<id>.md` — one readable Markdown file per entry, with YAML frontmatter (`date`, `time`, `title`, `mood`, `tags`, `location`, `coordinates`), the raw Markdown body, and relative image links (`![caption](../photos/<id>.jpg)`).
  - `photos/<id>.jpg` — every attached photo (the stored ≤ 1 MB JPEG).
  - Trashed entries are not exported.
- **Import (`POST /journal/archive/import`):** accepts a Journal archive ZIP and reads `journal.json` plus `photos/` (the `entries/*.md` files are for humans and other tools; import ignores them).
  - Every imported entry and template is **created new** for the signed-in user — ids are never reused. Photos are re-validated (size, type) but not re-processed.
  - Duplicate protection: an entry whose `entry_at`, `title` and `body` exactly match an existing (non-trashed) entry is skipped, so importing the same archive twice is harmless.
  - Runs in one transaction; a malformed archive changes nothing and reports a clear error. A summary notice reports created / skipped counts.
  - Upload cap: 200 MB.

---

## 6. Data Model

All tables are prefixed with `journal_` and created by forward-only SQL migrations in `internal/apps/journal/migrations/`. J1 creates entries, tags and FTS; J2 adds photos; J3 adds templates.

```sql
-- 0001_entries.sql (J1)
CREATE TABLE journal_entries (
    id            INTEGER PRIMARY KEY,
    user_id       INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title         TEXT    NOT NULL DEFAULT '',
    body          TEXT    NOT NULL,
    mood          TEXT    NOT NULL DEFAULT '' CHECK (mood IN ('', 'great', 'good', 'steady', 'low', 'rough')),
    location_name TEXT    NOT NULL DEFAULT '',
    latitude      REAL,
    longitude     REAL,
    word_count    INTEGER NOT NULL DEFAULT 0,
    entry_at      TEXT    NOT NULL, -- 30-char UTC db.TimeLayout
    entry_date    TEXT    NOT NULL, -- YYYY-MM-DD, entry_at in server local time
    deleted_at    TEXT,             -- NULL = live; 30-char UTC db.TimeLayout = in trash
    created_at    TEXT    NOT NULL, -- 30-char UTC db.TimeLayout
    updated_at    TEXT    NOT NULL  -- 30-char UTC db.TimeLayout
);

CREATE INDEX idx_journal_entries_user_date ON journal_entries(user_id, entry_date DESC, entry_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX idx_journal_entries_user_md   ON journal_entries(user_id, substr(entry_date, 6, 5), entry_date DESC) WHERE deleted_at IS NULL;
CREATE INDEX idx_journal_entries_trash     ON journal_entries(user_id, deleted_at) WHERE deleted_at IS NOT NULL;

CREATE TABLE journal_tags (
    id      INTEGER PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name    TEXT    NOT NULL,
    UNIQUE(user_id, name)
);

CREATE TABLE journal_entry_tags (
    entry_id INTEGER NOT NULL REFERENCES journal_entries(id) ON DELETE CASCADE,
    tag_id   INTEGER NOT NULL REFERENCES journal_tags(id) ON DELETE CASCADE,
    PRIMARY KEY (entry_id, tag_id)
);

CREATE INDEX idx_journal_entry_tags_tag ON journal_entry_tags(tag_id, entry_id);

CREATE VIRTUAL TABLE journal_entries_fts USING fts5(
    title,
    body,
    location_name,
    content='journal_entries',
    content_rowid='id',
    tokenize='unicode61'
);
-- + AFTER INSERT / AFTER DELETE / AFTER UPDATE triggers keeping it in sync.

-- 0002_photos.sql (J2)
CREATE TABLE journal_photos (
    id            INTEGER PRIMARY KEY,
    entry_id      INTEGER NOT NULL REFERENCES journal_entries(id) ON DELETE CASCADE,
    user_id       INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    position      INTEGER NOT NULL DEFAULT 0,
    caption       TEXT    NOT NULL DEFAULT '',
    width         INTEGER NOT NULL,
    height        INTEGER NOT NULL,
    sha256        TEXT    NOT NULL, -- of bytes
    bytes         BLOB    NOT NULL, -- JPEG, long edge <= 2048 px, <= 1 MB, no EXIF
    thumb         BLOB    NOT NULL, -- JPEG, long edge <= 640 px
    exif_taken_at TEXT,
    exif_lat      REAL,
    exif_lng      REAL,
    created_at    TEXT    NOT NULL
);

CREATE INDEX idx_journal_photos_entry ON journal_photos(entry_id, position, id);

-- 0003_templates.sql (J3)
CREATE TABLE journal_templates (
    id           INTEGER PRIMARY KEY,
    user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name         TEXT    NOT NULL,
    body         TEXT    NOT NULL,
    default_tags TEXT    NOT NULL DEFAULT '',
    created_at   TEXT    NOT NULL,
    updated_at   TEXT    NOT NULL
);

CREATE INDEX idx_journal_templates_user ON journal_templates(user_id, name);
```

- **Content type is always JPEG** after processing, so `journal_photos` has no `content_type` column; `width`/`height` let the templates set image dimensions and avoid layout shift.
- **Search and trash:** FTS rows stay in sync with all entries, trashed or not; every search query joins back to `journal_entries` and filters `deleted_at IS NULL`. Restoring an entry therefore needs no reindexing.
- **Search scope:** FTS covers title, body, and place name. Tags are not in the index; the `?tag=` filter combines with `?q=` instead.
- **Timestamps:** `entry_at`, `deleted_at`, `created_at`, `updated_at`, and `exif_taken_at` always use `db.FormatTime` / `db.ParseTime` (30-char UTC `db.TimeLayout`).
- **Days:** Like Focus, Reader and Flash, days are counted in **server local time** (`time.Local`). `entry_date` is always computed from `entry_at` in `time.Local` when an entry is written — from the composer's date/time inputs, from quick-capture (now), or from MCP. Streaks, the calendar, the heatmap and On This Day all key on `entry_date`, so the web UI and MCP always agree on which day an entry belongs to. There is no browser-supplied day and no UTC default anywhere.
- **Tag normalization:** Trimmed, lowercased, deduplicated; unused `journal_tags` rows are pruned when no entries reference them (including when the purge job deletes entries).

---

## 7. MCP Integration (Capture & Reflection Only) — J5

ON Journal implements `app.ToolProvider` (`Tools(deps app.Deps) []app.Tool`). Two scopes are added to `internal/platform/oauth`: `journal:read` and `journal:write`. They work with personal tokens like the other apps' scopes.

All tools ignore trashed entries. "Today" always means today in server local time (§6, Days).

### Read Tools (`journal:read`, `ReadOnly: true`)
1. **`journal_list`** — Lists recent entries for the user.
   - Inputs: `from_date` (`YYYY-MM-DD`, optional), `to_date` (`YYYY-MM-DD`, optional), `tag` (optional), `mood` (optional), `limit` (default 20, max 50).
   - Returns: Entry IDs, dates/times, titles, mood, tags, location name, photo count, and short excerpts.
2. **`journal_get`** — Reads a single entry in full.
   - Inputs: `id` (required).
   - Returns: Full Markdown body and all metadata, plus photo captions (not images). Returns `app.ToolError` if not found, trashed, or not owned by the user.
3. **`journal_search`** — Full-text search across the user's entries.
   - Inputs: `query` (required), `tag` (optional), `limit` (default 20, max 50).
   - Returns: Matching entries with IDs, dates, titles, and snippets.
4. **`journal_on_this_day`** — Returns entries from the same calendar month/day in earlier years.
   - Inputs: `date` (`YYYY-MM-DD`, optional — defaults to today).
5. **`journal_stats`** — Returns current streak, longest streak, days written this month/year, total entries, total words, and recent mood counts, as of today.

### Write Tool (`journal:write`, `ReadOnly: false`, `Idempotent: false`)
6. **`journal_create`** — Creates a new journal entry.
   - Inputs: `body` (required, non-empty Markdown), `title` (optional), `mood` (optional, validated against the 5 mood values), `tags` (optional string slice), `location_name` (optional), `entry_date` (`YYYY-MM-DD`, optional — defaults to today; a past date sets `entry_at` to noon local time on that day, a future date is rejected).
   - Returns: Confirmation with the created entry's ID, `entry_date`, and summary.

### Explicit Guardrail
- **No edit tool and no delete tool** are declared. Entries can only be edited, trashed or deleted in the authenticated web UI.

---

## 8. Architecture & Platform Touchpoints

### 8.1 App Package (`internal/apps/journal/`)
Split into small, focused units:
- `journal.go` — `App` struct, `Meta()` (`Order: 55`, after Focus), `Migrations()`, `Templates()`, `Mount()`.
- `admin.go` — `Stats()` for `/admin/` (counts only, §5.4).
- `store.go` — `Store`, write transactions, CRUD for entries, tags, photos, templates, trash, FTS5 search, clock injection (`now()`).
- `trash.go` — Trash/restore/delete-forever, the purge job (`Jobs()`).
- `stats.go` — Pure streak calculation, calendar month aggregation, heatmap grid, mood breakdown, On This Day query helpers.
- `photo.go` — Decode, orient, flatten, downscale, encode, thumbnail. The only importer of `golang.org/x/image`.
- `exif.go` — Pure-Go JPEG APP1 EXIF parser (orientation, `DateTimeOriginal`, GPS lat/lng).
- `prompts.go` — Curated ~60 journaling prompts + selection helpers + 4 built-in starter templates.
- `archive.go` — Archive ZIP export and import (`archive/zip`), plus the `app.Exporter` JSON.
- `tools.go` / `tools_write.go` — The 6 MCP tools.
- `handlers.go` — Timeline, quick-capture, reading view, composer, preview, calendar, stats.
- `handlers_photos.go` — Photo upload, serving, caption update, reorder, delete.
- `handlers_templates.go` — Custom template CRUD.
- `handlers_archive.go` — Trash view actions, archive export/import.
- `migrations/` — Per-milestone schema files (§6).
- `templates/` — `timeline.html`, `entry.html`, `compose.html`, `calendar.html`, `stats.html`, `templates.html`, `trash.html`, `archive.html`, plus HTMX partials (`_entry_card.html`, `_prompt.html`, `_calendar_day.html`, `_photo_list.html`).
- `static/journal.js` — Progressive-enhancement JS: auto-grow textarea, on-demand formatting bar & shortcuts, full-screen mode toggle, Details summary text, `localStorage` draft autosave, browser geolocation capture, EXIF apply chip, photo lightbox, and HTMX error notices via `OnSuite.notices`.

### 8.2 Shared Platform Leaf (`internal/platform/markdown/`)
- Minimal leaf package exposing `RenderSimple(src string) template.HTML` using `goldmark` + `bluemonday` with a strict allowlist (`h1`–`h3`, `p`, `br`, `strong`, `em`, `ul`, `ol`, `li`, `blockquote`, `code`, `hr`, `a[href]` with `http`/`https`/`mailto` only, links get `rel="noopener noreferrer"`), and `dir="auto"` added to block elements (§4.2).
- Imports no other internal packages (leaf rule enforced by `internal/arch/arch_test.go`).

### 8.3 Platform Wiring
- `cmd/onsuite/main.go` — Register `journal.New()` in `registeredApps()`.
- `internal/ui/icons.go` — `journal` icon and `"journal": "wine"` in `appColors`.
- `internal/ui/toolbar_icons.go` — Journal reuses `edit`, `trash`, `plus`, `close` and `expand`, and adds `shuffle`, `image`, `eye`, `pin` and `collapse` (drawn in the mockups, same 24-unit grid and 1.5 stroke).
- `internal/ui/static/app.css` — `swatch-c-wine` (light and dark), and Journal's editorial styles (including `@media (max-width: 640px)` mobile polish and `@media (prefers-reduced-motion: reduce)`).
- `internal/platform/oauth/` — `journal:read` and `journal:write` in supported scopes and the consent screen grouping (J5).
- `internal/arch/arch_test.go` — Update `TestGoldmarkIsContained`, add `TestXImageIsContained`, update any pinned app-list tests.
- `go.mod` — add `golang.org/x/image` (J2).
- `docs/user/journal.md` — End-user guide served at `/help`, updated per milestone; `AGENTS.md` app list; `changelog.md` entry before each release tag.

---

## 9. Error Handling & Testing Strategy

### Error Handling
- Invalid entry/photo/template IDs, trashed entries outside the Trash view, and cross-user access always return `404` via `deps.Errors.Status` (never `403`, avoiding ID enumeration).
- Validation errors (empty body, invalid mood, oversized/unsupported photo, invalid coordinates, malformed archive) re-render with clear inline messages or return `422` surfaced via `OnSuite.notices` on HTMX requests.
- Multi-step mutations (entry + tags + photos; import; purge) run in one write transaction and never half-apply.
- All structural buttons mirror `formaction` as `hx-post` for progressive enhancement.

### Testing
- **Store tests:** Real SQLite file in `t.TempDir()` covering CRUD, tag normalization & orphan pruning, FTS5 search (including that trashed entries never match), photo ownership & cascade delete, cross-user isolation, `entry_date` ordering, trash/restore/delete-forever, and the purge job's 20-day boundary with a pinned clock.
- **Day tests:** `entry_date` derivation from `entry_at` in `time.Local` around midnight, using a fixed local noon for day-keyed tests (lesson from #521).
- **Stats tests:** Streak edge cases (today written vs. yesterday written, gap resets, multiple entries on one day, trashed entries not counting, leap day `02-29` On This Day, heatmap boundaries).
- **Photo tests:** each input type downscales to ≤ 2048 px and ≤ 1 MB JPEG with no EXIF; small images are never upscaled; each EXIF orientation produces an upright result; transparency is flattened; thumbnails are ≤ 640 px; oversize and non-image uploads get `422`.
- **Unit tests:** `internal/platform/markdown` XSS, syntax and `dir="auto"` tests; `exif_test.go` with minimal valid/malformed JPEG EXIF byte fixtures.
- **Archive tests:** export ZIP layout, YAML frontmatter and photo paths; export → import round trip into a second user reproduces entries, tags, photos and templates; importing twice skips duplicates; malformed archives change nothing; trashed entries aren't exported.
- **Handler & MCP tests:** Pinned `apptest.Clock`, full auth/404 isolation, HTMX partial swaps + progressive enhancement, photo `ETag`/`304`, and MCP tests verifying all 6 tools, scope enforcement, user isolation, trashed entries being invisible, and the absence of any edit/delete tool.
- **Full CI check:** `gofmt -l .`, `go vet ./...`, `staticcheck@v0.8.2 ./...`, `go mod tidy`, `go test ./... -race -count=1`.
