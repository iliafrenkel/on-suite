package render_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/iliafrenkel/on-suite/internal/htmlassert"
	"github.com/iliafrenkel/on-suite/internal/platform/render"
	"github.com/iliafrenkel/on-suite/internal/platform/web"
	"github.com/iliafrenkel/on-suite/internal/ui"
	"golang.org/x/net/html"
)

func testRenderer(t *testing.T) *render.Renderer {
	t.Helper()
	r, err := render.NewRenderer(render.Options{
		Layouts:       ui.Templates(),
		AssetURL:      func(name string) string { return "/static/" + name + "?v=test" },
		CSRFFieldName: web.CSRFFormField,
	})
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	return r
}

func TestNewRendererParsesTheRealTemplates(t *testing.T) {
	r := testRenderer(t)
	if !r.Has("error") {
		t.Errorf("error template not registered; got %v", r.Names())
	}
}

func TestPageRendersADocumentWithTheShell(t *testing.T) {
	r := testRenderer(t)
	rec := httptest.NewRecorder()

	err := r.Page(rec, http.StatusOK, "error", render.Page{
		Title: "Not found",
		Shell: render.Shell{
			LoggedIn:  true,
			Username:  "ilia",
			CSRFToken: "tok123",
			ActiveApp: "paste",
			Apps: []render.NavItem{
				{ID: "paste", Name: "ON Paste", Path: "/paste/"},
				{ID: "notes", Name: "ON Notes", Path: "/notes/"},
			},
		},
		Data: map[string]any{"Status": 404, "Title": "Not found", "Message": "no such page"},
	})
	if err != nil {
		t.Fatalf("Page: %v", err)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type = %q", ct)
	}

	doc := htmlassert.Parse(t, rec.Body.String())

	if got := htmlassert.Text(doc.MustHave("title")); got != "Not found · ON Suite" {
		t.Errorf("title = %q", got)
	}

	// The asset function must have been applied, not the raw filename.
	if href, _ := htmlassert.Attr(doc.MustHave("link[rel=stylesheet]"), "href"); href != "/static/app.css?v=test" {
		t.Errorf("stylesheet href = %q", href)
	}

	// The nav renders every app, and marks the active one.
	links := doc.QueryAll("nav.shell-nav a")
	if len(links) != 2 {
		t.Fatalf("nav has %d links, want 2", len(links))
	}
	if got := htmlassert.Text(links[0]); got != "ON Paste" {
		t.Errorf("first nav link = %q", got)
	}
	if _, ok := htmlassert.Attr(links[0], "aria-current"); !ok {
		t.Error("active app is not marked with aria-current")
	}
	if _, ok := htmlassert.Attr(links[1], "aria-current"); ok {
		t.Error("inactive app is marked with aria-current")
	}

	doc.MustHave(".shell-user")
	if got := htmlassert.Text(doc.MustHave(`.shell-user-menu summary`)); got != "ilia" {
		t.Errorf("user menu button = %q, want the username", got)
	}
}

// TestUserMenuHelpLinkFollowsTheActiveApp covers #309: the user menu's Help
// item opens the guide for whichever app is active, and the welcome guide
// when no app is active (e.g. /account, the dashboard, /help itself).
func TestUserMenuHelpLinkFollowsTheActiveApp(t *testing.T) {
	r := testRenderer(t)
	for active, want := range map[string]string{
		"":      "/help",
		"notes": "/help/notes",
		"flash": "/help/flash",
		"admin": "/help/admin",
	} {
		rec := httptest.NewRecorder()
		err := r.Page(rec, http.StatusOK, "error", render.Page{
			Shell: render.Shell{LoggedIn: true, Username: "ilia", CSRFToken: "tok", ActiveApp: active},
			Data:  map[string]any{"Status": 404, "Title": "Not found", "Message": "x"},
		})
		if err != nil {
			t.Fatal(err)
		}
		doc := htmlassert.Parse(t, rec.Body.String())
		link := doc.MustHave(`.shell-user-menu-panel a[href="` + want + `"]`)
		if got := htmlassert.Text(link); got != "Help" {
			t.Errorf("active %q: Help link text = %q", active, got)
		}
	}
}

// TestShellPutsUserActionsBehindOneMenu covers #403: the top right holds the
// connectivity dot and a single user menu, and everything else (Account,
// Log out, theme and font) lives inside that menu.
func TestShellPutsUserActionsBehindOneMenu(t *testing.T) {
	r := testRenderer(t)
	rec := httptest.NewRecorder()

	err := r.Page(rec, http.StatusOK, "error", render.Page{
		Shell: render.Shell{LoggedIn: true, Username: "ilia", CSRFToken: "tok123"},
		Data:  map[string]any{"Status": 404, "Title": "Not found", "Message": "no such page"},
	})
	if err != nil {
		t.Fatalf("Page: %v", err)
	}
	doc := htmlassert.Parse(t, rec.Body.String())

	// Only two things sit directly in the header's user area.
	var children []*html.Node
	for c := doc.MustHave(".shell-user").FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode {
			children = append(children, c)
		}
	}
	if len(children) != 2 {
		t.Fatalf(".shell-user has %d child elements, want 2 (indicator and menu)", len(children))
	}
	if _, ok := htmlassert.Attr(children[0], "data-conn-indicator"); !ok {
		t.Errorf("first child is <%s>, want the connectivity indicator", children[0].Data)
	}
	menu := children[1]
	if class, _ := htmlassert.Attr(menu, "class"); menu.Data != "details" || class != "shell-user-menu" {
		t.Fatalf("second child is <%s class=%q>, want <details class=\"shell-user-menu\">", menu.Data, class)
	}
	if _, open := htmlassert.Attr(menu, "open"); open {
		t.Error("the user menu renders open")
	}
	doc.MustHave(".shell-user-menu summary svg")

	panel := ".shell-user-menu-panel"
	doc.MustHave(".shell-user-menu " + panel)
	if got := htmlassert.Text(doc.MustHave(panel + ` a[href="/account"]`)); got != "Account" {
		t.Errorf("Account link = %q", got)
	}
	form := doc.MustHave(panel + ` form[action="/logout"]`)
	if m, _ := htmlassert.Attr(form, "method"); m != "post" {
		t.Errorf("logout form method = %q, want post", m)
	}
	if got, _ := htmlassert.Attr(doc.MustHave(panel+` form[action="/logout"] input[name="`+web.CSRFFormField+`"]`), "value"); got != "tok123" {
		t.Errorf("logout CSRF token = %q", got)
	}
	if got := htmlassert.Text(doc.MustHave(panel + ` form[action="/logout"] button`)); got != "Log out" {
		t.Errorf("logout button = %q", got)
	}
	doc.MustHave(panel + " [data-theme-switch]")
	doc.MustNotHave(panel + " [data-font-switch]")
	doc.MustNotHave(panel + " [data-palette-switch]")
}

// TestShellHasConnectivityIndicator covers the element connectivity.js
// looks up and mutates (see internal/ui/static/connectivity.js) — its
// initial state must be "online" so a page rendered before the script
// runs never flashes a false "offline" reading.
func TestShellHasConnectivityIndicator(t *testing.T) {
	r := testRenderer(t)
	rec := httptest.NewRecorder()

	err := r.Page(rec, http.StatusOK, "error", render.Page{
		Shell: render.Shell{LoggedIn: true, Username: "ilia", CSRFToken: "tok123"},
		Data:  map[string]any{"Status": 404, "Title": "Not found", "Message": "no such page"},
	})
	if err != nil {
		t.Fatalf("Page: %v", err)
	}

	doc := htmlassert.Parse(t, rec.Body.String())
	indicator := doc.MustHave("[data-conn-indicator]")
	if got, _ := htmlassert.Attr(indicator, "data-status"); got != "online" {
		t.Errorf("data-status = %q, want %q", got, "online")
	}
	doc.MustHave(".shell-user [data-conn-indicator] .conn-dot")

}

// TestPageTurnsOffHTMXIndicatorStyles guards #400: htmx injects an inline
// <style> for .htmx-indicator on load unless told not to, and the CSP
// (style-src 'self') blocks it, logging a console error on every page. The
// meta tag must parse as JSON with includeIndicatorStyles false, since that
// is how htmx reads it; app.css carries the rules htmx would have injected.
func TestPageTurnsOffHTMXIndicatorStyles(t *testing.T) {
	r := testRenderer(t)
	rec := httptest.NewRecorder()

	err := r.Page(rec, http.StatusOK, "error", render.Page{
		Data: map[string]any{"Status": 404, "Title": "Not found", "Message": "no such page"},
	})
	if err != nil {
		t.Fatalf("Page: %v", err)
	}

	doc := htmlassert.Parse(t, rec.Body.String())
	content, _ := htmlassert.Attr(doc.MustHave(`head meta[name="htmx-config"]`), "content")
	var cfg map[string]any
	if err := json.Unmarshal([]byte(content), &cfg); err != nil {
		t.Fatalf("htmx-config content %q is not JSON: %v", content, err)
	}
	if got, ok := cfg["includeIndicatorStyles"]; !ok || got != false {
		t.Errorf("includeIndicatorStyles = %v (set: %v), want false", got, ok)
	}
}

// TestPageOmitsUserChromeWhenLoggedOut is the negative case that matters: the
// login page must not offer a logout button.
// TestShellHasAPhoneMenuDrawer pins #683's markup: a checkbox and its
// label (the visible menu button, with a name) sit in the header, and a
// backdrop label after the sidebar closes the drawer when tapped.
func TestShellHasAPhoneMenuDrawer(t *testing.T) {
	r := testRenderer(t)
	rec := httptest.NewRecorder()
	if err := r.Page(rec, http.StatusOK, "error", render.Page{
		Shell: render.Shell{LoggedIn: true, Username: "ilia"},
		Data:  map[string]any{"Status": 404, "Title": "Not found", "Message": "no such page"},
	}); err != nil {
		t.Fatal(err)
	}
	doc := htmlassert.Parse(t, rec.Body.String())
	box := doc.MustHave(`header #shell-menu`)
	if box.Data != "input" {
		t.Fatalf("#shell-menu is <%s>, want <input>", box.Data)
	}
	for attr, want := range map[string]string{"type": "checkbox", "autocomplete": "off"} {
		if v, _ := htmlassert.Attr(box, attr); v != want {
			t.Errorf("#shell-menu %s = %q, want %q", attr, v, want)
		}
	}
	btn := doc.MustHave(`header .shell-menu-btn`)
	if v, _ := htmlassert.Attr(btn, "for"); btn.Data != "label" || v != "shell-menu" {
		t.Errorf("menu button is <%s for=%q>, want <label for=\"shell-menu\">", btn.Data, v)
	}
	if got := strings.TrimSpace(htmlassert.Text(btn)); got != "Apps" {
		t.Errorf("menu button text = %q, want Apps", got)
	}
	doc.MustHave(`.shell-menu-btn svg`)
	// The backdrop comes right after the sidebar inside the app shell.
	dim := doc.MustHave(`.app-shell .shell-menu-dim`)
	if v, _ := htmlassert.Attr(dim, "for"); v != "shell-menu" {
		t.Errorf("backdrop for = %q, want shell-menu", v)
	}
	prev := dim.PrevSibling
	for prev != nil && prev.Type != html.ElementNode {
		prev = prev.PrevSibling
	}
	if prev == nil || prev.Data != "aside" {
		t.Error("the backdrop does not follow the sidebar")
	}
	if v, _ := htmlassert.Attr(dim, "aria-hidden"); v != "true" {
		t.Errorf("backdrop aria-hidden = %q, want true", v)
	}
}

func TestPageOmitsUserChromeWhenLoggedOut(t *testing.T) {
	r := testRenderer(t)
	rec := httptest.NewRecorder()

	if err := r.Page(rec, http.StatusOK, "error", render.Page{
		Shell: render.Shell{LoggedIn: false},
		Data:  map[string]any{"Status": 401, "Title": "Unauthorised", "Message": "log in"},
	}); err != nil {
		t.Fatal(err)
	}
	doc := htmlassert.Parse(t, rec.Body.String())
	doc.MustNotHave(".shell-user")
	// The connectivity indicator lives inside .shell-user, so the assertion
	// above already implies this, but pinning it explicitly documents the
	// invariant connectivity.js's graceful-degradation-on-public-pages story
	// depends on (see its init()'s comment).
	doc.MustNotHave("[data-conn-indicator]")
	doc.MustNotHave("#shell-menu")
}

// TestPageEscapesUntrustedValues guards the property html/template exists to
// provide. If this ever fails, stop and find out why.
func TestPageEscapesUntrustedValues(t *testing.T) {
	r := testRenderer(t)
	rec := httptest.NewRecorder()

	const attack = `<script>alert(1)</script>`
	if err := r.Page(rec, http.StatusOK, "error", render.Page{
		Shell: render.Shell{LoggedIn: true, Username: attack},
		Data:  map[string]any{"Status": 200, "Title": "x", "Message": attack},
	}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(rec.Body.String(), "<script>alert(1)</script>") {
		t.Fatal("untrusted input was rendered unescaped")
	}
	// It must still be present as text.
	if !strings.Contains(htmlassert.Parse(t, rec.Body.String()).Text(), "alert(1)") {
		t.Error("escaped value disappeared entirely")
	}
}

// TestCSRFTokenReachesHTMX covers the mechanism every non-GET HTMX request in
// the suite depends on. html/template escapes inside attribute values, so
// assert on the parsed attribute rather than the raw markup.
func TestCSRFTokenReachesHTMX(t *testing.T) {
	r := testRenderer(t)
	rec := httptest.NewRecorder()
	if err := r.Page(rec, http.StatusOK, "error", render.Page{
		Shell: render.Shell{CSRFToken: "tok-abc-123"},
		Data:  map[string]any{"Status": 200, "Title": "x", "Message": "y"},
	}); err != nil {
		t.Fatal(err)
	}

	doc := htmlassert.Parse(t, rec.Body.String())
	got, ok := htmlassert.Attr(doc.MustHave("body"), "hx-headers")
	if !ok {
		t.Fatal("body has no hx-headers attribute")
	}
	if !strings.Contains(got, "tok-abc-123") {
		t.Errorf("hx-headers = %q, does not carry the token", got)
	}
	if !strings.Contains(got, "X-CSRF-Token") {
		t.Errorf("hx-headers = %q, does not name the header", got)
	}
}

func TestFragmentRendersWithoutTheDocument(t *testing.T) {
	r := testRenderer(t)
	rec := httptest.NewRecorder()

	if err := r.Fragment(rec, http.StatusNotFound, "error", "fragment",
		map[string]any{"Status": 404, "Message": "gone"}); err != nil {
		t.Fatalf("Fragment: %v", err)
	}
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "<html") || strings.Contains(body, "shell-bar") {
		t.Errorf("fragment contains document chrome: %q", body)
	}
	if !strings.Contains(body, "gone") {
		t.Errorf("fragment missing its data: %q", body)
	}
}

func TestAddApp(t *testing.T) {
	r := testRenderer(t)
	app := fstest.MapFS{
		"list.html": {Data: []byte(`{{define "content"}}<ul id="items">{{range .Data}}{{template "row" .}}{{end}}</ul>{{end}}
		                            {{define "row"}}<li class="row">{{.}}</li>{{end}}`)},
	}
	if err := r.AddApp("paste", app); err != nil {
		t.Fatalf("AddApp: %v", err)
	}
	if !r.Has("paste/list") {
		t.Fatalf("paste/list not registered; got %v", r.Names())
	}

	rec := httptest.NewRecorder()
	if err := r.Page(rec, http.StatusOK, "paste/list", render.Page{
		Data: []string{"one", "two"},
	}); err != nil {
		t.Fatal(err)
	}
	doc := htmlassert.Parse(t, rec.Body.String())
	if rows := doc.QueryAll("li.row"); len(rows) != 2 {
		t.Errorf("rendered %d rows, want 2", len(rows))
	}

	// The same block, rendered alone as an HTMX swap.
	rec = httptest.NewRecorder()
	if err := r.Fragment(rec, http.StatusOK, "paste/list", "row", "three"); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `<li class="row">three</li>` {
		t.Errorf("fragment = %q", got)
	}
}

// TestAddAppSharesPartialsAcrossItsOwnPages is issue #89: a *.partial.html
// file's {{define}} blocks must be visible from every one of the app's own
// pages, not just its own file — each page is otherwise its own independent
// template set (addPage clones base and parses only that one page's file).
func TestAddAppSharesPartialsAcrossItsOwnPages(t *testing.T) {
	r := testRenderer(t)
	app := fstest.MapFS{
		"shared.partial.html": {Data: []byte(`{{define "greeting"}}<p class="greeting">Hello, {{.}}!</p>{{end}}`)},
		"one.html":            {Data: []byte(`{{define "content"}}{{template "greeting" "Alice"}}{{end}}`)},
		"two.html":            {Data: []byte(`{{define "content"}}{{template "greeting" "Bob"}}{{end}}`)},
	}
	if err := r.AddApp("greet", app); err != nil {
		t.Fatalf("AddApp: %v", err)
	}
	// The partial is not a page in its own right: it must not be registered
	// or renderable as one.
	if r.Has("greet/shared") {
		t.Error("the partial registered as its own page")
	}

	for _, tc := range []struct {
		page string
		want string
	}{
		{"greet/one", "Hello, Alice!"},
		{"greet/two", "Hello, Bob!"},
	} {
		rec := httptest.NewRecorder()
		if err := r.Page(rec, http.StatusOK, tc.page, render.Page{}); err != nil {
			t.Fatalf("Page(%s): %v", tc.page, err)
		}
		doc := htmlassert.Parse(t, rec.Body.String())
		if got := htmlassert.Text(doc.MustHave(".greeting")); got != tc.want {
			t.Errorf("%s greeting = %q, want %q", tc.page, got, tc.want)
		}
	}
}

// TestAddAppRejectsAnAppWithOnlyAPartial: a partial is shared content, not a
// page — an app consisting of nothing else still has no page to serve.
func TestAddAppRejectsAnAppWithOnlyAPartial(t *testing.T) {
	r := testRenderer(t)
	app := fstest.MapFS{
		"shared.partial.html": {Data: []byte(`{{define "x"}}x{{end}}`)},
	}
	if err := r.AddApp("onlypartial", app); err == nil {
		t.Error("AddApp accepted an app with only a partial and no page")
	}
}

// TestDictBuildsAMapForMultiArgTemplateCalls covers the dict template func
// (issue #89/#90's search box needed two values — Query and Autofocus —
// passed to one {{template}} call, which only accepts a single argument).
func TestDictBuildsAMapForMultiArgTemplateCalls(t *testing.T) {
	r := testRenderer(t)
	app := fstest.MapFS{
		"page.html": {Data: []byte(
			`{{define "content"}}{{with dict "A" "x" "B" "y"}}{{.A}}-{{.B}}{{end}}{{end}}`)},
	}
	if err := r.AddApp("dicttest", app); err != nil {
		t.Fatalf("AddApp: %v", err)
	}
	rec := httptest.NewRecorder()
	if err := r.Page(rec, http.StatusOK, "dicttest/page", render.Page{}); err != nil {
		t.Fatal(err)
	}
	if got := rec.Body.String(); !strings.Contains(got, "x-y") {
		t.Errorf("body = %q, want it to contain x-y", got)
	}
}

// TestDictRejectsAnOddArgumentCount is dict's own input validation: an
// unpaired key would otherwise silently drop a value.
func TestDictRejectsAnOddArgumentCount(t *testing.T) {
	r := testRenderer(t)
	app := fstest.MapFS{
		"page.html": {Data: []byte(`{{define "content"}}{{dict "A"}}{{end}}`)},
	}
	if err := r.AddApp("dictbad", app); err != nil {
		t.Fatalf("AddApp: %v", err)
	}
	rec := httptest.NewRecorder()
	if err := r.Page(rec, http.StatusOK, "dictbad/page", render.Page{}); err == nil {
		t.Error("Page succeeded with an odd number of dict arguments")
	}
}

func TestIconFuncIsAvailableInTemplates(t *testing.T) {
	r := testRenderer(t)
	app := fstest.MapFS{
		"icon.html": {Data: []byte(`{{define "content"}}{{icon "paste"}}{{end}}`)},
	}
	if err := r.AddApp("iconcheck", app); err != nil {
		t.Fatalf("AddApp: %v", err)
	}
	rec := httptest.NewRecorder()
	if err := r.Page(rec, http.StatusOK, "iconcheck/icon", render.Page{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(rec.Body.String(), "<svg") {
		t.Errorf("body has no <svg>: %q", rec.Body.String())
	}
}

// Spec 2026-10-13-app-identity-colours §4.2: each sidebar item carries its
// app's swatch class (Admin's is gray), so CSS can colour the glyph and tint
// the active row.
func TestSidebarItemsCarryTheirAppColour(t *testing.T) {
	r := testRenderer(t)
	rec := httptest.NewRecorder()

	err := r.Page(rec, http.StatusOK, "error", render.Page{
		Title: "Not found",
		Shell: render.Shell{
			LoggedIn:  true,
			IsAdmin:   true,
			Username:  "ilia",
			CSRFToken: "tok123",
			ActiveApp: "notes",
			Apps: []render.NavItem{
				{ID: "paste", Name: "ON Paste", Path: "/paste/"},
				{ID: "notes", Name: "ON Notes", Path: "/notes/"},
			},
		},
		Data: map[string]any{"Status": 404, "Title": "Not found", "Message": "no such page"},
	})
	if err != nil {
		t.Fatalf("Page: %v", err)
	}
	doc := htmlassert.Parse(t, rec.Body.String())

	for sel, want := range map[string]string{
		"nav.shell-nav a.swatch-c-blue":  "ON Paste",
		"nav.shell-nav a.swatch-c-amber": "ON Notes",
		"nav.shell-nav a.swatch-c-gray":  "Admin",
	} {
		if got := htmlassert.Text(doc.MustHave(sel)); got != want {
			t.Errorf("%s text = %q, want %q", sel, got, want)
		}
	}
	if _, ok := htmlassert.Attr(doc.MustHave("nav.shell-nav a.swatch-c-amber"), "aria-current"); !ok {
		t.Error("the active app's item (notes, amber) is not marked aria-current")
	}
}

func TestShellHasBreadcrumbsSidebarAndFooter(t *testing.T) {
	r := testRenderer(t)
	rec := httptest.NewRecorder()

	err := r.Page(rec, http.StatusOK, "error", render.Page{
		Title: "New snippet",
		Shell: render.Shell{
			LoggedIn:      true,
			Username:      "ilia",
			Theme:         "dark",
			ActiveApp:     "paste",
			ActiveAppName: "ON Paste",
			ActiveAppPath: "/paste/",
			Version:       "v1.2.3",
			Apps: []render.NavItem{
				{ID: "paste", Name: "ON Paste", Path: "/paste/"},
				{ID: "notes", Name: "ON Notes", ComingSoon: true},
			},
		},
		Data: map[string]any{"Status": 404, "Title": "Not found", "Message": "no such page"},
	})
	if err != nil {
		t.Fatal(err)
	}
	doc := htmlassert.Parse(t, rec.Body.String())

	// data-theme lands on <html> from the very first response; retired
	// data-font and data-palette attributes are absent.
	if v, _ := htmlassert.Attr(doc.MustHave("html"), "data-theme"); v != "dark" {
		t.Errorf("data-theme = %q, want dark", v)
	}
	if _, ok := htmlassert.Attr(doc.MustHave("html"), "data-font"); ok {
		t.Error("<html> must not carry data-font")
	}
	if _, ok := htmlassert.Attr(doc.MustHave("html"), "data-palette"); ok {
		t.Error("<html> must not carry data-palette")
	}

	// Breadcrumbs: Home / ON Paste / New snippet.
	doc.MustHave(".shell-logo svg polygon")
	crumbs := doc.Text()
	for _, want := range []string{"Home", "ON Paste", "New snippet"} {
		if !strings.Contains(crumbs, want) {
			t.Errorf("breadcrumb text missing %q; got %q", want, crumbs)
		}
	}

	// The app-name and title segments live in their own stable-id span, so
	// a fragment response can later OOB-swap just that (issue #205).
	tail := doc.MustHave("#shell-crumb-tail")
	tailText := htmlassert.Text(tail)
	for _, want := range []string{"ON Paste", "New snippet"} {
		if !strings.Contains(tailText, want) {
			t.Errorf("shell-crumb-tail text missing %q; got %q", want, tailText)
		}
	}

	// The sidebar shows the real app as a link and the coming-soon one as
	// something else, not a link.
	links := doc.QueryAll("nav.shell-nav a")
	if len(links) != 1 {
		t.Fatalf("nav has %d links, want 1 (the coming-soon entry must not be a link); got %+v", len(links), links)
	}

	// The footer carries the version, outside the sidebar/header.
	doc.MustHave("footer.app-footer")
	if !strings.Contains(htmlassert.Text(doc.MustHave("footer.app-footer")), "v1.2.3") {
		t.Error("footer does not show the version")
	}
}

func TestHomeRendersHeroPlateAndAppDirectory(t *testing.T) {
	r := testRenderer(t)
	rec := httptest.NewRecorder()
	type homeApp struct {
		ID, Name, Path, Summary string
		ComingSoon              bool
	}
	err := r.Page(rec, http.StatusOK, "home", render.Page{
		Shell: render.Shell{LoggedIn: true, Username: "ilia", Theme: "light"},
		Data: map[string]any{
			"Apps": []homeApp{
				{ID: "paste", Name: "ON Paste", Path: "/paste/", Summary: "Snippets"},
				{ID: "focus", Name: "ON Focus", Path: "/focus/", Summary: "Timers"},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	doc := htmlassert.Parse(t, rec.Body.String())
	doc.MustHave(".home-hero")
	doc.MustHave(".home-hero-art svg")
	doc.MustHave(".home-grid .app-card")
	doc.MustHave(`.home-grid a[href="/paste/"]`)
	doc.MustHave(`.home-grid a[href="/focus/"]`)
}

func TestRendererRejectsBadInput(t *testing.T) {
	if _, err := render.NewRenderer(render.Options{AssetURL: func(string) string { return "" }, CSRFFieldName: "csrf_token"}); err == nil {
		t.Error("NewRenderer accepted a nil Layouts")
	}
	if _, err := render.NewRenderer(render.Options{Layouts: ui.Templates(), CSRFFieldName: "csrf_token"}); err == nil {
		t.Error("NewRenderer accepted a nil AssetURL")
	}
	if _, err := render.NewRenderer(render.Options{Layouts: ui.Templates(), AssetURL: func(string) string { return "" }}); err == nil {
		t.Error("NewRenderer accepted an empty CSRFFieldName")
	}

	r := testRenderer(t)
	if err := r.AddApp("", fstest.MapFS{"a.html": {Data: []byte("x")}}); err == nil {
		t.Error("AddApp accepted an empty id")
	}
	if err := r.AddApp("empty", fstest.MapFS{}); err == nil {
		t.Error("AddApp accepted an app with no templates")
	}

	app := fstest.MapFS{"list.html": {Data: []byte(`{{define "content"}}x{{end}}`)}}
	if err := r.AddApp("dup", app); err != nil {
		t.Fatal(err)
	}
	if err := r.AddApp("dup", app); err == nil {
		t.Error("AddApp allowed the same app to register twice")
	}

	rec := httptest.NewRecorder()
	if err := r.Page(rec, http.StatusOK, "nope", render.Page{}); err == nil {
		t.Error("Page rendered an unregistered template")
	}
	if err := r.Fragment(rec, http.StatusOK, "error", "no-such-block", nil); err == nil {
		t.Error("Fragment rendered a nonexistent block")
	}
}

func TestShellWhatsNew(t *testing.T) {
	cases := []struct {
		loggedIn      bool
		version, seen string
		want          bool
	}{
		{false, "6.5.0", "", false},
		{true, "dev", "", false},
		{true, "", "", false},
		{true, "6.5.0", "6.5.0", false},
		{true, "6.5.0", "6.4.0", true},
		{true, "6.5.0", "", true},
	}
	for _, c := range cases {
		s := render.Shell{LoggedIn: c.loggedIn, Version: c.version, SeenVersion: c.seen}
		if got := s.WhatsNew(); got != c.want {
			t.Errorf("WhatsNew(loggedIn=%v, version=%q, seen=%q) = %v, want %v",
				c.loggedIn, c.version, c.seen, got, c.want)
		}
	}
}

func TestAdminSidebarUpdateBadge(t *testing.T) {
	called := false
	r, err := render.NewRenderer(render.Options{
		Layouts:         ui.Templates(),
		AssetURL:        func(name string) string { return "/static/" + name },
		CSRFFieldName:   "csrf_token",
		UpdateAvailable: func() bool { called = true; return true },
	})
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}

	// Non-admin must never see the badge or even invoke UpdateAvailable.
	rec := httptest.NewRecorder()
	if err := r.Page(rec, http.StatusOK, "home", render.Page{
		Shell: render.Shell{LoggedIn: true, Username: "sam", IsAdmin: false},
		Data:  map[string]any{},
	}); err != nil {
		t.Fatalf("Page (non-admin): %v", err)
	}
	if called {
		t.Error("UpdateAvailable was called for a non-admin")
	}
	if strings.Contains(rec.Body.String(), "update available") {
		t.Error("non-admin page rendered update badge")
	}

	// Logged-out visitor must never see the badge.
	rec = httptest.NewRecorder()
	if err := r.Page(rec, http.StatusOK, "home", render.Page{
		Shell: render.Shell{LoggedIn: false},
		Data:  map[string]any{},
	}); err != nil {
		t.Fatalf("Page (logged out): %v", err)
	}
	if strings.Contains(rec.Body.String(), "update available") {
		t.Error("logged-out page rendered update badge")
	}

	// Admin sees the badge via Options.UpdateAvailable.
	rec = httptest.NewRecorder()
	if err := r.Page(rec, http.StatusOK, "home", render.Page{
		Shell: render.Shell{LoggedIn: true, Username: "ilia", IsAdmin: true},
		Data:  map[string]any{},
	}); err != nil {
		t.Fatalf("Page (admin): %v", err)
	}
	if !called {
		t.Error("UpdateAvailable was not called for admin")
	}
	if !strings.Contains(rec.Body.String(), "update available") {
		t.Error("admin page missing update badge when UpdateAvailable is true")
	}

	// Admin does not see the badge when UpdateAvailable returns false.
	rOff, err := render.NewRenderer(render.Options{
		Layouts:         ui.Templates(),
		AssetURL:        func(name string) string { return "/static/" + name },
		CSRFFieldName:   "csrf_token",
		UpdateAvailable: func() bool { return false },
	})
	if err != nil {
		t.Fatalf("NewRenderer (off): %v", err)
	}
	rec = httptest.NewRecorder()
	if err := rOff.Page(rec, http.StatusOK, "home", render.Page{
		Shell: render.Shell{LoggedIn: true, Username: "ilia", IsAdmin: true},
		Data:  map[string]any{},
	}); err != nil {
		t.Fatalf("Page (admin, no update): %v", err)
	}
	if strings.Contains(rec.Body.String(), "update available") {
		t.Error("admin page rendered update badge when UpdateAvailable is false")
	}
}
