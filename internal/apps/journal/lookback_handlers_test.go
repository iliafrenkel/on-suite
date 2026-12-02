package journal_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/iliafrenkel/on-suite/internal/htmlassert"
	"golang.org/x/net/html"
)

// calendarServer is a server whose clock is pinned to 2 Dec 2026, local noon.
func calendarServer(t *testing.T) *server {
	t.Helper()
	s := newServer(t)
	s.Clock.Set(localAt(2026, 12, 2, 12, 0))
	return s
}

// calCell finds the grid cell with the given aria-label prefix.
func calCell(t *testing.T, doc *htmlassert.Doc, label string) *html.Node {
	t.Helper()
	for _, n := range doc.QueryAll("a.journal-cal-day") {
		if v, _ := htmlassert.Attr(n, "aria-label"); strings.HasPrefix(v, label) {
			return n
		}
	}
	t.Fatalf("no calendar cell labelled %q", label)
	return nil
}

func hasClass(n *html.Node, c string) bool {
	v, _ := htmlassert.Attr(n, "class")
	for _, f := range strings.Fields(v) {
		if f == c {
			return true
		}
	}
	return false
}

func TestCalendarDefaultsToThisMonth(t *testing.T) {
	s := calendarServer(t)
	doc := s.Get(t, s.Alice, "/journal/calendar")
	if got := htmlassert.Text(doc.MustHave("#journal-calendar h1")); got != "December 2026" {
		t.Errorf("h1 = %q", got)
	}
	cur := doc.QueryAll(`a[aria-current="date"]`)
	if len(cur) != 1 || !strings.HasPrefix(func() string { v, _ := htmlassert.Attr(cur[0], "aria-label"); return v }(), "2 December 2026") {
		t.Errorf("aria-current=date cells = %d, want the 2nd", len(cur))
	}
	if h, _ := htmlassert.Attr(doc.MustHave(`nav.journal-subnav a[aria-current="page"]`), "href"); h != "/journal/calendar" {
		t.Errorf("current sub-nav tab = %q", h)
	}
	var hrefs []string
	for _, n := range doc.QueryAll("nav.journal-subnav a") {
		h, _ := htmlassert.Attr(n, "href")
		hrefs = append(hrefs, h)
	}
	if len(hrefs) < 3 || hrefs[0] != "/journal/" || hrefs[1] != "/journal/calendar" || hrefs[2] != "/journal/templates" {
		t.Errorf("sub-nav = %v, want Journal, Calendar, Templates", hrefs)
	}
	if !strings.Contains(doc.Text(), "Calendar") {
		t.Error("no Calendar title")
	}
}

func TestCalendarMonth(t *testing.T) {
	s := calendarServer(t)
	alice, bob := s.Alice.User.ID, s.Bob.User.ID
	write(t, s, alice, localAt(2026, 11, 11, 9, 0), "", "a")
	write(t, s, alice, localAt(2026, 11, 11, 20, 0), "", "b")
	write(t, s, alice, localAt(2026, 11, 28, 20, 0), "", "c")
	write(t, s, bob, localAt(2026, 11, 12, 9, 0), "", "bob")
	gone := write(t, s, alice, localAt(2026, 11, 13, 9, 0), "", "gone")
	if err := s.Store.Trash(t.Context(), alice, gone.ID); err != nil {
		t.Fatal(err)
	}

	doc := s.Get(t, s.Alice, "/journal/calendar?month=2026-11")
	if got := htmlassert.Text(doc.MustHave("#journal-calendar h1")); got != "November 2026" {
		t.Errorf("h1 = %q", got)
	}
	doc.MustHave(`a[href="/journal/calendar?month=2026-10"]`)
	doc.MustHave(`a[href="/journal/calendar?month=2026-12"]`)
	c := calCell(t, doc, "11 November 2026, 2 entries")
	if !hasClass(c, "has") {
		t.Error("11th lacks .has")
	}
	if !hasClass(calCell(t, doc, "28 November 2026, 1 entry"), "has") {
		t.Error("28th lacks .has")
	}
	for _, d := range []string{"12", "13"} {
		n := calCell(t, doc, d+" November 2026, no entries")
		if hasClass(n, "has") {
			t.Errorf("%s November has .has", d)
		}
	}
	if len(doc.QueryAll(".journal-cal .wd")) != 7 {
		t.Error("want 7 weekday heads")
	}
	c = calCell(t, doc, "11 November 2026")
	for k, want := range map[string]string{"hx-target": "#journal-calendar", "hx-select": "#journal-calendar", "hx-swap": "outerHTML", "hx-push-url": "true",
		"href": "/journal/calendar?month=2026-11&date=2026-11-11", "hx-get": "/journal/calendar?month=2026-11&date=2026-11-11"} {
		if v, _ := htmlassert.Attr(c, k); v != want {
			t.Errorf("%s = %q, want %q", k, v, want)
		}
	}

	doc = s.Get(t, s.Alice, "/journal/calendar?month=2026-12")
	doc.MustHave(`a[href="/journal/calendar?month=2027-01"]`)
}

func TestCalendarBadMonth(t *testing.T) {
	s := calendarServer(t)
	for _, q := range []string{"2026-13", "abc"} {
		doc := s.Get(t, s.Alice, "/journal/calendar?month="+q)
		if got := htmlassert.Text(doc.MustHave("#journal-calendar h1")); got != "December 2026" {
			t.Errorf("month=%s: h1 = %q", q, got)
		}
	}
}

func TestCalendarDay(t *testing.T) {
	s := calendarServer(t)
	alice := s.Alice.User.ID
	write(t, s, alice, localAt(2026, 11, 11, 9, 0), "", "First note.")
	write(t, s, alice, localAt(2026, 11, 11, 20, 0), "", "Second note.")
	write(t, s, alice, localAt(2026, 11, 12, 9, 0), "", "Other day.")
	write(t, s, alice, localAt(2026, 10, 5, 9, 0), "", "October note.")

	doc := s.Get(t, s.Alice, "/journal/calendar?month=2026-11&date=2026-11-11")
	if !hasClass(calCell(t, doc, "11 November 2026"), "sel") {
		t.Error("11th lacks .sel")
	}
	if got := htmlassert.Text(doc.MustHave(".journal-cal-kicker")); got != "WEDNESDAY 11 NOVEMBER" {
		t.Errorf("kicker = %q", got)
	}
	if got := cards(doc); got != 2 {
		t.Errorf("cards = %d, want 2", got)
	}
	if !strings.Contains(doc.Text(), "First note.") || !strings.Contains(doc.Text(), "Second note.") || strings.Contains(doc.Text(), "Other day.") {
		t.Error("wrong entries on the day")
	}

	doc = s.Get(t, s.Alice, "/journal/calendar?month=2026-11&date=2026-11-03")
	if !strings.Contains(doc.Text(), "Nothing written on this day.") || cards(doc) != 0 {
		t.Error("empty day not shown as empty")
	}

	doc = s.Get(t, s.Alice, "/journal/calendar?date=2026-10-05")
	if got := htmlassert.Text(doc.MustHave("#journal-calendar h1")); got != "October 2026" {
		t.Errorf("h1 = %q", got)
	}
	if !hasClass(calCell(t, doc, "5 October 2026"), "sel") || cards(doc) != 1 {
		t.Error("date alone: October day not selected")
	}

	doc = s.Get(t, s.Alice, "/journal/calendar?month=2026-11&date=2026-10-05")
	doc.MustNotHave(".journal-cal-kicker")
	if cards(doc) != 0 || strings.Contains(doc.Text(), "Nothing written") {
		t.Error("date outside the month shows a day list")
	}
}

func TestCalendarRequiresSignIn(t *testing.T) {
	s := calendarServer(t)
	rec := s.Do(t, nil, httptest.NewRequest("GET", "/journal/calendar", nil))
	if rec.Code != http.StatusSeeOther {
		t.Errorf("anonymous = %d, want 303", rec.Code)
	}
}
