package journal_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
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

func idStrs(n ...int64) []string {
	out := make([]string, len(n))
	for i, v := range n {
		out[i] = strconv.FormatInt(v, 10)
	}
	return out
}

func TestComposerHasPlaceAndPhotos(t *testing.T) {
	s := newServer(t)
	doc := s.Get(t, s.Alice, "/journal/new")
	for _, sel := range []string{
		`input#journal-place`, `input[name="lat"]`, `input[name="lng"]`, `button[data-geo]`,
		`#journal-photo-input`, `label.journal-photo-btn`, `.journal-exif`,
	} {
		doc.MustHave(sel)
	}
	if v, _ := htmlassert.Attr(doc.MustHave(`input#journal-place`), "name"); v != "place" {
		t.Errorf("place input name = %q", v)
	}
	if _, ok := htmlassert.Attr(doc.MustHave(`#journal-photo-input`), "name"); ok {
		t.Error("the file input has a name, so it would be posted with the form")
	}
}

func composeForm(body string, photos []string, extra url.Values) url.Values {
	f := url.Values{"body": {body}, "date": {"2026-12-01"}, "time": {"09:30"}, "photo": photos}
	for k, v := range extra {
		f[k] = v
	}
	return f
}

func TestCreateWithPhotosAndPlace(t *testing.T) {
	s := newServer(t)
	alice := s.Alice.User.ID
	a, b := stage(t, s.Store, alice), stage(t, s.Store, alice)
	rec := s.Post(t, s.Alice, "/journal/new", composeForm("Out.", idStrs(b, a), url.Values{
		fmt.Sprintf("caption-%d", a): {"Low tide"}, "place": {"Home"}, "lat": {"-37.8"}, "lng": {"144.9"},
	}))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	list, _, err := s.Store.List(context.Background(), alice, journalListAll)
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %v, %v", list, err)
	}
	e, err := s.Store.Entry(context.Background(), alice, list[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := photoIDs(e.Photos); !equalIDs(got, []int64{b, a}) {
		t.Fatalf("photos = %v, want [%d %d]", got, b, a)
	}
	if e.Photos[1].Caption != "Low tide" || e.Photos[0].Caption != "" {
		t.Errorf("captions = %q, %q", e.Photos[0].Caption, e.Photos[1].Caption)
	}
	if e.Place != "Home" || e.Lat == nil || e.Lng == nil || *e.Lat != -37.8 || *e.Lng != 144.9 {
		t.Errorf("place = %q %v %v", e.Place, e.Lat, e.Lng)
	}
}

func TestRefusedSaveKeepsPhotos(t *testing.T) {
	s := newServer(t)
	alice := s.Alice.User.ID
	a, b := stage(t, s.Store, alice), stage(t, s.Store, alice)
	rec := s.Post(t, s.Alice, "/journal/new", composeForm("", idStrs(b, a), url.Values{
		fmt.Sprintf("caption-%d", a): {"Low tide"},
	}))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d", rec.Code)
	}
	doc := parse(t, rec)
	tiles := doc.QueryAll(".journal-photo")
	if len(tiles) != 2 {
		t.Fatalf("tiles = %d, want 2", len(tiles))
	}
	if v, _ := htmlassert.Attr(tiles[0], "data-photo"); v != fmt.Sprint(b) {
		t.Errorf("first tile = %q, want %d", v, b)
	}
	cap := doc.MustHave(fmt.Sprintf(`input[name="caption-%d"]`, a))
	if v, _ := htmlassert.Attr(cap, "value"); v != "Low tide" {
		t.Errorf("caption = %q", v)
	}
	doc.MustNotHave(`details[open]`)
	if !strings.Contains(doc.Text(), "Write something first.") {
		t.Error("body error missing")
	}
}

func TestEditRemovesPhotoOnSave(t *testing.T) {
	s := newServer(t)
	alice := s.Alice.User.ID
	a, b := stage(t, s.Store, alice), stage(t, s.Store, alice)
	e := createWithPhotos(t, s.Store, alice, journal.PhotoInput{ID: a}, journal.PhotoInput{ID: b})
	doc := s.Get(t, s.Alice, fmt.Sprintf("/journal/edit/%d", e.ID))
	if got := len(doc.QueryAll(".journal-photo")); got != 2 {
		t.Fatalf("tiles = %d, want 2", got)
	}
	rec := s.Post(t, s.Alice, fmt.Sprintf("/journal/edit/%d", e.ID), composeForm("Still here.", idStrs(a), nil))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d", rec.Code)
	}
	got, err := s.Store.Entry(context.Background(), alice, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !equalIDs(photoIDs(got.Photos), []int64{a}) {
		t.Errorf("photos = %v, want [%d]", photoIDs(got.Photos), a)
	}
}

func TestEditSaveKeepsPhotos(t *testing.T) {
	s := newServer(t)
	alice := s.Alice.User.ID
	a, b := stage(t, s.Store, alice), stage(t, s.Store, alice)
	e := createWithPhotos(t, s.Store, alice, journal.PhotoInput{ID: a, Caption: "One"}, journal.PhotoInput{ID: b, Caption: "Two"})
	path := fmt.Sprintf("/journal/edit/%d", e.ID)
	doc := s.Get(t, s.Alice, path)
	form := url.Values{}
	fields := append(doc.QueryAll(`form.journal-compose input`), doc.QueryAll(`form.journal-compose textarea`)...)
	for _, in := range fields {
		name, _ := htmlassert.Attr(in, "name")
		if name == "" || strings.Contains(name, "csrf") {
			continue
		}
		v, _ := htmlassert.Attr(in, "value")
		if in.Data == "textarea" {
			v = "A changed body."
		}
		form.Add(name, v)
	}
	if len(form["photo"]) != 2 {
		t.Fatalf("photo inputs = %v", form["photo"])
	}
	rec := s.Post(t, s.Alice, path, form)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	got, err := s.Store.Entry(context.Background(), alice, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !equalIDs(photoIDs(got.Photos), []int64{a, b}) || got.Photos[0].Caption != "One" || got.Photos[1].Caption != "Two" {
		t.Errorf("photos = %+v", got.Photos)
	}
	if got.Body != "A changed body." {
		t.Errorf("body = %q", got.Body)
	}
}

func TestSaveIgnoresForeignPhoto(t *testing.T) {
	s := newServer(t)
	bobs := stage(t, s.Store, s.Bob.User.ID)
	rec := s.Post(t, s.Alice, "/journal/new", composeForm("Mine.", idStrs(bobs), nil))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d", rec.Code)
	}
	list, _, _ := s.Store.List(context.Background(), s.Alice.User.ID, journalListAll)
	e, err := s.Store.Entry(context.Background(), s.Alice.User.ID, list[0].ID)
	if err != nil || len(e.Photos) != 0 {
		t.Fatalf("entry photos = %v, %v", e.Photos, err)
	}
	if got, err := s.Store.Attachable(context.Background(), s.Bob.User.ID, 0, []int64{bobs}); err != nil || len(got) != 1 {
		t.Errorf("Bob's photo no longer staged: %v, %v", got, err)
	}
}

func TestSaveAfterStagedPurge(t *testing.T) {
	s := newServer(t)
	alice := s.Alice.User.ID
	t0 := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	s.Clock.Set(t0)
	id := stage(t, s.Store, alice)
	s.Clock.Set(t0.Add(48 * time.Hour))
	if _, err := s.Store.PurgeStagedPhotos(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec := s.Post(t, s.Alice, "/journal/new", composeForm("Late.", idStrs(id), nil))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d", rec.Code)
	}
	list, _, _ := s.Store.List(context.Background(), alice, journalListAll)
	e, err := s.Store.Entry(context.Background(), alice, list[0].ID)
	if err != nil || len(list) != 1 || len(e.Photos) != 0 {
		t.Errorf("entries = %d, photos = %v, %v", len(list), e.Photos, err)
	}
}

func TestBadCoordsOpenDetails(t *testing.T) {
	s := newServer(t)
	rec := s.Post(t, s.Alice, "/journal/new", composeForm("Here.", nil, url.Values{"lat": {"91"}, "lng": {"0"}}))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d", rec.Code)
	}
	doc := parse(t, rec)
	doc.MustHave(`details[open]`)
	if !strings.Contains(doc.Text(), "Those coordinates don't look right.") {
		t.Error("coords error missing")
	}
}

func TestComposerHasMoodChips(t *testing.T) {
	s := newServer(t)
	doc := s.Get(t, s.Alice, "/journal/new")
	doc.MustHave(`.journal-chips`)
	if v, _ := htmlassert.Attr(doc.MustHave(`.journal-chips`), "role"); v != "radiogroup" {
		t.Errorf("role = %q", v)
	}
	if v, _ := htmlassert.Attr(doc.MustHave(`.journal-chips`), "aria-label"); v != "Mood" {
		t.Errorf("aria-label = %q", v)
	}
	radios := doc.QueryAll(`details.journal-details input[name="mood"]`)
	want := []string{"great", "good", "steady", "low", "rough"}
	labels := []string{"Great", "Good", "Steady", "Low", "Rough"}
	if len(radios) != 5 {
		t.Fatalf("radios = %d, want 5", len(radios))
	}
	for i, r := range radios {
		if v, _ := htmlassert.Attr(r, "value"); v != want[i] {
			t.Errorf("radio %d value = %q", i, v)
		}
		if v, _ := htmlassert.Attr(r, "type"); v != "radio" {
			t.Errorf("radio %d type = %q", i, v)
		}
		if _, ok := htmlassert.Attr(r, "checked"); ok {
			t.Errorf("radio %d is checked on a new entry", i)
		}
		if v, _ := htmlassert.Attr(r, "id"); v != "journal-mood-"+want[i] {
			t.Errorf("radio %d id = %q", i, v)
		}
	}
	for i, l := range doc.QueryAll(`.journal-chips label.journal-chip`) {
		if got := htmlassert.Text(l); got != labels[i] {
			t.Errorf("label %d = %q", i, got)
		}
		if v, _ := htmlassert.Attr(l, "for"); v != "journal-mood-"+want[i] {
			t.Errorf("label %d for = %q", i, v)
		}
	}
	var found bool
	for _, n := range doc.QueryAll(`.journal-details-label`) {
		if htmlassert.Text(n) == "Mood" {
			found = true
		}
	}
	if !found {
		t.Error("no Mood label in the details grid")
	}

	e, err := s.Store.Create(context.Background(), s.Alice.User.ID, journal.EntryFields{Body: "x", At: localAt(2026, 12, 1, 9, 0).UTC(), Date: "2026-12-01", Mood: "low", Words: 1})
	if err != nil {
		t.Fatal(err)
	}
	edit := s.Get(t, s.Alice, "/journal/edit/"+idStr(e.ID))
	if _, ok := htmlassert.Attr(edit.MustHave(`#journal-mood-low`), "checked"); !ok {
		t.Error("low is not checked on the edit form")
	}
	checked := 0
	for _, r := range edit.QueryAll(`input[name="mood"]`) {
		if _, ok := htmlassert.Attr(r, "checked"); ok {
			checked++
		}
	}
	if checked != 1 {
		t.Errorf("checked radios = %d, want 1", checked)
	}
}

// A save refused with 422 keeps the chosen mood chip checked (#665).
func TestComposerRefusalKeepsMood(t *testing.T) {
	s := newServer(t)
	rec := s.Post(t, s.Alice, "/journal/new", composeForm("   ", nil, url.Values{"mood": {"steady"}}))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", rec.Code)
	}
	doc := parse(t, rec)
	for _, r := range doc.QueryAll(`form.journal-compose input[name="mood"]`) {
		id, _ := htmlassert.Attr(r, "id")
		_, checked := htmlassert.Attr(r, "checked")
		if checked != (id == "journal-mood-steady") {
			t.Errorf("%s checked = %v", id, checked)
		}
	}
	doc.MustHave(`#journal-mood-steady`)
}

func TestCreateWithMood(t *testing.T) {
	s := newServer(t)
	rec := s.Post(t, s.Alice, "/journal/new", composeForm("Bright.", nil, url.Values{"mood": {"great"}}))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	list, _, err := s.Store.List(context.Background(), s.Alice.User.ID, journalListAll)
	if err != nil || len(list) != 1 || list[0].Mood != "great" {
		t.Fatalf("list = %+v, %v", list, err)
	}

	for _, bad := range []string{"happy", "GREAT", " good"} {
		rec = s.Post(t, s.Alice, "/journal/new", composeForm("Odd.", nil, url.Values{"mood": {bad}}))
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("mood %q status = %d, want 422", bad, rec.Code)
		}
		doc := parse(t, rec)
		if got := htmlassert.Text(doc.MustHave(".journal-field-error")); got != "Pick one of the moods." {
			t.Errorf("mood %q error = %q", bad, got)
		}
		doc.MustHave(`details[open]`)
	}
}

func TestNewEntryShowsAPrompt(t *testing.T) {
	s := newServer(t)
	doc := s.Get(t, s.Alice, "/journal/new")
	text := htmlassert.Text(doc.MustHave(`#journal-prompt .journal-prompt-text`))
	found := false
	for _, p := range journal.Prompts() {
		if p == strings.TrimSpace(text) {
			found = true
		}
	}
	if !found {
		t.Errorf("prompt text %q is not one of Prompts()", text)
	}
	labels := map[string]bool{}
	for _, b := range doc.QueryAll(`#journal-prompt button`) {
		if _, ok := htmlassert.Attr(b, "hidden"); !ok {
			t.Error("a prompt button is not hidden until script")
		}
		l, _ := htmlassert.Attr(b, "aria-label")
		labels[l] = true
		if l == "Another prompt" {
			if hx, _ := htmlassert.Attr(b, "hx-get"); !strings.HasPrefix(hx, "/journal/prompt?exclude=") {
				t.Errorf("hx-get = %q", hx)
			}
		}
	}
	if len(labels) != 3 || !labels["Use this prompt"] || !labels["Another prompt"] || !labels["Dismiss prompt"] {
		t.Errorf("button labels = %v", labels)
	}
	e := write(t, s, s.Alice.User.ID, localAt(2026, 12, 1, 7, 42), "", "Pillow fort.")
	s.Get(t, s.Alice, "/journal/edit/"+strconv.FormatInt(e.ID, 10)).MustNotHave(`#journal-prompt`)
}

func TestAnotherPrompt(t *testing.T) {
	s := newServer(t)
	var ex []string
	for i := 0; i < 60; i++ {
		if i != 12 {
			ex = append(ex, strconv.Itoa(i))
		}
	}
	doc := s.Get(t, s.Alice, "/journal/prompt?exclude="+strings.Join(ex, ","))
	if got := strings.TrimSpace(htmlassert.Text(doc.MustHave(`.journal-prompt-text`))); got != journal.Prompts()[12] {
		t.Errorf("text = %q, want %q", got, journal.Prompts()[12])
	}
	for _, q := range []string{
		func() string {
			var all []string
			for i := 0; i < 60; i++ {
				all = append(all, strconv.Itoa(i))
			}
			return strings.Join(all, ",")
		}(),
		"a,,-1,999",
		"",
	} {
		s.Get(t, s.Alice, "/journal/prompt?exclude="+q).MustHave(`#journal-prompt .journal-prompt-text`)
	}
	rec := s.Do(t, nil, httptest.NewRequest("GET", "/journal/prompt?exclude=", nil))
	if rec.Code != http.StatusSeeOther {
		t.Errorf("anonymous = %d, want 303", rec.Code)
	}
}

// shuffleExclude is the shown prompt's index in Prompts() and the exclude
// list the Another prompt button sends next.
func shuffleExclude(t *testing.T, doc *htmlassert.Doc) (int, []string) {
	t.Helper()
	text := strings.TrimSpace(htmlassert.Text(doc.MustHave(`.journal-prompt-text`)))
	shown := -1
	for i, p := range journal.Prompts() {
		if p == text {
			shown = i
		}
	}
	if shown < 0 {
		t.Fatalf("prompt %q is not one of Prompts()", text)
	}
	var hx string
	for _, b := range doc.QueryAll(`#journal-prompt button`) {
		if l, _ := htmlassert.Attr(b, "aria-label"); l == "Another prompt" {
			hx, _ = htmlassert.Attr(b, "hx-get")
		}
	}
	u, err := url.Parse(hx)
	if err != nil || u.Path != "/journal/prompt" {
		t.Fatalf("hx-get = %q", hx)
	}
	return shown, strings.Split(u.Query().Get("exclude"), ",")
}

// The exclude list keeps only real prompt indexes, appends the one shown and
// holds at most 59 (#663).
func TestPromptExcludeList(t *testing.T) {
	s := newServer(t)
	shown, ex := shuffleExclude(t, s.Get(t, s.Alice, "/journal/prompt?exclude=a,,-1,999,3"))
	if want := []string{"3", strconv.Itoa(shown)}; strings.Join(ex, ",") != strings.Join(want, ",") {
		t.Errorf("exclude = %q, want %q", ex, want)
	}

	// Everything but 12 excluded: 12 is shown, and the oldest index drops
	// off so the list stays at 59.
	var all []string
	for i := 0; i < len(journal.Prompts()); i++ {
		if i != 12 {
			all = append(all, strconv.Itoa(i))
		}
	}
	shown, ex = shuffleExclude(t, s.Get(t, s.Alice, "/journal/prompt?exclude="+strings.Join(all, ",")))
	if shown != 12 {
		t.Fatalf("shown = %d, want 12", shown)
	}
	if len(ex) != 59 || ex[0] != "1" || ex[len(ex)-1] != "12" {
		t.Errorf("exclude = %d entries from %s to %s, want 59 from 1 to 12", len(ex), ex[0], ex[len(ex)-1])
	}
}

// With every prompt excluded the shuffle still changes the line: it never
// repeats the last one shown (#663).
func TestPromptAllExcludedChangesLine(t *testing.T) {
	s := newServer(t)
	n := len(journal.Prompts())
	for last := 0; last < n; last += 7 {
		var all []string
		for i := 0; i < n; i++ {
			if i != last {
				all = append(all, strconv.Itoa(i))
			}
		}
		all = append(all, strconv.Itoa(last))
		shown, _ := shuffleExclude(t, s.Get(t, s.Alice, "/journal/prompt?exclude="+strings.Join(all, ",")))
		if shown == last {
			t.Errorf("last = %d: the shuffle showed it again", last)
		}
	}
}

func TestComposerTemplatePicker(t *testing.T) {
	s := newServer(t)
	doc := s.Get(t, s.Alice, "/journal/new")
	sel := doc.MustHave(`#journal-template`)
	if sel.Data != "select" {
		t.Errorf("#journal-template is a %s", sel.Data)
	}
	if _, ok := htmlassert.Attr(sel, "name"); ok {
		t.Error("the picker has a name, so it would reach the server")
	}
	if _, ok := htmlassert.Attr(sel, "hidden"); !ok {
		t.Error("the picker is not hidden until script")
	}
	lbl := doc.MustHave(`label[for="journal-template"]`)
	if _, ok := htmlassert.Attr(lbl, "hidden"); !ok {
		t.Error("the label is not hidden until script")
	}
	if got := htmlassert.Text(lbl); got != "Template" {
		t.Errorf("label = %q", got)
	}
	opts := doc.QueryAll(`#journal-template option`)
	if len(opts) != 1+len(journal.Starters()) || htmlassert.Text(opts[0]) != "None" {
		t.Fatalf("options = %d, first %q", len(opts), htmlassert.Text(opts[0]))
	}
	if v, _ := htmlassert.Attr(opts[0], "value"); v != "" {
		t.Errorf("None value = %q", v)
	}
	built := doc.QueryAll(`optgroup[label="Built-in"] option`)
	starters := journal.Starters()
	if len(built) != len(starters) {
		t.Fatalf("%d built-in options, want %d", len(built), len(starters))
	}
	for i, o := range built {
		if v, _ := htmlassert.Attr(o, "value"); v != starters[i].Key {
			t.Errorf("option %d value = %q", i, v)
		}
		if b, _ := htmlassert.Attr(o, "data-body"); b != starters[i].Body {
			t.Errorf("option %d data-body = %q", i, b)
		}
	}
	doc.MustNotHave(`optgroup[label="Yours"]`)

	mine := mkTemplate(t, s, s.Alice.User.ID, "Gratitude", "Thanks for\nmore", "grateful, calm")
	mkTemplate(t, s, s.Bob.User.ID, "Bobs secret", "x", "")
	doc = s.Get(t, s.Alice, "/journal/new")
	yours := doc.QueryAll(`optgroup[label="Yours"] option`)
	if len(yours) != 1 {
		t.Fatalf("%d options under Yours, want 1", len(yours))
	}
	o := yours[0]
	if v, _ := htmlassert.Attr(o, "value"); v != idStr(mine.ID) {
		t.Errorf("value = %q", v)
	}
	if b, _ := htmlassert.Attr(o, "data-body"); b != "Thanks for\nmore" {
		t.Errorf("data-body = %q", b)
	}
	if g, _ := htmlassert.Attr(o, "data-tags"); g != "grateful, calm" {
		t.Errorf("data-tags = %q", g)
	}
	if strings.Contains(doc.Text(), "Bobs secret") {
		t.Error("Bob's template is in Alice's picker")
	}
}

func TestNewFromTemplate(t *testing.T) {
	s := newServer(t)
	doc := s.Get(t, s.Alice, "/journal/new?template=weekly")
	w, _ := journal.StarterByKey("weekly")
	if got := htmlassert.Text(doc.MustHave(`textarea.journal-body`)); got != strings.Join(strings.Fields(w.Body), " ") {
		t.Errorf("body = %q", got)
	}
	doc.MustNotHave(`#journal-prompt`)
	if v, _ := htmlassert.Attr(doc.MustHave(`form.journal-compose`), "data-prefilled"); v != "template" {
		t.Errorf("data-prefilled = %q, want template", v)
	}
	doc.MustHave(`.journal-draft-offer [data-draft-restore]`)
	mustHidden(t, doc, `.journal-draft-offer`)
	if got := htmlassert.Text(doc.MustHave(`.journal-draft-offer`)); got != "Unsaved draft · Restore" {
		t.Errorf("offer = %q", got)
	}
	blank := s.Get(t, s.Alice, "/journal/new")
	if _, ok := htmlassert.Attr(blank.MustHave(`form.journal-compose`), "data-prefilled"); ok {
		t.Error("blank form has data-prefilled")
	}
	blank.MustNotHave(`[data-draft-restore]`)

	mine := mkTemplate(t, s, s.Alice.User.ID, "Gratitude", "Thanks for\nmore", "grateful, calm")
	doc = s.Get(t, s.Alice, "/journal/new?template="+idStr(mine.ID))
	if got := htmlassert.Text(doc.MustHave(`textarea.journal-body`)); got != "Thanks for more" {
		t.Errorf("body = %q", got)
	}
	if v, _ := htmlassert.Attr(doc.MustHave(`#journal-tags`), "value"); v != "grateful, calm" {
		t.Errorf("tags = %q", v)
	}
	doc.MustNotHave(`#journal-prompt`)

	bob := mkTemplate(t, s, s.Bob.User.ID, "Bobs secret", "x", "")
	for _, bad := range []string{idStr(bob.ID), "nope", "0", "-1", "abc"} {
		if rec := s.Do(t, s.Alice, httptest.NewRequest("GET", "/journal/new?template="+bad, nil)); rec.Code != 404 {
			t.Errorf("template=%s = %d, want 404", bad, rec.Code)
		}
	}
}

func TestPickerOnEditAndReRender(t *testing.T) {
	s := newServer(t)
	mkTemplate(t, s, s.Alice.User.ID, "Gratitude", "Thanks", "calm")
	e := write(t, s, s.Alice.User.ID, localAt(2026, 12, 1, 7, 42), "", "Pillow fort.")
	check := func(name string, doc *htmlassert.Doc) {
		if n := len(doc.QueryAll(`optgroup[label="Built-in"] option`)); n != 4 {
			t.Errorf("%s: %d built-in options, want 4", name, n)
		}
		if n := len(doc.QueryAll(`optgroup[label="Yours"] option`)); n != 1 {
			t.Errorf("%s: %d own options, want 1", name, n)
		}
	}
	check("edit", s.Get(t, s.Alice, "/journal/edit/"+idStr(e.ID)))
	rec := s.Post(t, s.Alice, "/journal/new", url.Values{"body": {"  "}, "date": {"2026-11-28"}, "time": {"16:05"}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d", rec.Code)
	}
	check("refused save", parse(t, rec))
}
