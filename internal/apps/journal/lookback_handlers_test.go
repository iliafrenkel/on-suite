package journal_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/iliafrenkel/on-suite/internal/apps/journal"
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
	if len(hrefs) < 4 || hrefs[0] != "/journal/" || hrefs[1] != "/journal/calendar" || hrefs[3] != "/journal/templates" {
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

// statCards maps each Stats card label to its value.
func statCards(t *testing.T, doc *htmlassert.Doc) map[string]string {
	t.Helper()
	out := map[string]string{}
	ls, ns := doc.QueryAll(".journal-stat-cards .l"), doc.QueryAll(".journal-stat-cards .n")
	if len(ls) == len(ns) {
		for i := range ls {
			out[htmlassert.Text(ls[i])] = htmlassert.Text(ns[i])
		}
	}
	if len(out) != 5 {
		t.Fatalf("stat cards = %v, want 5", out)
	}
	return out
}

func TestStatsCards(t *testing.T) {
	s := calendarServer(t)
	alice, bob := s.Alice.User.ID, s.Bob.User.ID
	for _, d := range []int{28, 29, 30} {
		write(t, s, alice, localAt(2026, 11, d, 9, 0), "", "x")
	}
	write(t, s, alice, localAt(2026, 12, 1, 9, 0), "", "x")
	for _, d := range []int{10, 11, 12} {
		write(t, s, alice, localAt(2026, 10, d, 9, 0), "", "x")
	}
	long := strings.Repeat("word ", 52400) // a long entry; its stored count is what the card sums
	if _, err := s.Store.Create(t.Context(), alice, journal.EntryFields{
		Body: long, At: localAt(2026, 9, 1, 9, 0).UTC(), Date: "2026-09-01", Words: 52407 - 7,
	}); err != nil {
		t.Fatal(err)
	}
	gone := write(t, s, alice, localAt(2026, 12, 2, 8, 0), "", "gone")
	if err := s.Store.Trash(t.Context(), alice, gone.ID); err != nil {
		t.Fatal(err)
	}
	write(t, s, bob, localAt(2026, 12, 2, 8, 0), "", "bob")
	write(t, s, bob, localAt(2026, 12, 1, 8, 0), "", "bob")

	doc := s.Get(t, s.Alice, "/journal/stats")
	got := statCards(t, doc)
	want := map[string]string{
		"Day streak": "4", "Longest streak": "4", "Days written in December": "1",
		"Entries": "8", "Words": "52,407",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("card %q = %q, want %q", k, got[k], v)
		}
	}
	if h := htmlassert.Text(doc.MustHave("h1")); h != "Stats" {
		t.Errorf("h1 = %q", h)
	}
}

func TestStatsEmpty(t *testing.T) {
	s := calendarServer(t)
	doc := s.Get(t, s.Alice, "/journal/stats")
	for k, v := range statCards(t, doc) {
		if v != "0" {
			t.Errorf("card %q = %q, want 0", k, v)
		}
	}
	txt := doc.Text()
	if !strings.Contains(txt, "Nothing in the last 30 days — today is a good day to start.") {
		t.Error("no empty encouragement")
	}
	if n := strings.Count(txt, "No moods yet. Pick one when you write and it shows up here."); n != 2 {
		t.Errorf("no-moods lines = %d, want 2", n)
	}
}

func TestStatsHeatmap(t *testing.T) {
	s := calendarServer(t)
	alice := s.Alice.User.ID
	writeFields(t, s, alice, localAt(2026, 12, 1, 9, 0), "", 120)
	writeFields(t, s, alice, localAt(2026, 11, 30, 9, 0), "", 5)
	doc := s.Get(t, s.Alice, "/journal/stats")
	hm := doc.MustHave(".journal-heatmap")
	if v, _ := htmlassert.Attr(hm, "role"); v != "img" {
		t.Errorf("role = %q", v)
	}
	if v, _ := htmlassert.Attr(hm, "aria-label"); v != "Writing activity, last 12 months: 2 days written" {
		t.Errorf("aria-label = %q", v)
	}
	cells := doc.QueryAll(".journal-heatmap i")
	if len(cells) != 364 {
		t.Fatalf("cells = %d, want 364", len(cells))
	}
	var found bool
	for _, c := range cells {
		title, _ := htmlassert.Attr(c, "title")
		if title == "Tue 1 Dec 2026 · 120 words" {
			found = true
			if !hasClass(c, "l2") {
				t.Errorf("12-01 class = %v", c.Attr)
			}
		}
	}
	if !found {
		t.Error("no cell for 1 Dec")
	}
	// The last column is 30 Nov-6 Dec: Thu 3 Dec onward is future and untitled.
	last := cells[len(cells)-1]
	if title, _ := htmlassert.Attr(last, "title"); title != "" || !hasClass(last, "future") {
		t.Errorf("6 Dec cell = %v, want .future without a title", last.Attr)
	}
	if n := len(doc.QueryAll(".journal-heatmap i.future")); n != 4 {
		t.Errorf("future cells = %d, want 4 (Thu 3 - Sun 6 Dec)", n)
	}
	// Column-major, 7 cells a week: the first 26 weeks are the ones the
	// narrow (26-week) view hides, the last 26 stay.
	for i, c := range cells {
		if old := i < 26*7; hasClass(c, "old") != old {
			t.Fatalf("cell %d .old = %v, want %v", i, !old, old)
		}
	}
}

func TestStatsHeatmapLabelSingular(t *testing.T) {
	s := calendarServer(t)
	writeFields(t, s, s.Alice.User.ID, localAt(2026, 12, 1, 9, 0), "", 120)
	doc := s.Get(t, s.Alice, "/journal/stats")
	if v, _ := htmlassert.Attr(doc.MustHave(".journal-heatmap"), "aria-label"); v != "Writing activity, last 12 months: 1 day written" {
		t.Errorf("aria-label = %q", v)
	}
}

func TestStatsMoods(t *testing.T) {
	s := calendarServer(t)
	alice := s.Alice.User.ID
	writeFields(t, s, alice, localAt(2026, 12, 1, 9, 0), "great", 1)
	writeFields(t, s, alice, localAt(2026, 11, 20, 9, 0), "great", 1)
	writeFields(t, s, alice, localAt(2026, 11, 10, 9, 0), "good", 1)
	writeFields(t, s, alice, localAt(2026, 11, 3, 9, 0), "great", 1)
	writeFields(t, s, alice, localAt(2026, 5, 3, 9, 0), "rough", 1)
	writeFields(t, s, alice, localAt(2026, 5, 4, 9, 0), "rough", 1)

	doc := s.Get(t, s.Alice, "/journal/stats")
	widths := func(sel string) []string {
		var out []string
		for _, r := range doc.QueryAll(sel + " rect") {
			w, _ := htmlassert.Attr(r, "width")
			out = append(out, w)
		}
		return out
	}
	// 30 days: great 3, good 1 -> 75%, 25%, others 0.
	if got := strings.Join(widths("#journal-mood-30"), ","); got != "75,25,0,0,0" {
		t.Errorf("30-day widths = %s", got)
	}
	// all time: great 3, good 1, rough 2 of 6.
	if got := strings.Join(widths("#journal-mood-all"), ","); got != "50,17,0,0,33" {
		t.Errorf("all-time widths = %s", got)
	}
	if !strings.Contains(doc.Text(), "You wrote on 4 of the last 30 days.") {
		t.Errorf("encouragement missing: %s", doc.Text())
	}
}

func TestSubnavHasAllTabs(t *testing.T) {
	s := calendarServer(t)
	doc := s.Get(t, s.Alice, "/journal/stats")
	var labels []string
	for _, n := range doc.QueryAll("nav.journal-subnav a") {
		labels = append(labels, strings.TrimSpace(htmlassert.Text(n)))
	}
	if len(labels) < 4 || strings.Join(labels[:4], ",") != "Timeline,Calendar,Stats,Templates" {
		t.Errorf("sub-nav = %v", labels)
	}
	if h, _ := htmlassert.Attr(doc.MustHave(`nav.journal-subnav a[aria-current="page"]`), "href"); h != "/journal/stats" {
		t.Errorf("current = %q", h)
	}
}

func TestStatsIgnoreFutureEntries(t *testing.T) {
	s := calendarServer(t)
	alice := s.Alice.User.ID
	writeFields(t, s, alice, localAt(2026, 12, 3, 9, 0), "great", 500)
	writeFields(t, s, alice, localAt(2026, 12, 4, 9, 0), "great", 500)
	doc := s.Get(t, s.Alice, "/journal/stats")
	cards := statCards(t, doc)
	if cards["Day streak"] != "0" || cards["Longest streak"] != "0" || cards["Days written in December"] != "0" {
		t.Errorf("cards = %v, want no streaks or December days", cards)
	}
	if cards["Entries"] != "0" || cards["Words"] != "0" {
		t.Errorf("cards = %v, want future entries left out of Entries and Words", cards)
	}
	if !strings.Contains(doc.Text(), "Nothing in the last 30 days") {
		t.Error("future entry counted in the last 30 days")
	}
	if l, _ := htmlassert.Attr(doc.MustHave(".journal-heatmap"), "aria-label"); !strings.HasSuffix(l, "0 days written") {
		t.Errorf("aria-label = %q", l)
	}
	future := doc.QueryAll(".journal-heatmap i.future")
	if len(future) == 0 {
		t.Fatal("no future cells in the heatmap")
	}
	for _, c := range future {
		class, _ := htmlassert.Attr(c, "class")
		for _, l := range strings.Fields(class) {
			if l == "l1" || l == "l2" || l == "l3" {
				t.Errorf("future cell has class %q", class)
			}
		}
	}
	for _, r := range doc.QueryAll("#journal-mood-30 rect") {
		if w, _ := htmlassert.Attr(r, "width"); w != "0" {
			t.Errorf("30-day bar width = %q, want 0", w)
		}
	}
	if !strings.Contains(doc.Text(), "No moods yet") {
		t.Error("30-day moods should be empty")
	}
}
