# ON Journal J1 — Write & read Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Ship ON Journal as a registered app where you can write an entry (quick-capture or the full composer), read it back in a date-grouped timeline and a reading view, tag and search entries, and move them to a trash that empties itself after 20 days.

**Architecture:** A new app package `internal/apps/journal` shaped like ON Books: `journal.go` (App/Meta/Mount), `store.go` (all SQL, owns the clock, `Ops`/`Do` write transactions), `entry.go` (input, validation, day derivation), `tag.go`, `search.go`, `trash.go` (trash + purge job), `admin.go`, `view.go` (timeline grouping), handlers split by page, Go templates, and one `static/journal.js`. Markdown is rendered by a new leaf package `internal/platform/markdown` (goldmark + bluemonday), the second allowed goldmark importer.

**Tech Stack:** Go 1.22+ `ServeMux`, `html/template`, htmx 2.0.10 (vendored), SQLite FTS5 via `modernc.org/sqlite`, `github.com/yuin/goldmark`, `github.com/microcosm-cc/bluemonday`, plain ES5-style JavaScript (no build step).

**Spec:** [docs/superpowers/specs/2026-12-01-on-journal-design.md](../specs/2026-12-01-on-journal-design.md) — J1 row of §2, §3.1–3.3 (timeline, reading view, trash), §4.1–4.2, §5.3, §5.4 "Admin stats", §6 (`0001_entries.sql`, Days, Search, Tags), §8, §9. Mockups: [2026-12-01-on-journal-mockups.html](../specs/2026-12-01-on-journal-mockups.html) §1, §2, §3, §6, §7, §8.

## Global Constraints

- App ID `journal`, name `ON Journal`, summary `A private daily journal you'll enjoy reading back.`, `Order: 55`; tables prefixed `journal_`; routes under `/journal/`; CSS classes prefixed `journal-`.
- Identity colour `wine`: light `--swatch: #8C3348; --swatch-soft: #F6E6EA; --swatch-line: #8C3348;` dark `--swatch-soft: #5A1E2D; --swatch-line: #D97C91;` (line on soft: 6.5:1 light, 3.7:1 dark; line on page surfaces ≥ 5:1 in both).
- Every route uses `Router.HandleFunc` (no `Public`). Every query filters by `user_id`. Missing, trashed (outside the Trash page) or someone else's entry → 404 via `deps.Errors.Status`.
- Days: `entry_date` = `entry_at` in `time.Local`, formatted `2006-01-02`, computed whenever `entry_at` is written. No browser-supplied day, no UTC day anywhere.
- Timestamps in TEXT columns only through `formatTime`/`parseTime` wrapping `db.FormatTime`/`db.ParseTime`. Tables `STRICT`. Every `user_id`: `REFERENCES users (id) ON DELETE CASCADE`.
- Limits: title ≤ 200 runes; body 1–100 000 runes after trimming; tags as Books (`MaxTagRunes = 40`, `MaxTags = 20`, lowercased, deduplicated, leading `#` dropped).
- Short entry = no title **and** body ≤ 400 runes → rendered in full on the timeline; otherwise title + excerpt (first 280 runes of plain text, cut at a word boundary, `…`).
- Trash: `deleted_at` set = in trash; purge after **20 days** (`trashKeep = 20 * 24 * time.Hour`), daily job `purge journal trash`, description `Permanently deletes journal entries that have been in the trash for more than 20 days.`
- Markdown allowlist: `h1`–`h3`, `p`, `br`, `strong`, `em`, `ul`, `ol`, `li`, `blockquote`, `code`, `hr`, `a[href]` (`http`, `https`, `mailto` only; `rel` gets `nofollow noreferrer` via bluemonday's `RequireNoFollowOnLinks`/`RequireNoReferrerOnLinks`, as `internal/platform/article/sanitize.go` does). Block elements carry `dir="auto"`. Raw HTML in the source is dropped.
- CSP: no inline `<script>`, no `style=""`, no `hx-on`. Copy from the spec/mockups verbatim: quick-capture placeholder `Write a moment…`, link `Open full editor →`, title placeholder `Title, if you like`, `Details ▸`/`Details ▾`, `Draft restored · Discard`, `Read entry →`, `Older entries`, `Entry moved to trash` + `Undo`, trash note `Entries in the trash are deleted forever after 20 days.`, `Deleted forever in N days`, `Restore`, `Delete forever`, `Empty trash`.
- Icon-only buttons have `aria-label` and `title`; Edit and Move to trash use the existing `edit`/`trash` toolbar icons; full screen uses `expand`, leaving it the new `collapse`; Preview the new `eye`.
- Work on branch `feat/journal-j1` in a worktree under `.claude/worktrees/`, never on `main`. One PR as `iliafrenkel-claude`; never merge. Full check from AGENTS.md green on every commit:
  ```bash
  gofmt -l .
  go vet ./...
  go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
  go mod tidy && git diff --exit-code go.mod go.sum
  go test ./... -race -count=1
  ```
- Lessons from earlier app plans: add a helper in the task that first calls it (staticcheck U1000); `htmlassert` supports one qualifier per selector; keep `<dialog>`s out of `.stack`; the help handler test pins the sidebar link count.

## Deviations from the spec (decided while planning)

- **URLs follow Books' verb-first shape** (adding-an-app.md §3) instead of `/journal/{id}` and `/journal/{id}/edit`: `GET /e/{id}`, `GET|POST /edit/{id}`, `POST /trash/{id}`, `POST /restore/{id}`, `POST /delete/{id}`, `POST /empty-trash`, `GET /trash`.
- **FTS is a regular FTS5 table with its own copy of the text** (`prefix='2 3 4'`), maintained by triggers, as ON Later and ON Books do, instead of `content='journal_entries'`. Same search behaviour, and the house's `ftsQuery` and trigger shapes apply unchanged.
- **"Undo" after Move to trash** is a server-rendered notice: the trash POST redirects to `/journal/?trashed=<id>`, and the timeline shows `Entry moved to trash` with an Undo form when that id is in the user's trash. No flash cookies, works without JS.
- **Full screen is checkbox-driven CSS** (PATTERNS.md "Checkbox-driven CSS state"): a visually hidden `#journal-fs` checkbox and `body:has(#journal-fs:checked)` rules hide the shell. It works without JS; `journal.js` only remembers it in `localStorage` and adds Esc.
- **The formatting bar shows via `.journal-compose:focus-within`**; it carries `hidden` in the markup and `journal.js` removes it, so without JS there is no dead toolbar.
- J1's Details panel holds **When** and **Tags** only; Mood (J3), Place (J2), Template (J3) and Photos (J2) arrive with their milestones. The timeline's `?mood=` and `?date=` filters arrive with J3 and J4.

## Review Focus

- **Entries near midnight and backdated entries.** An entry saved at 23:50 or 00:10 local, or with an earlier date picked, must sit under the day the user picked, never the UTC day. Unit-tested in Task 3 with an explicit `Australia/Melbourne` location.
- **Search text with FTS syntax** (`"`, `AND`, `(`, `*`, `-`, a lone `NEAR`). Never a 500; it matches the words. Test in Task 5.
- **A trashed entry leaking somewhere.** It must be absent from the timeline, search, `?tag=` results, the tag datalist and the tag filter, and its reading view is 404; after Restore it is back in search without reindexing. Tests in Tasks 4 (tag list), 5 (list/search), 6 (restore), 7 (tag filter), 8 (reading view) and 9 (datalist).
- **Another user's entry ids** on `/e/`, `/edit/`, `/trash/`, `/restore/`, `/delete/`, and Empty trash touching only the caller's trash. Tests in Tasks 6 and 8.
- **Hostile or mixed-direction Markdown**: `<script>`, `<img onerror>`, `[x](javascript:alert(1))`, raw `<div>`; and a Hebrew paragraph inside English text. Stripped/neutralised, and every block has `dir="auto"`. Tests in Task 1.

## File map

| File | Responsibility |
|---|---|
| `internal/platform/markdown/markdown.go` | `RenderSimple`, `Excerpt`; the only new goldmark importer |
| `internal/apps/journal/journal.go` | `App`, `Meta`, `Templates`, `Mount`, script route, interface checks |
| `internal/apps/journal/store.go` | `ID`, `Migrations`, errors, `Store`, `Ops`/`Do`, clock, entry CRUD |
| `internal/apps/journal/entry.go` | `EntryInput`, `Normalize`, `Validate`, `FieldErrors`, `entryDate`, `wordCount`, `isShort` |
| `internal/apps/journal/tag.go` | `ParseTags` (mirrors Books), tag writes and pruning |
| `internal/apps/journal/search.go` | `ftsQuery` (mirrors Books), `ListFilter`, `List` |
| `internal/apps/journal/trash.go` | trash/restore/delete-forever/empty/purge, `Jobs` |
| `internal/apps/journal/admin.go` | `Stats` |
| `internal/apps/journal/view.go` | timeline grouping and card view models |
| `internal/apps/journal/handlers.go` | helpers, timeline, quick-capture, reading view |
| `internal/apps/journal/compose.go` | composer form, create/update, preview |
| `internal/apps/journal/handlers_trash.go` | trash page and actions |
| `internal/apps/journal/migrations/0001_entries.sql` | schema, FTS, triggers |
| `internal/apps/journal/templates/{index,entry,compose,trash}.html`, `journal.partial.html` | pages and shared blocks |
| `internal/apps/journal/static/journal.js` | composer enhancements |
| `internal/ui/static/app.css` | `swatch-c-wine`, "ON Journal" section |
| `internal/ui/icons.go`, `internal/ui/toolbar_icons.go` | `journal` icon + colour; `eye`, `collapse` |
| `cmd/onsuite/main.go`, `cmd/onsuite/database_test.go`, `internal/arch/arch_test.go`, `internal/ui/templates_test.go`, `internal/ui/icons_test.go` | registration and pinned lists |
| `internal/platform/help/pages.go`, `docs/user/journal.md`, `docs/user/index.md` | user guide |
| `docs/screenshots/seed/{seed.go,journal.go}` | demo entries |
| `AGENTS.md`, `CONTRIBUTING.md` (dependency list), `docs/developers/index.md`, `docs/developers/repository-layout.md`, `README.md` app list | docs |

---

### Task 0: Worktree and branch

- [ ] **Step 1: Create the worktree**

```bash
cd /Users/iliaf/src/WEB/on-suite
git fetch origin
git worktree add .claude/worktrees/journal-j1 -b feat/journal-j1 origin/main
cd .claude/worktrees/journal-j1
go build ./cmd/onsuite
```
Expected: builds with no output. Every later command runs in this worktree.

---

### Task 1: Shared Markdown renderer

**Files:**
- Create: `internal/platform/markdown/markdown.go`, `internal/platform/markdown/markdown_test.go`
- Modify: `internal/arch/arch_test.go` (`TestGoldmarkIsContained` want list; `TestWebContentPackagesAreLeaves` allowlist), `AGENTS.md` and `CONTRIBUTING.md` (goldmark's containment wording)

**Interfaces:**
- Produces (package `markdown`):
  - `func RenderSimple(src string) template.HTML` — goldmark (CommonMark, no extensions, no `html.WithUnsafe`) → bluemonday policy from Global Constraints → `dir="auto"` on `p`, `li`, `blockquote`, `h1`–`h3`. Headings `####`+ render as `h3`.
  - `func Excerpt(src string, max int) string` — plain text of the rendered document (text nodes joined with single spaces, no markup), cut to at most `max` runes at the last space, `…` appended only when cut.

- [ ] **Step 1: Write the failing tests** in `markdown_test.go`:
  - `TestRenderSimpleSyntax`: `# A` → `<h1 dir="auto">A</h1>`; `**b** *i* `+"`c`"+`` → `<strong>b</strong>`, `<em>i</em>`, `<code>c</code>`; `- x` → `<ul>` `<li dir="auto">x</li>`; `1. x` → `<ol>`; `> q` → `<blockquote dir="auto">`; `---` → `<hr>`; `#### d` → `<h3 dir="auto">d</h3>`.
  - `TestRenderSimpleLinks`: `[a](https://x.test)` → `href="https://x.test"` and a `rel` containing `noreferrer`; `mailto:` kept; `[a](javascript:alert(1))` has no `href`.
  - `TestRenderSimpleStripsHTML`: for `<script>alert(1)</script>`, `<img src=x onerror=alert(1)>`, `<div style="x">hi</div>`, `<iframe>`: output contains none of `<script`, `<img`, `onerror`, `<div`, `style=`, `<iframe`.
  - `TestRenderSimpleHebrewParagraph`: `"Hello\n\nשלום עולם"` → two `<p dir="auto">`, the second containing `שלום עולם` unchanged.
  - `TestExcerpt`: `Excerpt("**Bold** and [link](https://x.test)", 100) == "Bold and link"`; a 50-word body with `max=20` ends in `…`, has ≤ 21 runes and doesn't end mid-word; a short body is returned without `…`.
- [ ] **Step 2: Run and see them fail**

Run: `go test ./internal/platform/markdown/ -count=1`
Expected: FAIL — no Go files / undefined `RenderSimple`.

- [ ] **Step 3: Implement `markdown.go`**

Build the goldmark `Markdown` (defaults: CommonMark, raw HTML not rendered) and the bluemonday `Policy` once at package level. Parse to an AST, then `ast.Walk` it: on `*ast.Paragraph`, `*ast.ListItem`, `*ast.Blockquote` and `*ast.Heading` call `n.SetAttributeString("dir", []byte("auto"))` (goldmark's default HTML renderer writes `dir` — it's in `html.GlobalAttributeFilter`), and set `Heading.Level = 3` when it's above 3. Render, then sanitize with a policy that allows `dir="auto"` (`AllowAttrs("dir").Matching(regexp.MustCompile("^auto$"))`) on those elements only. Package doc comment cites spec §4.2/§8.2 and says why this is goldmark and not Notes' renderer.

- [ ] **Step 4: Update the arch tests and docs**

`TestGoldmarkIsContained` want: `[]string{"internal/platform/help/pages.go", "internal/platform/markdown/markdown.go"}` (sorted as `importersOf` returns them) and its comment cites spec §4.2. Add `"internal/platform/markdown": nil` to `TestWebContentPackagesAreLeaves`' allowlist. In `AGENTS.md` and `CONTRIBUTING.md`, change "contained to `internal/platform/help`" to "contained to `internal/platform/help` and `internal/platform/markdown`".

- [ ] **Step 5: Run and see them pass**

Run: `go test ./internal/platform/markdown/ ./internal/arch/ -count=1`
Expected: PASS.

- [ ] **Step 6: Full check, commit**

```bash
git add internal/platform/markdown internal/arch/arch_test.go AGENTS.md CONTRIBUTING.md
git commit -m "feat(platform): add a simple Markdown renderer for journal entries"
```

---

### Task 2: App skeleton, schema, identity and registration

**Files:**
- Create: `internal/apps/journal/{journal.go,store.go,handlers.go}`, `migrations/0001_entries.sql`, `templates/index.html`, `templates/journal.partial.html`, `static/journal.js` (a one-line comment for now), `handlers_test.go`, `store_test.go`, `docs/user/journal.md`
- Modify: `cmd/onsuite/main.go`, `cmd/onsuite/database_test.go` (both pinned app lists: add `journal`, count 8), `internal/arch/arch_test.go` (`TestAppsReadTheirStoreClock` want + `internal/apps/journal/store.go`), `internal/ui/templates_test.go` (`appClassPattern` + `journal`), `internal/ui/icons.go` (icon + `"journal": "wine"`), `internal/ui/icons_test.go` (the id lists and `"journal": "swatch-c-wine"`), `internal/ui/static/app.css` (`swatch-c-wine` light + dark beside the others), `internal/platform/help/pages.go` (`{"journal", "ON Journal"}` after focus) and the help handler test that pins the sidebar link count, `docs/user/index.md`, `docs/screenshots/seed/seed.go` (registry list only)

**Interfaces:**
- Produces: `journal.ID = "journal"`, `journal.Migrations() fs.FS`, `journal.New() *App`, `journal.NewStore(*sql.DB) *Store`, `(*Store).SetClock(func() time.Time)`, `(*Store).Now() time.Time` (the store clock, for handlers that default a date/time — they never call `time.Now`), `(*Store).Do(ctx, func(*Ops) error) error`, `journal.ErrNotFound`, `journal.ErrInvalid`, `formatTime`, `parseTime`, `(*App).userID`, `(*App).pathID`, `(*App).fail` (all mirroring Books' `handlers.go`), `(*App).script(name)`. Page `journal/index`. Test helper `newServer(t) *apptest.Server[*journal.Store]` in `handlers_test.go`; store fixture `newStore(t) (*journal.Store, alice, bob int64)` in `store_test.go` using `apptest.PasswordHash`.

- [ ] **Step 1: Write the failing tests**
  - `TestJournalRequiresSignIn`: anonymous `GET /journal/` → 303.
  - `TestIndexShowsTheEmptyState`: Alice's `GET /journal/` has `.journal-page`, `.journal-empty`, `form.journal-quick`, `a[href="/journal/new"]`.
  - `TestSchemaHasTheJournalTables` (store test): after migrating, `journal_entries`, `journal_tags`, `journal_entry_tags`, `journal_search` exist.
- [ ] **Step 2: Run and see them fail**

Run: `go test ./internal/apps/journal/... -count=1`
Expected: FAIL — package has no Go files.

- [ ] **Step 3: Write `0001_entries.sql`**

`journal_entries` exactly as spec §6 (`0001_entries.sql`) with `AUTOINCREMENT`, `STRICT`, and the three partial indexes. `journal_tags` and `journal_entry_tags` as spec §6, `STRICT`. Then, in the Books `0005_search.sql` shape (commented):

```sql
CREATE VIRTUAL TABLE journal_search USING fts5(
    title, body, location_name, tags,
    tokenize='unicode61', prefix='2 3 4'
);
```
Triggers: `journal_search_ai` (AFTER INSERT on entries, `tags` = `''`), `journal_search_au` (AFTER UPDATE OF title, body, location_name), `journal_search_ad` (AFTER DELETE), and `journal_search_tag_ai`/`_ad` on `journal_entry_tags` rebuilding the entry's `tags` column with `group_concat(t.name, ' ')`. Tags are indexed so `?q=commute` finds a tagged entry (spec §6 says FTS covers title, body and place; indexing tags too is a small widening, record it in the migration comment). The index never filters on `deleted_at`; queries do.

- [ ] **Step 4: Write `store.go`, `journal.go`, `handlers.go`, `index.html`, `journal.partial.html`**

Mirror Books' `books.go`/`handlers.go`/`store.go` shapes. `Meta` from Global Constraints. `Mount` registers `GET /{$}` and `GET /journal.js`. `index.html` renders the page shell (`.journal-page`), a header with the `journal` badge and the chamfered `New entry` link (`a.primary[href="/journal/new"]`), the sub-nav with only **Journal** active plus the `⋯` menu holding **Trash** (later tasks fill it), the quick-capture form (Task 7 gives it its handler), and the empty state `.journal-empty` ("Nothing written yet. Write a moment above, or open the full editor.").

- [ ] **Step 5: Identity, registration and pinned lists**

Add the swatch rules (values in Global Constraints), the icon (from the mockups' `i-journal` symbol, 24-unit grid, 1.5 stroke) and `"journal": "wine"`. Register `journal.New()` in `registeredApps()` and the seed registry. Update every pinned list in the Files block. `docs/user/journal.md`: a short guide following `docs/user/focus.md`'s outline — what ON Journal is, writing an entry, reading back, tags and search, the trash — kept to what J1 ships. Link it from `docs/user/index.md` in both lists.

- [ ] **Step 6: Run and see them pass**

Run: `go test ./internal/apps/journal/... ./cmd/onsuite/... ./internal/ui/... ./internal/arch/... ./internal/platform/help/... ./docs/... -count=1`
Expected: PASS.

- [ ] **Step 7: Full check, commit**

```bash
git add -A
git commit -m "feat(journal): add the ON Journal app skeleton"
```

---

### Task 3: Entry input, validation and days

**Files:**
- Create: `internal/apps/journal/entry.go`, `internal/apps/journal/tag.go`, `entry_test.go`, `tag_test.go`

**Interfaces:**
- Produces:
  - `type EntryInput struct { Title, Body, Date, Time, Tags string }` — raw form values (`Date` `YYYY-MM-DD`, `Time` `HH:MM`, `Tags` comma-separated).
  - `type FieldErrors map[string]string` (keys `title`, `body`, `date`, `time`) and `type ValidationError struct{ Fields FieldErrors }` with `Error()`; `errors.Is(err, ErrInvalid)` is true for it.
  - `func (in EntryInput) Normalize() EntryInput` — trims title and body (body keeps inner newlines; `\r\n` → `\n`).
  - `type EntryFields struct { Title, Body string; At time.Time /* UTC */; Date string; Tags []string; Words int }` — a validated entry, what the store writes.
  - `func (in EntryInput) Parse(loc *time.Location) (EntryFields, error)` — normalizes, then validates (limits from Global Constraints; date and time must parse; empty Date/Time is an error here — handlers fill defaults). Returns a `ValidationError` listing every bad field at once.
  - `func entryDate(at time.Time, loc *time.Location) string` — `at.In(loc).Format("2006-01-02")`.
  - `func wordCount(body string) int` — `len(strings.Fields(body))` on the body with Markdown markers left in (cheap, and good enough for the footer).
  - `func isShort(title, body string) bool` — the rule in Global Constraints.
  - `func ParseTags(s string) []string` and constants `MaxTagRunes = 40`, `MaxTags = 20` — mirrors `books.ParseTags`, with the "mirrors X's own Y" doc comment.

- [ ] **Step 1: Write the failing tests**
  - `TestParseUsesTheLocalDay`: with `loc, _ := time.LoadLocation("Australia/Melbourne")`, Date `2026-12-01` Time `00:10` → `At` = `2026-11-30T13:10:00Z`, `Date == "2026-12-01"`; Time `23:50` → `Date == "2026-12-01"`.
  - `TestEntryDateFollowsTheLocation`: `entryDate(2026-11-30T13:10Z, Melbourne) == "2026-12-01"`, `entryDate(same, time.UTC) == "2026-11-30"`.
  - `TestParseRejects`: empty/whitespace body → `Fields["body"]`; 201-rune title → `Fields["title"]`; 100 001-rune body; `Date` `2026-02-30` and `nope` → `Fields["date"]`; `Time` `25:00` → `Fields["time"]`; all with `errors.Is(err, ErrInvalid)`.
  - `TestParseCountsWords`: `"one two\nthree"` → 3.
  - `TestIsShort`: `("", 400 runes)` true; `("", 401 runes)` false; `("T", "hi")` false; a 400-rune Hebrew body counts runes, not bytes.
  - `TestParseTags`: `" #Commute, reading,READING ,, "` → `["commute", "reading"]`; 21 tags → 20; a 45-rune tag is cut to 40.
- [ ] **Step 2: Run and see them fail** — `go test ./internal/apps/journal/ -run 'Parse|EntryDate|IsShort' -count=1` → FAIL (undefined).
- [ ] **Step 3: Implement `entry.go` and `tag.go`** (parse Date+Time with `time.ParseInLocation("2006-01-02 15:04", …, loc)`).
- [ ] **Step 4: Run and see them pass.**
- [ ] **Step 5: Full check, commit** — `feat(journal): entry input, validation and local days`.

---

### Task 4: Store — create, read, update, tags

**Files:**
- Modify: `internal/apps/journal/store.go`, `internal/apps/journal/tag.go`
- Test: `internal/apps/journal/store_test.go`

**Interfaces:**
- Consumes: `EntryFields`, `ParseTags`, `entryDate`, `Ops`/`Do` (Tasks 2–3).
- Produces:
  - `type Entry struct { ID, UserID int64; Title, Body string; At time.Time; Date string; Words int; Tags []string; DeletedAt *time.Time; CreatedAt, UpdatedAt time.Time }` (mood and place fields arrive with J3/J2; their columns already default to empty)
  - `func (o *Ops) Create(ctx, userID int64, f EntryFields) (Entry, error)`
  - `func (o *Ops) Update(ctx, userID, id int64, f EntryFields) (Entry, error)` — `ErrNotFound` for missing, trashed or someone else's.
  - `func (st *Store) Entry(ctx, userID, id int64) (Entry, error)` — live entries only; `ErrNotFound` otherwise.
  - `func (st *Store) Tags(ctx, userID int64) ([]string, error)` — names used by at least one **live** entry, sorted.
  - `func (o *Ops) setTags(ctx, userID, entryID int64, names []string) error` and `func (o *Ops) pruneTags(ctx, userID int64) error` (deletes the user's tags no entry references, live or trashed — a trashed entry keeps its tags for Restore).
  - `func (st *Store) Create(ctx, userID int64, f EntryFields) (Entry, error)` and `Update(...)` — thin `Do` wrappers for handlers.

- [ ] **Step 1: Write the failing tests**
  - `TestCreateAndReadBack`: all fields round-trip; `Date` is `entryDate(f.At, time.Local)`; `CreatedAt == UpdatedAt ==` the pinned clock.
  - `TestUpdateChangesDayAndTags`: moving `At` to an earlier day changes `Date`; tags `[a b]` → `[b c]` leaves `a` absent from `Tags()`; `UpdatedAt` advances with the clock.
  - `TestEntryIsOwnerScoped`: Bob's `Entry`/`Update` on Alice's id → `ErrNotFound`.
  - `TestTagsOnlyFromLiveEntries`: tag `x` only on an entry with `deleted_at` set (set it with raw SQL here; Task 6 adds the method) → `Tags()` lacks `x`, but the `journal_tags` row survives.
  - `TestTagsAreIndexed`: an entry tagged `commute` is found by `SELECT rowid FROM journal_search WHERE journal_search MATCH 'commute'`.
- [ ] **Step 2: Run and see them fail.**
- [ ] **Step 3: Implement** (all writes through `Ops`; `entry_date` computed from `f.At` with `time.Local`; `word_count` from `f.Words`).
- [ ] **Step 4: Run and see them pass.**
- [ ] **Step 5: Full check, commit** — `feat(journal): store entries and tags`.

---

### Task 5: Store — timeline list, filters, search and paging

**Files:**
- Create: `internal/apps/journal/search.go`, `search_test.go`
- Modify: `internal/apps/journal/store.go`

**Interfaces:**
- Consumes: `Entry`, `Store` (Task 4).
- Produces:
  - `func ftsQuery(q string) string` — mirrors `books.ftsQuery` exactly, with its doc comment pointing there.
  - `type ListFilter struct { Q, Tag string; Before int64; Limit int }` — `Before` is an entry id (0 = first page); `Limit` defaults to `pageSize = 30`.
  - `func (st *Store) List(ctx, userID int64, f ListFilter) (entries []Entry, more bool, err error)` — live entries, newest first by `(entry_date DESC, entry_at DESC, id DESC)`; keyset paging from the `Before` entry's own `(entry_date, entry_at, id)` (an unknown or foreign `Before` → first page); `Q` joins `journal_search` with `MATCH ftsQuery(Q)` (blank `Q` ignored); `Tag` filters through `journal_entry_tags`; both combine. Tags are loaded for the page in one extra query, not per row.

- [ ] **Step 1: Write the failing tests**
  - `TestListNewestFirstGroupsByDay`: entries at three dates come back in `entry_date DESC, entry_at DESC` order; two entries with the same `At` are ordered by id DESC.
  - `TestListPagesWithoutGapsOrRepeats`: 65 entries, page size 30: three pages of 30/30/5, `more` true/true/false, union is all 65 ids once.
  - `TestListSkipsTrashed`: a trashed entry is in no page, no `Q` result, no `Tag` result.
  - `TestListSearch`: `Q: "comm"` (prefix) finds a body containing `commute`; `Q` = each of `"\"`, `AND`, `(x`, `a*b`, `-`, `NEAR` returns without error; `Q: "שלום"` finds a Hebrew body.
  - `TestListTagAndSearchCombine`: only the entry with both tag `reading` and word `train` comes back.
  - `TestListIsOwnerScoped`: Bob's `List` never returns Alice's entries; Alice's id as Bob's `Before` gives Bob's first page.
- [ ] **Step 2: Run and see them fail.**
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run and see them pass.**
- [ ] **Step 5: Full check, commit** — `feat(journal): list, filter and search entries`.

---

### Task 6: Trash, purge job and admin stats

**Files:**
- Create: `internal/apps/journal/trash.go`, `internal/apps/journal/admin.go`, `trash_test.go`, `admin_test.go`
- Modify: `internal/apps/journal/journal.go` (interface checks `app.Scheduler`, `app.Stater`)

**Interfaces:**
- Consumes: `Store`, `Ops`, `pruneTags` (Task 4).
- Produces:
  - `const trashKeep = 20 * 24 * time.Hour`
  - `func (st *Store) Trash(ctx, userID, id int64) error` — live → trashed (`deleted_at = now`); `ErrNotFound` if not live/owned.
  - `func (st *Store) Restore(ctx, userID, id int64) error` — trashed → live; `ErrNotFound` if not in the user's trash.
  - `func (st *Store) DeleteForever(ctx, userID, id int64) error` — trashed only (a live entry → `ErrNotFound`); prunes tags.
  - `func (st *Store) EmptyTrash(ctx, userID int64) (int, error)` — prunes tags.
  - `type TrashedEntry struct { Entry; DaysLeft int }` and `func (st *Store) ListTrash(ctx, userID int64) ([]TrashedEntry, error)` — newest-trashed first; `DaysLeft` = whole days until `deleted_at + trashKeep`, minimum 0, rounded up.
  - `func (st *Store) TrashedEntry(ctx, userID, id int64) (Entry, error)` — for the Undo notice.
  - `func (st *Store) PurgeTrash(ctx context.Context) (int, error)` — every user's entries with `deleted_at < now - trashKeep`, then orphan tags; one transaction.
  - `func (a *App) Jobs(deps app.Deps) []app.Job` — one job, name/description from Global Constraints, `Every: 24 * time.Hour`, logs the count when > 0 (shape of Flash's `Jobs`).
  - `func (a *App) Stats(ctx, handle *sql.DB) ([]app.Stat, error)` → `(*Store).AdminStats`: `Users writing`, `Entries`, `In trash`, `Words` — counts only, never content.

- [ ] **Step 1: Write the failing tests**
  - `TestTrashAndRestore`: trash → `Entry` is `ErrNotFound`, `ListTrash` has it with `DaysLeft == 20`; restore → `Entry` works and `List{Q: <a body word>}` finds it again.
  - `TestTrashActionsAreOwnerScoped`: Bob's `Trash`/`Restore`/`DeleteForever` on Alice's ids → `ErrNotFound`, nothing changes; Bob's `EmptyTrash` leaves Alice's trash alone.
  - `TestDeleteForeverOnlyFromTrash`: on a live entry → `ErrNotFound`; on a trashed one → gone from `journal_entries`, `journal_search` and `journal_entry_tags`, and its only tag is pruned.
  - `TestDaysLeftCountsDown`: advance the clock 19 days 1 hour → `DaysLeft == 1`; 20 days 1 hour → 0.
  - `TestPurgeTrashBoundary`: trashed at T; at T + 20d − 1m `PurgeTrash` returns 0; at T + 20d + 1m returns 1 and the entry and its orphan tags are gone; a live entry and a 1-day-old trashed entry survive.
  - `TestJobsDescribesThePurge`: one job, exact name and description, `Every == 24h`.
  - `TestAdminStatsCountsOnly`: values for 2 users, 3 live, 1 trashed entries; no stat's `Value` or `Hint` contains any title or body text used in the fixture.
- [ ] **Step 2: Run and see them fail.**
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run and see them pass.**
- [ ] **Step 5: Full check, commit** — `feat(journal): trash with a 20-day purge, admin stats`.

---

### Task 7: Timeline page and quick-capture

**Files:**
- Create: `internal/apps/journal/view.go`, `view_test.go`
- Modify: `internal/apps/journal/handlers.go`, `journal.go` (routes), `templates/index.html`, `templates/journal.partial.html`, `internal/ui/static/app.css` (new "ON Journal" section), `handlers_test.go`

**Interfaces:**
- Consumes: `Store.List`, `Store.Tags`, `Store.Create`, `Store.TrashedEntry`, `markdown.RenderSimple`, `markdown.Excerpt`, `isShort`, `EntryInput.Parse`.
- Produces:
  - `type Card struct { ID int64; Time, Title string; Short bool; Body template.HTML; Excerpt string; Tags []string }`
  - `type DayGroup struct { Date, Weekday, Day string; Today, Continued bool; Cards []Card }` (`"2026-12-01"`, `"TUE"`, `"01"`)
  - `type MonthGroup struct { Label string; Continued bool; Days []DayGroup }` (`"DECEMBER 2026"`)
  - `func groupTimeline(entries []Entry, prevDate, today string) []MonthGroup` — entries arrive sorted. `prevDate` is the date the previous page ended on (`""` on the first page): if the first entry has that date, its `DayGroup.Continued` is true and the template omits the day marker; if it shares that month, `MonthGroup.Continued` omits the month kicker. Card times use `At.In(time.Local)`.
  - Routes: `GET /{$}` (query `q`, `tag`, `before`, `day` = previous page's last date, `trashed`), `POST /quick`.
  - Template blocks: `journal-stream` (the groups + "Older entries" control), `journal-card`, `journal-quick` (the form, with `hx-swap-oob` variant), `journal-filters`.

- [ ] **Step 1: Write the failing tests**
  - `TestGroupTimeline` (view_test): entries on 2026-12-01 (two), 2026-11-28 → two months, the first day `TUE`/`01` with `Today` true when `today == "2026-12-01"` and 2 cards in order; a short entry has `Short` and rendered `Body`; a titled entry has `Excerpt` and no `Body`.
  - `TestGroupTimelineContinuesAcrossPages`: with `prevDate "2026-12-01"` and a first entry on that date, the first month and day are `Continued`; with `prevDate "2026-12-03"` only the month is.
  - `TestTimelineShowsEntries`: `.journal-card` count matches; a long entry links `a[href="/journal/e/<id>"]` with text `Read entry →`; month kicker text `DECEMBER 2026`.
  - `TestQuickCaptureNoJS`: `s.Submit(t, s.Alice, "/journal/quick", {"body": {"Lunch by the river."}}, "/journal/")` then the timeline contains the text; entry `At` equals the pinned clock and `Date` its local day.
  - `TestQuickCaptureHTMX`: `PostHX` → 200, body contains `id="journal-stream"` content with the new entry first and an OOB `form.journal-quick` whose textarea is empty.
  - `TestQuickCaptureRejectsEmpty`: blank body via HTMX → 422 and no entry; without HTMX → 422 re-render with `.journal-error`.
  - `TestTimelineFilters`: `?q=river` shows only the matching entry and keeps `q` in the search input; `?tag=reading` likewise; the tag `<select>` lists only live entries' tags; `?tag=` for a tag only on trashed entries shows `.journal-empty`.
  - `TestOlderEntriesPage`: with 35 entries the first page has 30 cards and an `Older entries` link whose `href` and `hx-get` are equal and carry `before=<id of the 30th>` and `day=<its date>` (plus any `q`/`tag`); following it returns the last 5 and no further link.
  - `TestTrashedNoticeOffersUndo`: `GET /journal/?trashed=<id>` for Alice's trashed entry shows `.journal-notice` with `Entry moved to trash` and a form posting to `/journal/restore/<id>`; for a live id, Bob's id or junk, no notice.
- [ ] **Step 2: Run and see them fail.**
- [ ] **Step 3: Implement** handlers, view, templates and CSS. Quick-capture fills `Date`/`Time` from `a.store.Now().In(time.Local)` and has no title or tags (mockups §1 and §7: mono kickers, 52px day column → 38px under 640px, borderless short entries, hairline separators; quick-capture box with the `Write a moment…` placeholder, `Open full editor →`, quiet Save). Search input `hx-get="/journal/"` `hx-trigger="input changed delay:300ms, search"` `hx-target="#journal-stream"` `hx-select="#journal-stream"` `hx-push-url="true"`; the tag select triggers on `change`; a plain submit button inside `<noscript>`.
- [ ] **Step 4: Run and see them pass.**
- [ ] **Step 5: Full check, commit** — `feat(journal): timeline and quick-capture`.

---

### Task 8: Reading view and trash page

**Files:**
- Create: `internal/apps/journal/handlers_trash.go`, `templates/entry.html`, `templates/trash.html`, `trash_handlers_test.go`
- Modify: `handlers.go`, `journal.go` (routes), `templates/index.html` (⋯ menu link to Trash), `internal/ui/toolbar_icons.go` (no change if `edit`/`trash` suffice), `internal/ui/static/app.css`, `handlers_test.go`

**Interfaces:**
- Consumes: `Store.Entry`, `Trash`, `Restore`, `DeleteForever`, `EmptyTrash`, `ListTrash`, `markdown.RenderSimple`.
- Produces routes: `GET /e/{id}`, `POST /trash/{id}` → 303 `/journal/?trashed={id}`, `POST /restore/{id}` → 303 `/journal/e/{id}`, `GET /trash`, `POST /delete/{id}` → 303 `/journal/trash`, `POST /empty-trash` → 303 `/journal/trash`.

- [ ] **Step 1: Write the failing tests**
  - `TestReadingView`: `.journal-kicker` text contains `Tuesday 1 Dec 2026` (Go layout `Monday 2 Jan 2006`; CSS uppercases it) and `at.In(time.Local).Format("15:04")` of the entry; `h1` is the title (no `h1` when untitled); `.journal-prose` holds the rendered body; footer has `a[href="/journal/?tag=reading"]` and the word count; `a[href="/journal/edit/<id>"]` exists and `htmlassert.Attr(it, "aria-label") == "Edit"`; `form[action="/journal/trash/<id>"]` exists and its button's `aria-label` is `Move to trash` (one qualifier per selector, attributes checked with `Attr`).
  - `TestEntryActionsAreIconOnly`: the Edit link and the trash button have empty `htmlassert.Text` (only the SVG) and a `title` equal to their `aria-label`.
  - `TestReadingViewIs404`: for Bob on Alice's id, for a trashed id, for `abc` and `0`.
  - `TestTrashFlow`: POST trash → 303 to `/journal/?trashed=<id>`; `/journal/e/<id>` → 404; `/journal/trash` lists it with `Deleted forever in 20 days`, a Restore form and a Delete forever form; Restore → 303 to `/journal/e/<id>` and it reads again.
  - `TestTrashRoutesAreOwnerScoped`: Bob's POSTs to `/journal/trash/`, `/restore/`, `/delete/` with Alice's ids → 404; Bob's Empty trash leaves Alice's trash intact.
  - `TestDeleteForeverAndEmptyTrashConfirm`: both forms carry `data-confirm` (the suite-wide gate in `internal/ui/static/theme.js`) — `Delete this entry forever? This can't be undone.` and `Delete everything in the trash forever? This can't be undone.` — and are plain POST forms that work without JS.
- [ ] **Step 2: Run and see them fail.**
- [ ] **Step 3: Implement** (mockups §2 and §6; reading column at `--measure` in `--font-body`; footer icons faint `--c-text-faint` until `:hover`/`:focus-visible`; under `(hover: none)` they stay at full `--c-text-dim`, extending the existing media-query block).
- [ ] **Step 4: Run and see them pass.**
- [ ] **Step 5: Full check, commit** — `feat(journal): reading view and trash`.

---

### Task 9: Composer — new, edit, preview

**Files:**
- Create: `internal/apps/journal/compose.go`, `templates/compose.html`, `compose_test.go`
- Modify: `journal.go` (routes), `internal/ui/toolbar_icons.go` (`eye`, `collapse` from the mockups' `t-eye`/`t-collapse` symbols), `internal/ui/toolbar_icons_test.go` if it pins names, `internal/ui/static/app.css`

**Interfaces:**
- Consumes: `EntryInput.Parse`, `Store.Create`, `Store.Update`, `Store.Entry`, `Store.Tags`, `markdown.RenderSimple`.
- Produces:
  - `type composeView struct { ID int64; In EntryInput; Errors FieldErrors; DetailsOpen bool; TagOptions []string; MetaLine string }` — `MetaLine` like `TUE 1 DEC 2026 · 21:12`; `DetailsOpen` is true when any of `date`, `time` has an error.
  - Routes: `GET /new` (Date/Time default to `a.store.Now().In(time.Local)`), `POST /new` → 303 `/journal/e/{id}`, `GET /edit/{id}`, `POST /edit/{id}` → 303 `/journal/e/{id}`, `POST /preview` → fragment `journal-preview` (rendered body in `.journal-prose`; empty body → the placeholder `Nothing to preview yet.`).
  - Markup hooks for Task 10: `form.journal-compose[data-draft-key="journal:draft:new"|"journal:draft:<id>"]`, `textarea.journal-body`, `.journal-fbar[hidden]` with `button[data-md="bold|italic|heading|quote|list|olist|link"]`, `input#journal-fs.visually-hidden` + `label[for="journal-fs"]` icon buttons (`expand` while off, `collapse` while on, swapped by CSS), `details.journal-details` with `summary` `Details ▸`, `.journal-draft[hidden]` holding `Draft restored · <button>Discard</button>`, `button.journal-preview-btn[hidden]` with `hx-post="/journal/preview"` `hx-target="#journal-preview"` `hx-include="closest form"`, `#journal-preview[hidden]`.

- [ ] **Step 1: Write the failing tests**
  - `TestNewFormDefaultsToNow`: pinned clock 2026-12-01 10:12 UTC with `time.Local` whatever the machine has → the date/time inputs hold `entryDate(clock, time.Local)` and that time's local `15:04`; `details.journal-details` is not `[open]`.
  - `TestNewFormIsPaper`: title input placeholder `Title, if you like`; no `.journal-prompt` (J3); the Details panel has `input[name="date"]`, `input[name="time"]`, `input[name="tags"]` with `list="journal-tag-options"` and a datalist of live tags only.
  - `TestCreateFromComposer`: `Submit` `/journal/new` with title/body/date `2026-11-28`/time `16:05`/tags → 303 to `/journal/e/<id>`; the entry's `Date == "2026-11-28"`.
  - `TestComposerErrorsReRender`: empty body → 422, the body field shows its message, other values kept; bad date → 422 with `details.journal-details[open]`.
  - `TestEditForm`: prefilled from the entry (date/time in local), saves changes; Bob → 404; a trashed id → 404.
  - `TestPreview`: `PostHX /journal/preview` with `**hi**` → contains `<strong>hi</strong>` inside `.journal-prose`; `<script>` is stripped.
  - `TestFullScreenWorksWithoutJS`: the page has `input#journal-fs[type="checkbox"]` and both `label[for="journal-fs"]` buttons with `aria-label` `Full screen` / `Leave full screen`.
- [ ] **Step 2: Run and see them fail.**
- [ ] **Step 3: Implement** compose handlers and the template (mockups §3). CSS: `.journal-compose` paper canvas on `--c-bg-subtle`; borderless title (`--font-display`, 30px) and body textarea (`--font-body`, 17px/1.75, no border, no resize handle, transparent background); `.journal-compose:focus-within .journal-fbar:not([hidden])` shows the bar (fade 150ms; none under `prefers-reduced-motion`); `body:has(#journal-fs:checked) .shell-bar, … .app-sidebar, … .app-footer { display: none; }` and `main:has(#journal-fs:checked)` full width, mirroring `body:has(.later-reader)`. Bottom line: Preview icon, spacer, `Cancel` link (to `/journal/e/<id>` or `/journal/`), `button.primary` `Save entry`.
- [ ] **Step 4: Run and see them pass.**
- [ ] **Step 5: Full check, commit** — `feat(journal): distraction-free composer with preview`.

---

### Task 10: `journal.js` — the composer's enhancements

**Files:**
- Modify: `internal/apps/journal/static/journal.js`, `templates/compose.html` and `templates/index.html` (script tag `<script src="/journal/journal.js" defer>` in the `head` block), `compose_test.go`

**Interfaces:**
- Consumes: the markup hooks listed in Task 9's Produces; `OnSuite.notices.show/clear` (`internal/ui/static/htmx-notices.js`).
- Produces: nothing other tasks call. One IIFE with one function per behaviour, each a no-op when its hook is absent.

Behaviours, each a named function:
1. `autoGrow` — the body textarea grows with its content (height = `scrollHeight`), on `input` and once on load.
2. `formattingBar` — removes `hidden` from `.journal-fbar`; each `data-md` button wraps the selection (`**`, `*`) or prefixes the selected lines (`## `, `> `, `- `, `1. `), or inserts `[text](https://)` selecting `https://`; `mousedown` on the bar `preventDefault`s so the textarea keeps focus. Shortcuts `Ctrl/Cmd+B`, `I`, `K` on the textarea.
3. `fullScreen` — restores `#journal-fs` from `localStorage['journal:fullscreen']` on load, saves on `change`, and `Escape` unchecks it (not while a `<dialog>` is open).
4. `drafts` — on `input` (debounced 500ms) saves `{title, body, date, time, tags, savedAt}` to `localStorage[form.dataset.draftKey]`; on load, if a draft exists and differs from the form, fills the fields and un-hides `.journal-draft`; Discard removes the draft and reloads the page; `submit` removes it. Every `localStorage` access in `try/catch`. In full-screen mode the bottom line's `.journal-wordcount` shows `N words · draft saved HH:MM`.
5. `detailsSummary` — while `details.journal-details` is closed, its `summary` reads `Details ▸` or, when tags are set, `N tag(s) ▸`; open: `Details ▾`.
6. `preview` — un-hides the Preview button; on click toggles between the textarea and `#journal-preview` (the htmx request fills it), setting `aria-pressed`.
7. `notices` — `htmx:responseError`/`htmx:sendError` on the quick-capture form and the preview call `OnSuite.notices.show(anchor, 'journal-error', message)`; the next successful swap clears it (PATTERNS.md "Server-rejection surfaced as a dismissable notice").

- [ ] **Step 1: Write the failing tests**
  - `TestJournalScriptIsServed`: `GET /journal/journal.js` → 200, `Content-Type` `text/javascript; charset=utf-8`; body contains each function name above.
  - `TestPagesLoadTheScript`: `/journal/` and `/journal/new` have `script[src="/journal/journal.js"]`.
  - `TestNoInlineScriptOrStyle`: on `/journal/`, `/journal/new`, `/journal/e/<id>`, `/journal/trash`: no `script` without `src`, no element with a `style` attribute, no `hx-on` attribute.
- [ ] **Step 2: Run and see them fail.**
- [ ] **Step 3: Implement `journal.js`** (ES5 style like `books.js`; no frameworks).
- [ ] **Step 4: Run and see them pass.**
- [ ] **Step 5: Full check, commit** — `feat(journal): composer toolbar, drafts and full screen`.

---

### Task 11: Demo entries and docs

**Files:**
- Create: `docs/screenshots/seed/journal.go`
- Modify: `docs/screenshots/seed/seed.go` (call `seedJournal`), `docs/screenshots/seed/seed_test.go` (`TestSeedFillsEveryApp`), `docs/user/journal.md` (finish the J1 guide), `AGENTS.md` (app list in "What this is"), `README.md` (app list), `docs/developers/index.md`, `docs/developers/repository-layout.md`

**Interfaces:**
- Consumes: `journal.NewStore`, `(*Store).Create`, `journal.EntryFields`, `(*Store).Trash`.
- Produces: `func seedJournal(ctx context.Context, st *journal.Store, userID int64, now time.Time) error` — about 15 entries over the last 40 days: mostly short moments, three titled essays with headings, a list and a blockquote, tags `family`, `reading`, `commute`, `walks`, one entry in the trash. Generic content only — no real names, places or personal details.

- [ ] **Step 1: Write the failing test** — extend `TestSeedFillsEveryApp` (as it does for Focus/Books): after seeding, the demo user's `List` returns ≥ 14 entries and `ListTrash` 1.
- [ ] **Step 2: Run and see it fail.**
- [ ] **Step 3: Implement the seed; finish the docs** (guide sections: Writing an entry — quick-capture, the composer, Details, full screen, drafts; Reading back — timeline, reading view; Tags and search; The trash).
- [ ] **Step 4: Run and see it pass.**
- [ ] **Step 5: Full check, commit** — `docs(journal): demo entries and the J1 user guide`.

---

### Task 12: Verify in the browser and open the PR

- [ ] **Step 1: Run a seeded demo server**

Build to the scratchpad, seed with `go run ./docs/screenshots/seed` into a scratch data dir, add a `.claude/launch.json` entry (`onsuite-journal`, port 8095), and `preview_start` it.

- [ ] **Step 2: Check by hand, light and dark, desktop and 375px**
  - Timeline: month/day grouping, short vs long cards, quick-capture (with and without JS), search-as-you-type, tag filter, Older entries.
  - Reading view: typography, Hebrew paragraph right-to-left, faint icon-only Edit/Trash, Move to trash → Undo notice → Restore.
  - Composer: paper look, Details open/closed summary, toolbar appears only while typing, shortcuts, Preview, full screen on/off/Esc and remembered after reload, draft restore + Discard, 422 errors with Details open.
  - Trash page: days left, Delete forever and Empty trash confirmations.
  - `/admin/` card and `/admin/jobs` lists `purge journal trash` and Run now works.
  - Sidebar/home badge in burgundy, both themes.

- [ ] **Step 3: Fix anything found** (with a test where one fits), full check, commit.

- [ ] **Step 4: Push and open the PR**

```bash
git push -u origin feat/journal-j1
gh pr create --title "feat(journal): ON Journal J1 — write & read" --body "<summary, spec/plan links, screenshots, test plan>"
```
Then bind it with the ccd_pr tools and hand it to Ilia. Remove the launch.json entry and scratch data when the PR is merged.
