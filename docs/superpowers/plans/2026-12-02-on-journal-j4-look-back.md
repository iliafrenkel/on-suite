# ON Journal J4 — Look back Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Help you look back at what you've written: a month calendar with each day's entries, a Stats page (streaks, totals, a heatmap, mood breakdown) and a quiet On This Day strip on the timeline.

**Architecture:** Store queries return plain per-day data (`entry_date` counts, words, moods) for live entries only; pure functions in `stats.go` turn them into streaks, a month grid and a heatmap, so the tricky date logic is unit-tested without a database. Two new pages (`/journal/calendar`, `/journal/stats`) and two sub-nav tabs; On This Day is a store query plus a strip above the quick-capture box. Days are always `entry_date` (server local time), as in J1–J3.

**Tech Stack:** Go 1.22+ `ServeMux`, `html/template`, htmx 2.0.10, SQLite via `modernc.org/sqlite`, plain ES5-style JavaScript, inline SVG for bars.

**Spec:** [docs/superpowers/specs/2026-12-01-on-journal-design.md](../specs/2026-12-01-on-journal-design.md) — J4 row of §2, §3.2 (Calendar and Stats tabs), §3.3 views 1 (On This Day strip, `?date=` filter), 3 (Calendar) and 4 (Stats), §6 (Days), §8.1 (`stats.go`), §9 (Stats tests). Mockups: [2026-12-01-on-journal-mockups.html](../specs/2026-12-01-on-journal-mockups.html) §1 (`.otd` strip), §4 (calendar), §5 (stats), §7 (phone: 26-week heatmap, two stat cards per row). Builds on J1–J3 (#647, #654, #660).

## Global Constraints

- Everything in J1–J3's Global Constraints still holds (ids, `user_id` filtering, 404 for missing/trashed/foreign, `formatTime`/`parseTime`, `STRICT`, CSP: no inline script, **no `style=""`**, no `hx-on`; icon-only controls have `aria-label` and `title`; no sideways scroll at 375 px).
- **Days are `entry_date`** (`YYYY-MM-DD`, server local time). "Today" is `a.today()` (the store clock in `time.Local`). Trashed entries never count anywhere in J4. Entries dated after today are ignored by streaks, the heatmap and "last 30 days".
- **Weeks start Monday** (as in Focus).
- **Current streak:** consecutive days with an entry ending today; if today has none yet, ending yesterday (a day not yet written doesn't break it — Flash's rule). **Longest streak:** the longest run of consecutive days ever.
- **Heatmap:** one cell per day, 7 rows (Mon–Sun) × **52** week columns ending with the current week; below 640 px only the last **26** weeks show. Level by words written that day: `0` → none, `1–99` → 1, `100–399` → 2, `400+` → 3. Days after today render as empty, unshaded cells.
- **Mood breakdown:** count of live entries per mood (entries without a mood are left out), for the last 30 days (today and the 29 days before) and for all time; each bar's length is that mood's share of the window's mood entries.
- **On This Day:** entries whose month-day equals today's, in earlier years only; show **one** entry — from the most recent earlier year that has one, the latest by `entry_at` that day. In a non-leap year, 28 February also matches 29 February entries. Hidden when there are none (no fallback). Dismissible for the browser session: `sessionStorage["journal:otd-hidden"]` = today's `YYYY-MM-DD`. Shown on the unfiltered first page of the timeline only.
- **Calendar URL:** `/journal/calendar?month=YYYY-MM&date=YYYY-MM-DD`; a missing or unparseable `month` is the current month (or `date`'s month when only `date` is valid); a `date` outside the shown month is ignored.
- Bars are inline SVG (`<svg viewBox="0 0 100 8" preserveAspectRatio="none"><rect width="N" height="8"/></svg>`) so widths need no `style=""`.
- Copy, verbatim: tabs `Calendar`, `Stats`; calendar `← Prev`, `Today`, `Next →`, weekday heads `Mon`…`Sun`, empty day `Nothing written on this day.`; stats cards `Day streak`, `Longest streak`, `Days written in <Month>` (e.g. `Days written in December`), `Entries`, `Words`; headings `The last 12 months` (`The last 26 weeks` below 640 px), `Mood · last 30 days`, `Mood · all time`; encouragement `You wrote on N of the last 30 days.` (`1 of the last 30 days` singular as written), with none: `Nothing in the last 30 days — today is a good day to start.`; no moods: `No moods yet. Pick one when you write and it shows up here.`; On This Day kicker `On this day · 1 Dec 2025`, dismiss `Hide On This Day`; timeline date chip `Day: 28 Nov 2026` with clear link `Clear day filter`.
- Numbers on the Stats cards use digit grouping with commas (`52,407`).
- Work on branch `feat/journal-j4` in a worktree under `.claude/worktrees/`, never on `main`. One PR as `iliafrenkel-claude`; never merge. Full check green on every commit:
  ```bash
  gofmt -l .
  go vet ./...
  go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
  go mod tidy && git diff --exit-code go.mod go.sum
  go test ./... -race -count=1
  ```
- Lessons: day-keyed tests pin the clock to a fixed **local noon** (#521); add a helper in the task that first calls it (staticcheck U1000); `htmlassert` supports one qualifier per selector; never declare a second JS function with an existing name (`TestJournalScriptHasNoDuplicateFunctions`); CSS that sets `display` on an element JS hides with `hidden` needs its own `[hidden]` rule; `--swatch-line`/`--swatch-soft` exist only inside a `.swatch-c-*` container; the controller does the browser checks.

## Decisions (Ilia, while planning)

- **Heatmap strength is words written** that day (thresholds above).
- **29 February entries come back on 28 February** in non-leap years.
- **On This Day shows just the most recent earlier year**, one entry.

## Deviations from the spec (decided while planning)

- **The calendar's day list is the same page with `?date=`.** Day cells are links to `/journal/calendar?month=…&date=…`; with htmx they swap `#journal-calendar` in place (`hx-select`, `hx-push-url`). No separate partial file.
- **The heatmap has one accessible summary, not 364 labels:** the grid is `role="img"` with `aria-label="Writing activity, last 12 months: N days written"`; each cell is `aria-hidden` with a `title` (`Tue 1 Dec 2026 · 120 words`) for pointer users.
- **Heatmap labels are the first and last month** (`DEC 2025` … `DEC 2026`), not every quarter; below 640 px the first label is the 26-week start.
- **Mood breakdown shows both windows** (the spec asks for both; the mockup draws only 30 days): two stacked groups.
- **The `?date=` timeline filter** works like `?mood=` (J3): combinable, shown as a `Day: …` chip with a clear link, carried by Older entries. Nothing links to it yet except the URL.

## Review Focus

- **Streak across midnight and across a gap:** wrote yesterday but not yet today → streak still counts; a missed day resets it; several entries on one day count once; a trashed entry doesn't hold a streak together; an entry dated tomorrow doesn't extend it. Tests in Task 2 (pure) and Task 4 (page, pinned clock at local noon).
- **Month edges:** a month starting on Sunday (6 leading blanks), February in a leap year (29 cells), December → January navigation across the year, `month=2026-13`, `month=abc`, `date` in another month. Tests in Tasks 2 and 3.
- **Leap day On This Day:** an entry on 2024-02-29 shows on 2025-02-28 and 2028-02-29, not on 2028-02-28; an entry from this year's date never shows. Tests in Task 1.
- **Empty journal:** the Stats page with no entries shows zeros, the "Nothing in the last 30 days" line and the no-moods line, and never divides by zero; the calendar with no entries renders a plain grid. Tests in Tasks 2 and 4.
- **Other users and the trash:** Bob's entries never appear in Alice's calendar counts, stats, heatmap, mood bars or On This Day; a trashed entry disappears from all of them. Tests in Tasks 1, 3, 4 and 5.

## File map

| File | Responsibility |
|---|---|
| `internal/apps/journal/stats.go` | pure: streaks, month grid, heatmap, mood shares, digit grouping |
| `internal/apps/journal/stats_store.go` | store: `DayCounts`, `DailyWords`, `MoodCounts`, `EntryTotals`, `OnThisDay` |
| `internal/apps/journal/handlers_lookback.go` | Calendar and Stats pages, view models |
| `internal/apps/journal/{store,view,handlers,journal}.go` | `ListFilter.Date`, date chip, On This Day on the timeline, routes |
| `internal/apps/journal/templates/{calendar,stats}.html` | the two pages |
| `internal/apps/journal/templates/{index,journal.partial}.html` | tabs, On This Day strip, date chip |
| `internal/apps/journal/static/journal.js` | `onThisDay` (session dismiss) |
| `internal/ui/static/app.css` | J4 styles |
| `docs/user/journal.md`, `docs/screenshots/seed/journal.go` | guide; a demo entry one year ago |

---

### Task 0: Worktree and branch

- [ ] **Step 1: Create the worktree**

```bash
cd /Users/iliaf/src/WEB/on-suite
git fetch origin
git worktree add .claude/worktrees/journal-j4 -b feat/journal-j4 origin/main
cd .claude/worktrees/journal-j4
go build ./cmd/onsuite
```
Expected: builds with no output. Every later command runs in this worktree.

---

### Task 1: Look-back queries in the store

**Files:**
- Create: `internal/apps/journal/stats_store.go`, `internal/apps/journal/stats_store_test.go`
- Modify: `internal/apps/journal/store.go` (`ListFilter`, `List`)

**Interfaces:**
- Produces (all for live entries of `userID` only):
  - `func (st *Store) DayCounts(ctx, userID int64, from, to string) (map[string]int, error)` — entries per `entry_date` with `from <= entry_date <= to`.
  - `type DayWords struct{ Date string; Words int }`; `func (st *Store) DailyWords(ctx, userID int64) ([]DayWords, error)` — one row per day with entries, `sum(word_count)`, ascending by date.
  - `func (st *Store) MoodCounts(ctx, userID int64, from, to string) (map[string]int, error)` — entries per non-empty mood in the date range; `from == ""` means no lower bound.
  - `type EntryTotals struct{ Entries, Words int }`; `func (st *Store) EntryTotals(ctx, userID int64) (EntryTotals, error)`.
  - `func (st *Store) OnThisDay(ctx, userID int64, today string) (Entry, bool, error)` — per Global Constraints (earlier years only; most recent year; latest `entry_at`; 28 Feb in a non-leap year also matches `02-29`). Uses `substr(entry_date, 6, 5)` so `idx_journal_entries_user_md` applies. Tags filled (photos not needed).
  - `ListFilter` gains `Date string`; `List` adds `e.entry_date = ?` when it parses as `2006-01-02`, ignores it otherwise.

- [ ] **Step 1: Write the failing tests** (`stats_store_test.go`, package `journal_test`; create entries with the existing `write` helper at fixed local noons):
  - `TestDayCounts`: two entries on 2026-11-11, one on 2026-11-28, one on 2026-12-01; range `2026-11-01..2026-11-30` → `{"2026-11-11":2, "2026-11-28":1}`; a trashed entry and Bob's entry on 2026-11-11 don't count.
  - `TestDailyWords`: per-day word sums ascending; trashed excluded.
  - `TestMoodCounts`: moods across two months; range filter; `from == ""` counts all; no-mood entries absent from the map.
  - `TestEntryTotals`: counts and words of live entries only.
  - `TestOnThisDay`: with today `2026-12-01` — entries on 2025-12-01 (two, 09:00 and 21:00), 2024-12-01 and 2026-12-01 → the 2025-12-01 21:00 one; none in earlier years → `ok == false`; trashed or Bob's → not returned.
  - `TestOnThisDayLeap`: an entry on 2024-02-29 → found for today `2025-02-28` and `2028-02-29`; not for `2028-02-28` or `2025-03-01`.
  - `TestListFiltersByDate`: `ListFilter{Date: "2026-11-11"}` → only that day; `Date: "nope"` → everything; combines with `Mood`.
- [ ] **Step 2: Run and see them fail**

Run: `go test ./internal/apps/journal/ -run 'DayCounts|DailyWords|MoodCounts|EntryTotals|OnThisDay|ListFiltersByDate' -count=1`
Expected: FAIL — undefined methods.

- [ ] **Step 3: Implement.** All queries filter `user_id = ? AND deleted_at IS NULL`.
- [ ] **Step 4: Run and see them pass.**
- [ ] **Step 5: Full check, commit**

```bash
git add internal/apps/journal
git commit -m "feat(journal): look-back queries — day counts, words, moods, On This Day"
```

---

### Task 2: Pure look-back calculations

**Files:**
- Create: `internal/apps/journal/stats.go`, `internal/apps/journal/stats_test.go`

**Interfaces:**
- Consumes: `DayWords` (Task 1).
- Produces:
  - `func CurrentStreak(days []string, today string) int` and `func LongestStreak(days []string) int` — `days` ascending, unique `YYYY-MM-DD`; days after `today` ignored by `CurrentStreak` (callers pass only days ≤ today to `LongestStreak`). Day arithmetic with `time.Date(y, m, d+1, …)` in UTC on the parsed date only (no time-of-day, no DST).
  - `type CalendarDay struct{ Date string; Day, Count int; InMonth, Today, Selected bool }`; `func MonthGrid(month time.Time, counts map[string]int, today, selected string) [][]CalendarDay` — weeks Monday-first; leading/trailing cells outside the month have `InMonth == false` and `Date == ""`; 4–6 rows.
  - `type HeatCell struct{ Date string; Words, Level int; Future, Old bool }`; `func Heatmap(words map[string]int, today string, weeks int) [][]HeatCell` — `weeks` columns of 7 (Mon–Sun) ending with the week containing `today`; `Level` per Global Constraints; `Future` for dates after today; `Old` for the first `weeks-26` columns (hidden on phones).
  - `func HeatLevel(words int) int` (0–3).
  - `type MoodShare struct{ Mood, Label string; Count, Percent int }`; `func MoodShares(counts map[string]int) []MoodShare` — always the five moods in `Moods` order; `Percent` = round(100·count/total), 0 when total is 0.
  - `func DaysWritten(days []string, from, to string) int`.
  - `func groupDigits(n int) string` — `52407` → `52,407`, `0` → `0`, `-1200` → `-1,200`.

- [ ] **Step 1: Write the failing tests** (`stats_test.go`):
  - `TestCurrentStreak`: today written with 3 days before → 4; yesterday written (+2 before), today not → 3; last entry two days ago → 0; a day tomorrow in the list → ignored; empty → 0.
  - `TestLongestStreak`: `[11-01, 11-02, 11-03, 11-05, 11-06]` → 3; across a year end `[2025-12-30, 2025-12-31, 2026-01-01]` → 3; across 29 Feb 2024 → counts it; empty → 0.
  - `TestMonthGrid`: November 2026 (starts Sunday) → first row has 6 out-of-month cells then `2026-11-01`; 6 rows; counts and `Today`/`Selected` land on the right cells; February 2028 has 29 in-month cells; February 2027 starting Monday has 4 rows.
  - `TestHeatmap`: `weeks=52`, today Wednesday `2026-12-02` → 52 columns of 7; last column's Monday is `2026-11-30`, its Thursday–Sunday are `Future`; levels for 0, 1, 99, 100, 399, 400 words → 0,1,1,2,2,3; the first 26 columns are `Old`, the rest not.
  - `TestMoodShares`: `{good:12, great:7, steady:5, low:2, rough:1}` → five in order great…rough with percents 26,44,19,7,4; empty → five zeros.
  - `TestDaysWritten`, `TestGroupDigits` as in Interfaces.
- [ ] **Step 2: Run and see them fail.**
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run and see them pass.**
- [ ] **Step 5: Full check, commit**

```bash
git add internal/apps/journal
git commit -m "feat(journal): streaks, month grid, heatmap and mood shares"
```

---

### Task 3: Calendar page

**Files:**
- Create: `internal/apps/journal/handlers_lookback.go`, `internal/apps/journal/templates/calendar.html`, `internal/apps/journal/lookback_handlers_test.go`
- Modify: `internal/apps/journal/journal.go` (route), `internal/apps/journal/templates/journal.partial.html` (`journal-head` tabs), `internal/ui/static/app.css`

**Interfaces:**
- Consumes: `DayCounts`, `List` with `ListFilter{Date}` (Task 1); `MonthGrid` (Task 2); `groupTimeline`/`journal-card` (J1) for the day's entries.
- Produces:
  - `GET /calendar` → page title `Calendar`; `journal-head` with `Tab "calendar"` and `Plain true`; the sub-nav gains `Calendar` and (Task 4) `Stats` between Journal and Templates, in that order.
  - `#journal-calendar` holds: an `h1` with the month (`November 2026`, `--font-display`), `← Prev` / `Today` / `Next →` links (`?month=` of the neighbours; Today is `/journal/calendar`), the grid (`.journal-cal`: 7 weekday heads, then cells; in-month cells are `<a>` to `?month=…&date=…` with `hx-get`, `hx-target="#journal-calendar"`, `hx-select="#journal-calendar"`, `hx-swap="outerHTML"`, `hx-push-url="true"`, an `aria-label` like `28 November 2026, 1 entry` / `2 entries` / `no entries`, `aria-current="date"` on today; days with entries get `.has` and show the count; the selected day `.sel`), and, when a date is selected, its kicker (`SATURDAY 28 NOVEMBER`) and that day's entries as timeline cards, or `Nothing written on this day.`
  - Styles follow mockup §4 (`.grid7`, `.has`, `.sel`, `.dayl`); cells at least 44 px tall on phones and the grid fits 375 px.

- [ ] **Step 1: Write the failing tests** (`lookback_handlers_test.go`, pinned clock `2026-12-02 12:00` local):
  - `TestCalendarDefaultsToThisMonth`: `/journal/calendar` → `h1` `December 2026`; `a[aria-current="date"]` is the 2nd; the sub-nav `a[href="/journal/calendar"][aria-current="page"]`; links in order Journal, Calendar, Templates.
  - `TestCalendarMonth`: `?month=2026-11` → heading `November 2026`, Prev `?month=2026-10`, Next `?month=2026-12`; two entries on the 11th → that cell has `.has` and aria-label `11 November 2026, 2 entries`; Bob's and trashed entries not counted; `?month=2026-12` Next is `?month=2027-01`.
  - `TestCalendarBadMonth`: `?month=2026-13`, `?month=abc` → this month, 200.
  - `TestCalendarDay`: `?month=2026-11&date=2026-11-11` → the cell has `.sel`, the kicker reads `WEDNESDAY 11 NOVEMBER`, both entries' cards; `date=2026-11-03` (empty) → `Nothing written on this day.`; `?date=2026-10-05` alone → October shown with that day selected; `?month=2026-11&date=2026-10-05` → no day list.
  - Anonymous → 303 to sign in.
- [ ] **Step 2: Run and see them fail.**
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run and see them pass.**
- [ ] **Step 5: Full check, commit**

```bash
git add internal/apps/journal internal/ui/static/app.css
git commit -m "feat(journal): Calendar — a month at a glance and each day's entries"
```

---

### Task 4: Stats page

**Files:**
- Create: `internal/apps/journal/templates/stats.html`
- Modify: `internal/apps/journal/handlers_lookback.go`, `internal/apps/journal/journal.go` (route), `internal/apps/journal/templates/journal.partial.html` (Stats tab), `internal/ui/static/app.css`, `internal/apps/journal/lookback_handlers_test.go`

**Interfaces:**
- Consumes: `DailyWords`, `MoodCounts`, `EntryTotals` (Task 1); `CurrentStreak`, `LongestStreak`, `Heatmap`, `MoodShares`, `DaysWritten`, `groupDigits` (Task 2).
- Produces:
  - `GET /stats` → page title `Stats`; `Tab "stats"`; `h1` `Stats`.
  - Five cards (`.journal-stat-cards`): `Day streak` (value in `--swatch-line`), `Longest streak`, `Days written in <Month>`, `Entries`, `Words` — values grouped with `groupDigits`; five across on desktop, two per row under 640 px.
  - Heatmap section: heading `The last 12 months` (swapped for `The last 26 weeks` under 640 px with two spans and CSS), `.journal-heatmap[role="img"][aria-label="Writing activity, last 12 months: N days written"]`, cells `<i class="lN">` (`aria-hidden`, `title`), `.old` cells hidden under 640 px, `.future` cells unshaded; first/last month labels.
  - Mood section: `Mood · last 30 days` and `Mood · all time`, each five rows (label, SVG bar, count), or the no-moods line when the window has none.
  - Encouragement line per Global Constraints.
  - Styles follow mockup §5 and §7.

- [ ] **Step 1: Write the failing tests** (pinned clock `2026-12-02 12:00` local):
  - `TestStatsCards`: entries on 11-28, 11-29, 11-30, 12-01 (not 12-02) and a 3-day run in October → `Day streak` 4, `Longest streak` 4, `Days written in December` 1, `Entries` and `Words` match (a 52,407-word total renders `52,407` — use one long entry body built in the test); a trashed entry on 12-02 doesn't make it 5; Bob's entries never count.
  - `TestStatsEmpty`: no entries → every card `0`, `Nothing in the last 30 days — today is a good day to start.`, the no-moods line under both mood headings, 200.
  - `TestStatsHeatmap`: `.journal-heatmap` has 364 cells; the cell for 12-01 with 120 words has class `l2` and title `Tue 1 Dec 2026 · 120 words`; 12-03 onward have `.future`; the aria-label counts days written.
  - `TestStatsMoods`: moods in the last 30 days and older → the 30-day bars count only recent ones, all-time counts both; each bar's `rect` `width` equals the share; with entries on exactly 4 distinct days between 11-03 and 12-02, the encouragement reads `You wrote on 4 of the last 30 days.`
  - `TestSubnavHasAllTabs`: on `/journal/stats` the sub-nav links read Journal, Calendar, Stats, Templates with `aria-current` on Stats.
- [ ] **Step 2: Run and see them fail.**
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run and see them pass.**
- [ ] **Step 5: Full check, commit**

```bash
git add internal/apps/journal internal/ui/static/app.css
git commit -m "feat(journal): Stats — streaks, totals, a year of writing and moods"
```

---

### Task 5: On This Day and the date filter on the timeline

**Files:**
- Modify: `internal/apps/journal/handlers.go` (`index`, `timeline`), `internal/apps/journal/view.go` (`indexView`, `olderURL`, `timelineURL`), `internal/apps/journal/templates/{index,journal.partial}.html`, `internal/apps/journal/static/journal.js`, `internal/ui/static/app.css`, `internal/apps/journal/{handlers_test,script_test}.go`

**Interfaces:**
- Consumes: `OnThisDay`, `ListFilter.Date` (Task 1).
- Produces:
  - `indexView` gains `OnThisDay *otdView` (`ID int64; Kicker, Text string` — `Kicker` like `On this day · 1 Dec 2025`; `Text` the title if any, else `markdown.Excerpt(body, 160)`), set by `index` only on the unfiltered first page; and `Date, DateLabel, DateClearURL string` for the date chip.
  - Strip (mockup §1 `.otd`), above the quick-capture form, outside `#journal-stream`: `<aside class="journal-otd" id="journal-otd" data-otd-day="<today>">` with the kicker, the text linking to `/journal/e/<id>`, and a `close` icon button `aria-label="Hide On This Day"` `title="Hide On This Day"` (`hidden` until script).
  - Script `onThisDay()`: shows the button; hides the strip when `sessionStorage["journal:otd-hidden"]` equals `data-otd-day`; the button stores it and hides the strip.
  - `?date=` read in `index` (valid dates only); `Filtered` includes it; a `span.journal-date-filter` `Day: 28 Nov 2026` with a clear link (`aria-label`/`title` `Clear day filter`) to the same URL without `date`; the filters form carries `date` as a hidden field; `olderURL` and `timelineURL` carry it.

- [ ] **Step 1: Write the failing tests** (pinned clock `2026-12-01 12:00` local):
  - `TestOnThisDayStrip`: an entry on 2025-12-01 with title `First swim` → `#journal-otd` kicker `On this day · 1 Dec 2025`, link `/journal/e/<id>` reading `First swim`; an untitled one shows its excerpt; none in earlier years → no `#journal-otd`; `/journal/?q=x` and `?mood=good` → no strip; Bob's entry → no strip.
  - `TestTimelineDateFilter`: `/journal/?date=2026-11-11` lists only that day with `.journal-date-filter` reading `Day: 11 Nov 2026` and a clear link `/journal/`; `?date=2026-11-11&mood=good` clears to `/journal/?mood=good`; `?date=nope` shows everything, no chip.
  - `script_test.go`: `onThisDay` listed.
- [ ] **Step 2: Run and see them fail.**
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run and see them pass.**
- [ ] **Step 5: Full check, commit**

```bash
git add internal/apps/journal internal/ui/static/app.css
git commit -m "feat(journal): On This Day on the timeline, and a day filter"
```

---

### Task 6: Guide, demo, docs

**Files:**
- Modify: `docs/user/journal.md`, `docs/screenshots/seed/journal.go`, `docs/developers/repository-layout.md` (Journal's summary line)

- [ ] **Step 1: User guide.** Add **Calendar** (month grid, Monday first, counts, picking a day shows its entries, Prev/Today/Next), **Stats** (what each card means — the streak survives until the end of a day you haven't written yet; the heatmap by words over 12 months, 26 weeks on a phone; mood bars for 30 days and all time; trashed entries don't count) and **On This Day** (one entry from the most recent earlier year on today's date, 29 February on 28 February otherwise, Hide for this session). Keep J1–J3's tone; no personal details.
- [ ] **Step 2: Demo.** Add two entries one year before the seed's today (one titled, with a mood) so On This Day shows, and enough spread over the past months for a visible heatmap and a streak of a few days ending yesterday or today.
- [ ] **Step 3: Run** `go run ./docs/screenshots/seed --data-dir "$(mktemp -d)/demo"` and `go test ./... -count=1`.
- [ ] **Step 4: Full check, commit**

```bash
git add docs
git commit -m "docs(journal): calendar, stats and On This Day in the guide and demo"
```

---

### Task 7: Final browser pass and PR

- [ ] **Step 1:** On the demo, at desktop and 375 px, light and dark: timeline with On This Day (hide, reload in the same tab — still hidden; new tab — back), the date chip; Calendar (Prev/Next across a year end, picking days with and without entries, Today); Stats (cards, heatmap 52 → 26 weeks, mood bars, encouragement). Screenshots for the PR.
- [ ] **Step 2:** Open the PR `feat(journal): ON Journal J4 — look back` as `iliafrenkel-claude`, body listing what's in J4 and the Decisions and Deviations above.
