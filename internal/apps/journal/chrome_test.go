package journal_test

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/iliafrenkel/on-suite/internal/htmlassert"
	"golang.org/x/net/html"
)

func crumb(doc *htmlassert.Doc) string {
	return strings.Join(strings.Fields(htmlassert.Text(doc.MustHave("#shell-crumb-tail"))), " ")
}

// The identity colour comes from a swatch class on the page wrapper: the
// page's var(--swatch-line) rules have nothing to read without it.
func TestPagesCarryTheIdentityColour(t *testing.T) {
	s := newServer(t)
	e := write(t, s, s.Alice.User.ID, localAt(2026, 12, 1, 7, 42), "T", "b")
	id := idStr(e.ID)
	for _, p := range []string{"/journal/", "/journal/new", "/journal/e/" + id, "/journal/trash"} {
		doc := s.Get(t, s.Alice, p)
		if cls, _ := htmlassert.Attr(doc.MustHave(".journal-page"), "class"); !strings.Contains(cls, "swatch-c-") {
			t.Errorf("%s: .journal-page class %q lacks a swatch-c-* class", p, cls)
		}
	}
}

func TestCrumbsDoNotRepeatTheAppName(t *testing.T) {
	s := newServer(t)
	titled := write(t, s, s.Alice.User.ID, localAt(2026, 12, 1, 7, 42), "A quiet morning", "x")
	plain := write(t, s, s.Alice.User.ID, localAt(2026, 11, 30, 7, 42), "", "y")
	for path, want := range map[string]string{
		"/journal/":                         "/ ON Journal /Timeline",
		"/journal/new":                      "/ ON Journal /New entry",
		"/journal/edit/" + idStr(titled.ID): "/ ON Journal /Edit entry",
		"/journal/trash":                    "/ ON Journal /Trash",
		"/journal/e/" + idStr(titled.ID):    "/ ON Journal /A quiet morning",
		"/journal/e/" + idStr(plain.ID):     "/ ON Journal /Monday 30 Nov 2026",
	} {
		if got := crumb(s.Get(t, s.Alice, path)); got != want {
			t.Errorf("%s crumb = %q, want %q", path, got, want)
		}
	}
}

// The timeline names itself in the browser tab, like every other Journal
// page (#651), and keeps that title after a refused plain quick capture.
func TestTimelineTabTitle(t *testing.T) {
	s := newServer(t)
	const want = "Timeline · ON Suite"
	if got := htmlassert.Text(s.Get(t, s.Alice, "/journal/").MustHave("title")); got != want {
		t.Errorf("timeline title = %q, want %q", got, want)
	}
	rec := s.Post(t, s.Alice, "/journal/quick", url.Values{"body": {"   "}})
	if got := htmlassert.Text(parse(t, rec).MustHave("title")); got != want {
		t.Errorf("refused quick capture title = %q, want %q", got, want)
	}
}

func TestSubnavMarksOnlyTheTimeline(t *testing.T) {
	// The sub-nav also links to Templates, which is current only on its own pages.
	s := newServer(t)
	e := write(t, s, s.Alice.User.ID, localAt(2026, 12, 1, 7, 42), "T", "b")
	s.Get(t, s.Alice, "/journal/").MustHave(`.journal-subnav a[aria-current="page"]`)
	for _, p := range []string{"/journal/trash", "/journal/e/" + idStr(e.ID)} {
		s.Get(t, s.Alice, p).MustNotHave(`.journal-subnav [aria-current="page"]`)
	}
}

func TestTrashPageHasAHeading(t *testing.T) {
	s := newServer(t)
	doc := s.Get(t, s.Alice, "/journal/trash")
	if got := htmlassert.Text(doc.MustHave("h1")); got != "Trash" {
		t.Errorf("h1 = %q, want Trash", got)
	}
	if n := len(doc.QueryAll("h1")); n != 1 {
		t.Errorf("%d h1 elements, want 1", n)
	}
}

func TestTrashCountdownOnTheLastDay(t *testing.T) {
	s := newServer(t)
	t0 := time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)
	s.Clock.Set(t0)
	e := write(t, s, s.Alice.User.ID, localAt(2026, 12, 1, 7, 42), "Old", "x")
	s.Submit(t, s.Alice, "/journal/trash/"+idStr(e.ID), url.Values{}, "/journal/?trashed="+idStr(e.ID))
	s.Clock.Set(t0.Add(20*24*time.Hour + time.Hour))
	doc := s.Get(t, s.Alice, "/journal/trash")
	left := htmlassert.Text(doc.MustHave(".journal-trash-left"))
	if left != "Deleted forever today" {
		t.Errorf("countdown = %q, want %q", left, "Deleted forever today")
	}
}

func linkTexts(nodes []*html.Node) (texts, hrefs []string) {
	for _, n := range nodes {
		texts = append(texts, strings.TrimSpace(htmlassert.Text(n)))
		h, _ := htmlassert.Attr(n, "href")
		hrefs = append(hrefs, h)
	}
	return texts, hrefs
}

// TestToolbarOnEveryJournalPage pins the toolbar (spec "Toolbar"): the four
// views as toolbar buttons, the ⋯ menu with Trash and Export / Import, and
// New entry, on every page that had the old header.
func TestToolbarOnEveryJournalPage(t *testing.T) {
	s := newServer(t)
	e := write(t, s, s.Alice.User.ID, localAt(2026, 12, 1, 7, 42), "T", "b")
	for _, p := range []string{"/journal/", "/journal/calendar", "/journal/stats", "/journal/templates",
		"/journal/templates/new", "/journal/trash", "/journal/archive", "/journal/e/" + idStr(e.ID)} {
		doc := s.Get(t, s.Alice, p)
		texts, hrefs := linkTexts(doc.QueryAll(".journal-toolbar nav.journal-subnav a.toolbar-btn"))
		if strings.Join(texts, ",") != "Timeline,Calendar,Stats,Templates" ||
			strings.Join(hrefs, ",") != "/journal/,/journal/calendar,/journal/stats,/journal/templates" {
			t.Errorf("%s: views = %q %q", p, texts, hrefs)
		}
		menu := doc.MustHave(".journal-toolbar details.journal-menu")
		if _, ok := htmlassert.Attr(menu, "data-menu"); !ok {
			t.Errorf("%s: the ⋯ menu lacks data-menu", p)
		}
		doc.MustHave(".journal-menu summary.toolbar-btn")
		if _, hrefs := linkTexts(doc.QueryAll(".journal-menu a")); strings.Join(hrefs, ",") != "/journal/trash,/journal/archive" {
			t.Errorf("%s: menu links = %q", p, hrefs)
		}
		if cls, _ := htmlassert.Attr(doc.MustHave(`.journal-toolbar a[href="/journal/new"]`), "class"); !strings.Contains(cls, "primary") {
			t.Errorf("%s: New entry class = %q", p, cls)
		}
		doc.MustNotHave(".journal-head")
		doc.MustNotHave(".journal-head-title")
	}
}

// TestToolbarMarksTheCurrentView: the current tab is both aria-current and
// toolbar-btn-active; no other tab is either.
func TestToolbarMarksTheCurrentView(t *testing.T) {
	s := newServer(t)
	for path, want := range map[string]string{"/journal/": "/journal/", "/journal/stats": "/journal/stats", "/journal/trash": ""} {
		var got []string
		for _, a := range s.Get(t, s.Alice, path).QueryAll(".journal-subnav a") {
			_, cur := htmlassert.Attr(a, "aria-current")
			cls, _ := htmlassert.Attr(a, "class")
			active := strings.Contains(cls, "toolbar-btn-active")
			if cur != active {
				t.Errorf("%s: a tab has aria-current=%v but active=%v", path, cur, active)
			}
			if cur {
				h, _ := htmlassert.Attr(a, "href")
				got = append(got, h)
			}
		}
		if strings.Join(got, ",") != want {
			t.Errorf("%s: current tabs = %q, want %q", path, got, want)
		}
	}
}

// TestOnlyTheTimelineHasFiltersAndTheBadgeTitle (spec "Toolbar",
// "Headings").
func TestOnlyTheTimelineHasFiltersAndTheBadgeTitle(t *testing.T) {
	s := newServer(t)
	doc := s.Get(t, s.Alice, "/journal/")
	doc.MustHave(".journal-toolbar-end .journal-filters")
	h1s := doc.QueryAll("h1")
	if len(h1s) != 1 {
		t.Fatalf("timeline has %d h1, want 1", len(h1s))
	}
	if cls, _ := htmlassert.Attr(h1s[0], "class"); cls != "journal-page-title" || strings.TrimSpace(htmlassert.Text(h1s[0])) != "Journal" {
		t.Errorf("timeline h1 = class %q text %q", cls, htmlassert.Text(h1s[0]))
	}
	doc.MustHave("h1.journal-page-title .journal-badge")
	for _, p := range []string{"/journal/stats", "/journal/calendar"} {
		d := s.Get(t, s.Alice, p)
		d.MustNotHave(".journal-filters")
		d.MustNotHave(".journal-page-title")
		if n := len(d.QueryAll("h1")); n != 1 {
			t.Errorf("%s has %d h1, want 1", p, n)
		}
	}
}

// TestTimelineIsOneColumn: quick capture, On This Day and the stream sit in
// .journal-column (spec "Timeline width"); a search swap (hx-select
// #journal-stream) still answers with the stream, which htmx puts back in
// place inside the column.
func TestTimelineIsOneColumn(t *testing.T) {
	s := newServer(t)
	s.Clock.Set(localAt(2026, 12, 1, 12, 0))
	write(t, s, s.Alice.User.ID, localAt(2025, 12, 1, 9, 0), "First swim", "The water was cold.")
	doc := s.Get(t, s.Alice, "/journal/")
	for _, sel := range []string{".journal-column #journal-quick", ".journal-column #journal-stream", ".journal-column #journal-otd"} {
		doc.MustHave(sel)
	}
	req := httptest.NewRequest("GET", "/journal/?q=swim", nil)
	req.Header.Set("HX-Request", "true")
	htmlassert.Parse(t, s.Do(t, s.Alice, req).Body.String()).MustHave("#journal-stream")
}
