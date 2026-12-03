# ON Journal toolbar, reading width, heatmap, screenshots — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the Journal's untidy header with a Notes-style toolbar. Also narrow the timeline into a reading column, stretch the Stats heatmap to full width, and add Journal screenshots to the docs.

**Architecture:** This is a template and CSS change in `internal/apps/journal` and `internal/ui/static/app.css`.
- A new `journal-toolbar` partial replaces `journal-head`.
- The ⋯ menu's close-on-outside-click lives in the suite's `theme.js`, which every page loads, so it works on Journal pages that don't load `journal.js`.
- The screenshots use the existing seed and capture tools in `docs/screenshots`.

**Tech Stack:** Go `html/template` and HTMX, plain CSS, plain JS (no build step), strict CSP (no inline script or style).

**Spec:** `docs/superpowers/specs/2026-12-03-journal-toolbar-design.md`

## Global Constraints

- The view tabs are **Timeline**, **Calendar**, **Stats** and **Templates**, in that order. Their hrefs are `/journal/`, `/journal/calendar`, `/journal/stats` and `/journal/templates`.
- The ⋯ menu holds exactly **Trash** (`/journal/trash`) and **Export / Import** (`/journal/archive`).
- The timeline column is `max-width: 42rem`, centred. The toolbar keeps the full width of `main`.
- The phone breakpoint is `@media (max-width: 640px)`.
- No inline `style=` or `<script>` blocks (`TestNoInlineScriptOrStyle` and the platform CSP tests).
- Full check:
  ```
  gofmt -l .
  go vet ./...
  go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
  go mod tidy && git diff --exit-code go.mod go.sum
  go test ./... -race -count=1
  ```
- One commit per task.

## Review Focus

1. **A filtered timeline** (mood or date chip showing) still fits the toolbar. The chips wrap inside the right-hand group instead of pushing New entry off-screen. Check this in the browser at 1280px and 375px (Task 1, Step 6).
2. **An htmx search swap** replaces only `#journal-stream`. It must still land inside the new column wrapper, not outside it (Task 2's test).
3. **An open ⋯ menu** closes on a click elsewhere and on Esc, also on Stats and Calendar, which don't load `journal.js` (Task 1's script test plus the browser check).
4. **A narrow Stats page** (≤580px container) still drops to 26 weeks with square cells, and the label row lines up with the grid ends (Task 3's browser check).
5. **Dark theme:** toolbar buttons, the active tab and the menu panel use tokens only, with no hard-coded colours (screenshots in Task 4 include one dark README thumbnail).

---

### Task 1: Toolbar replaces the Journal header

**Files:**
- Modify: `internal/apps/journal/templates/journal.partial.html`. Replace `{{define "journal-head"}}` with `{{define "journal-toolbar"}}`.
- Modify: the eight callers. Each one's `{{template "journal-head" ...}}` becomes `{{template "journal-toolbar" ...}}` with only `Tab` and `Filters`; the `Plain` key goes:
  - `index.html`, `calendar.html`, `stats.html`, `templates.html`, `template_form.html`, `trash.html`, `archive.html`, `entry.html`.
- Modify: `internal/apps/journal/templates/index.html`. Add the timeline's own `<h1>` with the badge, right after the toolbar.
- Modify: `internal/ui/toolbar_icons.go`. Add a `calendar` icon.
- Modify: `internal/ui/toolbar_icons_test.go`. Add `"calendar"` to the known names.
- Modify: `internal/ui/static/theme.js`. Close `details[data-menu]` on an outside click or Esc.
- Modify: `internal/ui/static/app.css`, in the ON Journal section:
  - Remove `.journal-head`, `.journal-subnav`, `.journal-menu*`, `.journal-filters + .journal-menu`, and the `@media (max-width: 40rem)` filters block.
  - Keep `.journal-badge` and the `.journal-filters` input/select rules.
- Modify tests:
  - `internal/apps/journal/chrome_test.go`
  - `handlers_test.go:188,494`
  - `archive_handlers_test.go:164`
- Create: `internal/ui/journal_toolbar_test.go`, for the CSS and `theme.js` checks.

**Interfaces:**
- Produces:
  - Template `journal-toolbar`, taking a dict: `Tab` ∈ {"journal","calendar","stats","templates",""} and `Filters` (the timeline's view, or nil).
  - Class `.journal-toolbar` on the wrapper.
  - `nav.journal-subnav` holding only the four view links. It keeps its class, so the existing `aria-current` tests in `lookback_handlers_test.go` and `templates_handlers_test.go` still pass.
  - `.journal-toolbar-end` holding the filters, `details.journal-menu[data-menu]` and New entry.
  - The `data-menu` attribute contract in `theme.js`.

**Markup** (the part a builder can't guess):

```html
<div class="journal-toolbar">
  <nav class="journal-subnav" aria-label="Journal">
    <a href="/journal/" class="toolbar-btn toolbar-btn-nav[ toolbar-btn-active]"[ aria-current="page"]>{{ticon "list"}}Timeline</a>
    … Calendar {{ticon "calendar"}}, Stats {{ticon "stats"}}, Templates {{ticon "doc"}} …
  </nav>
  <div class="journal-toolbar-end">
    {{with .Filters}}{{template "journal-filters" .}}{{end}}
    <details class="journal-menu" data-menu>
      <summary class="toolbar-btn toolbar-btn-disclosure" aria-label="More" title="More">{{ticon "more"}}</summary>
      <div class="journal-menu-panel">
        <a class="shell-menu-item" href="/journal/trash">{{ticon "trash"}}<span>Trash</span></a>
        <a class="shell-menu-item" href="/journal/archive">{{ticon "export"}}<span>Export / Import</span></a>
      </div>
    </details>
    <a class="button primary" href="/journal/new">New entry</a>
  </div>
</div>
```

The timeline heading in `index.html`, right after the toolbar:

```html
<h1 class="journal-title"><span class="journal-badge {{appColor "journal"}}">{{icon "journal"}}</span>Journal</h1>
```

- [ ] **Step 1: Write the failing tests** in `chrome_test.go`

```go
// TestToolbarOnEveryJournalPage pins the toolbar (spec "Toolbar"): the four
// views as toolbar buttons, the ⋯ menu with Trash and Export / Import, and
// New entry, on every page that had the old header.
func TestToolbarOnEveryJournalPage(t *testing.T)
```
- For each of these paths:
  - `/journal/`, `/journal/calendar`, `/journal/stats`, `/journal/templates`, `/journal/templates/new`, `/journal/trash`, `/journal/archive`, `/journal/e/{id}`.
- Assert:
  - `QueryAll(".journal-toolbar nav.journal-subnav a.toolbar-btn")` has 4 links.
  - Their trimmed texts are `["Timeline","Calendar","Stats","Templates"]`, and their hrefs are as in Global Constraints.
  - `.journal-toolbar details.journal-menu` has the `data-menu` attribute.
  - Its `summary` has the class `toolbar-btn`.
  - Its links' hrefs are `["/journal/trash","/journal/archive"]`.
  - `.journal-toolbar a[href="/journal/new"]` has the class `primary`.
  - The page has no `.journal-head` and no `.journal-head-title`.

```go
// TestToolbarMarksTheCurrentView: the current tab is both aria-current and
// toolbar-btn-active; no other tab is either.
func TestToolbarMarksTheCurrentView(t *testing.T)
```
- Expected current tab per page:
  - `/journal/` → `/journal/`
  - `/journal/stats` → `/journal/stats`
  - `/journal/trash` → none
- For each page, assert that exactly the expected link carries both `aria-current="page"` and `toolbar-btn-active`.

```go
// TestOnlyTheTimelineHasFiltersAndTheBadgeTitle (spec "Toolbar",
// "Headings").
func TestOnlyTheTimelineHasFiltersAndTheBadgeTitle(t *testing.T)
```
- `/journal/`:
  - Has `.journal-toolbar-end .journal-filters`.
  - Has exactly one `h1`, with class `journal-title`, text `Journal`, and a `.journal-badge` inside.
- `/journal/stats` and `/journal/calendar`:
  - Have no `.journal-filters` and no `.journal-title`.
  - Still have exactly one `h1`.

Update the existing tests:
- `handlers_test.go:188`: `.journal-subnav .journal-filters` → `.journal-toolbar-end .journal-filters`.
- `handlers_test.go:494`: `.journal-subnav .journal-mood-filter` → `.journal-toolbar-end .journal-mood-filter`.
- `archive_handlers_test.go:164` keeps `.journal-menu a[href="/journal/archive"]`. It should pass unchanged; leave it.

- [ ] **Step 2: Write the failing CSS, icon and script tests** in `internal/ui/journal_toolbar_test.go`, using the `loadAppCSS`/`mustDeclare` helpers from `cssrules_test.go`.

```go
func TestJournalToolbarLayout(t *testing.T)
```
Uses `css.mustDeclare`:
- `"", ".journal-toolbar"`: `display: flex`, `flex-wrap: wrap`, `justify-content: space-between`, `align-items: center`.
- `"", ".journal-toolbar-end"`: `display: flex`, `flex-wrap: wrap`, `align-items: center`.
- `"", ".journal-menu-panel"`: `position: absolute`, `right: 0`.
- `"@media (max-width: 640px)", ".journal-toolbar-end"`: `flex: 1 0 100%`.

```go
// The ⋯ menu closes like the user menu, on every page (theme.js is the
// suite script every page loads).
func TestThemeScriptClosesDataMenus(t *testing.T)
```
- Read `theme.js` from `ui.Static()`.
- It must contain:
  - `querySelectorAll("details[data-menu][open]")`
  - `e.key !== "Escape"`
  - `initMenus();`

In `toolbar_icons_test.go`, add `"calendar"` to `names`.

- [ ] **Step 3: Run the tests and see them fail**

Run: `go test ./internal/apps/journal/ ./internal/ui/ -count=1`
Expected: FAIL. There is no `.journal-toolbar`, no `calendar` icon, and no `initMenus`.

- [ ] **Step 4: Implement**
- **Templates:** as in the Markup above. Remove the old `journal-head` define entirely.
- **`calendar` icon:** a 24×24 `toolbar-icon` showing a page with a top bar and two rings. Draw it as `rect` plus `path`, using the stroke style of the other icons.
- **`theme.js`:** add `initMenus()`, called after `initUserMenu()`. It works with delegated `click` and `keydown` listeners on `document`:
  - A click outside an open `details[data-menu]` closes it.
  - Esc closes every open one and focuses its `summary`.

  Delegation is needed because htmx can swap the toolbar in.
- **CSS** (tokens only):
  - `.journal-toolbar`: padding-bottom `var(--s-3)`, border-bottom `1px solid var(--c-border)`, gap `var(--s-3)`, `font-size: var(--fs-sm)`.
  - `.journal-subnav`: `display: flex; flex-wrap: wrap; gap: var(--s-1)`.
  - `.journal-toolbar-end`: gap `var(--s-2)`.
  - `.journal-filters`: lose `margin-left: auto` and `padding-bottom`, and set `margin: 0`.
  - `.journal-menu`: `position: relative`.
  - `.journal-menu summary`: `list-style: none`, plus `::-webkit-details-marker { display: none }`.
  - `.journal-menu-panel`: positioned below the summary, `right: 0`, `z-index: 10`, `min-width: 12rem`, with the look of `.shell-user-menu-panel`. Read that rule (`grep -n "shell-user-menu-panel" app.css`) and reuse its values.
  - `.journal-title`: the old `.journal-head h1` rule (flex, gap, `margin: 0`).
  - Phone: `@media (max-width: 640px) { .journal-toolbar-end { flex: 1 0 100%; } }`, plus the search box `flex: 1 1 10rem`.

- [ ] **Step 5: Run the tests and see them pass**

Run: `go test ./internal/apps/journal/ ./internal/ui/ ./internal/platform/... -count=1`
Expected: PASS, with the lookback and templates tests unchanged.

- [ ] **Step 6: Check in the browser.** Build, seed the demo data (`docs/screenshots/README.md`) and serve it through `.claude/launch.json` in the main checkout.
- At 1280×800, on Timeline, Stats, Calendar, Templates, Trash and an entry:
  - The toolbar is one row.
  - The active tab is highlighted.
  - ⋯ opens a styled panel, which closes on an outside click and on Esc.
- At 375px:
  - The views are on the first row; the filters, ⋯ and New entry are on the second.
- With `?mood=good`:
  - The chip fits.
- In dark theme, take one screenshot.

- [ ] **Step 7: Commit**

```bash
git add internal docs
git commit -m "feat(journal): a Notes-style toolbar replaces the header"
```

### Task 2: Timeline reading column

**Files:**
- Modify: `internal/apps/journal/templates/index.html`. Wrap the trash notice, On This Day, `journal-quick` and `journal-stream` in `<div class="journal-column stack">`. The h1 stays outside, with the toolbar, but is aligned to the column (see the CSS below).
- Modify: `internal/ui/static/app.css`.
- Test: `internal/apps/journal/chrome_test.go`, `internal/ui/journal_toolbar_test.go`.

**Interfaces:**
- Consumes: `.journal-title` from Task 1.
- Produces: `.journal-column`.

- [ ] **Step 1: Write the failing tests**

```go
// TestTimelineIsOneColumn: quick capture, On This Day and the stream sit in
// .journal-column; a search swap (hx-select #journal-stream) keeps it there.
func TestTimelineIsOneColumn(t *testing.T)
```
- Seed a year-ago entry so On This Day shows.
- `GET /journal/` must have:
  - `.journal-column #journal-quick`
  - `.journal-column #journal-stream`
  - `.journal-column #journal-otd`
- `GET /journal/?q=x` with `HX-Request: true` (use `s.GetHX` if present; else `s.Do` with the header) must have `#journal-stream`.

In `journal_toolbar_test.go`:
- `TestJournalTimelineColumn`: `mustDeclare("", ".journal-column", "max-width: 42rem", "margin-inline: auto", "width: 100%")`.
- Also `mustDeclare("", ".journal-title", "max-width: 42rem", "margin-inline: auto")`, so the heading lines up with the column.

- [ ] **Step 2: Run them and see them fail.**
Run: `go test ./internal/apps/journal/ ./internal/ui/ -run 'Column' -count=1`
Expected: FAIL.

- [ ] **Step 3: Implement** the wrapper and the two CSS rules. `.journal-title` also gets `width: 100%`.

- [ ] **Step 4: Run them and see them pass.** Also check in the browser at 1280px that the column is centred and that a search keeps the results in it.

- [ ] **Step 5: Commit**

```bash
git commit -am "feat(journal): the timeline reads as a 42rem column"
```

### Task 3: Full-width heatmap

**Files:**
- Modify: `internal/ui/static/app.css` (`.journal-hm`, `.journal-heatmap`, `.journal-heatmap i`).
- Test: `internal/ui/journal_toolbar_test.go`.

- [ ] **Step 1: Write the failing test**

```go
func TestJournalHeatmapFillsTheWidth(t *testing.T)
```
Uses `css.mustDeclare`:
- `".journal-hm"`: `width: 100%`.
- `".journal-heatmap"`: `grid-auto-columns: minmax(0, 1fr)` and `grid-template-rows: repeat(7, auto)`.
- `".journal-heatmap i"`: `aspect-ratio: 1`, `width: 100%`.

- [ ] **Step 2: Run it and see it fail.**

- [ ] **Step 3: Implement.**
- Drop the fixed 9px column, row, width and height.
- Keep `gap: 2px` and `overflow: hidden`.
- Leave the 580px container query (26 weeks) as is.

- [ ] **Step 4: Run it and see it pass. Check in the browser:**
- At 1280px the heatmap spans the stat cards' width with square cells, and the `.journal-hml` labels sit under its ends.
- At 375px it shows 26 weeks, still square.

- [ ] **Step 5: Commit**

```bash
git commit -am "feat(journal): the Stats heatmap fills the page width"
```

### Task 4: Journal screenshots

**Files:**
- Modify: `docs/screenshots/capture/shots.go`. Add a `// docs/user/journal.md` group after Focus's, plus README thumbnails.
- Modify: `docs/screenshots/seed/seed_test.go`:
  - Add `"journal"` to `shotIDs`, `lookup` and `shotIDRe`.
  - The lookup is `journal.NewStore(handle).Entry(ctx, demo.ID, id)`, returning the entry's `Title`.
- Modify: `docs/user/journal.md`, `README.md`.
- Create: the PNGs in `docs/user/images/` and `docs/images/`.

**Shots** (names are fixed; URLs and heights are a starting point; adjust the height so nothing is cut mid-row):

| File | URL | Notes |
|---|---|---|
| `docs/user/images/journal-timeline.png` | `/journal/` | Height 900 |
| `docs/user/images/journal-composer.png` | `/journal/new` | Setup: open `details.journal-details`, type a title and two lines into `#journal-body` (look up the real ids in `compose.html`). Height 820 |
| `docs/user/images/journal-entry.png` | `/journal/e/{ID of "A slower Sunday"}` | Has photos and a place. Height 1000 |
| `docs/user/images/journal-calendar.png` | `/journal/calendar` | Height 760 |
| `docs/user/images/journal-stats.png` | `/journal/stats` | Height 820 |
| `docs/images/app-journal-light.png` | `/journal/` | Default size |
| `docs/images/app-journal-dark.png` | `/journal/` | `Theme: "dark"` |

- [ ] **Step 1: Write the failing test.**
  - Add `"journal": {<id>: "A slower Sunday"}` to `shotIDs`, with the `lookup` entry. Find the ID by running the seed and reading `journal_entries`, or from fixture order.
  - Extend `shotIDRe` with `journal/e`.
  - Add the five `journal-*` shots and two `app-journal-*` shots to `shots.go`.

  Run: `go test ./docs/screenshots/... -count=1`
  Expected: PASS once the ID is right. Fix the ID until it passes.

- [ ] **Step 2: Capture.** Follow "Refreshing every screenshot" in `docs/screenshots/README.md` with `VERSION=7.1.0`, `--only` the seven new files.
  - Look at each PNG.
  - If a page looks thin, add to `docs/screenshots/seed/journal.go`, not to the capture setup, then re-seed.

- [ ] **Step 3: Place the guide images** in `docs/user/journal.md`, each with alt text that describes what it shows, in the style of `focus.md`:
  - timeline → under "Reading back"
  - composer → under "The composer"
  - entry → under "Reading back", after the timeline
  - calendar → "Calendar"
  - stats → "Stats"

- [ ] **Step 4: Add the README thumbnail.** Under `### ON Journal`, add the same `<p align="center"><picture>` block as ON Books, with alt text "ON Journal: the timeline, with quick capture above the latest entries".

- [ ] **Step 5: Run the full check** (Global Constraints). Expected: all green.

- [ ] **Step 6: Commit**

```bash
git add docs README.md
git commit -m "docs(journal): screenshots for the guide and the README"
```
