# ON Journal: toolbar, reading width, heatmap, screenshots

*Short design, 2026-12-03. Ilia's feedback after deploying 7.1.0.*

## Why

The Journal's top area looks untidy next to the rest of the suite. It has a bare row of unstyled links, it spills onto several lines, and the "⋯" menu looks out of place and doesn't close when you click outside it. The timeline is also wider than a comfortable reading column, the Stats heatmap is smaller than the elements around it, and the user guide has no Journal screenshots.

## Goals

1. **One tidy toolbar, styled like Notes.** It replaces the `journal-head` block and `journal-subnav`.
2. **The timeline reads as a column:** narrower, editorial, and centred.
3. **The heatmap is as wide as the rest of the Stats page.**
4. **The Journal guide gets screenshots,** produced by the usual seed and capture tools.

## Non-goals

- A sidebar or a separate phone drawer.
- New views or features.
- Changes to the composer or the reading view.

## Approaches

Ilia compared two mockups built from the real page:

- **A, a top toolbar.** This is what Ilia picked.
- **B, a Books-style sidebar** with the views, a tag list and Trash/Export.

B gives tags a home. But it costs a pane layout and a phone drawer, and with four views and a few tags it would be mostly empty. A matches Notes and Focus.

## Design

### Toolbar

The toolbar sits on every page that shows the Journal header today: timeline, calendar, stats, templates, template form, entry, trash and archive.

**Left side:** Timeline, Calendar, Stats and Templates as `toolbar-btn`s with icons.
- The current view gets `toolbar-btn-active` and `aria-current="page"`.
- The first one is renamed from "Journal" to **Timeline**, matching the page title (#651).
- Calendar needs a new `calendar` toolbar icon.

**Right side:**
- **Search and the tag filter, only on the timeline (as now).** The search box gets the suite's input look.
- **A ⋯ menu holding Trash and Export / Import.**
  - It is a `<details>` styled like the user menu, with `toolbar-btn` items carrying icons.
  - It closes on an outside click or Esc.
  - It works without JS, because `<details>` opens on its own.
- **New entry,** the primary button.

**Headings:**
- The big badge + "Journal" title moves below the toolbar, on the timeline only. There it stays the page's h1.
- Pages with their own h1 (Stats, Calendar and so on) keep it.
- *My call:* the badge title is not repeated on those pages; the toolbar and breadcrumb already say where you are.

**Phones (640px and below):** the row wraps into two lines, with the views on the first and the search, tags, ⋯ and New entry on the second. The labels stay.

### Timeline width

The quick capture box, On This Day and the timeline stream sit in one centred column, `max-width: 42rem` (the composer is 640px). The toolbar keeps the full width. Calendar, Stats and Templates keep their current widths.

### Heatmap

`.journal-hm` fills the page width (`width: 100%`), and its cells grow while staying square. On a phone it keeps today's behaviour of showing the most recent months.

### Screenshots

- **New Journal shots in `docs/screenshots/capture/shots.go`:**
  - the timeline;
  - the composer with details open;
  - an entry in the reading view;
  - the calendar;
  - stats.
- **Each shot is placed in the matching section of `docs/user/journal.md`.**
- **The images come from a fresh seed, as described in `docs/screenshots/README.md`.**
- The seed already has Journal content. *My call:* if any page looks thin, add to the seed rather than fake it in the capture.

## Left to the builder

- Exact spacing.
- The calendar icon's drawing.
- Exactly how the heatmap scales, as long as the cells stay square and it fills the width.
