package journal_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/iliafrenkel/on-suite/internal/htmlassert"
)

func TestOnThisDayStrip(t *testing.T) {
	s := newServer(t)
	s.Clock.Set(localAt(2026, 12, 1, 12, 0))
	alice, bob := s.Alice.User.ID, s.Bob.User.ID

	doc := s.Get(t, s.Alice, "/journal/")
	if len(doc.QueryAll("#journal-otd")) != 0 {
		t.Fatal("strip shown with no earlier entries")
	}

	titled := write(t, s, alice, localAt(2025, 12, 1, 9, 0), "First swim", "The water was cold.")
	doc = s.Get(t, s.Alice, "/journal/")
	strip := doc.MustHave("#journal-otd")
	if v, _ := htmlassert.Attr(strip, "data-otd-day"); v != "2026-12-01" {
		t.Errorf("data-otd-day = %q", v)
	}
	if got := htmlassert.Text(doc.MustHave("#journal-otd .journal-otd-kicker")); got != "On this day · 1 Dec 2025" {
		t.Errorf("kicker = %q", got)
	}
	link := doc.MustHave("#journal-otd a.journal-otd-text")
	if h, _ := htmlassert.Attr(link, "href"); h != "/journal/e/"+idStr(titled.ID) {
		t.Errorf("href = %q", h)
	}
	if got := htmlassert.Text(link); got != "First swim" {
		t.Errorf("text = %q", got)
	}
	btn := doc.MustHave("#journal-otd button")
	if v, _ := htmlassert.Attr(btn, "aria-label"); v != "Hide On This Day" {
		t.Errorf("aria-label = %q", v)
	}
	if v, _ := htmlassert.Attr(btn, "title"); v != "Hide On This Day" {
		t.Errorf("title = %q", v)
	}
	if _, ok := htmlassert.Attr(btn, "hidden"); !ok {
		t.Error("dismiss button not hidden until script")
	}
	if len(doc.QueryAll("#journal-stream #journal-otd")) != 0 {
		t.Error("strip is inside the stream")
	}

	// A more recent year with no title shows its excerpt.
	write(t, s, alice, localAt(2025, 12, 1, 18, 0), "", "A quiet day at home.")
	doc = s.Get(t, s.Alice, "/journal/")
	if got := htmlassert.Text(doc.MustHave("#journal-otd a.journal-otd-text")); got != "A quiet day at home." {
		t.Errorf("untitled text = %q", got)
	}

	for _, p := range []string{"/journal/?q=x", "/journal/?mood=good", "/journal/?tag=x", "/journal/?date=2026-11-11"} {
		if n := len(s.Get(t, s.Alice, p).QueryAll("#journal-otd")); n != 0 {
			t.Errorf("%s: strip shown", p)
		}
	}

	if n := len(s.Get(t, s.Bob, "/journal/").QueryAll("#journal-otd")); n != 0 {
		t.Error("Bob sees Alice's entry")
	}
	write(t, s, bob, localAt(2025, 12, 1, 9, 0), "Bob's swim", "x")
	if got := htmlassert.Text(s.Get(t, s.Bob, "/journal/").MustHave("#journal-otd a.journal-otd-text")); got != "Bob's swim" {
		t.Errorf("Bob's strip = %q", got)
	}
}

// The strip belongs to the top of the timeline, not to an Older entries
// page (#670).
func TestOnThisDayNotOnOlderPages(t *testing.T) {
	s := newServer(t)
	s.Clock.Set(localAt(2026, 12, 1, 12, 0))
	alice := s.Alice.User.ID
	write(t, s, alice, localAt(2025, 12, 1, 9, 0), "First swim", "The water was cold.")
	base := localAt(2026, 10, 1, 9, 0)
	for i := 0; i < 35; i++ {
		write(t, s, alice, base.Add(time.Duration(i)*24*time.Hour), "", fmt.Sprintf("entry %d", i))
	}
	doc := s.Get(t, s.Alice, "/journal/")
	doc.MustHave("#journal-otd")
	href, _ := htmlassert.Attr(doc.MustHave("a.journal-older"), "href")
	if !strings.Contains(href, "before=") {
		t.Fatalf("older link = %q, lacks before=", href)
	}
	if n := len(s.Get(t, s.Alice, href).QueryAll("#journal-otd")); n != 0 {
		t.Error("strip shown on an Older entries page")
	}
}

// Hiding the strip sets a session cookie naming the day; while it names
// today the server leaves the strip out, so it can't flash before the
// script runs (#669). A cookie from another day doesn't hide it.
func TestOnThisDayHiddenByCookie(t *testing.T) {
	s := newServer(t)
	s.Clock.Set(localAt(2026, 12, 1, 12, 0))
	write(t, s, s.Alice.User.ID, localAt(2025, 12, 1, 9, 0), "First swim", "The water was cold.")
	get := func(day string) *htmlassert.Doc {
		req := httptest.NewRequest("GET", "/journal/", nil)
		req.AddCookie(&http.Cookie{Name: "journal_otd_hidden", Value: day})
		return parse(t, s.Do(t, s.Alice, req))
	}
	if n := len(get("2026-12-01").QueryAll("#journal-otd")); n != 0 {
		t.Error("strip shown although hidden today")
	}
	get("2026-11-30").MustHave("#journal-otd")

	body := s.Do(t, s.Alice, httptest.NewRequest("GET", "/journal/journal.js", nil)).Body.String()
	if !strings.Contains(body, `"journal_otd_hidden"`) {
		t.Error("journal.js doesn't set the journal_otd_hidden cookie")
	}
}

// A plain (no-JS) refused quick capture re-renders the timeline with the
// strip, like the timeline itself (#669).
func TestOnThisDayAfterRefusedQuickCapture(t *testing.T) {
	s := newServer(t)
	s.Clock.Set(localAt(2026, 12, 1, 12, 0))
	write(t, s, s.Alice.User.ID, localAt(2025, 12, 1, 9, 0), "First swim", "The water was cold.")
	rec := s.Post(t, s.Alice, "/journal/quick", url.Values{"body": {"   "}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", rec.Code)
	}
	parse(t, rec).MustHave("#journal-otd")
}

func TestTimelineDateFilter(t *testing.T) {
	s := newServer(t)
	s.Clock.Set(localAt(2026, 12, 1, 12, 0))
	alice := s.Alice.User.ID
	write(t, s, alice, localAt(2026, 11, 11, 9, 0), "", "On the eleventh.")
	writeMood(t, s, localAt(2026, 11, 11, 10, 0), "Good eleventh.", "good", "x")
	write(t, s, alice, localAt(2026, 11, 12, 9, 0), "", "On the twelfth.")

	doc := s.Get(t, s.Alice, "/journal/?date=2026-11-11")
	if got := cards(doc); got != 2 {
		t.Errorf("cards = %d, want 2", got)
	}
	if got := strings.Join(strings.Fields(htmlassert.Text(doc.MustHave(".journal-date-filter"))), " "); got != "Day: 11 Nov 2026" {
		t.Errorf("chip = %q", got)
	}
	clear := doc.MustHave(".journal-date-filter a")
	if h, _ := htmlassert.Attr(clear, "href"); h != "/journal/" {
		t.Errorf("clear href = %q", h)
	}
	if v, _ := htmlassert.Attr(clear, "aria-label"); v != "Clear day filter" {
		t.Errorf("aria-label = %q", v)
	}
	if v, _ := htmlassert.Attr(doc.MustHave(`input[name="date"]`), "value"); v != "2026-11-11" {
		t.Errorf("hidden date = %q", v)
	}

	doc = s.Get(t, s.Alice, "/journal/?date=2026-11-11&mood=good")
	if got := cards(doc); got != 1 {
		t.Errorf("cards with mood = %d, want 1", got)
	}
	if h, _ := htmlassert.Attr(doc.MustHave(".journal-date-filter a"), "href"); h != "/journal/?mood=good" {
		t.Errorf("date clear = %q", h)
	}
	if h, _ := htmlassert.Attr(doc.MustHave(".journal-mood-filter a"), "href"); h != "/journal/?date=2026-11-11" {
		t.Errorf("mood clear = %q", h)
	}

	doc = s.Get(t, s.Alice, "/journal/?date=nope")
	if got := cards(doc); got != 3 {
		t.Errorf("bad date: cards = %d, want 3", got)
	}
	if len(doc.QueryAll(".journal-date-filter")) != 0 {
		t.Error("chip shown for a bad date")
	}
}
