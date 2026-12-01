# ON Journal — Design Specification

- **Date:** 2026-12-01
- **Status:** Draft for review
- **App ID / Name:** `journal` / `ON Journal`
- **Summary:** A private daily journal with calm editorial presentation, prompts, photos, and habit stats.

---

## 1. Purpose & Design Intent

**Why we're building ON Journal:**
ON Journal is a strictly private, self-hosted personal journal designed to make daily journaling effortless and genuinely rewarding. Paper notebooks feel wonderful, but they aren't always within reach — and most digital journaling apps feel clinical or utilitarian. ON Journal brings the warmth, calm typography, and tactile pleasure of a favourite paper notebook to the web, removing friction so you can capture a two-line moment from your phone or settle into a long-form essay, and making it a joy to read back over time.

**Core principles:**
- **Presentation first:** Reading and writing must feel calm, generous, and editorial — never like a database form.
- **Low friction daily habit:** Capturing a short moment takes seconds; gentle habit cues (calendar, streaks, On This Day, prompts, mood check-ins) encourage consistency without guilt.
- **Strictly private and portable:** Per-user private storage with zero sharing or public links, paired with clean Markdown and JSON export.
- **Native to ON Suite:** Single Go binary, single SQLite file, zero Node/npm build step, strict CSP, HTMX + small vanilla JS, and full alignment with the Braun Folio visual system.

---

## 2. Scope & Phasing

This specification covers **Phase 1 (Complete Daily Journal)**, which delivers the full writing, reading, habit, export, and MCP experience — including capturing and storing entry locations from day one.

### In Scope (Phase 1)
1. **Editorial Timeline & Reading View** — multiple entries per day, grouped by month and day, tailored to both short moments and long-form essays.
2. **Quick-Capture & Distraction-Free Composer** — inline quick-capture on the timeline plus a full Markdown composer with subtle toolbar, server-rendered HTMX Preview, local draft autosave, and backdating.
3. **Simple Markdown** — restrained Markdown subset rendered server-side via a shared `internal/platform/markdown` leaf (`goldmark` + `bluemonday`).
4. **Photo Attachments (Images Only)** — upload JPEG/PNG/WebP/GIF images to entries, stored in SQLite, rendered as hero or grid with captions and lightbox, with pure-Go JPEG EXIF `DateTimeOriginal` and GPS reading.
5. **Blank-Page Helpers** — curated rotating daily prompt (shuffle/use/dismiss), 4 built-in starter templates + custom user templates, and an optional 5-state calm mood check-in.
6. **Organisation & Retrieval** — per-user tags and FTS5 full-text search.
7. **Calendar View** — monthly calendar grid showing written days with day-level entry drill-down.
8. **Streaks & Stats** — calm habit metrics (current/longest streak, days written this month/year, entry/word totals, 12-month activity heatmap, mood breakdown).
9. **"On This Day"** — quiet card resurfacing entries from the same calendar month/day in earlier years (or earlier months when no prior-year entries exist).
10. **Location Capture** — optional `location_name`, `latitude`, and `longitude` captured via manual entry, browser geolocation, or photo EXIF GPS, displayed quietly on entries.
11. **Export** — `app.Exporter` JSON integration (`onsuite export`) plus in-app JSON and Markdown ZIP (`.md` files with YAML frontmatter + `photos/` directory) downloads.
12. **MCP Integration (Capture & Reflection Only)** — `journal:read` tools (`journal_list`, `journal_get`, `journal_search`, `journal_on_this_day`, `journal_stats`) and one `journal:write` tool (`journal_create`). **No edit and no delete tools.**

### Deferred to Phase 2
- **Interactive Map View (`/journal/map`):** Browsing geolocated entries on an OpenStreetMap slippy map (vendored Leaflet + configurable tile URL + CSP allowance for tile hosts). Phase 1 captures and stores coordinates so entries are already map-ready when Phase 2 lands.

### Non-Goals
- No household sharing, collaborative journals, or public share links.
- No audio, video, PDF, or arbitrary file attachments (images only).
- No third-party journal importers (Day One / Apple Journal) in Phase 1.
- No reverse-geocoding API calls in Phase 1 (coordinates and manual place names are stored independently).
- No built-in LLM features (AI reflection happens through MCP with the user's own assistant).
- No MCP edit or delete tools.

---

## 3. Visual Direction, Navigation & Views

### 3.1 Braun Folio Editorial Identity
ON Journal sits on the **editorial print** pole of Braun Folio:
- **Surfaces & Ink:** Inherits Braun Folio Alabaster Stone (`#f4f1ea` / `#fbf9f5`) in Light mode and Warm Obsidian (`#151412` / `#1d1b18`) in Dark mode.
- **Typography:**
  - `IBM Plex Serif` (`--font-display`) for page headings, entry titles, and date headers.
  - `Source Serif 4` (`--font-body`) for entry prose and the distraction-free composer (~65ch measure, generous line-height).
  - `IBM Plex Sans` (`--font-ui`) for controls, sub-navigation, forms, and tag chips.
  - `IBM Plex Mono` (`--font-mono`) for month/day kickers, timestamps, coordinates, and tabular stats.
- **App Identity Colour:** Deep Burgundy / Oxblood (`#8c3348` in Light, `#d97c91` in Dark), distinct from all 7 existing app markers.
- **Primary CTA:** Chamfered Signal Vermilion **New entry** button in the header (`--c-accent-attention`).

### 3.2 Sub-Navigation
A clean hairline sub-nav bar inside `/journal/`:
- **Journal** (`/journal/`) — Editorial timeline (default)
- **Calendar** (`/journal/calendar`) — Monthly calendar & day view
- **Stats** (`/journal/stats`) — Streaks, 12-month heatmap, totals, mood breakdown
- **Templates** (`/journal/templates`) — Built-in & custom templates
- Right-aligned utility controls: compact **Search** input, **Tag** filter selector, and **Export** link (`/journal/export`).

### 3.3 Views
1. **Editorial Timeline (`/journal/`):**
   - **On This Day strip:** Shown quietly at the top when entries exist for today's month/day in earlier years (falling back to earlier months if the journal is less than a year old). Dismissible for the session.
   - **Quick-capture bar:** A lightweight inline box (*"Write a moment…"*) directly above the stream with optional mood chips, a photo attach button, submit button, and an *"Open full editor →"* link. Submits via HTMX (with full progressive enhancement fallback) and prepends the new entry cleanly.
   - **Date-grouped stream:** Entries ordered newest-first (`entry_date DESC, entry_at DESC`), grouped under monospaced month kickers (`DECEMBER 2026`) and day markers (`TUE 01`).
     - **Short entries** (no title and ≤ 400 characters) render *in full* directly in the timeline so scrolling reads like a real diary page.
     - **Long-form entries** (titled or > 400 characters) display their title, metadata (time, mood, location, tags), lead photo (if any), and a clean excerpt with a **"Read entry →"** link to `/journal/{id}`.
   - Supports filtering by `?q=` (FTS5 search), `?tag=`, `?mood=`, `?date=YYYY-MM-DD`, and cursor/offset pagination (*"Older entries"*).

2. **Entry Reading View (`/journal/{id}`):**
   - Centered ~65ch editorial column in `Source Serif 4`.
   - Top metadata kicker: formatted date, time, mood pill (if set), and location (if set).
   - Photo presentation: 1 photo renders as a full-width editorial hero with caption; 2+ photos render in a crisp `1px` hairline grid. Clicking any photo opens a lightweight built-in `<dialog>` lightbox.
   - Quiet footer with clickable tag pills (filtering the timeline), word count, and **Edit** / **Delete** (with confirmation) controls.

3. **Calendar (`/journal/calendar?month=YYYY-MM`):**
   - Month navigation (`← Prev` / `Today` / `Next →`) and a `1px` hairline 7-column calendar grid.
   - Days with entries show an entry-count indicator and subtle burgundy highlight; clicking a day loads that day's entries directly below the calendar (via HTMX swap or query param `?date=YYYY-MM-DD`).

4. **Stats (`/journal/stats`):**
   - Tabular `IBM Plex Mono` summary cards: **Current streak** (days), **Longest streak** (days), **Days written this month**, **Total entries**, and **Total words**.
   - **12-month activity heatmap:** 52-week × 7-day hairline grid rendered in pure HTML/CSS (no charting library), shaded by daily writing activity, with accessible tooltips.
   - **Mood breakdown:** Horizontal hairline bars showing mood distribution over the last 30 days and all-time.
   - Tone is warm and encouraging — celebrating consistency and days written rather than punishing missed days.

---

## 4. Writing Experience, Simple Markdown & Blank-Page Helpers

### 4.1 Distraction-Free Composer (`/journal/new` & `/journal/{id}/edit`)
- Centered ~65ch writing canvas set in `Source Serif 4` with an auto-growing `<textarea>`.
- **Optional Title:** Single clean heading input (*"Optional title…"*). Never required.
- **Date & Time:** Editable local date (`YYYY-MM-DD`) and time (`HH:MM`) inputs defaulting to the browser's current local date/time (populated by `journal.js` with a server fallback), enabling natural backdating.
- **Tags input:** Comma-separated or chip-assisted tag input with `<datalist>` suggestions from the user's existing tags.
- **Local draft autosave:** `journal.js` saves unsaved composer fields to `localStorage` keyed by `journal:draft:new` or `journal:draft:<id>`. Returning to the composer with an unsaved draft shows a subtle *"Draft restored · Discard"* banner; saving or discarding clears the draft.

### 4.2 Simple Markdown
- **Supported syntax:** Headings (`#`, `##`, `###`), **bold**, *italic*, unordered & ordered lists, blockquotes (`>`), inline code, links (`[text](url)`), and horizontal rules (`---`). Raw HTML in input is stripped.
- **Editing ergonomics:**
  - Compact formatting bar (`B`, `I`, `H`, `Quote`, `List`, `Link`) that wraps/inserts Markdown at the textarea selection.
  - Keyboard shortcuts: `Ctrl/Cmd+B` (bold), `Ctrl/Cmd+I` (italic), `Ctrl/Cmd+K` (link).
  - **Write / Preview toggle:** Clicking **Preview** posts the raw Markdown via HTMX to `POST /journal/preview` and swaps in the exact server-rendered HTML used by the reading view.
- **Backend renderer (`internal/platform/markdown`):**
  - A new leaf package `internal/platform/markdown` wraps `github.com/yuin/goldmark` (already in `go.mod`) and `github.com/microcosm-cc/bluemonday` to provide safe, sanitized HTML rendering for simple Markdown.
  - `internal/platform/help` can either continue using `goldmark` or delegate to `internal/platform/markdown`; `TestGoldmarkIsContained` in `internal/arch/arch_test.go` is updated to contain `goldmark` to `internal/platform/markdown` (and `internal/platform/help` if help keeps custom heading-ID extensions).

### 4.3 Blank-Page Helpers
1. **Quiet Rotating Prompt:**
   - Curated built-in list of ~60 grounded journaling prompts in `prompts.go` (grouped across observation, reflection, gratitude, memory, and perspective).
   - Opening `/journal/new` displays one quiet prompt card above the editor with **Use** (inserts prompt as a `## ` heading or `> ` blockquote into the body), **Shuffle** (`GET /journal/prompt?exclude=...` via HTMX), and **Dismiss**.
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

## 5. Photos, Location Capture & Privacy/Export

### 5.1 Photo Attachments (Images Only)
- **Validation & limits:** Accept `image/jpeg`, `image/png`, `image/webp`, and `image/gif` only, verified via magic-byte sniffing (`http.DetectContentType` / header bytes). Maximum **10 MB per photo**, maximum **10 photos per entry**.
- **Storage:** Stored as `BLOB` rows in `journal_photos`, linked to `entry_id` (`ON DELETE CASCADE`) and `user_id`. Photos are included automatically in `onsuite backup`.
- **Serving (`GET /journal/photos/{id}`):**
  - Verifies the photo exists **and** belongs to the signed-in user; otherwise returns `404` (never confirms another user's photo ID).
  - Sets `Content-Type`, `ETag` (SHA-256 hex), `Cache-Control: private, max-age=86400`, `X-Content-Type-Options: nosniff`, and honours `If-None-Match` with `304 Not Modified`.
- **Management:** Photos can be attached during entry creation or edited later (add, update caption, reorder, remove).
- **Pure-Go EXIF Extraction (`exif.go`):**
  - Zero-dependency JPEG APP1 EXIF parser extracts `DateTimeOriginal` (tag `0x9003`) and GPS latitude/longitude (`GPSLatitude`, `GPSLatitudeRef`, `GPSLongitude`, `GPSLongitudeRef`) when present.
  - Stored on `journal_photos` (`exif_taken_at`, `exif_lat`, `exif_lng`).
  - When an uploaded photo contains EXIF date or GPS, the composer displays a non-intrusive one-click chip (*"Photo has date & location — apply to entry?"*) so the user opts in explicitly.

### 5.2 Location Capture
- Each entry stores optional `location_name` (up to 120 chars), `latitude` (`-90..90`), and `longitude` (`-180..180`).
- **Capture paths:**
  1. Manual place name input (e.g. *"Home"*, *"Melbourne"*, *"Kyoto"*).
  2. **"Use current location"** button calling `navigator.geolocation.getCurrentPosition`, populating hidden/editable lat/lng inputs with clear status feedback on permission denial or error.
  3. One-click apply from photo EXIF GPS.
- Coordinates can be cleared at any time with a *"Clear coordinates"* control.

### 5.3 Privacy & Export
- **Strictly private:** Every route is mounted with `Router.Handle` (zero `Router.Public` routes). Every store query filters explicitly by `user_id`.
- **Platform export (`app.Exporter`):** `Export(ctx, db, userID)` returns a structured JSON payload of the user's entries (with tags, mood, location, and photo metadata) and custom templates for `onsuite export`.
- **In-app export (`/journal/export`):**
  - **Download JSON (`GET /journal/export?format=json`):** Complete structured export of entries, tags, and templates.
  - **Download Markdown ZIP (`GET /journal/export?format=markdown`):** Standard `.zip` archive containing:
    - `entries/YYYY-MM-DD-<id>.md` (or `YYYY-MM-DD-<id>-<slug>.md`) with YAML frontmatter (`date`, `time`, `title`, `mood`, `tags`, `location`, `coordinates`), the raw Markdown body, and relative Markdown image links (`![caption](../photos/<id>.<ext>)`).
    - `photos/<id>.<ext>` containing every attached photo in its original format.

---

## 6. Data Model

All tables are prefixed with `journal_` and created by forward-only SQL migrations in `internal/apps/journal/migrations/0001_init.sql`:

```sql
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
    entry_date    TEXT    NOT NULL, -- YYYY-MM-DD local calendar date
    created_at    TEXT    NOT NULL, -- 30-char UTC db.TimeLayout
    updated_at    TEXT    NOT NULL  -- 30-char UTC db.TimeLayout
);

CREATE INDEX idx_journal_entries_user_date ON journal_entries(user_id, entry_date DESC, entry_at DESC);
CREATE INDEX idx_journal_entries_user_md   ON journal_entries(user_id, substr(entry_date, 6, 5), entry_date DESC);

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

CREATE TABLE journal_photos (
    id            INTEGER PRIMARY KEY,
    entry_id      INTEGER NOT NULL REFERENCES journal_entries(id) ON DELETE CASCADE,
    user_id       INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    position      INTEGER NOT NULL DEFAULT 0,
    caption       TEXT    NOT NULL DEFAULT '',
    content_type  TEXT    NOT NULL,
    sha256        TEXT    NOT NULL,
    bytes         BLOB    NOT NULL,
    exif_taken_at TEXT,
    exif_lat      REAL,
    exif_lng      REAL,
    created_at    TEXT    NOT NULL
);

CREATE INDEX idx_journal_photos_entry ON journal_photos(entry_id, position, id);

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

CREATE VIRTUAL TABLE journal_entries_fts USING fts5(
    title,
    body,
    location_name,
    content='journal_entries',
    content_rowid='id',
    tokenize='unicode61'
);
```

- FTS5 triggers (`AFTER INSERT`, `AFTER DELETE`, `AFTER UPDATE` on `journal_entries`) keep `journal_entries_fts` automatically synchronized inside the same SQLite transaction.
- **Timestamps & Timezones:** `entry_at`, `created_at`, `updated_at`, and `exif_taken_at` always use `db.FormatTime` / `db.ParseTime` (30-char UTC `db.TimeLayout`). `entry_date` (`YYYY-MM-DD`) records the user's local calendar date submitted by the browser (or supplied to `journal_create`, defaulting to UTC date of `entry_at`), ensuring streaks, Calendar, and On This Day match the user's wall-clock day.
- **Tag normalization:** Trimmed, lowercased, deduplicated; unused `journal_tags` rows are pruned when no entries reference them.

---

## 7. MCP Integration (Capture & Reflection Only)

ON Journal implements `app.ToolProvider` (`Tools(deps app.Deps) []app.Tool`). Two scopes are added to `internal/platform/oauth`: `journal:read` and `journal:write`.

### Read Tools (`journal:read`, `ReadOnly: true`)
1. **`journal_list`** — Lists recent entries for the user.
   - Inputs: `from_date` (`YYYY-MM-DD`, optional), `to_date` (`YYYY-MM-DD`, optional), `tag` (optional), `mood` (optional), `limit` (default 20, max 50).
   - Returns: Entry IDs, dates/times, titles, mood, tags, location name, photo count, and short excerpts.
2. **`journal_get`** — Reads a single entry in full.
   - Inputs: `id` (required).
   - Returns: Full Markdown body and all metadata (returns `app.ToolError` if not found or not owned by user).
3. **`journal_search`** — Full-text search across the user's entries.
   - Inputs: `query` (required), `limit` (default 20, max 50).
   - Returns: Matching entries with IDs, dates, titles, and snippets.
4. **`journal_on_this_day`** — Returns entries from the same calendar month/day in earlier years (or earlier months if `include_months` is true or no prior-year entries exist).
   - Inputs: `date` (`YYYY-MM-DD`, optional — defaults to today).
5. **`journal_stats`** — Returns current streak, longest streak, days written this month/year, total entries, total words, and recent mood counts.
   - Inputs: `today` (`YYYY-MM-DD`, optional — defaults to UTC today).

### Write Tool (`journal:write`, `ReadOnly: false`, `Idempotent: false`)
6. **`journal_create`** — Creates a new journal entry.
   - Inputs: `body` (required, non-empty Markdown), `title` (optional), `mood` (optional, validated against the 5 mood values), `tags` (optional string slice), `location_name` (optional), `entry_date` (`YYYY-MM-DD`, optional — defaults to today).
   - Returns: Confirmation with the created entry's ID, `entry_date`, and summary.

### Explicit Guardrail
- **No edit tool and no delete tool** are declared. Entries can only be edited or deleted in the authenticated web UI.

---

## 8. Architecture & Platform Touchpoints

### 8.1 App Package (`internal/apps/journal/`)
Split into small, focused units:
- `app.go` — `App` struct, `Meta()`, `Migrations()`, `Templates()`, `Mount()`, `Stats()` (for `/admin/`), `Export()`.
- `store.go` — `Store`, `Ops` write-transaction wrapper (`Store.Do`), CRUD for entries, tags, photos, templates, FTS5 search, clock injection (`now()`).
- `stats.go` — Pure streak calculation, calendar month aggregation, 12-month heatmap grid, mood breakdown, On This Day query helpers.
- `exif.go` — Pure-Go JPEG APP1 EXIF parser (`DateTimeOriginal`, GPS lat/lng).
- `prompts.go` — Curated ~60 journaling prompts + deterministic/random selection helpers + 4 built-in starter templates.
- `export.go` — JSON export struct + Markdown ZIP archive builder (`archive/zip`).
- `mcp.go` — `Tools(deps app.Deps) []app.Tool` implementation for the 6 MCP tools.
- `handlers.go` — Timeline, quick-capture, reading view, composer, preview, calendar, stats, export.
- `handlers_photos.go` — Photo upload, serving (`GET /journal/photos/{id}`), caption update, delete.
- `handlers_templates.go` — Custom template CRUD.
- `migrations/0001_init.sql` — Schema + FTS5 triggers.
- `templates/` — `timeline.html`, `entry.html`, `compose.html`, `calendar.html`, `stats.html`, `templates.html`, `export.html`, plus HTMX partials (`_entry_card.html`, `_prompt.html`, `_calendar_day.html`, `_photo_list.html`).
- `static/journal.js` — Progressive-enhancement JS: auto-grow textarea, formatting toolbar & shortcuts, `localStorage` draft autosave, browser geolocation capture, EXIF apply chip, photo lightbox, and HTMX error notices via `OnSuite.notices`.

### 8.2 Shared Platform Leaf (`internal/platform/markdown/`)
- Minimal leaf package exposing `RenderSimple(src string) template.HTML` using `goldmark` + `bluemonday` with a strict allowlist (`h1`–`h3`, `p`, `br`, `strong`, `em`, `ul`, `ol`, `li`, `blockquote`, `code`, `hr`, `a[href]` with `http`/`https`/`mailto` only).
- Imports no other internal packages (leaf rule enforced by `internal/arch/arch_test.go`).

### 8.3 Platform Wiring
- `cmd/onsuite/main.go` — Register `journal.New()` in `registeredApps()` (Order 8).
- `internal/platform/oauth/` — Add `journal:read` and `journal:write` to supported scopes and consent screen grouping.
- `internal/ui/static/app.css` — Add `--app-journal` Deep Burgundy identity marker and editorial styles for ON Journal (including `@media (max-width: 640px)` mobile polish and `@media (prefers-reduced-motion: reduce)`).
- `internal/arch/arch_test.go` — Update `TestGoldmarkIsContained` and any pinned app-list tests.
- `docs/user/journal.md` — End-user guide served at `/help` (plus `AGENTS.md` app list update).

---

## 9. Error Handling & Testing Strategy

### Error Handling
- Invalid entry/photo/template IDs or cross-user access always return `404` via `deps.Errors.Status` (never `403`, avoiding ID enumeration).
- Validation errors (empty body, invalid mood, oversized/unsupported photo, invalid coordinates) re-render with clear inline messages or return `422` surfaced via `OnSuite.notices` on HTMX requests.
- `Ops` transaction wrapper ensures multi-step mutations (entry + tags + photos) never half-apply.
- All structural buttons mirror `formaction` as `hx-post` for progressive enhancement.

### Testing
- **Store tests (`store_test.go`):** Real SQLite file in `t.TempDir()` covering CRUD, tag normalization & orphan pruning, FTS5 search, photo ownership & cascade delete, cross-user isolation, and `entry_date` ordering.
- **Stats tests (`stats_test.go`):** Streak edge cases (today written vs. yesterday written, gap resets, multiple entries on one day, leap day `02-29` On This Day, 12-month heatmap boundaries).
- **Unit tests:** `internal/platform/markdown` XSS & syntax tests; `exif_test.go` with minimal valid/malformed JPEG EXIF byte fixtures; `export_test.go` verifying ZIP entries, YAML frontmatter, and photo paths.
- **Handler & MCP tests (`handlers_test.go`, `mcp_test.go`):** Pinned `apptest.Clock`, full auth/404 isolation, HTMX partial swaps + progressive enhancement, photo `ETag`/`304`, and MCP tests verifying all 6 tools, scope enforcement, user isolation, and the absence of any edit/delete tool.
- **Full CI check:** `gofmt -l .`, `go vet ./...`, `staticcheck@v0.8.2 ./...`, `go mod tidy`, `go test ./... -race -count=1`.
