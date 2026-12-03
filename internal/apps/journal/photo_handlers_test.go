package journal_test

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/iliafrenkel/on-suite/internal/apps/journal"
	"github.com/iliafrenkel/on-suite/internal/apptest"
	"github.com/iliafrenkel/on-suite/internal/htmlassert"
	"github.com/iliafrenkel/on-suite/internal/platform/db"
)

// newPhotoServer is newServer with the database handle, to count photo rows.
func newPhotoServer(t *testing.T) (*server, *sql.DB) {
	t.Helper()
	handle, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = handle.Close() })
	return apptest.NewServer(t, journal.New(), journal.NewStore, apptest.WithDatabase(handle)), handle
}

func photoRows(t *testing.T, handle *sql.DB) int {
	t.Helper()
	var n int
	if err := handle.QueryRow(`SELECT count(*) FROM journal_photos`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestUploadPhoto(t *testing.T) {
	s, handle := newPhotoServer(t)
	data := withExif(t, quadrantJPEG(t, 64, 48), exifSpec{
		Taken: "2026:11:30 18:40:05",
		Lat:   [3][2]uint32{{48, 1}, {51, 1}, {238, 10}}, Lng: [3][2]uint32{{2, 1}, {21, 1}, {799, 100}},
		LatRef: "N", LngRef: "E",
	})
	rec := s.UploadHX(t, s.Alice, "/journal/photos", "photo", "p.jpg", data)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %q", rec.Code, rec.Body.String())
	}
	doc := htmlassert.Parse(t, rec.Body.String())
	doc.MustHave(".journal-photo")
	tile := doc.MustHave("[data-photo]")
	doc.MustHave(`.journal-photo input[name="photo"]`)
	for _, a := range []string{"data-exif-date", "data-exif-lat", "data-exif-label"} {
		if v, ok := htmlassert.Attr(tile, a); !ok || v == "" {
			t.Errorf("%s missing", a)
		}
	}
	if photoRows(t, handle) != 1 {
		t.Errorf("photo rows = %d, want 1 staged", photoRows(t, handle))
	}
}

func TestUploadRejects(t *testing.T) {
	s, handle := newPhotoServer(t)
	tooBig := "Photos can be up to 20 MB."
	cases := []struct {
		name string
		data []byte
		want string
	}{
		{"text", []byte("hello, I am not an image"), "That file isn't a JPEG, PNG, WebP or GIF image."},
		// One byte over the cap still fits the route's body limit, so the
		// handler's own size check answers.
		{"over 20 MB", append(quadrantJPEG(t, 8, 8), make([]byte, 20<<20)...), tooBig},
		{"huge pixels", hugePNGHeader(t, 30000, 30000), "That photo is too large to process."},
	}
	for _, c := range cases {
		rec := s.UploadHX(t, s.Alice, "/journal/photos", "photo", "p.jpg", c.data)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: status = %d, want 422", c.name, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
			t.Errorf("%s: Content-Type = %q", c.name, ct)
		}
		if got := rec.Body.String(); got != c.want {
			t.Errorf("%s: body = %q, want %q", c.name, got, c.want)
		}
	}
	if n := photoRows(t, handle); n != 0 {
		t.Errorf("photo rows = %d, want 0", n)
	}
}

// A body past the route's limit never reaches the handler: the CSRF layer
// answers 413 with the platform's too-large page.
func TestUploadBeyondTheBodyLimitIsRefused(t *testing.T) {
	s, handle := newPhotoServer(t)
	rec := s.UploadHX(t, s.Alice, "/journal/photos", "photo", "p.jpg", make([]byte, 22<<20))
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want 413", rec.Code)
	}
	if n := photoRows(t, handle); n != 0 {
		t.Errorf("photo rows = %d, want 0", n)
	}
}

// /journal/quick has the same body limit as /journal/photos: past it the
// CSRF layer answers 413 and nothing is saved or staged (#657).
func TestQuickBeyondTheBodyLimitIsRefused(t *testing.T) {
	s, handle := newPhotoServer(t)
	rec := postMultipart(t, s, s.Alice, "/journal/quick", url.Values{"body": {"Words."}}, make([]byte, 22<<20), false)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want 413", rec.Code)
	}
	if n := photoRows(t, handle); n != 0 {
		t.Errorf("photo rows = %d, want 0", n)
	}
	if list, _, _ := s.Store.List(t.Context(), s.Alice.User.ID, journal.ListFilter{}); len(list) != 0 {
		t.Errorf("entries = %d, want 0", len(list))
	}
}

// A quick capture refused for an empty note neither stages nor saves its
// photo, with or without htmx (#657).
func TestQuickEmptyNoteDropsThePhoto(t *testing.T) {
	s, handle := newPhotoServer(t)
	for _, hx := range []bool{false, true} {
		rec := postMultipart(t, s, s.Alice, "/journal/quick", url.Values{"body": {"   "}}, quadrantJPEG(t, 64, 48), hx)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("htmx=%v: status = %d, want 422", hx, rec.Code)
		}
	}
	if n := photoRows(t, handle); n != 0 {
		t.Errorf("photo rows = %d, want 0", n)
	}
	if list, _, _ := s.Store.List(t.Context(), s.Alice.User.ID, journal.ListFilter{}); len(list) != 0 {
		t.Errorf("entries = %d, want 0", len(list))
	}
}

// Photo thumbnails are decoration: in the composer the caption field is
// what a keyboard or screen reader reaches, and on a timeline card the
// title link is, so the thumbnail's own link is out of the tab order and
// hidden from assistive tech (#657).
func TestPhotoThumbnailsAreDecorative(t *testing.T) {
	s, _ := newPhotoServer(t)
	rec := s.UploadHX(t, s.Alice, "/journal/photos", "photo", "p.jpg", quadrantJPEG(t, 64, 48))
	tile := htmlassert.Parse(t, rec.Body.String())
	if alt, ok := htmlassert.Attr(tile.MustHave(".journal-photo img"), "alt"); !ok || alt != "" {
		t.Errorf("tile img alt = %q (present %v), want empty", alt, ok)
	}
	tile.MustNotHave(".journal-photo a")
	id, _ := htmlassert.Attr(tile.MustHave(".journal-photo"), "data-photo")
	if f, _ := htmlassert.Attr(tile.MustHave(`label[for="journal-caption-`+id+`"]`), "for"); f == "" {
		t.Error("caption has no label")
	}

	rec = postMultipart(t, s, s.Alice, "/journal/quick", url.Values{"body": {"Pillow fort."}}, quadrantJPEG(t, 64, 48), false)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("quick status = %d", rec.Code)
	}
	link := s.Get(t, s.Alice, "/journal/").MustHave("a.journal-lead-thumb")
	if v, _ := htmlassert.Attr(link, "tabindex"); v != "-1" {
		t.Errorf("lead thumb tabindex = %q, want -1", v)
	}
	if v, _ := htmlassert.Attr(link, "aria-hidden"); v != "true" {
		t.Errorf("lead thumb aria-hidden = %q, want true", v)
	}
}

func TestServePhoto(t *testing.T) {
	s := newServer(t)
	alice := s.Alice.User.ID
	id := stage(t, s.Store, alice)
	e := createWithPhotos(t, s.Store, alice, journal.PhotoInput{ID: id})
	sha := processed(t).SHA256

	get := func(sess *apptest.Session, path, inm string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", path, nil)
		if inm != "" {
			req.Header.Set("If-None-Match", inm)
		}
		return s.Do(t, sess, req)
	}
	for _, c := range []struct{ path, etag string }{
		{"/journal/photo/" + strconv.FormatInt(id, 10), `"` + sha + `"`},
		{"/journal/thumb/" + strconv.FormatInt(id, 10), `"` + sha + `-t"`},
	} {
		rec := get(s.Alice, c.path, "")
		h := rec.Header()
		if rec.Code != 200 || h.Get("Content-Type") != "image/jpeg" || h.Get("ETag") != c.etag ||
			h.Get("Cache-Control") != "private, max-age=86400" || h.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s: %d %v", c.path, rec.Code, h)
		}
		if rec.Body.Len() == 0 {
			t.Errorf("%s: empty body", c.path)
		}
		again := get(s.Alice, c.path, c.etag)
		if again.Code != http.StatusNotModified || again.Body.Len() != 0 {
			t.Errorf("%s with If-None-Match: %d, %d bytes", c.path, again.Code, again.Body.Len())
		}
		if rec := get(s.Bob, c.path, ""); rec.Code != http.StatusNotFound {
			t.Errorf("%s as Bob = %d, want 404", c.path, rec.Code)
		}
	}
	for _, p := range []string{"/journal/photo/abc", "/journal/photo/0", "/journal/thumb/abc"} {
		if rec := get(s.Alice, p, ""); rec.Code != http.StatusNotFound {
			t.Errorf("%s = %d, want 404", p, rec.Code)
		}
	}

	if err := s.Store.Trash(t.Context(), alice, e.ID); err != nil {
		t.Fatal(err)
	}
	if rec := get(s.Alice, "/journal/photo/"+strconv.FormatInt(id, 10), ""); rec.Code != 200 {
		t.Errorf("photo of a trashed entry = %d, want 200", rec.Code)
	}
}
