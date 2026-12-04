# Patterns

An index of recurring, deliberate patterns in this codebase — grep here
before inventing a new way to solve a problem this project has already
solved. Each entry is a pointer, not an explanation: the canonical example's
own comments carry the "why." When you copy a pattern, cross-reference the
original the way existing copies do (e.g. "mirrors X's own Y") rather than
extracting a shared abstraction — see "Cross-app mirroring" below for why
that's often the deliberate choice here, not an oversight. That default is
about cross-app domain-logic duplication specifically (two apps that must
never import each other); shared UI chrome infrastructure living in
`internal/ui/static` (alongside `theme.js`) is a different layer and is the
deliberate exception — it's already extracted and shared across all apps.

Add to this list when you notice yourself reusing (or wishing you could
find) a shape that already exists elsewhere. Keep entries to one line each;
if an entry needs more than that to explain, the explanation belongs in the
canonical example's own comment, not here.

- **Cheap pre-hashed password in test fixtures** — reach for this whenever a
  test needs a user account: store `apptest.PasswordHash` rather than calling
  `auth.HashPassword`, because a PHC string carries its own Argon2id cost
  parameters and the production ones cost ~27ms a call. Canonical:
  `internal/apptest/apptest.go`'s `PasswordHash`, used by every app's
  `store_test.go` fixture.

- **Server-rejection surfaced as a dismissable notice** — reach for this
  when an htmx request can be rejected (4xx/5xx), or fails at the network
  level (offline), and swap:false would otherwise leave the user with no
  feedback at all: listen for `htmx:responseError` and `htmx:sendError`,
  call `OnSuite.notices.show`/`.clear` to insert/remove a
  `.notice.notice-error` element, clearing it on the next successful swap
  of the same target. Canonical: `internal/ui/static/htmx-notices.js`,
  used by `internal/apps/notes/static/notes.js`'s `initPasteErrors`,
  `initMoveErrors` and `initImportErrors`.

- **View-model projection instead of embedding a domain struct** — reach for
  this whenever a struct is rendered somewhere less trusted than where it
  was loaded (a public page, an export, an API response): declare only the
  fields that destination actually uses, rather than embedding the full
  domain type and hoping nothing sensitive gets rendered. Canonical:
  `internal/apps/notes/share.go`'s `sharedRow`/`sharedView`.

- **Reflection-based structural invariant test** — reach for this to pin an
  invariant like "this type must never carry field X," which a
  template-only test can't catch if the template happens not to print that
  field today. Canonical: `internal/apps/notes/view_test.go`'s
  `TestSharedRowHasNoPrivateFields`.

- **Mobile/touch CSS added to the existing media-query block** — reach for
  this for a responsive or touch-affordance fix: extend the existing
  `@media (max-width: 640px)` or `@media (hover: none)` block in
  `internal/ui/static/app.css` rather than opening a new one elsewhere in
  the file.

- **Chrome visibility gated on `Shell.LoggedIn`** — reach for this whenever
  a piece of shared chrome (nav, breadcrumb, user menu) must not leak a
  login-gated affordance to a signed-out visitor on a public page.
  Canonical: `internal/ui/templates/base.html`'s breadcrumb link.

- **`Ops` write-transaction wrapper** — reach for this whenever a mutation
  touches more than one row/step and must not half-apply; add a method to
  the store's `Ops` type, run only inside `Store.Do`, and never call
  another `Store` method from inside that closure. Canonical:
  `internal/apps/notes/tree.go`'s `Ops` type and `Store.Do`.

- **Real-SQLite-file store tests, not `:memory:`** — reach for this for any
  store/SQL test: `:memory:` can hide bugs that only show up with real
  file-backed transactions and WAL behavior. Get the migrated file from
  `apptest.MigratedDB` (migrates once per test binary, copies per test)
  rather than `db.Open` + `db.Apply`. Canonical:
  `internal/apps/notes/store_test.go`'s test fixture setup.

- **Stored timestamps through `db.FormatTime`** — reach for this whenever a
  time goes into (or is compared against) a TEXT column: each package keeps
  a one-line `formatTime`/`parseTime` wrapping `db.FormatTime`/
  `db.ParseTime`, whose fixed-width `db.TimeLayout` makes text order time
  order (#356). Canonical: `internal/platform/db/timefmt.go`, wrapped in
  `internal/apps/flash/store.go`.

- **Pinned test clock** — reach for this whenever a handler test depends on
  "now": pin it with `s.Clock.Set(t)`/`.Advance(d)` rather than computing an
  expected value from the real clock, since app code and the harness's
  `Store` both read time through the same `Clock`. Canonical:
  `internal/apptest/clock.go`, used by
  `TestReviewOfASnoozedDeckSaysItIsOnABreak`.

- **Status-code-to-title/message table for error pages** — reach for this
  when adding a new HTTP error response: add an entry to `titles` rather
  than hand-writing another error page. Canonical:
  `internal/platform/web/errors.go`'s `titles` map and `Errors.Status`.

- **`hx-post` mirrors `formaction` (progressive enhancement)** — reach for
  this for any structural button: give it a real `formaction` first, then
  make `hx-post` identical, so a JS-disabled request and an HTMX request hit
  the same route. Enforced by
  `internal/apps/notes/handlers_test.go`'s
  `TestEveryStructuralButtonMirrorsItsFormactionAsHTMX`.

- **`hx-swap-oob` for state living outside the swapped fragment** — reach
  for this when a UI element (a toolbar toggle, a badge) sits outside the
  container a normal HTMX response replaces, so it needs an out-of-band
  copy to stay in sync. Canonical: `internal/apps/notes/view.go`'s `OOB`
  field, used by outline.html's toolbar toggle. That includes a plain link
  or hidden field that carries something the swap can change, like the
  zoom root (issue #392). Don't swap out the input that sent the request
  (see `SyncSearch`): it would throw away whatever the user typed while
  the request was in flight.

- **Fetching publisher-controlled URLs** — reach for
  `internal/platform/webfetch` (and `article` / `favicon` on top of it)
  rather than `net/http` or a mirrored copy: one SSRF guard, one set of
  caps. Canonical: `internal/apps/reader/client.go`'s `NewClient`.

- **Cross-app mirroring instead of a shared package** — reach for this when
  two apps need identical behavior (slug generation, revoke-then-remint
  sharing) but apps must never import each other (see AGENTS.md's
  Architecture section): duplicate the logic and say so in the doc comment
  ("mirrors X's own Y... apps never import each other, so this is an
  independent implementation") rather than extracting a shared package.
  Canonical: `internal/apps/notes/share.go`'s `newShareSlug`, which mirrors
  `internal/apps/paste/store.go`'s. Exception: outbound fetching and HTML
  sanitising, which live in `internal/platform/webfetch` and
  `internal/platform/article` because they are security-critical.

- **Owner-matching re-checked at every tree-descent step** — reach for this
  whenever code walks a parent/child structure keyed by a plain foreign key
  rather than a composite `(parent_id, user_id)` one: re-verify `user_id`
  at each level of the walk, not just once at the root. Canonical:
  `internal/apps/notes/store.go`'s `Outline`, mirrored by `export.go` and
  `share.go`'s `SharedSubtree`.

- **Cross a layering boundary with an injected func, not an import** —
  reach for this when a lower layer needs a value or behavior only a
  forbidden-to-import higher layer knows (a constant, a URL scheme): add a
  field to that layer's `Options`/config struct and wire it from whichever
  caller may import both, the same way `render.Options.AssetURL` and
  `CSRFFieldName` (a `template.FuncMap` entry, since it's exposed to
  templates) let `render` use `web`'s asset URLs and CSRF field name
  without ever importing `web`. Canonical: `internal/platform/render/render.go`.

- **App boundary via `app.App` + `Deps`, no cross-app imports** — reach for
  this when wiring in a new app: implement `app.App`, take only `app.Deps`,
  never import another app package. Enforced by
  `internal/arch/arch_test.go`. Canonical:
  `internal/platform/app/app.go`.

- **Doc comments state "why," with a spec section or issue number** — reach
  for this convention on any nontrivial function: cite the spec section
  (`docs/superpowers/specs/...`) or GitHub issue that justifies a
  non-obvious choice, not just a restatement of what the code does.
  Canonical: pervasive — e.g. `internal/apps/notes/tree.go`'s `Ops` doc
  comment, `internal/apps/notes/store.go`'s `Outline`.

- **JS-driven "..." overflow menu with native `<dialog>` popups** — reach for
  this when a toolbar has more actions than fit inline: a `.reader-menu`
  toggle button plus a `.reader-menu-list` shown/hidden via the `hidden`
  attribute (not `display:none` in CSS, so no extra selector is needed to
  reverse it), and destructive `hx-confirm` buttons routed through a single
  shared `<dialog>` via `htmx:confirm` instead of `window.confirm`. Canonical:
  `internal/apps/reader/templates/panes.partial.html`'s `reader-toolbar`/
  `reader-dialogs` defines and `internal/apps/reader/static/reader.js`'s
  menu/dialog sections.

- **No-JS `<details>` disclosure menu** — reach for this for a per-row or
  toolbar "..."/options menu whose actions are all form submits: a
  `<details class="outline-menu">` with a `<summary class="outline-menu-toggle">`
  (or a `.toolbar-btn` summary for a toolbar split button) and an
  `.outline-menu-list` of submit buttons living inside the form they act on.
  Works with JavaScript off, htmx sends the clicked button's own name/value,
  and it closes because the panes re-render on success — no outside-click or
  Escape handling by design, unlike the JS-driven `.reader-menu` above.
  Add the shared `.outline-menu-list-end` modifier to right-anchor it in
  panes narrow enough that the left-anchored default would force horizontal
  scroll (reader's row menus, `/admin/users`). Canonical:
  `internal/apps/notes/templates/outline.html`'s outline row menu, reader's
  row/folder menus and its "Mark all read" split button
  (`.reader-mark-all-menu`) in
  `internal/apps/reader/templates/panes.partial.html`.

- **A section's one action as its own disclosure's lifted summary** —
  reach for this when a section heading needs a single action (+ add, ✎
  edit) that opens a form in the section, without JavaScript: put the
  `<details>` right after the heading and give its `<summary>`
  `position: absolute` in the heading row (the section is
  `position: relative`), so the closed disclosure takes no room and the
  open form flows under the heading. Entries use the same trick for ✎,
  with 🗑 a separate delete form beside it. Both are shown on `:hover`
  and `:focus-within`, and always under `(hover: none)`, and they're
  hidden with `opacity` so they stay in the tab order. `:has(> details[open])`
  hides the entry's text while its form stands in. The same lifted summary
  makes a collapsible section's toggle (a chevron) without putting the
  heading inside `<summary>`, where some screen readers lose it. Canonical:
  `internal/apps/books/templates/book.partial.html`'s `notes`, `take` and
  `history` blocks, and the `.books-section` / `.books-entry` rules in
  `internal/ui/static/app.css`.

- **Draggable, persisted, keyboard-accessible pane gutters** — reach for this
  for any multi-pane layout that wants real resize-by-drag: a flex row with
  `role="separator"` gutter elements between panes, widths held as CSS custom
  properties set by JS (never inline `flex-basis` directly, so a CSS default
  via `var(--x, fallback)` still applies before JS runs), persisted to
  `localStorage`, and cleared below the layout's own mobile breakpoint via a
  `matchMedia` listener rather than left to silently misapply. The
  properties live on `<html>`, not on `.reader-panes-row`, because anything
  inside an htmx swap target loses its inline styles on the swap (issue
  #453). Canonical:
  `internal/ui/static/app.css`'s `.reader-panes-row`/`.pane-gutter` and
  `internal/apps/reader/static/reader.js`'s resizable-panes section.

- **Checkbox-driven CSS state instead of JS** — reach for this when a
  purely visual state (which pane shows, which face of a card is up)
  should work without JavaScript and inside the CSP: a visually hidden
  checkbox, a `<label for>` as the control, and `:checked + / ~` rules.
  Canonical: `internal/apps/flash/templates/card.partial.html`'s
  `flash-card` (the flip), also `#paste-detail-open` in
  `internal/apps/paste/templates/index.html`.
