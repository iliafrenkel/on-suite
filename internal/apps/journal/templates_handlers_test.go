package journal_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/iliafrenkel/on-suite/internal/apps/journal"
	"github.com/iliafrenkel/on-suite/internal/htmlassert"
)

func mkTemplate(t *testing.T, s *server, userID int64, name, body, tags string) journal.Template {
	t.Helper()
	f, err := journal.TemplateInput{Name: name, Body: body, Tags: tags}.Parse()
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := s.Store.CreateTemplate(t.Context(), userID, f)
	if err != nil {
		t.Fatal(err)
	}
	return tpl
}

func TestTemplatesPageLists(t *testing.T) {
	s := newServer(t)
	doc := s.Get(t, s.Alice, "/journal/templates")
	if got := htmlassert.Text(doc.MustHave("h1")); got != "Templates" {
		t.Errorf("h1 = %q", got)
	}
	doc.MustHave(`a[href="/journal/templates/new"]`)
	doc.MustHave(".journal-templates-builtin")
	for _, st := range journal.Starters() {
		doc.MustHave(`a[href="/journal/new?template=` + st.Key + `"]`)
		doc.MustHave(`a[href="/journal/templates/new?from=` + st.Key + `"]`)
	}
	if n := len(doc.QueryAll(".journal-templates-builtin .journal-trash-row")); n != 4 {
		t.Errorf("%d built-in rows, want 4", n)
	}
	if !strings.Contains(doc.Text(), "No templates of your own yet.") {
		t.Error("empty state missing")
	}

	mine := mkTemplate(t, s, s.Alice.User.ID, "Gratitude", "Thanks for\nmore", "grateful, calm")
	bob := mkTemplate(t, s, s.Bob.User.ID, "Bobs secret", "x", "")
	id := idStr(mine.ID)
	doc = s.Get(t, s.Alice, "/journal/templates")
	doc.MustHave(`a[href="/journal/new?template=` + id + `"]`)
	doc.MustHave(`a[href="/journal/templates/edit/` + id + `"]`)
	del := doc.MustHave(`form[action="/journal/templates/delete/` + id + `"]`)
	if v, _ := htmlassert.Attr(del, "data-confirm"); v != "Delete this template? Entries written with it stay as they are." {
		t.Errorf("data-confirm = %q", v)
	}
	doc.MustNotHave(`a[href="/journal/templates/edit/` + idStr(bob.ID) + `"]`)
	if strings.Contains(doc.Text(), "Bobs secret") || strings.Contains(doc.Text(), "No templates of your own yet.") {
		t.Error("page shows Bob's template or the empty state")
	}
	if !strings.Contains(doc.Text(), "grateful") {
		t.Error("tag pills missing")
	}
}

func TestTemplatesTab(t *testing.T) {
	s := newServer(t)
	current := func(path string) string {
		n := s.Get(t, s.Alice, path).MustHave(`.journal-subnav a[aria-current="page"]`)
		href, _ := htmlassert.Attr(n, "href")
		return href
	}
	for path, want := range map[string]string{
		"/journal/templates":     "/journal/templates",
		"/journal/templates/new": "/journal/templates",
		"/journal/":              "/journal/",
	} {
		if got := current(path); got != want {
			t.Errorf("%s: current tab = %q, want %q", path, got, want)
		}
	}
	if n := len(s.Get(t, s.Alice, "/journal/templates").QueryAll(`.journal-subnav a[aria-current="page"]`)); n != 1 {
		t.Errorf("%d current tabs, want 1", n)
	}
}

func TestCreateTemplate(t *testing.T) {
	s := newServer(t)
	s.Submit(t, s.Alice, "/journal/templates/new", url.Values{"name": {"Mine"}, "body": {"Hello"}, "tags": {"a, b"}}, "/journal/templates")
	list, _ := s.Store.ListTemplates(t.Context(), s.Alice.User.ID)
	if len(list) != 1 || list[0].Name != "Mine" || len(list[0].Tags) != 2 {
		t.Fatalf("templates = %+v", list)
	}
	if !strings.Contains(s.Get(t, s.Alice, "/journal/templates").Text(), "Mine") {
		t.Error("not listed")
	}

	rec := s.Post(t, s.Alice, "/journal/templates/new", url.Values{"name": {"  "}, "body": {"Typed text"}, "tags": {"x"}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("blank name = %d", rec.Code)
	}
	doc := parse(t, rec)
	if got := htmlassert.Text(doc.MustHave(".journal-field-error")); got != "Give the template a name." {
		t.Errorf("error = %q", got)
	}
	if got := htmlassert.Text(doc.MustHave(`textarea[name="body"]`)); got != "Typed text" {
		t.Errorf("text kept = %q", got)
	}
}

func TestTemplateFormFields(t *testing.T) {
	s := newServer(t)
	doc := s.Get(t, s.Alice, "/journal/templates/new")
	if got := htmlassert.Text(doc.MustHave("h1")); got != "New template" {
		t.Errorf("h1 = %q", got)
	}
	n := doc.MustHave(`input[name="name"]`)
	if v, _ := htmlassert.Attr(n, "maxlength"); v != "80" {
		t.Errorf("maxlength = %q", v)
	}
	if v, _ := htmlassert.Attr(n, "dir"); v != "auto" {
		t.Errorf("dir = %q", v)
	}
	doc.MustHave(`textarea[name="body"]`)
	doc.MustHave(`input[name="tags"]`)
	doc.MustHave(`datalist`)
	doc.MustHave(`a[href="/journal/templates"]`)
}

func TestCopyStarter(t *testing.T) {
	s := newServer(t)
	doc := s.Get(t, s.Alice, "/journal/templates/new?from=evening")
	st, _ := journal.StarterByKey("evening")
	if v, _ := htmlassert.Attr(doc.MustHave(`input[name="name"]`), "value"); v != "Evening Check-in (copy)" {
		t.Errorf("name = %q", v)
	}
	if got := doc.MustHave(`textarea[name="body"]`).FirstChild.Data; strings.TrimSpace(got) != strings.TrimSpace(st.Body) {
		t.Errorf("body = %q, want %q", got, st.Body)
	}

	mine := mkTemplate(t, s, s.Alice.User.ID, "Mine", "Body", "calm")
	doc = s.Get(t, s.Alice, "/journal/templates/new?from="+idStr(mine.ID))
	if v, _ := htmlassert.Attr(doc.MustHave(`input[name="name"]`), "value"); v != "Mine (copy)" {
		t.Errorf("name = %q", v)
	}
	if v, _ := htmlassert.Attr(doc.MustHave(`input[name="tags"]`), "value"); v != "calm" {
		t.Errorf("tags = %q", v)
	}

	bob := mkTemplate(t, s, s.Bob.User.ID, "Bobs", "x", "")
	for _, from := range []string{idStr(bob.ID), "nope", "0"} {
		if rec := s.Do(t, s.Alice, mustReq(t, "/journal/templates/new?from="+from)); rec.Code != http.StatusNotFound {
			t.Errorf("from=%s = %d, want 404", from, rec.Code)
		}
	}
}

func mustReq(t *testing.T, path string) *http.Request {
	t.Helper()
	return httptest.NewRequest(http.MethodGet, path, nil)
}

func TestEditAndDeleteTemplate(t *testing.T) {
	s := newServer(t)
	mine := mkTemplate(t, s, s.Alice.User.ID, "Mine", "Body", "")
	bob := mkTemplate(t, s, s.Bob.User.ID, "Bobs", "Bob body", "")
	id := idStr(mine.ID)

	doc := s.Get(t, s.Alice, "/journal/templates/edit/"+id)
	if got := htmlassert.Text(doc.MustHave("h1")); got != "Edit template" {
		t.Errorf("h1 = %q", got)
	}
	if v, _ := htmlassert.Attr(doc.MustHave(`input[name="name"]`), "value"); v != "Mine" {
		t.Errorf("name = %q", v)
	}
	s.Submit(t, s.Alice, "/journal/templates/edit/"+id, url.Values{"name": {"Renamed"}, "body": {"New body"}, "tags": {"z"}}, "/journal/templates")
	got, _ := s.Store.Template(t.Context(), s.Alice.User.ID, mine.ID)
	if got.Name != "Renamed" || got.Body != "New body" || len(got.Tags) != 1 {
		t.Errorf("after edit = %+v", got)
	}
	if rec := s.Post(t, s.Alice, "/journal/templates/edit/"+id, url.Values{"name": {""}, "body": {"b"}}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("blank name = %d", rec.Code)
	}

	for _, bad := range []string{idStr(bob.ID), "0", "abc"} {
		if rec := s.Do(t, s.Alice, mustReq(t, "/journal/templates/edit/"+bad)); rec.Code != http.StatusNotFound {
			t.Errorf("GET edit %s = %d", bad, rec.Code)
		}
		if rec := s.Post(t, s.Alice, "/journal/templates/edit/"+bad, url.Values{"name": {"X"}, "body": {"Y"}}); rec.Code != http.StatusNotFound {
			t.Errorf("POST edit %s = %d", bad, rec.Code)
		}
		if rec := s.Post(t, s.Alice, "/journal/templates/delete/"+bad, url.Values{}); rec.Code != http.StatusNotFound {
			t.Errorf("POST delete %s = %d", bad, rec.Code)
		}
	}
	if b, err := s.Store.Template(t.Context(), s.Bob.User.ID, bob.ID); err != nil || b.Name != "Bobs" || b.Body != "Bob body" {
		t.Errorf("Bob's template changed: %+v, %v", b, err)
	}

	s.Submit(t, s.Alice, "/journal/templates/delete/"+id, url.Values{}, "/journal/templates")
	if _, err := s.Store.Template(t.Context(), s.Alice.User.ID, mine.ID); err == nil {
		t.Error("template not deleted")
	}
}
