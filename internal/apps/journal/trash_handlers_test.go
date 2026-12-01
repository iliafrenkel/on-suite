package journal_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/iliafrenkel/on-suite/internal/apps/journal"
	"github.com/iliafrenkel/on-suite/internal/apptest"
	"github.com/iliafrenkel/on-suite/internal/htmlassert"
)

func TestReadingView(t *testing.T) {
	s := newServer(t)
	at := localAt(2026, 12, 1, 7, 42)
	e := write(t, s, s.Alice.User.ID, at, "A quiet morning", "First *light* on the water.", "reading")
	id := idStr(e.ID)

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
	if foot := htmlassert.Text(doc.MustHave(".journal-foot")); !strings.Contains(foot, "· 1 word") || strings.Contains(foot, "1 words") {
		t.Errorf("footer = %q, want \"1 word\"", foot)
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

	many, err := s.Store.Create(t.Context(), s.Alice.User.ID, journal.EntryFields{
		Body: "Lots of words.", At: at.UTC(), Date: at.Format("2006-01-02"), Words: 214,
	})
	if err != nil {
		t.Fatal(err)
	}
	if foot := htmlassert.Text(s.Get(t, s.Alice, "/journal/e/"+idStr(many.ID)).MustHave(".journal-foot")); !strings.Contains(foot, "· 214 words") {
		t.Errorf("footer = %q, want 214 words", foot)
	}

	u := write(t, s, s.Alice.User.ID, at.Add(time.Hour), "", "No title here.")
	s.Get(t, s.Alice, "/journal/e/"+idStr(u.ID)).MustNotHave("h1")
}

func idStr(id int64) string { return fmt.Sprint(id) }

func TestEntryActionsAreIconOnly(t *testing.T) {
	s := newServer(t)
	e := write(t, s, s.Alice.User.ID, localAt(2026, 12, 1, 7, 42), "T", "Body.")
	id := idStr(e.ID)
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
		"someone else's": {"/journal/e/" + idStr(e.ID), nil},
		"trashed":        {"/journal/e/" + idStr(gone.ID), s.Alice},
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
	id := idStr(e.ID)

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
	id := idStr(e.ID)
	if rec := s.Post(t, s.Bob, "/journal/trash/"+id, url.Values{}); rec.Code != http.StatusNotFound {
		t.Errorf("Bob POST /journal/trash/ = %d, want 404", rec.Code)
	}
	s.Submit(t, s.Alice, "/journal/trash/"+id, url.Values{}, "/journal/?trashed="+id)
	for _, p := range []string{"/journal/restore/", "/journal/delete/"} {
		if rec := s.Post(t, s.Bob, p+id, url.Values{}); rec.Code != http.StatusNotFound {
			t.Errorf("Bob POST %s = %d, want 404", p, rec.Code)
		}
	}
	if !strings.Contains(s.Get(t, s.Alice, "/journal/trash").Text(), "Alice's.") {
		t.Error("Bob's restore or delete touched Alice's trashed entry")
	}
	s.Submit(t, s.Bob, "/journal/empty-trash", url.Values{}, "/journal/trash")
	if !strings.Contains(s.Get(t, s.Alice, "/journal/trash").Text(), "Alice's.") {
		t.Error("Bob's Empty trash touched Alice's trash")
	}
}

func TestDeleteForeverAndEmptyTrashConfirm(t *testing.T) {
	s := newServer(t)
	e := write(t, s, s.Alice.User.ID, localAt(2026, 12, 1, 7, 42), "", "Bye.")
	id := idStr(e.ID)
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

func TestPostFormsCarryTheCSRFToken(t *testing.T) {
	s := newServer(t)
	live := write(t, s, s.Alice.User.ID, localAt(2026, 12, 1, 7, 42), "", "Live.")
	gone := write(t, s, s.Alice.User.ID, localAt(2026, 12, 1, 8, 42), "", "Gone.")
	if err := s.Store.Trash(t.Context(), s.Alice.User.ID, gone.ID); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/journal/", "/journal/?trashed=" + idStr(gone.ID), "/journal/e/" + idStr(live.ID), "/journal/trash", "/journal/new", "/journal/edit/" + idStr(live.ID)} {
		doc := s.Get(t, s.Alice, p)
		forms := doc.QueryAll(`form[method="post"]`)
		if len(forms) == 0 {
			t.Errorf("%s: no post forms found", p)
		}
		inputs := doc.QueryAll(`input[name="csrf_token"]`)
		if len(inputs) < len(forms) {
			t.Errorf("%s: %d forms but %d csrf inputs", p, len(forms), len(inputs))
		}
		for _, in := range inputs {
			if v, _ := htmlassert.Attr(in, "value"); v == "" {
				t.Errorf("%s: a csrf_token input is empty", p)
			}
		}
	}
}

// A refused composer re-renders with its form, and the form still needs a token.
func TestComposerReRenderCarriesTheCSRFToken(t *testing.T) {
	s := newServer(t)
	e := write(t, s, s.Alice.User.ID, localAt(2026, 12, 1, 7, 42), "", "Live.")
	for _, p := range []string{"/journal/new", "/journal/edit/" + idStr(e.ID)} {
		rec := s.Post(t, s.Alice, p, url.Values{"body": {" "}, "date": {"2026-12-01"}, "time": {"07:42"}})
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%s = %d, want 422", p, rec.Code)
		}
		doc := htmlassert.Parse(t, rec.Body.String())
		for _, in := range doc.QueryAll(`input[name="csrf_token"]`) {
			if v, _ := htmlassert.Attr(in, "value"); v == "" {
				t.Errorf("%s: a csrf_token input is empty", p)
			}
		}
		if len(doc.QueryAll(`form.journal-compose input[name="csrf_token"]`)) != 1 {
			t.Errorf("%s: the composer form lacks its csrf input", p)
		}
	}
}

// The token rendered in the page, not the harness's own, must be accepted.
func TestRenderedTrashFormTokenWorks(t *testing.T) {
	s := newServer(t)
	e := write(t, s, s.Alice.User.ID, localAt(2026, 12, 1, 7, 42), "", "Live.")
	id := idStr(e.ID)
	doc := s.Get(t, s.Alice, "/journal/e/"+id)
	tok, _ := htmlassert.Attr(doc.MustHave(`form[action="/journal/trash/`+id+`"] input[name="csrf_token"]`), "value")
	if tok == "" {
		t.Fatal("empty token")
	}
	req := httptest.NewRequest("POST", "/journal/trash/"+id, strings.NewReader(url.Values{"csrf_token": {tok}}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if rec := s.Do(t, s.Alice, req); rec.Code != http.StatusSeeOther {
		t.Errorf("POST with the rendered token = %d, want 303", rec.Code)
	}
}

func readWithPhotos(t *testing.T, s *server, place string, captions ...string) (journal.Entry, []int64) {
	t.Helper()
	var in []journal.PhotoInput
	var ids []int64
	for _, c := range captions {
		id := stage(t, s.Store, s.Alice.User.ID)
		ids = append(ids, id)
		in = append(in, journal.PhotoInput{ID: id, Caption: c})
	}
	at := localAt(2026, 12, 1, 21, 12)
	e, err := s.Store.Create(t.Context(), s.Alice.User.ID, journal.EntryFields{
		Body: "Out.", At: at.UTC(), Date: at.Format("2006-01-02"), Words: 1, Place: place, Photos: in,
	})
	if err != nil {
		t.Fatal(err)
	}
	return e, ids
}

func TestReadingViewOnePhoto(t *testing.T) {
	s := newServer(t)
	e, ids := readWithPhotos(t, s, "", "Low tide")
	doc := s.Get(t, s.Alice, "/journal/e/"+idStr(e.ID))
	url := "/journal/photo/" + idStr(ids[0])
	img := doc.MustHave(`figure.journal-hero img`)
	if v, _ := htmlassert.Attr(img, "src"); v != url {
		t.Errorf("img src = %q, want %q", v, url)
	}
	for _, a := range []string{"width", "height"} {
		if v, _ := htmlassert.Attr(img, a); v == "" {
			t.Errorf("img lacks %s", a)
		}
	}
	if v, ok := htmlassert.Attr(img, "alt"); !ok || v != "" {
		t.Errorf("captioned hero alt = %q, want empty (the figcaption says it)", v)
	}
	if got := htmlassert.Text(doc.MustHave(`figure.journal-hero figcaption`)); got != "Low tide" {
		t.Errorf("caption = %q", got)
	}
	link := doc.MustHave(`figure.journal-hero a[data-lightbox]`)
	if v, _ := htmlassert.Attr(link, "href"); v != url {
		t.Errorf("link href = %q", v)
	}
	doc.MustNotHave(".journal-photo-grid")
}

func TestReadingViewPhotoGrid(t *testing.T) {
	s := newServer(t)
	e, ids := readWithPhotos(t, s, "", "First", "", "Third")
	doc := s.Get(t, s.Alice, "/journal/e/"+idStr(e.ID))
	doc.MustNotHave("figure.journal-hero")
	links := doc.QueryAll(".journal-photo-grid a[data-lightbox]")
	if len(links) != 3 {
		t.Fatalf("links = %d, want 3", len(links))
	}
	alts := []string{"First", "Photo", "Third"}
	for i, l := range links {
		if v, _ := htmlassert.Attr(l, "href"); v != "/journal/photo/"+idStr(ids[i]) {
			t.Errorf("link %d href = %q", i, v)
		}
		img := l.FirstChild
		for img != nil && img.Data != "img" {
			img = img.NextSibling
		}
		if img == nil {
			t.Fatalf("link %d has no img", i)
		}
		if v, _ := htmlassert.Attr(img, "src"); v != "/journal/thumb/"+idStr(ids[i]) {
			t.Errorf("img %d src = %q", i, v)
		}
		if v, _ := htmlassert.Attr(img, "alt"); v != alts[i] {
			t.Errorf("img %d alt = %q, want %q", i, v, alts[i])
		}
	}
}

func TestReadingViewPlace(t *testing.T) {
	s := newServer(t)
	e, _ := readWithPhotos(t, s, "Home")
	doc := s.Get(t, s.Alice, "/journal/e/"+idStr(e.ID))
	if k := htmlassert.Text(doc.MustHave(".journal-kicker")); !strings.Contains(k, "Home") {
		t.Errorf("kicker = %q", k)
	}
	plain := write(t, s, s.Alice.User.ID, localAt(2026, 12, 2, 8, 0), "", "No place.")
	doc = s.Get(t, s.Alice, "/journal/e/"+idStr(plain.ID))
	if n := len(doc.QueryAll(".journal-kicker span")); n != 2 {
		t.Errorf("kicker spans = %d, want 2", n)
	}
}

func TestLightboxOutsideStack(t *testing.T) {
	s := newServer(t)
	e, _ := readWithPhotos(t, s, "", "x")
	doc := s.Get(t, s.Alice, "/journal/e/"+idStr(e.ID))
	doc.MustHave("dialog.journal-lightbox")
	doc.MustNotHave(".stack dialog")
	doc.MustHave("dialog.journal-lightbox img")
	doc.MustHave("dialog.journal-lightbox button")
}

func TestTimelinePhotoCard(t *testing.T) {
	s := newServer(t)
	e, ids := readWithPhotos(t, s, "Home", "")
	doc := s.Get(t, s.Alice, "/journal/")
	if got := htmlassert.Text(doc.MustHave("a.journal-read")); !strings.Contains(got, "Read entry →") {
		t.Errorf("read link = %q", got)
	}
	img := doc.MustHave(`.journal-card img`)
	if v, _ := htmlassert.Attr(img, "src"); v != "/journal/thumb/"+idStr(ids[0]) {
		t.Errorf("thumb src = %q", v)
	}
	if m := htmlassert.Text(doc.MustHave(".journal-meta")); !strings.Contains(m, "21:12 · Home") {
		t.Errorf("meta = %q (entry %d)", m, e.ID)
	}
}
