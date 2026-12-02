# ON Journal J5 — Archive & assistant Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let you take your whole journal with you and bring it back (a ZIP archive with JSON, readable Markdown and photos, plus the `onsuite export` JSON), and let your own AI assistant read your journal and add entries through MCP.

**Architecture:** Two PRs from one plan. **J5a — archive:** one export payload type (`journal.json`, also returned by `app.Exporter`), a streaming ZIP writer, and an importer that validates everything first and then writes in one transaction, skipping exact duplicates. **J5b — assistant:** `journal:read`/`journal:write` scopes in `internal/platform/oauth`, five read tools and one write tool built on the existing store and J4's pure stats.

**Tech Stack:** Go 1.22+ `ServeMux`, stdlib `archive/zip` and `encoding/json`, `html/template`, SQLite via `modernc.org/sqlite`, the platform MCP layer (`app.Tool`, `app.ParseToolArgs`, `app.MarshalTool`, `app.ToolError`).

**Spec:** [docs/superpowers/specs/2026-12-01-on-journal-design.md](../specs/2026-12-01-on-journal-design.md) — J5 row of §2, §3.2 (⋯ menu **Export / Import**), §5.4, §6 (Days), §7, §8.1 (`archive.go`, `tools.go`, `tools_write.go`, `handlers_archive.go`), §8.3 (oauth scopes), §9 (archive, handler and MCP tests). Builds on J1–J4 (#647, #654, #660, #668).

## Global Constraints

- Everything in J1–J4's Global Constraints still holds (`user_id` filtering, 404 for missing/trashed/foreign, `formatTime`/`parseTime`, `STRICT`, CSP: no inline script, no `style=""`, no `hx-on`; no sideways scroll at 375 px; days are `entry_date` in server local time).
- **Trashed entries are never exported**, never seen by a tool, and never count as a duplicate on import.
- **Export payload** (`journal.json` and `app.Exporter`), version **1**: `{"version":1,"exported_at":…,"entries":[…],"templates":[…]}`; each entry `id, title, body, mood, entry_at (UTC), entry_date, location_name, latitude, longitude (omitted when unset), tags, photos [{id, file:"photos/<id>.jpg", caption, position}], created_at, updated_at`, oldest `entry_at` first; each template `name, body, tags`. Photo bytes are **not** in the JSON.
- **Archive ZIP:** `GET /journal/archive/export`, `Content-Type: application/zip`, `Content-Disposition: attachment; filename="journal-export.zip"` (never derived from titles), streamed. Contents: `journal.json`; `entries/YYYY-MM-DD-<id>.md` per entry; `photos/<id>.jpg` per photo.
- **Entry Markdown:** YAML frontmatter between `---` lines with keys in this order, each omitted when empty: `date: 2026-12-01`, `time: "21:12"` (local), `title: "…"`, `mood: steady`, `tags: ["reading", "commute"]`, `location: "…"`, `coordinates: [-37.8136, 144.9631]`; strings JSON-quoted (valid YAML). Then a blank line, the raw body, and for each photo in order a blank line and `![<caption>](../photos/<id>.jpg)` (`]` and `\` in captions backslash-escaped).
- **Import** (`POST /journal/archive/import`, multipart field `archive`, body limit **200 MB**): reads `journal.json` and `photos/` only. Every entry and template is created new for the signed-in user; `entry_date` and word counts are recomputed (from `entry_at` in `time.Local`, and from the body). An entry whose `entry_at`, `title` and `body` exactly match a live entry is skipped with its photos; a template whose `name` and `body` exactly match one of the user's templates is skipped. Photos are re-validated — JPEG by `http.DetectContentType`, ≤ **1 MB**, long edge ≤ **2048 px** by `image.DecodeConfig` — and kept byte-for-byte; only the thumbnail (≤ 640 px, quality 80) is rebuilt. Everything is validated before the first write; the writes run in one transaction; any problem changes nothing.
- **Import copy:** success `Imported 12 entries and 2 templates.` (singular `1 entry`, `1 template`), with ` Skipped 3 already in your journal.` appended when anything was skipped (`1 already…` likewise). Errors: `Choose a Journal archive to import.` (no file), `Archives can be up to 200 MB.`, `That file isn't a Journal archive.` (not a ZIP, or no `journal.json`, or `journal.json` isn't valid JSON), `This archive was made by a newer version of ON Journal.` (version ≠ 1), `Entry <n> in the archive isn't valid: <the field's usual message>` (n is 1-based in `journal.json` order), `Template <n> in the archive isn't valid: <message>`, `A photo in the archive is missing or isn't valid.`
- **Archive page** `GET /journal/archive`, title and `h1` `Export & import`, linked from the ⋯ menu as `Export / Import` (after Trash). Copy: Export — `Download everything in your journal — entries, photos and templates — as one ZIP file. Entries in the trash aren't included.` and a link-button `Download archive`; Import — `Bring entries back from a Journal archive. Entries and templates you already have are skipped.`, a file input (`accept=".zip,application/zip"`, label `Journal archive`) and a button `Import`. Works without JS (plain multipart POST; success and errors re-render the page, 200 / 422).
- **Scopes:** `journal:read` (label `Read your journal`, ticked by default with the other reads) and `journal:write` (label `Add entries`); consent-screen row `Journal`, after Later. They work with personal tokens like the others.
- **Tools** (spec §7, names, inputs and scopes exactly): `journal_list`, `journal_get`, `journal_search`, `journal_on_this_day`, `journal_stats` (`journal:read`, `ReadOnly: true`); `journal_create` (`journal:write`, `ReadOnly: false`, `Idempotent: false`). **No edit or delete tool.** List/search `limit` default **20**, max **50**. Results are JSON via `app.MarshalTool`; user-facing failures are `app.ToolError`. "Today" is the store clock's local day.
- **Tool errors, verbatim:** `No journal entry with that id.`; `from_date must be a date like 2026-12-01.` (and `to_date …`, `date …`, `entry_date …`); `mood must be one of great, good, steady, low or rough.`; `query is required.`; `body is required.`; `entry_date can't be in the future.`; other entry validation failures pass the field's usual message (e.g. `Keep the title to 200 characters or fewer.`).
- Work on branches `feat/journal-j5a` then `feat/journal-j5b`, each in a worktree under `.claude/worktrees/`, never on `main`; J5b starts from `main` after J5a merges. PRs as `iliafrenkel-claude`; never merge. Full check green on every commit:
  ```bash
  gofmt -l .
  go vet ./...
  go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
  go mod tidy && git diff --exit-code go.mod go.sum
  go test ./... -race -count=1
  ```
- Lessons: pin day-keyed tests to a fixed local noon (#521); add a helper in the task that first calls it (staticcheck U1000); `htmlassert` supports one qualifier per selector; `golang.org/x/image` stays inside `photo.go` (`TestXImageIsContained`); the controller does the browser checks.

## Decisions (Ilia, while planning)

- **Two PRs:** J5a archive (Tasks 0–5), J5b assistant (Tasks 6–9).
- **Import skips a template with the same name and text** as one the user already has.

## Deviations from the spec (decided while planning)

- **One payload type for both exports.** `journal.json` *is* what `app.Exporter` returns, so `onsuite export` and the archive never drift apart. It carries photo metadata (id, file, caption, position), never bytes.
- **Imported photos get a rebuilt thumbnail.** The archive carries only the stored ≤ 1 MB JPEG, so the 640 px thumbnail is regenerated on import (the main image is kept as is, as the spec says).
- **Routes are verb-first-ish, under `/archive`:** `GET /archive` (the page), `GET /archive/export`, `POST /archive/import` — as the spec names them.
- **`journal_on_this_day` returns every earlier-year entry** for the date (newest year first, then latest time), with the same 29 February rule as the web strip; the web strip still shows one.
- **`journal_create` dates:** no `entry_date` → now; a past date → 12:00 local that day (spec); today given explicitly → now.

## Review Focus

- **A damaged or foreign archive:** a ZIP without `journal.json`, `journal.json` that isn't JSON, version 2, an entry with an empty body, a photo listed but missing, a 3 MB photo, a PNG renamed `.jpg` → a clear message and **nothing** imported (count entries, templates and photos before and after). Tests in Task 3.
- **Importing twice / into an account that already has some of it:** the second import creates nothing and says how many it skipped; a trashed copy doesn't count as a duplicate. Tests in Task 3.
- **Someone else's data:** export never includes Bob's entries or photos; every tool returns only the caller's entries; `journal_get` of Bob's id or a trashed id gives `No journal entry with that id.` Tests in Tasks 1, 2, 7.
- **Scope enforcement:** a `journal:read` grant sees the five read tools and not `journal_create`; there is no tool whose name contains `edit`, `update` or `delete`. Tests in Tasks 6 and 8.
- **Dates from an assistant:** `entry_date` `2026-13-01`, `tomorrow`, a future date, today, a past date → refused, refused, refused, now, noon local; the new entry's `entry_date` matches what the web UI shows. Tests in Task 8.

## File map

| File | Responsibility |
|---|---|
| `internal/apps/journal/export.go` | export payload types, `Store.Export`, `App.Export` (`app.Exporter`) |
| `internal/apps/journal/archive.go` | `WriteArchive` (ZIP + Markdown), `ReadArchive` (parse + validate), `entryMarkdown` |
| `internal/apps/journal/import.go` | `Ops.ImportArchive` / `Store.ImportArchive`, duplicate checks |
| `internal/apps/journal/photo.go` | `RebuildThumb` for imported photos |
| `internal/apps/journal/handlers_archive.go` | archive page, export download, import upload |
| `internal/apps/journal/templates/archive.html` | the page |
| `internal/apps/journal/tools.go`, `tools_write.go` | the six MCP tools |
| `internal/apps/journal/{store,stats_store}.go` | `ListFilter.From/To`, `OnThisDayAll` |
| `internal/platform/oauth/scopes.go` | journal scopes and consent row |
| `docs/user/journal.md`, `docs/user/ai-assistants.md` | guides |

---

## Part A — J5a: archive

### Task 0: Worktree and branch (J5a)

- [ ] **Step 1:**

```bash
cd /Users/iliaf/src/WEB/on-suite
git fetch origin
git worktree add .claude/worktrees/journal-j5a -b feat/journal-j5a origin/main
cd .claude/worktrees/journal-j5a
go build ./cmd/onsuite
```
Expected: builds with no output.

---

### Task 1: Export payload and `app.Exporter`

**Files:**
- Create: `internal/apps/journal/export.go`, `internal/apps/journal/export_test.go`
- Modify: `internal/apps/journal/journal.go` (`var _ app.Exporter = (*App)(nil)`)

**Interfaces:**
- Produces:
  - `const exportVersion = 1`
  - `type ExportPhoto struct{ ID int64 \`json:"id"\`; File string \`json:"file"\`; Caption string \`json:"caption"\`; Position int \`json:"position"\` }`
  - `type ExportEntry struct{ ID int64; Title, Body, Mood string; EntryAt time.Time; EntryDate string; Location string; Latitude, Longitude *float64; Tags []string; Photos []ExportPhoto; CreatedAt, UpdatedAt time.Time }` with JSON names `id, title, body, mood, entry_at, entry_date, location_name, latitude, longitude (omitempty), tags, photos, created_at, updated_at`; `Tags`/`Photos` never `null`.
  - `type ExportTemplate struct{ Name, Body string; Tags []string }` (`name, body, tags`).
  - `type ExportPayload struct{ Version int; ExportedAt time.Time; Entries []ExportEntry; Templates []ExportTemplate }` (`version, exported_at, entries, templates`).
  - `func (st *Store) Export(ctx, userID int64) (ExportPayload, error)` — live entries only, oldest `entry_at` first (then id); photos in position order; templates by name; `ExportedAt` from the store clock.
  - `func (a *App) Export(ctx, handle *sql.DB, userID int64) (any, error)` — `NewStore(handle).Export`.

- [ ] **Step 1: Write the failing tests** (`export_test.go`, pinned clock):
  - `TestExportPayload`: Alice has two entries (one with mood, place, coordinates, two tags and two captioned photos), one trashed entry, one custom template; Bob has an entry → payload has `Version 1`, Alice's two live entries oldest first with every field, photos `{id, "photos/<id>.jpg", caption, position}` in order, the template; no trashed or Bob data.
  - `TestExportJSONShape`: `json.Marshal` of the payload has keys `version`, `exported_at`, `entries`, `templates`; an entry without coordinates has no `latitude`/`longitude` keys; empty tags/photos marshal as `[]`.
  - `TestAppIsExporter`: `journal.New()` satisfies `app.Exporter`; `Export` on a fresh store returns an `ExportPayload` with empty slices.
- [ ] **Step 2: Run and see them fail.** `go test ./internal/apps/journal/ -run 'Export' -count=1` → undefined.
- [ ] **Step 3: Implement.** Read entries, tags and photo rows in a few queries (not per entry), closing each `rows` before the next query (one connection).
- [ ] **Step 4: Run and see them pass.**
- [ ] **Step 5: Full check, commit** — `feat(journal): export payload for onsuite export and the archive`

---

### Task 2: Archive ZIP export and the Export & import page

**Files:**
- Create: `internal/apps/journal/archive.go`, `internal/apps/journal/archive_test.go`, `internal/apps/journal/handlers_archive.go`, `internal/apps/journal/templates/archive.html`, `internal/apps/journal/archive_handlers_test.go`
- Modify: `internal/apps/journal/journal.go` (routes), `internal/apps/journal/templates/journal.partial.html` (⋯ menu), `internal/ui/static/app.css`

**Interfaces:**
- Consumes: `Store.Export`, `ExportPayload` (Task 1); `Store.PhotoData(ctx, userID, id, false)` (J2).
- Produces:
  - `func entryMarkdown(e ExportEntry) string` — the Markdown file per Global Constraints (time in `time.Local`).
  - `func (st *Store) WriteArchive(ctx, w io.Writer, userID int64) error` — `zip.NewWriter(w)`; `journal.json` (indented), `entries/<entry_date>-<id>.md`, `photos/<id>.jpg`; closes the zip writer.
  - Routes: `GET /archive` (page, title `Export & import`, `journal-head` with `Plain true`), `GET /archive/export` (headers per Global Constraints, streams `WriteArchive`; an error after the first byte is logged, not rendered).
  - Template `archive.html` with both sections per Global Constraints; the import form `method="post" action="/journal/archive/import" enctype="multipart/form-data"` with the CSRF field (Task 3 adds the handler). ⋯ menu gains `<a href="/journal/archive">Export / Import</a>`.

- [ ] **Step 1: Write the failing tests:**
  - `archive_test.go` `TestEntryMarkdown`: an entry dated 2026-12-01 21:12 local with title `On the "train"`, mood `steady`, tags `reading, commute`, place `Train home`, coordinates, body `Line one\n\nLine two`, photos with captions `Sea` and `a [b]` → exactly the expected text (frontmatter order, JSON quoting, `![Sea](../photos/7.jpg)`, `![a \[b\]](../photos/8.jpg)`); an untitled entry with nothing optional → only `date` and `time`.
  - `TestWriteArchive`: unzip the bytes → `journal.json` unmarshals to the payload; `entries/2026-12-01-<id>.md` per entry; `photos/<id>.jpg` equal to the stored JPEG; no file for a trashed entry or its photos.
  - `archive_handlers_test.go` `TestArchiveExportDownload`: status 200, `Content-Type: application/zip`, `Content-Disposition` exactly `attachment; filename="journal-export.zip"`, body is a valid ZIP containing `journal.json`; anonymous → 303 to sign in.
  - `TestArchivePage`: `h1` `Export & import`, link `a[href="/journal/archive/export"]` `Download archive`, `form[enctype="multipart/form-data"][action="/journal/archive/import"]` with `input[type="file"][name="archive"]`; the ⋯ menu on `/journal/` has `a[href="/journal/archive"]`.
- [ ] **Step 2: Run and see them fail.**
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run and see them pass.**
- [ ] **Step 5: Full check, commit** — `feat(journal): download your journal as a ZIP archive`

---

### Task 3: Archive import

**Files:**
- Create: `internal/apps/journal/import.go`, `internal/apps/journal/import_test.go`
- Modify: `internal/apps/journal/archive.go` (`ReadArchive`), `internal/apps/journal/photo.go` (`RebuildThumb`), `internal/apps/journal/handlers_archive.go`, `internal/apps/journal/journal.go` (route + body limit), `internal/apps/journal/templates/archive.html`, `internal/apps/journal/{photo_test,archive_handlers_test}.go`

**Interfaces:**
- Consumes: `ExportPayload` (Task 1), `WriteArchive` (Task 2, to build test archives), `EntryInput.Parse`, `TemplateInput.Parse`, `ParseTags`, `Ops.Create`, `Ops.AddPhoto`, `CreateTemplate` logic.
- Produces:
  - `func RebuildThumb(jpegData []byte) (ProcessedPhoto, error)` in `photo.go` — refuses (as `*PhotoError` with `A photo in the archive is missing or isn't valid.`) anything not `image/jpeg`, over `maxStoredBytes`, or with a long edge over 2048 px; else returns `JPEG` unchanged, a fresh `Thumb`, `Width`, `Height`, `SHA256`.
  - `type ArchiveImport struct{ Entries []importEntry; Templates []TemplateFields }` where `importEntry` holds the validated `EntryFields` (Date recomputed from `EntryAt` in `time.Local`, `Words` recomputed) plus `[]ProcessedPhoto` with captions in order.
  - `func ReadArchive(r io.ReaderAt, size int64) (ArchiveImport, error)` — opens the ZIP; reads `journal.json` (≤ 50 MB) and each listed `photos/<id>.jpg` (≤ 1 MB + 1 via `io.LimitReader`); validates per Global Constraints; returns a `*ValidationError`-like `*ImportError{Message string}` (wrapping `ErrInvalid`) with the exact copy.
  - `type ImportResult struct{ Entries, Templates, Skipped int }`; `func (st *Store) ImportArchive(ctx, userID int64, in ArchiveImport) (ImportResult, error)` — one `Store.Do`; duplicate checks per Global Constraints.
  - `POST /archive/import` with `r.RegisterBodyLimit("POST /archive/import", 200<<20)`; `ParseMultipartForm(1<<20)` (spools to disk); renders `archive.html` with `Notice` (200) or `Error` (422); a body over the limit → 413 from the middleware for htmx, and the page with `Archives can be up to 200 MB.` otherwise (mirror J2's handling of `*http.MaxBytesError`).

- [ ] **Step 1: Write the failing tests:**
  - `photo_test.go` `TestRebuildThumb`: a stored 2048×1536 JPEG → same bytes, 640-px thumb, right size and SHA; a PNG, a 3 MB JPEG, a 3000-px JPEG header → `*PhotoError`.
  - `import_test.go` `TestImportRoundTrip`: export Alice's journal (entries with moods, places, coordinates, tags, captioned photos; two templates) → import into Bob → Bob has the same entries (titles, bodies, moods, places, coordinates, tags, `entry_at`, `entry_date`), the same photos byte-for-byte with captions in order and working thumbnails, and the templates; ids are new; Alice is untouched. Result `{Entries: n, Templates: 2, Skipped: 0}`.
  - `TestImportTwiceSkips`: importing the same archive again → `{0, 0, Skipped: n+2}` and no new rows; trash one imported entry, import again → that one is created again (trashed copies aren't duplicates).
  - `TestImportRejects` (table, each asserting the exact message and that entry, template and photo counts are unchanged): not a ZIP; ZIP without `journal.json`; `journal.json` = `{`; `version: 2`; entry 2 with empty body (`Entry 2 in the archive isn't valid: Write something first.`); bad mood; a template with no name (`Template 1 …: Give the template a name.`); a listed photo missing; a PNG as `photos/5.jpg`; a 3 MB photo.
  - `archive_handlers_test.go` `TestArchiveImportUpload`: multipart upload of an exported archive → 200 and `Imported 2 entries and 1 template.`; again → `Imported 0 entries and 0 templates. Skipped 3 already in your journal.`; no file → 422 `Choose a Journal archive to import.`; a text file → 422 `That file isn't a Journal archive.`; a POST without the CSRF token is refused the way other journal POST tests expect, and imports nothing.
- [ ] **Step 2: Run and see them fail.**
- [ ] **Step 3: Implement.** Validate the whole archive in `ReadArchive` before any write; `ImportArchive` only checks duplicates and writes.
- [ ] **Step 4: Run and see them pass.**
- [ ] **Step 5: Full check, commit** — `feat(journal): import a Journal archive`

---

### Task 4: Guide and docs (J5a)

**Files:** `docs/user/journal.md`, `docs/developers/repository-layout.md` (Journal's line, if it lists features), `docs/user/admin.md` (only if it describes `onsuite export` per app)

- [ ] **Step 1:** Add **Export and import** to the guide: where (⋯ → **Export / Import**), what the ZIP holds (JSON, one Markdown file per entry readable in any editor, photos), trash not included, importing creates new entries and skips ones you already have (same time, title and text) and templates with the same name and text, the 200 MB limit, and that `onsuite export` includes the journal without photos. No personal details.
- [ ] **Step 2:** `go test ./... -count=1`, full check, commit — `docs(journal): export and import in the guide`

---

### Task 5: Browser pass and PR (J5a)

- [ ] **Step 1:** On the demo: download the archive (open it: JSON, a Markdown file with frontmatter and image links, photos), import it into the second demo account (`sam`), import again (skipped), import a bad file; the page at 375 px, light and dark.
- [ ] **Step 2:** PR `feat(journal): ON Journal J5a — archive export and import`, body with what's in it and the Decisions/Deviations that apply.

---

## Part B — J5b: assistant (after J5a merges)

### Task 6: Journal scopes

**Files:**
- Modify: `internal/platform/oauth/scopes.go`, the oauth/mcp tests that pin the scope lists (`clients_test.go`, `pages_personal_test.go`, `server_test.go` as needed)

**Interfaces:**
- Produces: `AllScopes` gains `"journal:read", "journal:write"` (after `later:*`); `ReadScopes` gains `"journal:read"`; `ScopeGroups` gains `{App: "Journal", ReadLabel: "Read your journal", WriteLabel: "Add entries"}` last; the comment's counts ("All eight", "four read-only") updated.

- [ ] **Step 0: Worktree (J5b).** Start from `main` after J5a merged:

```bash
cd /Users/iliaf/src/WEB/on-suite && git fetch origin
git worktree add .claude/worktrees/journal-j5b -b feat/journal-j5b origin/main
cd .claude/worktrees/journal-j5b && go build ./cmd/onsuite
```
- [ ] **Step 1: Write/adjust the failing tests:** the consent screen lists a `Journal` row with `Read your journal` (checked) and `Add entries` (unchecked); the personal-token form offers both journal scopes; `scopes_supported` in the authorization-server metadata includes both.
- [ ] **Step 2–4:** Run (fail), implement, run (pass).
- [ ] **Step 5: Full check, commit** — `feat(oauth): journal:read and journal:write scopes`

---

### Task 7: Read tools

**Files:**
- Create: `internal/apps/journal/tools.go`, `internal/apps/journal/tools_test.go`
- Modify: `internal/apps/journal/store.go` (`ListFilter.From`, `ListFilter.To`), `internal/apps/journal/stats_store.go` (`OnThisDayAll`)

**Interfaces:**
- Consumes: `List`, `Entry`, `MoodLabel`/`validMood`, `markdown.Excerpt`, `DailyWords`, `MoodCounts`, `EntryTotals`, `CurrentStreak`, `LongestStreak`, `DaysWritten` (J1–J4).
- Produces:
  - `ListFilter` gains `From, To string` (inclusive `entry_date` bounds, each ignored unless it parses).
  - `func (st *Store) OnThisDayAll(ctx, userID int64, date string) ([]Entry, error)` — every live entry in an earlier year with `date`'s month-day (29 Feb rule as `OnThisDay`), newest year first then latest time, tags filled; `OnThisDay` becomes its first element (keep its signature and tests).
  - `var _ app.ToolProvider = (*App)(nil)`; `func (a *App) Tools(deps app.Deps) []app.Tool` returning the five read tools (and, after Task 8, the write tool), each with a `Title` and a `Description` written for the model.
  - Tool results (`app.MarshalTool`): `journal_list` → `{"entries":[{id, date, time, title, mood, tags, location, photos (count), excerpt}]}` (excerpt `markdown.Excerpt(body, 200)`); `journal_get` → `{id, date, time, title, body, mood, tags, location, latitude, longitude, words, photo_captions}`; `journal_search` → `{"entries":[{id, date, title, snippet}]}`; `journal_on_this_day` → `{"date", "entries":[{id, date, title, excerpt}]}`; `journal_stats` → `{current_streak, longest_streak, days_written_this_month, days_written_this_year, total_entries, total_words, moods_last_30_days:{great,good,steady,low,rough}}`.

- [ ] **Step 1: Write the failing tests** (`tools_test.go`, a `toolFixture` like ON Books', pinned clock `2026-12-02 12:00` local):
  - `TestToolsDeclared`: exactly the five read tools (plus `journal_create` after Task 8), each read tool `journal:read` + `ReadOnly`; no tool name contains `edit`, `update` or `delete`; `app.Registry.Tools` accepts them.
  - `TestListTool`: default 20, `limit: 100` → 50; `from_date`/`to_date` bound by `entry_date`; `tag` and `mood` filter; `from_date: "2026-13-01"` → `from_date must be a date like 2026-12-01.`; `mood: "happy"` → the mood message; Bob's and trashed entries never appear.
  - `TestGetTool`: Alice's entry in full with photo captions; Bob's id, a trashed id, `0` → `No journal entry with that id.`
  - `TestSearchTool`: finds by body word and place; `query: ""` → `query is required.`; tag narrows.
  - `TestOnThisDayTool`: entries on 2025-12-02, 2024-12-02 (two) → three, newest year first; `date: "2025-02-28"` finds 2024-02-29; default date is today.
  - `TestStatsTool`: values match the Stats page's for the same data (streak, longest, month, year, totals, 30-day moods), future-dated and trashed entries excluded.
- [ ] **Step 2–4:** Run (fail), implement, run (pass).
- [ ] **Step 5: Full check, commit** — `feat(journal): read tools for your assistant`

---

### Task 8: Write tool

**Files:**
- Create: `internal/apps/journal/tools_write.go`, `internal/apps/journal/tools_write_test.go`
- Modify: `internal/apps/journal/tools.go` (add the tool to `Tools`)

**Interfaces:**
- Consumes: `EntryInput.Parse`, `Store.Create`, the store clock.
- Produces: `journal_create` (`journal:write`, `ReadOnly: false`, `Idempotent: false`), input `{body, title, mood, tags []string, location_name, entry_date}`; builds an `EntryInput` (tags joined with `", "`; date/time per the Deviation); returns `{id, entry_date, time, title, words}`.

- [ ] **Step 1: Write the failing tests** (pinned clock `2026-12-02 12:00` local):
  - `TestCreateToolNow`: `{body: "Tea and a chapter."}` → entry at 12:00 today, visible on `/journal/` for Alice, not Bob.
  - `TestCreateToolDates`: `entry_date: "2026-11-28"` → `entry_at` 12:00 local that day, `entry_date` `2026-11-28`; `"2026-12-02"` → now; `"2026-12-03"` → `entry_date can't be in the future.`; `"tomorrow"`, `"2026-13-01"` → the date message.
  - `TestCreateToolValidation`: empty body → `body is required.`; `mood: "happy"` → mood message; a 201-rune title → `Keep the title to 200 characters or fewer.`; tags `["#Work", "work", "home"]` → `work, home`; nothing created on any refusal.
  - `TestReadScopeCannotCreate`: through the platform MCP layer (as ON Books' write-tool tests do), a `journal:read` grant doesn't list `journal_create` and can't call it.
- [ ] **Step 2–4:** Run (fail), implement, run (pass).
- [ ] **Step 5: Full check, commit** — `feat(journal): let your assistant add an entry`

---

### Task 9: Guide, browser pass and PR (J5b)

- [ ] **Step 1:** `docs/user/ai-assistants.md`: a paragraph for **ON Journal** (it can list, read and search your entries, look at On This Day and your stats; with **Add entries** it can add a new entry, dated today or an earlier day; it can't edit or delete anything and never sees the trash), add **Add entries (for ON Journal)** to the "can only make changes if you ticked" sentence, and an example ("add to my journal: …", "what did I write this time last year?"). Mention it in `docs/user/journal.md` too. No personal details.
- [ ] **Step 2:** Browser: the consent screen and the personal-token form show the Journal row (light/dark, 375 px). If an MCP client is available locally, call `journal_list` and `journal_create` once; otherwise rely on the tests.
- [ ] **Step 3:** Full check, commit — `docs(journal): your assistant and your journal`; PR `feat(journal): ON Journal J5b — assistant tools`.
