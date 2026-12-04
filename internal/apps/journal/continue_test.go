package journal_test

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/iliafrenkel/on-suite/internal/apps/journal"
	"github.com/iliafrenkel/on-suite/internal/htmlassert"
)

// Full editor carries what's in the quick capture box into the composer
// (#694): the text as the body and the mood, with nothing saved yet.
func TestFullEditorCarriesTheQuickBox(t *testing.T) {
	s := newServer(t)
	rec := s.Post(t, s.Alice, "/journal/continue", url.Values{"body": {"This is getting long."}, "mood": {"good"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	doc := htmlassert.Parse(t, rec.Body.String())
	form := doc.MustHave("form.journal-compose")
	if v, _ := htmlassert.Attr(form, "action"); v != "/journal/new" {
		t.Errorf("form action = %q, want /journal/new", v)
	}
	// A leftover draft must not be restored over the carried words.
	if v, _ := htmlassert.Attr(form, "data-prefilled"); v != "quick" {
		t.Errorf("data-prefilled = %q, want quick", v)
	}
	doc.MustHave(".journal-draft-offer")
	if got := htmlassert.Text(doc.MustHave("textarea#journal-body")); got != "This is getting long." {
		t.Errorf("body = %q", got)
	}
	if _, ok := htmlassert.Attr(doc.MustHave(`form.journal-compose #journal-mood-good`), "checked"); !ok {
		t.Error("mood good is not checked")
	}
	list, _, err := s.Store.List(context.Background(), s.Alice.User.ID, journal.ListFilter{})
	if err != nil || len(list) != 0 {
		t.Errorf("entries = %v, %v, want none saved yet", list, err)
	}
}

// An empty box goes straight to the empty composer, as before.
func TestFullEditorEmptyBox(t *testing.T) {
	s := newServer(t)
	s.Submit(t, s.Alice, "/journal/continue", url.Values{"body": {"  "}}, "/journal/new")
	rec := postMultipart(t, s, s.Alice, "/journal/continue", url.Values{"body": {""}}, nil, false)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/journal/new" {
		t.Errorf("multipart empty = %d -> %q", rec.Code, rec.Header().Get("Location"))
	}
}

// A chosen photo is staged and shows as a tile, ready to attach on save.
func TestFullEditorCarriesThePhoto(t *testing.T) {
	s, handle := newPhotoServer(t)
	rec := postMultipart(t, s, s.Alice, "/journal/continue", url.Values{"body": {"Pillow fort."}}, quadrantJPEG(t, 64, 48), false)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	if photoRows(t, handle) != 1 {
		t.Fatalf("photo rows = %d, want 1", photoRows(t, handle))
	}
	var id int64
	if err := handle.QueryRow(`SELECT id FROM journal_photos WHERE entry_id IS NULL`).Scan(&id); err != nil {
		t.Fatalf("staged photo: %v", err)
	}
	doc := htmlassert.Parse(t, rec.Body.String())
	in := doc.MustHave(`form.journal-compose .journal-photo input[name="photo"]`)
	if v, _ := htmlassert.Attr(in, "value"); v != strconv.FormatInt(id, 10) {
		t.Errorf("tile photo = %q, want %d", v, id)
	}
	if got := htmlassert.Text(doc.MustHave("textarea#journal-body")); got != "Pillow fort." {
		t.Errorf("body = %q", got)
	}

	// Saving the composer attaches it.
	if rec := s.Post(t, s.Alice, "/journal/new", composeForm("Pillow fort.", []string{strconv.FormatInt(id, 10)}, nil)); rec.Code != http.StatusSeeOther {
		t.Fatalf("save = %d: %s", rec.Code, rec.Body.String())
	}
	var attached int
	if err := handle.QueryRow(`SELECT count(*) FROM journal_photos WHERE entry_id IS NOT NULL`).Scan(&attached); err != nil || attached != 1 {
		t.Errorf("attached = %d, %v", attached, err)
	}
}

// A photo that can't be used keeps the words and says why.
func TestFullEditorBadPhotoKeepsTheText(t *testing.T) {
	s, handle := newPhotoServer(t)
	rec := postMultipart(t, s, s.Alice, "/journal/continue", url.Values{"body": {"Keep this text."}}, []byte("not an image"), false)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	doc := htmlassert.Parse(t, rec.Body.String())
	if got := htmlassert.Text(doc.MustHave("textarea#journal-body")); got != "Keep this text." {
		t.Errorf("body = %q", got)
	}
	if got := htmlassert.Text(doc.MustHave(".journal-field-error")); !strings.Contains(got, "isn't a JPEG") {
		t.Errorf("error = %q", got)
	}
	if photoRows(t, handle) != 0 {
		t.Errorf("photo rows = %d, want 0", photoRows(t, handle))
	}
}
