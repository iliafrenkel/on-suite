package ui_test

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/iliafrenkel/on-suite/internal/ui"
)

// TestJournalToolbarLayout pins the Journal toolbar (spec
// docs/superpowers/specs/2026-12-03-journal-toolbar-design.md, "Toolbar").
func TestJournalToolbarLayout(t *testing.T) {
	css := loadAppCSS(t)
	css.mustDeclare("", ".journal-toolbar", "display: flex", "flex-wrap: wrap", "justify-content: space-between", "align-items: center")
	css.mustDeclare("", ".journal-toolbar-end", "display: flex", "flex-wrap: wrap", "align-items: center")
	// When the group wraps under the views (tablets, a filtered timeline), it
	// stays on the right rather than falling to the start of the new row.
	css.mustDeclare("", ".journal-toolbar-end", "margin-left: auto", "justify-content: flex-end")
	css.mustDeclare("", ".journal-menu-panel", "position: absolute", "right: 0")
	css.mustDeclare("@media (max-width: 640px)", ".journal-toolbar-end", "flex: 1 0 100%")
	// The four views fit one phone row as words alone.
	css.mustDeclare("@media (max-width: 640px)", ".journal-subnav", "flex-wrap: nowrap")
	css.mustDeclare("@media (max-width: 640px)", ".journal-subnav .toolbar-icon", "display: none")
	css.mustDeclare("@media (max-width: 640px)", ".journal-toolbar-end .journal-filters", "flex: 1 0 100%")
}

// The ⋯ menu closes like the user menu, on every page (theme.js is the
// suite script every page loads).
func TestThemeScriptClosesDataMenus(t *testing.T) {
	src, err := fs.ReadFile(ui.Static(), "theme.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(src)
	for _, want := range []string{`querySelectorAll("details[data-menu][open]")`, `e.key !== "Escape"`, "initMenus();"} {
		if !strings.Contains(js, want) {
			t.Errorf("theme.js is missing %q", want)
		}
	}
}

// TestJournalTimelineColumn: the timeline reads as one centred 42rem column,
// and its heading lines up with it (spec "Timeline width").
func TestJournalTimelineColumn(t *testing.T) {
	css := loadAppCSS(t)
	css.mustDeclare("", ".journal-column", "max-width: 42rem", "margin-inline: auto", "width: 100%")
	css.mustDeclare("", ".journal-page-title", "max-width: 42rem", "margin-inline: auto")
}

// TestJournalHeatmapFillsTheWidth: the heatmap spans the Stats page like
// the cards above it, with square cells (spec "Heatmap").
func TestJournalHeatmapFillsTheWidth(t *testing.T) {
	css := loadAppCSS(t)
	css.mustDeclare("", ".journal-hm", "width: 100%")
	css.mustDeclare("", ".journal-heatmap", "grid-auto-columns: minmax(0, 1fr)", "grid-template-rows: repeat(7, auto)")
	css.mustDeclare("", ".journal-heatmap i", "aspect-ratio: 1", "width: 100%")
}

// The quick capture box's actions (#692) sit on the right, also when they
// wrap under the mood chips, and Save is a compact bordered button.
func TestJournalQuickActions(t *testing.T) {
	css := loadAppCSS(t)
	// A chosen photo's name widens the group: it wraps from the right
	// instead of pushing Save out of the box on a phone.
	css.mustDeclare("", ".journal-quick-actions", "margin-left: auto", "flex-wrap: wrap", "justify-content: flex-end")
	css.mustDeclare("", ".journal-quick-full", "white-space: nowrap")
	css.mustDeclare("", ".journal-quick-save", "padding: var(--s-1) var(--s-3)", "font-size: var(--fs-sm)")
}
