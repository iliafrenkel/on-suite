# ON Journal J3 — Blank page Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Help with the blank page: an optional mood on every entry, a quiet rotating prompt in the new-entry composer, and reusable templates (four built-in, plus your own on a new Templates page) that fill the composer.

**Architecture:** Mood is a column J1 already created (`journal_entries.mood`), so it is wiring: `EntryInput`/`EntryFields`/`Entry`, the composer, quick capture, the timeline's `?mood=` filter and two pills. Prompts and the four built-in templates are Go data in `prompts.go`. Custom templates get a `journal_templates` table, store methods, a Templates page with its own form, and a picker in the composer that fills the body with script (and a `?template=` prefill on `/journal/new` without it).

**Tech Stack:** Go 1.22+ `ServeMux`, `html/template`, htmx 2.0.10, SQLite via `modernc.org/sqlite`, `math/rand/v2`, plain ES5-style JavaScript.

**Spec:** [docs/superpowers/specs/2026-12-01-on-journal-design.md](../specs/2026-12-01-on-journal-design.md) — J3 row of §2, §3.2 (Templates tab), §3.3 (quick-capture mood chips, `?mood=` filter, mood in card metadata and the reading kicker), §4.1 (Details: Mood, Template), §4.3, §6 (`mood` column, `0003_templates.sql`), §8, §9. Mockups: [2026-12-01-on-journal-mockups.html](../specs/2026-12-01-on-journal-mockups.html) §1 (quick-capture chips, `.mood` pills), §2 (mood in the kicker), §3 (prompt line at rest; Mood chips and Template picker in Details). Builds on J1 (#647) and J2 (#654).

## Global Constraints

- Everything in J1's and J2's Global Constraints still holds (ids, `user_id` filtering, 404 for missing/trashed/foreign, `formatTime`/`parseTime`, `STRICT`, CSP: no inline script, no `style=""`, no `hx-on`; icon-only buttons have `aria-label` and `title`).
- Moods, in this order, value → label: `great` → `Great`, `good` → `Good`, `steady` → `Steady`, `low` → `Low`, `rough` → `Rough`. `""` is no mood. Any other posted value is refused with `Pick one of the moods.` (`errs["mood"]`); an unknown `?mood=` on the timeline is ignored.
- Template limits: name required, ≤ **80 runes**; text required, ≤ **10 000 runes**; tags parsed with `ParseTags`. Stored `default_tags` is the parsed tags joined with `", "`.
- Built-in template keys and names (immutable, never stored): `evening` *Evening Check-in*, `morning` *Morning Pages*, `three-good-things` *Three Good Things*, `weekly` *Weekly Reflection*. They have no tags. Their text is fixed in Task 4.
- Prompts: 60 of them (12 each in observation, reflection, gratitude, memory, perspective), each one line ≤ **90 runes**, no duplicates, sentence case, ending in `?` or `.`; grounded and plain, not therapy-speak. Ilia reviews the list in the PR.
- Prompt dismissal is remembered in this browser for the rest of the day: `localStorage["journal:prompt-dismissed"]` = the browser's local `YYYY-MM-DD`.
- Copy, verbatim: `Mood`, `Great`, `Good`, `Steady`, `Low`, `Rough`, `Use this prompt`, `Another prompt`, `Dismiss prompt`, `Template`, `None`, `Built-in`, `Yours`, `Templates`, `New template`, `Write with this`, `Copy`, `Edit`, `Delete`, `Name`, `Text`, `Tags added`, `Save template`, `Cancel`, `No templates of your own yet.`, `Mood: <Label>`, `Clear mood filter`. Confirms: `Replace what you've written with this template?` (composer), `Delete this template? Entries written with it stay as they are.` (Templates page). Errors: `Pick one of the moods.`, `Give the template a name.`, `Keep the name to 80 characters or fewer.`, `Write the template's text.`, `Keep the template to 10000 characters or fewer.`
- New toolbar icon `shuffle`, path from the mockups' `#t-shuffle` (24-unit grid, 1.5 stroke). `plus` and `close` already exist.
- Work on branch `feat/journal-j3` in a worktree under `.claude/worktrees/`, never on `main`. One PR as `iliafrenkel-claude`; never merge. Full check green on every commit:
  ```bash
  gofmt -l .
  go vet ./...
  go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
  go mod tidy && git diff --exit-code go.mod go.sum
  go test ./... -race -count=1
  ```
- Lessons: add a helper in the task that first calls it (staticcheck U1000); `htmlassert` supports one qualifier per selector; a script-set `.value` or `.checked` fires no `input` event — dispatch one so drafts and the Details summary notice; CSS that sets `display` on an element JS hides with `hidden` needs its own `[hidden]` rule; `--swatch-line` exists only inside a `.swatch-c-*` container; the controller does the browser checks.

## Decisions (Ilia, while planning)

- **Built-in templates show on the Templates page, read-only, each with Copy.** Copy opens the new-template form filled from it (name `<Name> (copy)`); nothing is saved until Save.
- **Dismiss hides the prompt for the rest of the day** in this browser.
- **One PR**, like J2.

## Deviations from the spec (decided while planning)

- **Routes are verb-first, like J1's:** `GET /templates`, `GET|POST /templates/new` (`?from=<key or id>` prefills), `GET|POST /templates/edit/{id}`, `POST /templates/delete/{id}`, `GET /prompt?exclude=…`. Templates use their own page files (`templates.html`, `template_form.html`), not `_prompt.html`-style partial files: the prompt is a `define` in `compose.html`.
- **The template picker needs JavaScript.** It is hidden without script; the no-JS path is `/journal/new?template=<key or id>`, which every row on the Templates page links to as **Write with this**. Applying a template replaces the body and adds its tags (keeping the ones already typed); the picker has no `name`, so it never reaches the server.
- **`?template=` with an unknown key, a bad id or someone else's id is a 404** (spec §9: invalid template IDs are 404).
- **The prompt shows only on `GET /journal/new` without `?template=`**, and script hides it when a restored draft has text. Use this prompt inserts `> <prompt>` and a blank line at the top of the body and hides the prompt line.
- **The `?mood=` filter is reached from the mood pills** (cards and the reading view link to `/journal/?mood=<value>`). While it is on, the sub-nav filters show a `Mood: Good` chip with a clear link and carry `mood` as a hidden field, so search and the tag filter keep it. There is no mood selector in the sub-nav (the mockup has none; J4's mood breakdown links here too).
- **Unsetting a mood needs JavaScript** (clicking the chosen chip again). Radios can't be cleared without script; a no-JS user can still change the mood.
- **Template names need not be unique**; the picker groups Built-in and Yours.
- **The admin card gains `Custom templates`** (count only).

## Review Focus

- **Clearing a mood:** an entry saved as `steady`, edited, chip clicked off, saved → no mood on the reading view, the card and the edit form. Store test in Task 1 (`Update` with `Mood: ""`), browser check in Task 2.
- **Odd mood input:** posting `happy`, `GREAT` or ` good` is refused with `Pick one of the moods.` and the Details panel opens; `/journal/?mood=happy` shows the whole timeline. Tests in Tasks 1 and 2.
- **Someone else's template:** edit, delete, `?from=` and `?template=` with another user's id, a trashed-entry-style unknown id, `0`, `abc` → 404, and the other user's template is unchanged. Tests in Tasks 5 and 6.
- **Template over existing text:** picking a template when the body has text asks first; Cancel leaves body, tags and the picker as they were. Browser check in Task 6 (script).
- **Shuffling through every prompt:** `/journal/prompt` with all 60 indexes excluded still returns a prompt (never a 500 or an empty block), and a long `exclude` with junk values is ignored safely. Tests in Task 3.

## File map

| File | Responsibility |
|---|---|
| `internal/apps/journal/mood.go` | `Moods`, `MoodLabel`, `validMood` |
| `internal/apps/journal/prompts.go` | `Prompts`, `PickPrompt`, `Starter`, `Starters`, `StarterByKey` |
| `internal/apps/journal/templates.go` | `Template`, `TemplateInput`, `TemplateFields`, template store methods |
| `internal/apps/journal/handlers_templates.go` | Templates page, form, create/edit/delete, picker data |
| `internal/apps/journal/migrations/0003_templates.sql` | `journal_templates` |
| `internal/apps/journal/{entry,store,compose,view,handlers,handlers_trash,admin,journal}.go` | mood, prompt, picker, `?template=`, `?mood=`, routes, admin stat |
| `internal/apps/journal/templates/{compose,entry,index,journal.partial,templates,template_form}.html` | chips, pills, prompt line, picker, Templates tab and pages |
| `internal/apps/journal/static/journal.js` | `moodChips`, `promptLine`, `templatePicker`; drafts and summary extended |
| `internal/ui/toolbar_icons.go`, `internal/ui/static/app.css` | `shuffle`; J3 styles |
| `docs/user/journal.md`, `docs/screenshots/seed/journal.go` | guide, demo moods and a custom template |

---

### Task 0: Worktree and branch

- [ ] **Step 1: Create the worktree**

```bash
cd /Users/iliaf/src/WEB/on-suite
git fetch origin
git worktree add .claude/worktrees/journal-j3 -b feat/journal-j3 origin/main
cd .claude/worktrees/journal-j3
go build ./cmd/onsuite
```
Expected: builds with no output. Every later command runs in this worktree.

---

### Task 1: Mood on entries

**Files:**
- Create: `internal/apps/journal/mood.go`
- Modify: `internal/apps/journal/entry.go`, `internal/apps/journal/store.go`, `internal/apps/journal/view.go` (`olderURL`), `internal/apps/journal/handlers.go` (`firstMessage`), `internal/apps/journal/entry_test.go`, `internal/apps/journal/store_test.go`

**Interfaces:**
- Produces:
  - `var Moods = []string{"great", "good", "steady", "low", "rough"}`; `func MoodLabel(m string) string` (`""` for no mood or an unknown value); `func validMood(m string) bool` (true for `""` and the five).
  - `EntryInput` gains `Mood string`; `Normalize` leaves it as posted (no trimming or lowercasing: chips post exact values). `Parse` refuses anything `validMood` rejects with `errs["mood"] = "Pick one of the moods."`. `EntryFields` and `Entry` gain `Mood string`.
  - `Ops.Create`/`Ops.Update` write `mood`; `entryColumns`/`scanEntry` read it (append `mood` at the end of `entryColumns`, so `List`'s extra columns stay last).
  - `ListFilter` gains `Mood string`; `List` adds `e.mood = ?` when `validMood(f.Mood) && f.Mood != ""`, and ignores anything else.
  - `olderURL(q, tag, mood string, last Entry) string` carries `mood` when set. `firstMessage` checks `mood` after `body`.
  - Drop the "Mood arrives with J3" note from `Entry`'s comment.

- [ ] **Step 1: Write the failing tests**
  - `entry_test.go` `TestParseMood`: each of the five and `""` parse and come back in `EntryFields.Mood`; each of `"happy"`, `"GREAT"`, `" good"` → `hasField(err, "mood")`.
  - `store_test.go` `TestEntryKeepsMood`: create with `Mood: "steady"`, read back `steady`; update with `Mood: ""`, read back `""`.
  - `store_test.go` `TestListFiltersByMood`: three entries (`good`, `low`, none); `ListFilter{Mood: "good"}` → only the first; `ListFilter{Mood: "happy"}` → all three; `{Mood: "good", Tag: …}` combines with a tag.
- [ ] **Step 2: Run and see them fail**

Run: `go test ./internal/apps/journal/ -count=1`
Expected: FAIL — unknown field `Mood`.

- [ ] **Step 3: Implement** the fields, validation, column writes and filter. Update callers of `olderURL`.
- [ ] **Step 4: Run and see them pass**

Run: `go test ./internal/apps/journal/ -count=1`
Expected: PASS.

- [ ] **Step 5: Full check, commit**

```bash
git add internal/apps/journal
git commit -m "feat(journal): entries can carry a mood"
```

---

### Task 2: Mood in the composer, quick capture, timeline and reading view

**Files:**
- Modify: `internal/apps/journal/compose.go` (`formInput`, `composeView`, `composeEdit`), `internal/apps/journal/handlers.go` (`index`, `quick`, `timeline`), `internal/apps/journal/view.go` (`Card`, `indexView`), `internal/apps/journal/handlers_trash.go` (`entryView`, `read`), `internal/apps/journal/templates/{compose,entry,journal.partial}.html`, `internal/apps/journal/static/journal.js`, `internal/ui/static/app.css`, `internal/apps/journal/{compose_test,handlers_test,script_test}.go`

**Interfaces:**
- Consumes: Task 1.
- Produces:
  - A `journal-mood-chips` template (`journal.partial.html`) taking a dict `Name` (`mood`), `Current` (the chosen value), `IDPrefix` (`journal-mood` / `journal-quick-mood`): a `div.journal-chips[role="radiogroup"][aria-label="Mood"]` holding, per mood, `<input type="radio" class="visually-hidden" name="mood" value="good" id="<prefix>-good">` + `<label for=… class="journal-chip">Good</label>`, `checked` on `Current`.
  - Composer Details: a `Mood` row (label `<span class="journal-details-label">Mood</span>`) after **When**; `DetailsOpen` also when `errs["mood"]`. `composeEdit` fills `In.Mood`.
  - Quick capture: chips at the start of `.journal-quick-foot`; `quick` passes `Mood: r.PostFormValue("mood")`.
  - `Card` and `entryView` gain `Mood, MoodLabel string`. A pill `<a class="journal-mood" href="/journal/?mood=good">Good</a>` follows the time in the card's `.journal-meta` (time · mood · place) and the time in the reading kicker.
  - `indexView` gains `Mood, MoodLabel string`; `Filtered` includes mood. `index` reads `?mood=`. `journal-filters` adds `<input type="hidden" name="mood">` when set, and a `span.journal-mood-filter` reading `Mood: Good` with an `a[aria-label="Clear mood filter"][title="Clear mood filter"]` (`close` icon) linking to the same URL without `mood`.
  - Script: `moodChips()` — clicking the already-checked chip unchecks it and dispatches `input` on the form; `DRAFT_KEYS` gains `mood` (restore must check the matching radio or clear all; `RadioNodeList.value = ""` checks nothing and clears nothing); `detailsSummary()` leads with the mood label (`Steady · 2 tags · 1 photo`).

- [ ] **Step 1: Write the failing tests**
  - `compose_test.go` `TestComposerHasMoodChips`: `/journal/new` has five `input[type="radio"][name="mood"]` in order with labels `Great`…`Rough`, none checked; the edit form of a `low` entry has `#journal-mood-low[checked]`.
  - `compose_test.go` `TestCreateWithMood`: posting `mood=great` saves `great`; posting `mood=happy` → 422, `.journal-field-error` reads `Pick one of the moods.`, `details.journal-details[open]`.
  - `handlers_test.go` `TestQuickWithMood`: quick post with `mood=good` saves `good`; the swapped form has no chip checked.
  - `handlers_test.go` `TestMoodPills`: a `great` entry's card has `a.journal-mood[href="/journal/?mood=great"]` reading `Great`; the reading view's kicker has the same; an entry without mood has no `.journal-mood`.
  - `handlers_test.go` `TestTimelineMoodFilter`: `/journal/?mood=good` lists only `good` entries and shows `.journal-mood-filter` with `Mood: Good` and a clear link to `/journal/`; `/journal/?mood=good&tag=x` clears to `/journal/?tag=x`; `?mood=happy` lists everything and shows no chip; the Older entries link keeps `mood=good`.
  - `script_test.go`: `moodChips` listed.
- [ ] **Step 2: Run and see them fail.**
- [ ] **Step 3: Implement.** Chips follow mockup `.chip`/`.chip.on` (UI font 11px, pill, hairline border; checked: `--swatch-line` text on `--swatch-soft`), with a visible focus ring on the label when its radio has focus (`:focus-visible + label`). `.journal-mood` follows mockup `.mood`. The quick bar's chips wrap above the actions under 640 px.
- [ ] **Step 4: Run and see them pass**; in the browser (demo from Task 2 onward, see below): pick, change and clear a mood in the composer; draft restore keeps the mood; Details summary; quick capture with a mood; pills and the filter chip; 375 px with no horizontal scroll.

  Demo: build the branch and seed as J2 did — add a `onsuite-journal-j3` entry to the main checkout's `.claude/launch.json` (port 8097, data in the session scratchpad), removed after merge.
- [ ] **Step 5: Full check, commit**

```bash
git add internal/apps/journal internal/ui/static/app.css
git commit -m "feat(journal): mood check-in in the composer, quick capture and timeline"
```

---

### Task 3: Rotating prompt

**Files:**
- Create: `internal/apps/journal/prompts.go`, `internal/apps/journal/prompts_test.go`
- Modify: `internal/apps/journal/journal.go` (route, `intn`), `internal/apps/journal/compose.go` (`composeView`, `composeNew`, `prompt` handler), `internal/apps/journal/templates/compose.html`, `internal/apps/journal/static/journal.js`, `internal/ui/toolbar_icons.go`, `internal/ui/static/app.css`, `internal/apps/journal/{compose_test,script_test}.go`

**Interfaces:**
- Produces:
  - `func Prompts() []string` (a copy of the 60) and `func PickPrompt(exclude []int, intn func(int) int) int`: a uniformly chosen index not in `exclude`; indexes out of range are ignored; when every index is excluded, any index but `exclude`'s last one.
  - `App` gains `intn func(int) int`, set to `rand.IntN` (`math/rand/v2`) in `Mount`.
  - `type promptView struct{ Index int; Text string; Exclude string }` — `Exclude` is the comma-separated indexes already shown, this one included, for the next request; at most the last 59 kept.
  - `composeView` gains `Prompt *promptView`, set only by `composeNew` without `?template=`.
  - `GET /prompt?exclude=1,5` → `journal-prompt` fragment of `journal/compose` (status 200). `exclude` values that don't parse are dropped; at most 60 read.
  - Template `journal-prompt` (in `compose.html`): `<div class="journal-prompt" id="journal-prompt">` holding `<p class="journal-prompt-text" dir="auto">` and three icon-only buttons, `hidden` until script: `plus` `data-prompt-use` (`Use this prompt`), `shuffle` with `hx-get="/journal/prompt?exclude=<Exclude>" hx-target="#journal-prompt" hx-swap="outerHTML"` (`Another prompt`), `close` `data-prompt-dismiss` (`Dismiss prompt`). Placed above the title.
  - Script `promptLine()`: shows the buttons; hides the line when `journal:prompt-dismissed` equals today or the body has text after draft restore; Use inserts `> <text>\n\n` at the top of the body, dispatches `input`, focuses the body after it and hides the line; Dismiss stores today and hides it. Wire the buttons after htmx swaps the block (`htmx:afterSwap` on `#journal-prompt`, or delegate from the form).
  - Toolbar icon `shuffle` (mockup `#t-shuffle` paths).

- [ ] **Step 1: Write the failing tests**
  - `prompts_test.go` `TestPromptsList`: exactly 60, unique, each non-empty, trimmed, ≤ 90 runes, ending in `?` or `.`.
  - `prompts_test.go` `TestPickPrompt`: with `intn` = always 0 and `exclude = {0, 1}` → 2; excluding all but 7 → 7 for every `intn` result; excluding all 60 → never `exclude`'s last; `{-3, 99}` are ignored.
  - `compose_test.go` `TestNewEntryShowsAPrompt`: `/journal/new` has `#journal-prompt .journal-prompt-text` whose text is one of `Prompts()`, and three hidden buttons with the three `aria-label`s; the shuffle button's `hx-get` starts `/journal/prompt?exclude=`. The edit form has no `#journal-prompt`.
  - `compose_test.go` `TestAnotherPrompt`: `GET /journal/prompt?exclude=` + every index but 12 → the text is `Prompts()[12]`; with all 60 excluded → 200 with a prompt; `?exclude=a,,-1,999` → 200 with a prompt; anonymous → 303 to sign in.
  - `script_test.go`: `promptLine` listed.
- [ ] **Step 2: Run and see them fail.**
- [ ] **Step 3: Implement.** Write the 60 prompts to the Global Constraints rules, grouped by a comment per group, for example `What surprised you today?`, `What did you notice on the way home?`, `Who made today easier, and how?`, `What would you tell yourself a year ago?`, `Describe a small thing that went right.` Styling follows mockup `.pr`/`.pra`: italic `--font-body` 16px in `--c-text-dim`, no border or box; icons faint until hover/focus.
- [ ] **Step 4: Run and see them pass**; in the browser: shuffle several times, use, dismiss (reload: gone until tomorrow — clear the key to see it again), full screen keeps it, 375 px.
- [ ] **Step 5: Full check, commit**

```bash
git add internal/apps/journal internal/ui
git commit -m "feat(journal): a quiet rotating prompt in the new-entry composer"
```

---

### Task 4: Templates in the store, and the built-ins

**Files:**
- Create: `internal/apps/journal/migrations/0003_templates.sql`, `internal/apps/journal/templates.go`, `internal/apps/journal/templates_test.go`
- Modify: `internal/apps/journal/prompts.go` (starters), `internal/apps/journal/prompts_test.go`, `internal/apps/journal/admin.go`, `internal/apps/journal/admin_test.go`

**Interfaces:**
- Produces:
  - Migration: the spec's `journal_templates` (`id INTEGER PRIMARY KEY AUTOINCREMENT`, `STRICT`, `user_id … ON DELETE CASCADE`, index `(user_id, name)`), with a header comment like `0002_photos.sql`'s.
  - `type Starter struct{ Key, Name, Body string }`; `func Starters() []Starter` (in the order of Global Constraints); `func StarterByKey(key string) (Starter, bool)`. Bodies, exactly (each line ends with `\n`, blank lines as shown):
    - `evening`: `## What went well\n\n\n## What challenged me\n\n\n## One thing for tomorrow\n`
    - `morning`: `## What's on my mind\n\n\n## Top focus for today\n`
    - `three-good-things`: `Three good things from today, and why they happened.\n\n1. \n2. \n3. \n`
    - `weekly`: `## Highlights\n\n\n## Lessons\n\n\n## Looking ahead\n`
  - `type Template struct{ ID, UserID int64; Name, Body string; Tags []string; CreatedAt, UpdatedAt time.Time }`.
  - `type TemplateInput struct{ Name, Body, Tags string }` with `Parse() (TemplateFields, error)`: name trimmed; body `\r\n` → `\n`, then `strings.TrimSpace` (inner blank lines stay); errors on `name`/`body` (copy in Global Constraints) as a `*ValidationError`. `type TemplateFields struct{ Name, Body string; Tags []string }`.
  - Store: `ListTemplates(ctx, userID) ([]Template, error)` ordered `name COLLATE NOCASE, id`; `Template(ctx, userID, id) (Template, error)` (`ErrNotFound` for missing/foreign); `CreateTemplate(ctx, userID, TemplateFields) (Template, error)`; `UpdateTemplate(ctx, userID, id, TemplateFields) (Template, error)`; `DeleteTemplate(ctx, userID, id) error` (both `ErrNotFound` when nothing matched).
  - `AdminStats` gains `{Label: "Custom templates", Value: n(templates)}` after `Photos`.

- [ ] **Step 1: Write the failing tests**
  - `prompts_test.go` `TestStarters`: four, keys and names as in Global Constraints, bodies exactly as above; `StarterByKey("weekly")` finds it, `StarterByKey("nope")` doesn't.
  - `templates_test.go` `TestTemplateInputParse`: blank name → `name` error `Give the template a name.`; 81-rune name → `Keep the name to 80 characters or fewer.`; blank body → `Write the template's text.`; 10 001-rune body → `Keep the template to 10000 characters or fewer.`; `"  Evening  "` → `Evening`; tags `"#Work, work, home"` → `[work home]`; a body `"## A\r\n\r\n\r\n## B\n  "` → `"## A\n\n\n## B"`.
  - `templates_test.go` `TestTemplateCRUD`: create two, list sorts `apple` before `Banana`; update changes name/body/tags and `UpdatedAt`; delete removes it; `Template`, `UpdateTemplate`, `DeleteTemplate` with Bob's id as Alice → `ErrNotFound`, Bob's row unchanged.
  - `admin_test.go`: the `Custom templates` stat counts every user's templates.
- [ ] **Step 2: Run and see them fail.**
- [ ] **Step 3: Implement.** `default_tags` stores `strings.Join(tags, ", ")`; reading splits it back with `ParseTags`.
- [ ] **Step 4: Run and see them pass.**
- [ ] **Step 5: Full check, commit**

```bash
git add internal/apps/journal
git commit -m "feat(journal): templates in the store, with four built-in starters"
```

---

### Task 5: Templates page

**Files:**
- Create: `internal/apps/journal/handlers_templates.go`, `internal/apps/journal/templates/templates.html`, `internal/apps/journal/templates/template_form.html`, `internal/apps/journal/templates_handlers_test.go`
- Modify: `internal/apps/journal/journal.go` (routes), `internal/apps/journal/templates/journal.partial.html` (`journal-head`), `internal/apps/journal/templates/index.html`, `internal/ui/static/app.css`, `internal/apps/journal/chrome_test.go`

**Interfaces:**
- Consumes: Task 4.
- Produces:
  - `journal-head`'s dict key `Current bool` becomes `Tab string` (`"journal"` on the timeline, `"templates"` on the Templates page and its form); the sub-nav gains `<a href="/journal/templates">Templates</a>` after Journal, `aria-current="page"` on the current tab.
  - `GET /templates`: `h1` `Templates`, a `New template` button (`/journal/templates/new`), section `Built-in` (each starter: name, its first line without `## `, links `Write with this` → `/journal/new?template=<key>` and `Copy` → `/journal/templates/new?from=<key>`), section `Yours` (each: name, first line, tag pills, `Write with this` → `/journal/new?template=<id>`, `Edit` → `/journal/templates/edit/<id>`, a `Delete` form posting to `/journal/templates/delete/<id>` with `data-confirm`), or `No templates of your own yet.`
  - `GET /templates/new[?from=<key or id>]`, `POST /templates/new` → 303 to `/journal/templates`; `GET|POST /templates/edit/{id}` → 303 to `/journal/templates`; `POST /templates/delete/{id}` → 303 to `/journal/templates`. `?from=` with a starter key fills name `<Name> (copy)` and its body; with one of your ids fills `<Name> (copy)`, body and tags; anything else → 404. A refused save is 422 with the form and messages.
  - `template_form.html`: labels `Name` (text, `maxlength="80"`, `dir="auto"`), `Text` (textarea, `dir="auto"`, `rows="10"`, set in `--font-body` like the composer), `Tags added` (text with the tag `datalist`), buttons `Save template` and a `Cancel` link to `/journal/templates`. `h1` `New template` / `Edit template`; page titles the same; the list page's title `Templates`.

- [ ] **Step 1: Write the failing tests** (`templates_handlers_test.go`)
  - `TestTemplatesPageLists`: four built-in rows with `Write with this` (`/journal/new?template=evening` …) and `Copy` links; Alice's template under `Yours` with Edit, Delete (`form[data-confirm]`) and `Write with this` → `/journal/new?template=<id>`; Bob's template absent; empty state copy when she has none.
  - `TestTemplatesTab`: `/journal/templates` sub-nav `a[href="/journal/templates"][aria-current="page"]`; `/journal/` has `aria-current` on Journal instead.
  - `TestCreateTemplate`: post name/text/tags → 303, listed; a blank name → 422 with `Give the template a name.` and the typed text kept.
  - `TestCopyStarter`: `/journal/templates/new?from=evening` → name field `Evening Check-in (copy)`, textarea = the starter body; `?from=<Alice's id>` copies hers; `?from=<Bob's id>`, `?from=nope`, `?from=0` → 404.
  - `TestEditAndDeleteTemplate`: edit saves; delete removes; edit/delete with Bob's id, `0`, `abc` → 404 and Bob's template unchanged.
  - `chrome_test.go`: update any test that pinned the sub-nav to one link.
- [ ] **Step 2: Run and see them fail.**
- [ ] **Step 3: Implement.** Rows on a hairline list like the Trash page (`journal-trash-row` pattern): name in `--font-display`, first line in `--c-text-dim`, actions as quiet buttons/links at the right; stacked under 640 px.
- [ ] **Step 4: Run and see them pass**; in the browser: list, copy a built-in, create, edit, delete (confirm), 375 px.
- [ ] **Step 5: Full check, commit**

```bash
git add internal/apps/journal internal/ui/static/app.css
git commit -m "feat(journal): Templates page — built-ins to copy, your own to edit"
```

---

### Task 6: Template picker in the composer

**Files:**
- Modify: `internal/apps/journal/compose.go` (`composeView`, `composeNew`), `internal/apps/journal/handlers_templates.go` (picker data), `internal/apps/journal/templates/compose.html`, `internal/apps/journal/static/journal.js`, `internal/ui/static/app.css`, `internal/apps/journal/{compose_test,script_test}.go`

**Interfaces:**
- Consumes: Tasks 3–5.
- Produces:
  - `type pickerOption struct{ Value, Name, Body, Tags string }`; `composeView` gains `Starters, Custom []pickerOption` (values `evening`… and the decimal id; `Tags` joined `", "`).
  - Details row `Template` (after Place, before Photos): `<label for="journal-template">Template</label>` + `<select id="journal-template">` (no `name`) with `<option value="">None</option>`, `<optgroup label="Built-in">`, `<optgroup label="Yours">` (omitted when empty); each option carries `data-body` and `data-tags`. Label and select are `hidden` until script.
  - `composeNew` with `?template=<key>` or `?template=<id>` prefills `In.Body` and `In.Tags` from it and sets no prompt; unknown key, bad, `0` or foreign id → 404.
  - Script `templatePicker()`: unhides the row; on `change` to a non-empty option, if the body has non-blank text and `!window.confirm("Replace what you've written with this template?")`, put the select back to its previous value and stop; else set the body, add the option's tags to the tags field (skipping ones already there, compared as `countTags` does), dispatch `input` on both, and put the caret at the end of the body's first line.

- [ ] **Step 1: Write the failing tests** (`compose_test.go`)
  - `TestComposerTemplatePicker`: `/journal/new` has `select#journal-template` with no `name`, hidden, first option `None`, a `Built-in` optgroup with four options whose `data-body` equals the starter bodies, and Alice's template under `Yours` with `data-tags`; Bob's absent; with no templates of her own, no `Yours` optgroup.
  - `TestNewFromTemplate`: `/journal/new?template=weekly` → textarea holds the weekly body, no `#journal-prompt`; `?template=<Alice's id>` → her body and tags field; `?template=<Bob's id>`, `?template=nope`, `?template=0` → 404.
  - `script_test.go`: `templatePicker` listed.
- [ ] **Step 2: Run and see them fail.**
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run and see them pass**; in the browser: pick into an empty body; pick over text (OK replaces; Cancel keeps body, tags and the select's previous value); tags merge; Details summary and draft notice the change; `Write with this` from the Templates page.
- [ ] **Step 5: Full check, commit**

```bash
git add internal/apps/journal internal/ui/static/app.css
git commit -m "feat(journal): fill the composer from a template"
```

---

### Task 7: Guide, demo, docs

**Files:**
- Modify: `docs/user/journal.md`, `docs/screenshots/seed/journal.go`, `docs/developers/repository-layout.md` (if it lists Journal's files)

- [ ] **Step 1: User guide.** Add **Mood** (five moods, optional, set in Details or the quick-capture bar, click again to clear; pills filter the timeline), **Prompts** (one on each new entry; use, another, dismiss for today), **Templates** (the four built-ins, Copy to make your own, Write with this, the composer's Template picker replaces the text after asking and adds the template's tags). Keep J1/J2's tone; no personal details.
- [ ] **Step 2: Demo.** Give about half the seeded entries a mood (a spread of all five) and the `demo` account one custom template (`Reading notes`, text `## Book\n\n\n## What stayed with me\n`, tags `reading`).
- [ ] **Step 3: Run** `go test ./... -count=1`.
- [ ] **Step 4: Full check, commit**

```bash
git add docs
git commit -m "docs(journal): mood, prompts and templates in the guide and demo"
```

---

### Task 8: Final browser pass and PR

- [ ] **Step 1:** On the demo, check at desktop and 375 px, light and dark: composer at rest with the prompt, Details open with Mood and Template, full screen; quick capture with chips; timeline with pills and the mood filter chip; reading view kicker; Templates page and form. Screenshots for the PR.
- [ ] **Step 2:** Open the PR `feat(journal): ON Journal J3 — blank page` as `iliafrenkel-claude`, body listing what's in J3, the Decisions and Deviations above, and asking Ilia to read the 60 prompts.
