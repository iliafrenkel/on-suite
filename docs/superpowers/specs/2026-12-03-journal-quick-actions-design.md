# ON Journal: quick capture actions (#692)

*Short design, 2026-12-03.*

## Why

The bottom-right corner of the timeline's quick capture box looks unfinished:

- "Open full editor →" is an unstyled link.
- Save is a `.quiet` button that reads as plain text.

It doesn't match the chips beside it or the toolbar above. We missed it in #686.

## Approaches

Ilia compared mockups of A and C built from the real CSS and picked **A**.

- **A. One action row.** "Full editor" becomes a toolbar button, and Save becomes a plain bordered button. The label stays readable, and nothing competes with the vermilion **New entry** above.
- **B. Vermilion Save,** like the composer's Save entry. Not picked: it would put two vermilion buttons close together on the timeline.
- **C. Expand icon in the box's top-right corner.** Not picked: tidier, but an icon on its own is easier to miss.

## Design

- **The footer's right-hand group,** in this order:
  1. **Full editor:** `<a class="toolbar-btn">` with the existing `expand` toolbar icon and the label "Full editor", titled "Open the full editor". It still goes to `/journal/new`.
  2. **The photo button,** as now.
  3. **Save:** no longer `.quiet`. It uses the suite's base button with compact padding (`var(--s-1) var(--s-3)`, `--fs-sm`), so it is about as tall as the chips.
- **When the group wraps under the chips** (phones, narrow windows), it stays on the right.
- **Docs:**
  - The guide says **Full editor** instead of **Open full editor →**.
  - The timeline screenshot and the README thumbnails are recaptured.

## Non-goals

- The chips, the photo picker's behaviour, and the full composer.

## Left to the builder

- The exact class name for the compact Save.
