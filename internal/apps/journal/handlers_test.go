package journal_test

import (
	"bytes"
	"context"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/iliafrenkel/on-suite/internal/apps/journal"
	"github.com/iliafrenkel/on-suite/internal/apptest"
	"github.com/iliafrenkel/on-suite/internal/htmlassert"
	"github.com/iliafrenkel/on-suite/internal/platform/web"
)

type server = apptest.Server[*journal.Store]

// newServer mounts ON Journal with its own store as the test's handle.
func newServer(t *testing.T) *server {
	t.Helper()
	return apptest.NewServer(t, journal.New(), journal.NewStore)
}

func TestJournalRequiresSignIn(t *testing.T) {
	s := newServer(t)
	rec := s.Do(t, nil, httptest.NewRequest("GET", "/journal/", nil))
	if rec.Code != http.StatusSeeOther {
		t.Errorf("GET /journal/ anonymous = %d, want a 303 to the login page", rec.Code)
	}
}

func TestIndexShowsTheEmptyState(t *testing.T) {
	s := newServer(t)
	doc := s.Get(t, s.Alice, "/journal/")
	for _, sel := range []string{".journal-page", ".journal-empty", "form.journal-quick", `a[href="/journal/new"]`} {
		doc.MustHave(sel)
	}
}

// write saves an entry for user at a local wall-clock time.
func write(t *testing.T, s *server, user int64, at time.Time, title, body string, tags ...string) journal.Entry {
	t.Helper()
	e, err := s.Store.Create(context.Background(), user, journal.EntryFields{
		Title: title, Body: body, At: at.UTC(), Date: at.In(time.Local).Format("2006-01-02"), Tags: tags, Words: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func localAt(y int, mo time.Month, d, h, m int) time.Time {
	return time.Date(y, mo, d, h, m, 0, 0, time.Local)
}

func cards(doc *htmlassert.Doc) int { return len(doc.QueryAll(".journal-card")) }

func TestTimelineShowsEntries(t *testing.T) {
	s := newServer(t)
	short := write(t, s, s.Alice.User.ID, localAt(2026, 12, 1, 7, 42), "", "Pillow fort.")
	long := write(t, s, s.Alice.User.ID, localAt(2026, 11, 28, 16, 5), "A day by the sea", strings.Repeat("crab ", 100))
	write(t, s, s.Bob.User.ID, localAt(2026, 12, 1, 8, 0), "", "Bob's secret.")

	doc := s.Get(t, s.Alice, "/journal/")
	if got := cards(doc); got != 2 {
		t.Errorf("cards = %d, want 2", got)
	}
	doc.MustNotHave(".journal-empty")
	if !strings.Contains(doc.Text(), "DECEMBER 2026") || !strings.Contains(doc.Text(), "NOVEMBER 2026") {
		t.Error("month kickers missing")
	}
	if strings.Contains(doc.Text(), "Bob's secret.") {
		t.Error("another user's entry shown")
	}
	n := doc.MustHave(".journal-read")
	if href, _ := htmlassert.Attr(n, "href"); href != fmt.Sprintf("/journal/e/%d", long.ID) || htmlassert.Text(n) != "Read entry →" {
		t.Errorf("long entry link = %q %q", href, htmlassert.Text(n))
	}
	// The time on every card, short or long, opens the entry.
	tl := doc.MustHave(fmt.Sprintf(`.journal-meta a[href="/journal/e/%d"]`, short.ID))
	if got := htmlassert.Text(tl); got != "07:42" {
		t.Errorf("short card time link = %q, want 07:42", got)
	}
	doc.MustHave(fmt.Sprintf(`.journal-meta a[href="/journal/e/%d"]`, long.ID))
}

func TestQuickCaptureNoJS(t *testing.T) {
	s := newServer(t)
	now := time.Date(2026, 12, 1, 3, 4, 59, 0, time.UTC) // 14:04 in Melbourne
	s.Clock.Set(now)
	s.Submit(t, s.Alice, "/journal/quick", url.Values{"body": {"Lunch by the river."}}, "/journal/")

	if !strings.Contains(s.Get(t, s.Alice, "/journal/").Text(), "Lunch by the river.") {
		t.Error("timeline lacks the new entry")
	}
	list, _, err := s.Store.List(context.Background(), s.Alice.User.ID, journal.ListFilter{})
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %v, %v", list, err)
	}
	want := now.In(time.Local).Truncate(time.Minute)
	if !list[0].At.Equal(want) {
		t.Errorf("At = %v, want %v", list[0].At, want)
	}
	if list[0].Date != now.In(time.Local).Format("2006-01-02") {
		t.Errorf("Date = %q", list[0].Date)
	}
}

func TestQuickCaptureHTMX(t *testing.T) {
	s := newServer(t)
	s.Clock.Set(time.Date(2026, 12, 1, 3, 4, 0, 0, time.UTC))
	write(t, s, s.Alice.User.ID, localAt(2026, 11, 20, 9, 0), "", "Older one.")

	rec := s.PostHX(t, s.Alice, "/journal/quick", url.Values{"body": {"Fresh thought."}})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	doc := htmlassert.Parse(t, rec.Body.String())
	doc.MustHave("#journal-stream")
	first := doc.MustHave(".journal-card")
	if !strings.Contains(htmlassert.Text(first), "Fresh thought.") {
		t.Errorf("first card = %q", htmlassert.Text(first))
	}
	form := doc.MustHave("form.journal-quick")
	if v, _ := htmlassert.Attr(form, "hx-swap-oob"); v == "" {
		t.Error("quick form is not out of band")
	}
	ta := doc.MustHave("form.journal-quick textarea")
	if got := strings.TrimSpace(htmlassert.Text(ta)); got != "" {
		t.Errorf("textarea = %q, want empty", got)
	}
}

func TestQuickCaptureRejectsEmpty(t *testing.T) {
	s := newServer(t)
	rec := s.PostHX(t, s.Alice, "/journal/quick", url.Values{"body": {"   "}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("htmx status = %d, want 422", rec.Code)
	}
	rec = s.Post(t, s.Alice, "/journal/quick", url.Values{"body": {"   "}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("plain status = %d, want 422", rec.Code)
	}
	doc := htmlassert.Parse(t, rec.Body.String())
	if got := htmlassert.Text(doc.MustHave(".journal-error")); got != "Write something first." {
		t.Errorf("error = %q", got)
	}
	doc.MustHave("form.journal-quick")
	list, _, _ := s.Store.List(context.Background(), s.Alice.User.ID, journal.ListFilter{})
	if len(list) != 0 {
		t.Errorf("entries = %d, want 0", len(list))
	}
}

func TestTimelineFilters(t *testing.T) {
	s := newServer(t)
	a := s.Alice.User.ID
	write(t, s, a, localAt(2026, 12, 1, 7, 0), "", "Lunch by the river.", "walks")
	write(t, s, a, localAt(2026, 11, 30, 7, 0), "", "Finished a novel.", "reading")
	gone := write(t, s, a, localAt(2026, 11, 29, 7, 0), "", "Old plan.", "secret")
	if err := s.Store.Trash(context.Background(), a, gone.ID); err != nil {
		t.Fatal(err)
	}

	doc := s.Get(t, s.Alice, "/journal/?q=river")
	if cards(doc) != 1 || !strings.Contains(doc.Text(), "Lunch by the river.") {
		t.Errorf("q=river: cards = %d", cards(doc))
	}
	if v, _ := htmlassert.Attr(doc.MustHave(`input[name="q"]`), "value"); v != "river" {
		t.Errorf("search value = %q", v)
	}

	doc = s.Get(t, s.Alice, "/journal/?tag=reading")
	if cards(doc) != 1 || !strings.Contains(doc.Text(), "Finished a novel.") {
		t.Errorf("tag=reading: cards = %d", cards(doc))
	}
	if _, sel := htmlassert.Attr(doc.MustHave(`select[name="tag"] option[selected]`), "selected"); !sel {
		t.Error("reading not selected")
	}
	if htmlassert.Text(doc.MustHave(`select[name="tag"] option[selected]`)) != "reading" {
		t.Error("selected option is not reading")
	}
	doc.MustHave(".journal-toolbar-end .journal-filters")
	var opts []string
	for _, o := range doc.QueryAll(`select[name="tag"] option`) {
		v, _ := htmlassert.Attr(o, "value")
		opts = append(opts, v)
	}
	if strings.Join(opts, ",") != ",reading,walks" {
		t.Errorf("tag options = %v, want live tags only", opts)
	}

	doc = s.Get(t, s.Alice, "/journal/?tag=secret")
	doc.MustHave(".journal-empty")
	if cards(doc) != 0 {
		t.Error("cards for a trashed-only tag")
	}
}

func TestOlderEntriesPage(t *testing.T) {
	s := newServer(t)
	base := localAt(2026, 10, 1, 9, 0)
	var ids []int64 // newest first
	for i := 0; i < 35; i++ {
		e := write(t, s, s.Alice.User.ID, base.Add(time.Duration(34-i)*24*time.Hour), "", fmt.Sprintf("entry %d", i), "x")
		ids = append(ids, e.ID)
	}
	doc := s.Get(t, s.Alice, "/journal/?tag=x")
	if got := cards(doc); got != 30 {
		t.Fatalf("first page cards = %d, want 30", got)
	}
	link := doc.MustHave("a.journal-older")
	href, _ := htmlassert.Attr(link, "href")
	hx, _ := htmlassert.Attr(link, "hx-get")
	if href != hx {
		t.Errorf("href %q != hx-get %q", href, hx)
	}
	if htmlassert.Text(link) != "Older entries" {
		t.Errorf("link text = %q", htmlassert.Text(link))
	}
	u, err := url.Parse(href)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	last := ids[29]
	lastDate := base.Add(time.Duration(34-29) * 24 * time.Hour).Format("2006-01-02")
	if q.Get("before") != fmt.Sprint(last) || q.Get("day") != lastDate || q.Get("tag") != "x" {
		t.Errorf("link query = %v", q)
	}

	doc = s.Get(t, s.Alice, href)
	if got := cards(doc); got != 5 {
		t.Errorf("second page cards = %d, want 5", got)
	}
	doc.MustNotHave("a.journal-older")
}

func TestTrashedNoticeOffersUndo(t *testing.T) {
	s := newServer(t)
	ctx := context.Background()
	mine := write(t, s, s.Alice.User.ID, localAt(2026, 12, 1, 7, 0), "", "Mine.")
	live := write(t, s, s.Alice.User.ID, localAt(2026, 12, 1, 8, 0), "", "Live.")
	theirs := write(t, s, s.Bob.User.ID, localAt(2026, 12, 1, 9, 0), "", "Theirs.")
	for _, e := range []journal.Entry{mine} {
		if err := s.Store.Trash(ctx, s.Alice.User.ID, e.ID); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Store.Trash(ctx, s.Bob.User.ID, theirs.ID); err != nil {
		t.Fatal(err)
	}

	doc := s.Get(t, s.Alice, fmt.Sprintf("/journal/?trashed=%d", mine.ID))
	n := doc.MustHave(".journal-notice")
	if !strings.Contains(htmlassert.Text(n), "Entry moved to trash") {
		t.Errorf("notice = %q", htmlassert.Text(n))
	}
	f := doc.MustHave(fmt.Sprintf(`form[action="/journal/restore/%d"]`, mine.ID))
	if m, _ := htmlassert.Attr(f, "method"); !strings.EqualFold(m, "post") {
		t.Errorf("method = %q", m)
	}
	for _, q := range []string{fmt.Sprint(live.ID), fmt.Sprint(theirs.ID), "junk", "0"} {
		s.Get(t, s.Alice, "/journal/?trashed="+q).MustNotHave(".journal-notice")
	}
}

// postMultipart posts fields and, when file is not nil, a "photo" part, with
// the session's CSRF token; htmx sets HX-Request.
func postMultipart(t *testing.T, s *server, sess *apptest.Session, path string, fields url.Values, file []byte, htmx bool) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	if err := mw.WriteField(web.CSRFFormField, s.CSRFToken(t, sess)); err != nil {
		t.Fatal(err)
	}
	for k, vs := range fields {
		for _, v := range vs {
			if err := mw.WriteField(k, v); err != nil {
				t.Fatal(err)
			}
		}
	}
	if file != nil {
		part, err := mw.CreateFormFile("photo", "p.jpg")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(file); err != nil {
			t.Fatal(err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, path, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if htmx {
		req.Header.Set("HX-Request", "true")
	}
	return s.Do(t, sess, req)
}

func TestQuickWithPhoto(t *testing.T) {
	s, handle := newPhotoServer(t)
	rec := postMultipart(t, s, s.Alice, "/journal/quick", url.Values{"body": {"Pillow fort."}}, quadrantJPEG(t, 64, 48), false)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	list, _, err := s.Store.List(context.Background(), s.Alice.User.ID, journal.ListFilter{})
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %v, %v", list, err)
	}
	if photoRows(t, handle) != 1 {
		t.Errorf("photo rows = %d, want 1", photoRows(t, handle))
	}
	var attached int
	if err := handle.QueryRow(`SELECT count(*) FROM journal_photos WHERE entry_id = ?`, list[0].ID).Scan(&attached); err != nil || attached != 1 {
		t.Errorf("photos on the entry = %d, %v", attached, err)
	}
	doc := s.Get(t, s.Alice, "/journal/")
	doc.MustHave(".journal-card")
	doc.MustNotHave(".journal-card-short")
}

func TestQuickWithoutPhotoStillWorks(t *testing.T) {
	s := newServer(t)
	rec := postMultipart(t, s, s.Alice, "/journal/quick", url.Values{"body": {"Just words."}}, nil, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("multipart no photo: %d: %s", rec.Code, rec.Body.String())
	}
	s.Submit(t, s.Alice, "/journal/quick", url.Values{"body": {"More words."}}, "/journal/")
	list, _, _ := s.Store.List(context.Background(), s.Alice.User.ID, journal.ListFilter{})
	if len(list) != 2 {
		t.Errorf("entries = %d, want 2", len(list))
	}
}

func TestQuickBadPhoto(t *testing.T) {
	s, handle := newPhotoServer(t)
	const msg = "That file isn't a JPEG, PNG, WebP or GIF image."
	fields := url.Values{"body": {"Keep this text."}}
	text := []byte("not an image at all, just words")

	rec := postMultipart(t, s, s.Alice, "/journal/quick", fields, text, false)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("plain status = %d", rec.Code)
	}
	doc := htmlassert.Parse(t, rec.Body.String())
	if got := htmlassert.Text(doc.MustHave(".journal-error")); got != msg {
		t.Errorf("error = %q", got)
	}
	if got := htmlassert.Text(doc.MustHave("form.journal-quick textarea")); got != "Keep this text." {
		t.Errorf("draft = %q", got)
	}

	rec = postMultipart(t, s, s.Alice, "/journal/quick", fields, text, true)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("htmx status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Errorf("Content-Type = %q", ct)
	}
	if rec.Body.String() != msg {
		t.Errorf("body = %q", rec.Body.String())
	}
	list, _, _ := s.Store.List(context.Background(), s.Alice.User.ID, journal.ListFilter{})
	if len(list) != 0 || photoRows(t, handle) != 0 {
		t.Errorf("entries = %d, photo rows = %d, want none", len(list), photoRows(t, handle))
	}
}

func TestQuickFormMultipart(t *testing.T) {
	s := newServer(t)
	doc := s.Get(t, s.Alice, "/journal/")
	form := doc.MustHave("form#journal-quick")
	for _, a := range []string{"enctype", "hx-encoding"} {
		if v, _ := htmlassert.Attr(form, a); v != "multipart/form-data" {
			t.Errorf("%s = %q", a, v)
		}
	}
	file := doc.MustHave(`form#journal-quick input[name="photo"]`)
	if v, _ := htmlassert.Attr(file, "type"); v != "file" {
		t.Errorf("photo input type = %q", v)
	}
	doc.MustHave(`form#journal-quick label.journal-quick-photo`)
}

// writeMood is write with a mood.
func writeMood(t *testing.T, s *server, at time.Time, body, mood string, tags ...string) journal.Entry {
	t.Helper()
	e, err := s.Store.Create(context.Background(), s.Alice.User.ID, journal.EntryFields{
		Body: body, At: at.UTC(), Date: at.In(time.Local).Format("2006-01-02"), Tags: tags, Mood: mood, Words: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestQuickWithMood(t *testing.T) {
	s := newServer(t)
	s.Clock.Set(time.Date(2026, 12, 1, 3, 4, 0, 0, time.UTC))
	doc := s.Get(t, s.Alice, "/journal/")
	if got := len(doc.QueryAll(`form.journal-quick input[name="mood"]`)); got != 5 {
		t.Fatalf("quick chips = %d, want 5", got)
	}
	doc.MustHave(`form.journal-quick #journal-quick-mood-good`)

	rec := s.PostHX(t, s.Alice, "/journal/quick", url.Values{"body": {"Fine day."}, "mood": {"good"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	list, _, err := s.Store.List(context.Background(), s.Alice.User.ID, journal.ListFilter{})
	if err != nil || len(list) != 1 || list[0].Mood != "good" {
		t.Fatalf("list = %+v, %v", list, err)
	}
	form := parse(t, rec)
	form.MustHave(`form.journal-quick input[name="mood"]`)
	for _, r := range form.QueryAll(`form.journal-quick input[name="mood"]`) {
		if _, ok := htmlassert.Attr(r, "checked"); ok {
			t.Error("a chip is checked after the swap")
		}
	}

	rec = s.PostHX(t, s.Alice, "/journal/quick", url.Values{"body": {"Odd."}, "mood": {"happy"}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("bad mood status = %d, want 422", rec.Code)
	}

	// A plain (no-JS) refusal keeps the chosen mood chip (Draft text is
	// already covered by TestQuickCaptureRejectsEmpty's re-render).
	rec = s.Post(t, s.Alice, "/journal/quick", url.Values{"body": {"   "}, "mood": {"low"}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("plain reject status = %d, want 422", rec.Code)
	}
	doc = parse(t, rec)
	if _, ok := htmlassert.Attr(doc.MustHave("#journal-quick-mood-low"), "checked"); !ok {
		t.Error("plain reject dropped the low mood chip")
	}
	for _, r := range doc.QueryAll(`form.journal-quick input[name="mood"]`) {
		id, _ := htmlassert.Attr(r, "id")
		_, checked := htmlassert.Attr(r, "checked")
		if id != "journal-quick-mood-low" && checked {
			t.Errorf("%s is checked, want only low", id)
		}
	}
}

func TestMoodPills(t *testing.T) {
	s := newServer(t)
	great := writeMood(t, s, localAt(2026, 12, 1, 9, 0), "Sunny.", "great")
	plain := write(t, s, s.Alice.User.ID, localAt(2026, 12, 1, 8, 0), "", "Plain.")

	doc := s.Get(t, s.Alice, "/journal/")
	pill := doc.MustHave(".journal-card .journal-meta a.journal-mood")
	if v, _ := htmlassert.Attr(pill, "href"); v != "/journal/?mood=great" {
		t.Errorf("card pill href = %q", v)
	}
	if got := htmlassert.Text(pill); got != "Great" {
		t.Errorf("card pill = %q", got)
	}
	if got := len(doc.QueryAll(".journal-card .journal-mood")); got != 1 {
		t.Errorf("pills on the timeline = %d, want 1", got)
	}

	doc = s.Get(t, s.Alice, "/journal/e/"+idStr(great.ID))
	pill = doc.MustHave(".journal-read-kicker a.journal-mood")
	if v, _ := htmlassert.Attr(pill, "href"); v != "/journal/?mood=great" {
		t.Errorf("reading pill href = %q", v)
	}
	if got := htmlassert.Text(pill); got != "Great" {
		t.Errorf("reading pill = %q", got)
	}

	s.Get(t, s.Alice, "/journal/e/"+idStr(plain.ID)).MustNotHave(".journal-mood")
}

func TestTimelineMoodFilter(t *testing.T) {
	s := newServer(t)
	writeMood(t, s, localAt(2026, 12, 1, 9, 0), "Good one.", "good", "x")
	writeMood(t, s, localAt(2026, 12, 1, 8, 0), "Low one.", "low", "x")
	write(t, s, s.Alice.User.ID, localAt(2026, 12, 1, 7, 0), "", "No mood.")

	doc := s.Get(t, s.Alice, "/journal/?mood=good")
	if cards(doc) != 1 || !strings.Contains(doc.Text(), "Good one.") {
		t.Errorf("mood=good: cards = %d", cards(doc))
	}
	chip := doc.MustHave(".journal-toolbar-end .journal-mood-filter")
	if got := htmlassert.Text(chip); !strings.Contains(got, "Mood: Good") {
		t.Errorf("chip = %q", got)
	}
	clear := doc.MustHave(".journal-mood-filter a[aria-label]")
	if v, _ := htmlassert.Attr(clear, "aria-label"); v != "Clear mood filter" {
		t.Errorf("aria-label = %q", v)
	}
	if v, _ := htmlassert.Attr(clear, "title"); v != "Clear mood filter" {
		t.Errorf("title = %q", v)
	}
	if v, _ := htmlassert.Attr(clear, "href"); v != "/journal/" {
		t.Errorf("clear href = %q", v)
	}
	if v, _ := htmlassert.Attr(doc.MustHave(`.journal-filters input[name="mood"]`), "value"); v != "good" {
		t.Errorf("hidden mood = %q", v)
	}

	doc = s.Get(t, s.Alice, "/journal/?mood=good&tag=x")
	clear = doc.MustHave(".journal-mood-filter a[aria-label]")
	if v, _ := htmlassert.Attr(clear, "href"); v != "/journal/?tag=x" {
		t.Errorf("clear href with tag = %q", v)
	}

	doc = s.Get(t, s.Alice, "/journal/?mood=happy")
	if cards(doc) != 3 {
		t.Errorf("mood=happy: cards = %d, want 3", cards(doc))
	}
	doc.MustNotHave(".journal-mood-filter")
	doc.MustNotHave(`.journal-filters input[name="mood"]`)

	s.Get(t, s.Alice, "/journal/").MustNotHave(".journal-mood-filter")
}

func TestOlderEntriesKeepMood(t *testing.T) {
	s := newServer(t)
	base := localAt(2026, 10, 1, 9, 0)
	for i := 0; i < 35; i++ {
		writeMood(t, s, base.Add(time.Duration(i)*24*time.Hour), fmt.Sprintf("entry %d", i), "good")
	}
	doc := s.Get(t, s.Alice, "/journal/?mood=good")
	href, _ := htmlassert.Attr(doc.MustHave("a.journal-older"), "href")
	if !strings.Contains(href, "mood=good") {
		t.Errorf("older link = %q, lacks mood=good", href)
	}
}

// A day with more than a page of entries pages within that day (#670).
func TestOlderEntriesKeepDate(t *testing.T) {
	s := newServer(t)
	s.Clock.Set(localAt(2026, 12, 1, 12, 0))
	base := localAt(2026, 11, 11, 0, 0)
	for i := 0; i < 35; i++ {
		write(t, s, s.Alice.User.ID, base.Add(time.Duration(i)*time.Minute), "", fmt.Sprintf("entry %d", i))
	}
	doc := s.Get(t, s.Alice, "/journal/?date=2026-11-11")
	href, _ := htmlassert.Attr(doc.MustHave("a.journal-older"), "href")
	if !strings.Contains(href, "date=2026-11-11") {
		t.Errorf("older link = %q, lacks date=2026-11-11", href)
	}
	if got := cards(s.Get(t, s.Alice, href)); got != 5 {
		t.Errorf("older page cards = %d, want 5", got)
	}
}

// A card's excerpt gives a heading a full stop, and leaves out a leading
// heading that only repeats the title (#658).
func TestCardExcerptHeadings(t *testing.T) {
	s := newServer(t)
	s.Clock.Set(localAt(2026, 12, 1, 12, 0))
	write(t, s, s.Alice.User.ID, localAt(2026, 11, 28, 9, 0), "Saturday", "# Saturday\n\nWent to the market.")
	write(t, s, s.Alice.User.ID, localAt(2026, 11, 29, 9, 0), "Weekend", "# Sunday\n\nSlept in.")
	var got []string
	for _, p := range s.Get(t, s.Alice, "/journal/").QueryAll(".journal-excerpt") {
		got = append(got, htmlassert.Text(p))
	}
	want := []string{"Sunday. Slept in.", "Went to the market."}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("excerpts = %q, want %q", got, want)
	}
}

// The quick capture box's actions use the suite's buttons (#692): Full
// editor is a toolbar button, Save a plain bordered button.
func TestQuickFormActions(t *testing.T) {
	s := newServer(t)
	doc := s.Get(t, s.Alice, "/journal/")
	// Full editor posts the box to the composer rather than linking to an
	// empty one (#694); formnovalidate lets an empty box through.
	full := doc.MustHave("form#journal-quick .journal-quick-actions button.journal-quick-full")
	if v, _ := htmlassert.Attr(full, "type"); v != "submit" {
		t.Errorf("Full editor type = %q, want submit", v)
	}
	if v, _ := htmlassert.Attr(full, "formaction"); v != "/journal/continue" {
		t.Errorf("Full editor formaction = %q", v)
	}
	if _, ok := htmlassert.Attr(full, "formnovalidate"); !ok {
		t.Error("Full editor lacks formnovalidate")
	}
	if v, _ := htmlassert.Attr(full, "class"); !strings.Contains(v, "toolbar-btn") {
		t.Errorf("Full editor class = %q, want toolbar-btn", v)
	}
	doc.MustHave("form#journal-quick .journal-quick-full svg.toolbar-icon")
	if got := strings.TrimSpace(htmlassert.Text(full)); got != "Full editor" {
		t.Errorf("Full editor text = %q", got)
	}
	save := doc.MustHave("form#journal-quick button.journal-quick-save")
	if v, _ := htmlassert.Attr(save, "class"); strings.Contains(v, "quiet") {
		t.Errorf("Save class = %q, want no quiet", v)
	}
	if got := strings.TrimSpace(htmlassert.Text(save)); got != "Save" {
		t.Errorf("Save text = %q", got)
	}
	if strings.Contains(htmlassert.Text(doc.MustHave("form#journal-quick")), "Open full editor") {
		t.Error("the old Open full editor link is still in the form")
	}
}
