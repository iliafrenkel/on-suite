package ui_test

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/iliafrenkel/on-suite/internal/ui"
)

// TestSidebarIsADrawerOnPhones pins #683: at phone width the sidebar is
// off-screen until #shell-menu is checked, then the full sidebar (labels
// shown, whatever the collapsed cookie says) slides in over a backdrop.
func TestSidebarIsADrawerOnPhones(t *testing.T) {
	css := loadAppCSS(t)
	const phone = "@media (max-width: 640px)"
	for _, sel := range []string{".app-sidebar", ".app-sidebar[data-collapsed]"} {
		css.mustDeclare(phone, sel, "position: fixed", "width: 12.5rem", "transform: translateX(-105%)", "visibility: hidden")
	}
	css.mustDeclare(phone, "body:has(#shell-menu:checked) .app-sidebar", "transform: none", "visibility: visible")
	css.mustDeclare(phone, "body:has(#shell-menu:checked) .shell-menu-dim", "display: block", "position: fixed", "inset: 0")
	css.mustDeclare(phone, ".app-sidebar[data-collapsed] .sidebar-label", "display: inline")
	css.mustDeclare(phone, ".sidebar-toggle", "display: none")
	css.mustDeclare(phone, ".shell-menu-btn", "display: inline-flex")
	css.mustDeclare(phone, "body:has(#shell-menu:focus-visible) .shell-menu-btn", "outline: var(--ring)")

	// Off phones the button and backdrop are hidden, and the checkbox
	// leaves the tab order.
	css.mustDeclare("", ".shell-menu-btn", "display: none")
	css.mustDeclare("", ".shell-menu-dim", "display: none")
	css.mustDeclare("@media (min-width: 641px)", ".shell-menu-toggle", "display: none")
}

// TestShellMenuScript pins what theme.js adds to the drawer: focus moves in
// on opening, Escape closes it and returns focus, and a page restored from
// the back/forward cache comes back with it shut.
func TestShellMenuScript(t *testing.T) {
	src, err := fs.ReadFile(ui.Static(), "theme.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(src)
	for _, want := range []string{
		`document.getElementById("shell-menu")`,
		`if (e.key !== "Escape" || !toggle.checked) return;`,
		`toggle.checked = false;`,
		`toggle.focus();`,
		`if (e.persisted) toggle.checked = false;`,
		`link.focus({ preventScroll: true });`,
		"initShellMenu();",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("theme.js is missing %q", want)
		}
	}
}
