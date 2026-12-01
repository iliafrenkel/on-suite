package journal_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/iliafrenkel/on-suite/internal/apps/journal"
	"github.com/iliafrenkel/on-suite/internal/htmlassert"
)

var journalListAll = journal.ListFilter{}

func mustHidden(t *testing.T, doc *htmlassert.Doc, sel string) {
	t.Helper()
	if _, ok := htmlassert.Attr(doc.MustHave(sel), "hidden"); !ok {
		t.Errorf("%s lacks the hidden attribute", sel)
	}
}

func parse(t *testing.T, rec *httptest.ResponseRecorder) *htmlassert.Doc {
	t.Helper()
	return htmlassert.Parse(t, rec.Body.String())
}

func TestNewFormDefaultsToNow(t *testing.T) {
	s := newServer(t)
	clock := time.Date(2026, 12, 1, 10, 12, 0, 0, time.UTC)
	s.Clock.Set(clock)
	doc := s.Get(t, s.Alice, "/journal/new")
	local := clock.In(time.Local)
	if v, _ := htmlassert.Attr(doc.MustHave(`input[name="date"]`), "value"); v != local.Format("2006-01-02") {
		t.Errorf("date = %q", v)
	}
	if v, _ := htmlassert.Attr(doc.MustHave(`input[name="time"]`), "value"); v != local.Format("15:04") {
		t.Errorf("time = %q", v)
	}
	doc.MustNotHave(`details[open]`)
	doc.MustHave(`details.journal-details`)
	if v, _ := htmlassert.Attr(doc.MustHave(`form.journal-compose`), "data-draft-key"); v != "journal:draft:new" {
		t.Errorf("draft key = %q", v)
	}
}

func TestNewFormIsPaper(t *testing.T) {
	s := newServer(t)
	write(t, s, s.Alice.User.ID, localAt(2026, 12, 1, 7, 42), "", "Live.", "reading")
	gone := write(t, s, s.Alice.User.ID, localAt(2026, 12, 1, 8, 42), "", "Gone.", "ghost")
	if err := s.Store.Trash(context.Background(), s.Alice.User.ID, gone.ID); err != nil {
		t.Fatal(err)
	}
	doc := s.Get(t, s.Alice, "/journal/new")
	if v, _ := htmlassert.Attr(doc.MustHave(`input[name="title"]`), "placeholder"); v != "Title, if you like" {
		t.Errorf("title placeholder = %q", v)
	}
	doc.MustNotHave(".journal-prompt")
	tags := doc.MustHave(`details.journal-details input[name="tags"]`)
	if v, _ := htmlassert.Attr(tags, "list"); v != "journal-tag-options" {
		t.Errorf("tags list = %q", v)
	}
	doc.MustHave(`details.journal-details input[name="date"]`)
	doc.MustHave(`details.journal-details input[name="time"]`)
	if got := len(doc.QueryAll(`datalist#journal-tag-options option`)); got != 1 {
		t.Errorf("tag options = %d, want 1 (live tags only)", got)
	}
	if got := htmlassert.Text(doc.MustHave(`details.journal-details summary`)); got != "Details ▸" {
		t.Errorf("summary = %q", got)
	}
	if got := htmlassert.Text(doc.MustHave(`.journal-draft`)); !strings.Contains(got, "Draft restored · Discard") {
		t.Errorf("draft notice = %q", got)
	}
	mustHidden(t, doc, `.journal-draft`)
	mustHidden(t, doc, `.journal-fbar`)
	mustHidden(t, doc, `button.journal-preview-btn`)
	mustHidden(t, doc, `#journal-preview`)
	for _, k := range []string{"bold", "italic", "heading", "quote", "list", "olist", "link"} {
		doc.MustHave(fmt.Sprintf(`.journal-fbar button[data-md="%s"]`, k))
	}
	doc.MustHave(`textarea.journal-body`)
	doc.MustHave(`a[href="/journal/"]`)
	doc.MustHave(`button.primary`)
	if got := htmlassert.Text(doc.MustHave(`button.primary`)); got != "Save entry" {
		t.Errorf("primary = %q", got)
	}
	btn := doc.MustHave(`button.journal-preview-btn`)
	for k, want := range map[string]string{"hx-post": "/journal/preview", "hx-target": "#journal-preview", "hx-include": "closest form"} {
		if v, _ := htmlassert.Attr(btn, k); v != want {
			t.Errorf("preview %s = %q, want %q", k, v, want)
		}
	}
}

func TestCreateFromComposer(t *testing.T) {
	s := newServer(t)
	rec := s.Post(t, s.Alice, "/journal/new", url.Values{
		"title": {"By the sea"}, "body": {"Crabs."}, "date": {"2026-11-28"}, "time": {"16:05"}, "tags": {"Sea, Crabs"},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("POST /journal/new = %d: %s", rec.Code, rec.Body.String())
	}
	list, _, err := s.Store.List(context.Background(), s.Alice.User.ID, journalListAll)
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %v, %v", list, err)
	}
	e := list[0]
	if loc := rec.Header().Get("Location"); loc != fmt.Sprintf("/journal/e/%d", e.ID) {
		t.Errorf("Location = %q", loc)
	}
	if e.Date != "2026-11-28" || e.Title != "By the sea" || len(e.Tags) != 2 {
		t.Errorf("entry = %+v", e)
	}
	if got := e.At.In(time.Local).Format("15:04"); got != "16:05" {
		t.Errorf("local time = %q", got)
	}
}

func TestComposerErrorsReRender(t *testing.T) {
	s := newServer(t)
	rec := s.Post(t, s.Alice, "/journal/new", url.Values{
		"title": {"Keep me"}, "body": {"   "}, "date": {"2026-11-28"}, "time": {"16:05"}, "tags": {"a"},
	})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("empty body = %d, want 422", rec.Code)
	}
	doc := parse(t, rec)
	if got := htmlassert.Text(doc.MustHave(".journal-field-error")); got != "Write something first." {
		t.Errorf("error = %q", got)
	}
	if v, _ := htmlassert.Attr(doc.MustHave(`input[name="title"]`), "value"); v != "Keep me" {
		t.Errorf("title kept = %q", v)
	}
	doc.MustNotHave(`details[open]`)

	rec = s.Post(t, s.Alice, "/journal/new", url.Values{
		"body": {"Hi"}, "date": {"nope"}, "time": {"16:05"},
	})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad date = %d, want 422", rec.Code)
	}
	doc = parse(t, rec)
	doc.MustHave(`details[open]`)
	if got := htmlassert.Text(doc.MustHave(".journal-field-error")); got != "Pick a valid date." {
		t.Errorf("error = %q", got)
	}
	if n, _, _ := s.Store.List(context.Background(), s.Alice.User.ID, journalListAll); len(n) != 0 {
		t.Error("an invalid entry was saved")
	}
}

func TestEditForm(t *testing.T) {
	s := newServer(t)
	e := write(t, s, s.Alice.User.ID, localAt(2026, 11, 28, 16, 5), "Old", "Body.", "sea")
	id := idStr(e.ID)
	doc := s.Get(t, s.Alice, "/journal/edit/"+id)
	if v, _ := htmlassert.Attr(doc.MustHave(`input[name="title"]`), "value"); v != "Old" {
		t.Errorf("title = %q", v)
	}
	if v, _ := htmlassert.Attr(doc.MustHave(`input[name="date"]`), "value"); v != "2026-11-28" {
		t.Errorf("date = %q", v)
	}
	if v, _ := htmlassert.Attr(doc.MustHave(`input[name="time"]`), "value"); v != "16:05" {
		t.Errorf("time = %q", v)
	}
	if v, _ := htmlassert.Attr(doc.MustHave(`input[name="tags"]`), "value"); v != "sea" {
		t.Errorf("tags = %q", v)
	}
	if got := htmlassert.Text(doc.MustHave(`textarea.journal-body`)); got != "Body." {
		t.Errorf("body = %q", got)
	}
	if v, _ := htmlassert.Attr(doc.MustHave(`form.journal-compose`), "data-draft-key"); v != "journal:draft:"+id {
		t.Errorf("draft key = %q", v)
	}
	doc.MustHave(`a[href="/journal/e/` + id + `"]`)

	s.Submit(t, s.Alice, "/journal/edit/"+id, url.Values{
		"title": {"New"}, "body": {"Changed."}, "date": {"2026-11-27"}, "time": {"09:30"}, "tags": {"sea, sun"},
	}, "/journal/e/"+id)
	got, err := s.Store.Entry(context.Background(), s.Alice.User.ID, e.ID)
	if err != nil || got.Title != "New" || got.Body != "Changed." || got.Date != "2026-11-27" || len(got.Tags) != 2 {
		t.Errorf("after edit = %+v, %v", got, err)
	}

	if rec := s.Do(t, s.Bob, httptest.NewRequest("GET", "/journal/edit/"+id, nil)); rec.Code != http.StatusNotFound {
		t.Errorf("Bob GET edit = %d, want 404", rec.Code)
	}
	if rec := s.Post(t, s.Bob, "/journal/edit/"+id, url.Values{"body": {"x"}, "date": {"2026-11-27"}, "time": {"09:30"}}); rec.Code != http.StatusNotFound {
		t.Errorf("Bob POST edit = %d, want 404", rec.Code)
	}
	if err := s.Store.Trash(context.Background(), s.Alice.User.ID, e.ID); err != nil {
		t.Fatal(err)
	}
	if rec := s.Do(t, s.Alice, httptest.NewRequest("GET", "/journal/edit/"+id, nil)); rec.Code != http.StatusNotFound {
		t.Errorf("trashed GET edit = %d, want 404", rec.Code)
	}
}

func TestPreview(t *testing.T) {
	s := newServer(t)
	rec := s.PostHX(t, s.Alice, "/journal/preview", url.Values{"body": {"**hi** <script>alert(1)</script>"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("preview = %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<strong>hi</strong>") || strings.Contains(body, "<script") {
		t.Errorf("preview body = %s", body)
	}
	parse(t, rec).MustHave(".journal-prose")

	rec = s.PostHX(t, s.Alice, "/journal/preview", url.Values{"body": {"  "}})
	if !strings.Contains(rec.Body.String(), "Nothing to preview yet.") {
		t.Errorf("empty preview = %s", rec.Body.String())
	}
}

func TestFullScreenWorksWithoutJS(t *testing.T) {
	s := newServer(t)
	doc := s.Get(t, s.Alice, "/journal/new")
	fs := doc.MustHave(`input#journal-fs`)
	if v, _ := htmlassert.Attr(fs, "type"); v != "checkbox" {
		t.Errorf("journal-fs type = %q", v)
	}
	if v, _ := htmlassert.Attr(fs, "class"); !strings.Contains(v, "visually-hidden") {
		t.Errorf("journal-fs class = %q", v)
	}
	labels := doc.QueryAll(`label[for="journal-fs"]`)
	if len(labels) != 2 {
		t.Fatalf("full screen labels = %d, want 2", len(labels))
	}
	var got []string
	for _, l := range labels {
		v, _ := htmlassert.Attr(l, "aria-label")
		got = append(got, v)
	}
	if got[0] != "Full screen" || got[1] != "Leave full screen" {
		t.Errorf("aria-labels = %v", got)
	}
}
