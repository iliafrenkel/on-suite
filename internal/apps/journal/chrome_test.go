package journal_test

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/iliafrenkel/on-suite/internal/htmlassert"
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
