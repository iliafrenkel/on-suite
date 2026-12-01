package journal_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/iliafrenkel/on-suite/internal/apptest"
	"github.com/iliafrenkel/on-suite/internal/htmlassert"
)

func TestReadingView(t *testing.T) {
	s := newServer(t)
	at := localAt(2026, 12, 1, 7, 42)
	e := write(t, s, s.Alice.User.ID, at, "A quiet morning", "First *light* on the water.", "reading")
	id := itoaID(e.ID)

	doc := s.Get(t, s.Alice, "/journal/e/"+id)
	kicker := htmlassert.Text(doc.MustHave(".journal-kicker"))
	if !strings.Contains(kicker, "Tuesday 1 Dec 2026") || !strings.Contains(kicker, at.In(time.Local).Format("15:04")) {
		t.Errorf("kicker = %q", kicker)
	}
	if got := htmlassert.Text(doc.MustHave("h1")); got != "A quiet morning" {
		t.Errorf("h1 = %q", got)
	}
	if !strings.Contains(htmlassert.Text(doc.MustHave(".journal-prose")), "First light on the water.") {
		t.Error("prose lacks the body")
	}
	doc.MustHave(`.journal-foot a[href="/journal/?tag=reading"]`)
	if !strings.Contains(htmlassert.Text(doc.MustHave(".journal-foot")), "1 words") && !strings.Contains(htmlassert.Text(doc.MustHave(".journal-foot")), "1 word") {
		t.Errorf("footer lacks the word count: %q", htmlassert.Text(doc.MustHave(".journal-foot")))
	}
	edit := doc.MustHave(`a[href="/journal/edit/` + id + `"]`)
	if v, _ := htmlassert.Attr(edit, "aria-label"); v != "Edit" {
		t.Errorf("edit aria-label = %q", v)
	}
	doc.MustHave(`form[action="/journal/trash/` + id + `"]`)
	btn := doc.MustHave(`form[action="/journal/trash/` + id + `"] button`)
	if v, _ := htmlassert.Attr(btn, "aria-label"); v != "Move to trash" {
		t.Errorf("trash aria-label = %q", v)
	}

	u := write(t, s, s.Alice.User.ID, at.Add(time.Hour), "", "No title here.")
	s.Get(t, s.Alice, "/journal/e/"+itoaID(u.ID)).MustNotHave("h1")
}

func itoaID(id int64) string { return fmt.Sprint(id) }

func TestEntryActionsAreIconOnly(t *testing.T) {
	s := newServer(t)
	e := write(t, s, s.Alice.User.ID, localAt(2026, 12, 1, 7, 42), "T", "Body.")
	id := itoaID(e.ID)
	doc := s.Get(t, s.Alice, "/journal/e/"+id)
	for _, sel := range []string{`a[href="/journal/edit/` + id + `"]`, `form[action="/journal/trash/` + id + `"] button`} {
		n := doc.MustHave(sel)
		if got := htmlassert.Text(n); got != "" {
			t.Errorf("%s text = %q, want icon only", sel, got)
		}
		label, _ := htmlassert.Attr(n, "aria-label")
		title, _ := htmlassert.Attr(n, "title")
		if label == "" || title != label {
			t.Errorf("%s aria-label %q title %q", sel, label, title)
		}
	}
}

func TestReadingViewIs404(t *testing.T) {
	s := newServer(t)
	e := write(t, s, s.Alice.User.ID, localAt(2026, 12, 1, 7, 42), "", "Mine.")
	gone := write(t, s, s.Alice.User.ID, localAt(2026, 12, 1, 8, 42), "", "Gone.")
	if err := s.Store.Trash(t.Context(), s.Alice.User.ID, gone.ID); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		path string
		who  *apptest.Session
	}{
		"someone else's": {"/journal/e/" + itoaID(e.ID), nil},
		"trashed":        {"/journal/e/" + itoaID(gone.ID), s.Alice},
		"not a number":   {"/journal/e/abc", s.Alice},
		"zero":           {"/journal/e/0", s.Alice},
	} {
		who := c.who
		if who == nil {
			who = s.Bob
		}
		req := s.Do(t, who, httptest.NewRequest("GET", c.path, nil))
		if req.Code != http.StatusNotFound {
			t.Errorf("%s: GET %s = %d, want 404", name, c.path, req.Code)
		}
	}
}

func TestTrashFlow(t *testing.T) {
	s := newServer(t)
	s.Clock.Set(time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC))
	e := write(t, s, s.Alice.User.ID, localAt(2026, 12, 1, 7, 42), "Tram test", "Testing the tram.")
	id := itoaID(e.ID)

	s.Submit(t, s.Alice, "/journal/trash/"+id, url.Values{}, "/journal/?trashed="+id)
	if rec := s.Do(t, s.Alice, httptest.NewRequest("GET", "/journal/e/"+id, nil)); rec.Code != http.StatusNotFound {
		t.Fatalf("trashed entry reads %d, want 404", rec.Code)
	}
	doc := s.Get(t, s.Alice, "/journal/trash")
	if !strings.Contains(doc.Text(), "Deleted forever in 20 days") {
		t.Errorf("trash page lacks the countdown: %q", doc.Text())
	}
	if !strings.Contains(doc.Text(), "Entries in the trash are deleted forever after 20 days.") {
		t.Error("trash note missing")
	}
	doc.MustHave(`form[action="/journal/restore/` + id + `"]`)
	doc.MustHave(`form[action="/journal/delete/` + id + `"]`)

	s.Submit(t, s.Alice, "/journal/restore/"+id, url.Values{}, "/journal/e/"+id)
	s.Get(t, s.Alice, "/journal/e/"+id)
}

func TestTrashRoutesAreOwnerScoped(t *testing.T) {
	s := newServer(t)
	e := write(t, s, s.Alice.User.ID, localAt(2026, 12, 1, 7, 42), "", "Alice's.")
	id := itoaID(e.ID)
	for _, p := range []string{"/journal/trash/", "/journal/restore/", "/journal/delete/"} {
		if rec := s.Post(t, s.Bob, p+id, url.Values{}); rec.Code != http.StatusNotFound {
			t.Errorf("Bob POST %s = %d, want 404", p, rec.Code)
		}
	}
	s.Submit(t, s.Alice, "/journal/trash/"+id, url.Values{}, "/journal/?trashed="+id)
	s.Submit(t, s.Bob, "/journal/empty-trash", url.Values{}, "/journal/trash")
	if !strings.Contains(s.Get(t, s.Alice, "/journal/trash").Text(), "Alice's.") {
		t.Error("Bob's Empty trash touched Alice's trash")
	}
}

func TestDeleteForeverAndEmptyTrashConfirm(t *testing.T) {
	s := newServer(t)
	e := write(t, s, s.Alice.User.ID, localAt(2026, 12, 1, 7, 42), "", "Bye.")
	id := itoaID(e.ID)
	s.Submit(t, s.Alice, "/journal/trash/"+id, url.Values{}, "/journal/?trashed="+id)
	doc := s.Get(t, s.Alice, "/journal/trash")
	for sel, want := range map[string]string{
		`form[action="/journal/delete/` + id + `"]`: "Delete this entry forever? This can't be undone.",
		`form[action="/journal/empty-trash"]`:       "Delete everything in the trash forever? This can't be undone.",
	} {
		f := doc.MustHave(sel)
		if got, _ := htmlassert.Attr(f, "data-confirm"); got != want {
			t.Errorf("%s data-confirm = %q, want %q", sel, got, want)
		}
		if m, _ := htmlassert.Attr(f, "method"); !strings.EqualFold(m, "post") {
			t.Errorf("%s method = %q", sel, m)
		}
	}
	s.Submit(t, s.Alice, "/journal/delete/"+id, url.Values{}, "/journal/trash")
	if strings.Contains(s.Get(t, s.Alice, "/journal/trash").Text(), "Bye.") {
		t.Error("entry survived Delete forever")
	}
}
