# ON Journal quick capture actions (#692) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give the quick capture box's footer actions the suite's button styles: Full editor as a toolbar button, the photo button as now, and Save as a compact bordered button.

**Architecture:** One template change in `journal.partial.html` (`journal-quick`) and a few rules in `app.css`, each pinned by an existing test style (htmlassert for markup, `loadAppCSS`/`mustDeclare` for CSS). The docs change is in the same PR.

**Tech Stack:** Go templates, HTMX, plain CSS.

**Spec:** `docs/superpowers/specs/2026-12-03-journal-quick-actions-design.md`

## Global Constraints

- No inline `style=` or `<script>` (strict CSP).
- Tokens only for colours.
- The full check must be green before committing (from AGENTS.md: gofmt, vet, staticcheck v0.8.2, `go mod tidy` with no diff, `go test ./... -race -count=1`).

## Review Focus

1. **A narrow window or a phone** (the chips wrap): the action group sits on the right, not the left. Covered by the CSS assertion in Task 1.
2. **A chosen photo** (`.journal-quick-file` is shown): the filename, Full editor, the photo button and Save still fit, or wrap cleanly. Checked in the browser.
3. **Dark theme:** the Save button uses the base button's tokens and doesn't look disabled. Checked in the browser.
4. **Keyboard:** Full editor and Save keep a visible focus ring. Checked in the browser.
5. **No JS:** Save still submits the form. Unchanged behaviour, and the existing quick-save tests cover it.

---

### Task 1: The footer actions

**Files:**
- Modify: `internal/apps/journal/templates/journal.partial.html` (`journal-quick`, the `journal-quick-foot` div)
- Modify: `internal/ui/static/app.css` (the `.journal-quick-*` block, about line 5306)
- Test: `internal/apps/journal/handlers_test.go`, `internal/ui/journal_toolbar_test.go`

**Interfaces:**
- Produces: `a.toolbar-btn.journal-quick-full` inside `.journal-quick-actions`, before the photo label; `button.journal-quick-save` (no `.quiet`).

- [ ] **Step 1: Write the failing tests.**
  - In handlers_test.go, `TestQuickFormActions`:
    - `doc.MustHave("form#journal-quick .journal-quick-actions a.journal-quick-full")`
    - That link's `href` is `/journal/new`, its `class` contains `toolbar-btn`, it contains an `svg.toolbar-icon`, and its trimmed text is `Full editor`.
    - `doc.MustHave("form#journal-quick button.journal-quick-save")`, with a `class` that doesn't contain `quiet` and trimmed text `Save`.
    - The text `Open full editor` no longer appears in the form.
  - In journal_toolbar_test.go, `TestJournalQuickActions`:
    - `css.mustDeclare("", ".journal-quick-actions", "margin-left: auto")`
    - `css.mustDeclare("", ".journal-quick-save", "padding: var(--s-1) var(--s-3)", "font-size: var(--fs-sm)")`
- [ ] **Step 2: Run** `go test ./internal/apps/journal/ ./internal/ui/ -run 'TestQuickFormActions|TestJournalQuickActions' -count=1`. Expected: FAIL on the missing `a.journal-quick-full` and the missing CSS.
- [ ] **Step 3: Implement.**
  - Move the link into `.journal-quick-actions`, first, as `<a class="toolbar-btn journal-quick-full" href="/journal/new" title="Open the full editor">{{ticon "expand"}}Full editor</a>`.
  - Make Save `class="journal-quick-save"`.
  - Add the two CSS rules.
- [ ] **Step 4: Run** the same command, then `go test ./internal/apps/journal/ ./internal/ui/ -count=1`. Expected: PASS. If an existing test pinned the old link text, update it and ledger a ruling.
- [ ] **Step 5: Check in the browser,** at 1280px and 375px, light and dark, with a photo chosen (Review Focus 2–4).
- [ ] **Step 6: Commit** `fix(journal): the quick capture box gets proper buttons (#692)`.

### Task 2: Docs and screenshots

**Files:**
- Modify: `docs/user/journal.md:16`
- Regenerate: `docs/user/images/journal-timeline.png`, `docs/images/app-journal-light.png` and `docs/images/app-journal-dark.png`, with `docs/screenshots/capture --only`, from a fresh seed (`docs/screenshots/README.md`).

- [ ] **Step 1:** In the guide, change "(or **Open full editor →** under the quick box)" to "(or **Full editor** under the quick box)".
- [ ] **Step 2:** Recapture the three shots and look at each.
- [ ] **Step 3: Run the full check.** Expected: all green.
- [ ] **Step 4: Commit** `docs(journal): the quick capture's Full editor button in the guide and screenshots`.
