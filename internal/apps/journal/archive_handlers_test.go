package journal_test

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/iliafrenkel/on-suite/internal/apps/journal"
	"github.com/iliafrenkel/on-suite/internal/apptest"
	"github.com/iliafrenkel/on-suite/internal/htmlassert"
	"github.com/iliafrenkel/on-suite/internal/platform/db"
	"github.com/iliafrenkel/on-suite/internal/platform/web"
)

func unzip(t *testing.T, data []byte) map[string][]byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		files[f.Name] = b
	}
	return files
}

func TestWriteArchive(t *testing.T) {
	st, alice, _ := newStore(t)
	ctx := context.Background()
	pin(st, at(2026, 12, 5, 3))

	pid, goneID := stage(t, st, alice), stage(t, st, alice)
	kept, err := st.Create(ctx, alice, journal.EntryFields{
		Title: "Kept", Body: "body", At: at(2026, 12, 1, 3), Date: "2026-12-01", Words: 1,
		Photos: []journal.PhotoInput{{ID: pid, Caption: "Sea"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	gone, err := st.Create(ctx, alice, journal.EntryFields{
		Body: "trashed", At: at(2026, 12, 2, 3), Date: "2026-12-02", Words: 1,
		Photos: []journal.PhotoInput{{ID: goneID}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Trash(ctx, alice, gone.ID); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := st.WriteArchive(ctx, &buf, alice); err != nil {
		t.Fatal(err)
	}
	files := unzip(t, buf.Bytes())

	var payload journal.ExportPayload
	if err := json.Unmarshal(files["journal.json"], &payload); err != nil {
		t.Fatalf("journal.json: %v", err)
	}
	want, err := st.Export(ctx, alice)
	if err != nil {
		t.Fatal(err)
	}
	if len(payload.Entries) != 1 || payload.Entries[0].ID != kept.ID || payload.Version != 1 || !payload.ExportedAt.Equal(want.ExportedAt) {
		t.Errorf("payload = %+v", payload)
	}
	md := "entries/2026-12-01-" + itoa(kept.ID) + ".md"
	if len(files[md]) == 0 {
		t.Errorf("missing %s; files: %v", md, keys(files))
	}
	stored, _, err := st.PhotoData(ctx, alice, pid, false)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(files["photos/"+itoa(pid)+".jpg"], stored) {
		t.Error("photo bytes differ from the stored JPEG")
	}
	if len(files) != 3 {
		t.Errorf("files = %v, want journal.json, one entry, one photo", keys(files))
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		isPhoto := f.Name == "photos/"+itoa(pid)+".jpg"
		if isPhoto && f.Method != zip.Store {
			t.Errorf("%s method = %d, want Store", f.Name, f.Method)
		}
		if !isPhoto && f.Method != zip.Deflate {
			t.Errorf("%s method = %d, want Deflate", f.Name, f.Method)
		}
	}
}

func keys(m map[string][]byte) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	return ks
}

func TestArchiveExportDownload(t *testing.T) {
	s := newServer(t)
	write(t, s, s.Alice.User.ID, localAt(2026, 12, 1, 12, 0), "Title", "Body.")

	rec := s.Do(t, s.Alice, httptest.NewRequest("GET", "/journal/archive/export", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/zip" {
		t.Errorf("Content-Type = %q", got)
	}
	if got := rec.Header().Get("Content-Disposition"); got != `attachment; filename="journal-export.zip"` {
		t.Errorf("Content-Disposition = %q", got)
	}
	if _, ok := unzip(t, rec.Body.Bytes())["journal.json"]; !ok {
		t.Error("zip has no journal.json")
	}

	anon := s.Do(t, nil, httptest.NewRequest("GET", "/journal/archive/export", nil))
	if anon.Code != http.StatusSeeOther {
		t.Errorf("anonymous = %d, want 303", anon.Code)
	}
}

func TestArchivePage(t *testing.T) {
	s := newServer(t)
	doc := s.Get(t, s.Alice, "/journal/archive")
	if got := htmlassert.Text(doc.MustHave("h1")); got != "Export & import" {
		t.Errorf("h1 = %q", got)
	}
	if got := htmlassert.Text(doc.MustHave(`a[href="/journal/archive/export"]`)); got != "Download archive" {
		t.Errorf("download link = %q", got)
	}
	form := doc.MustHave(`form[action="/journal/archive/import"]`)
	if v, _ := htmlassert.Attr(form, "enctype"); v != "multipart/form-data" {
		t.Errorf("import form enctype = %q", v)
	}
	file := doc.MustHave(`form[action="/journal/archive/import"] input[type="file"]`)
	if v, _ := htmlassert.Attr(file, "name"); v != "archive" {
		t.Errorf("file input name = %q", v)
	}
	s.Get(t, s.Alice, "/journal/").MustHave(`.journal-menu a[href="/journal/archive"]`)
}

// uploadArchive posts data as the "archive" file (no part when data is nil),
// with the session's CSRF token unless csrf is false.
func uploadArchive(t *testing.T, s *server, sess *apptest.Session, data []byte, csrf bool) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	if csrf {
		if err := mw.WriteField(web.CSRFFormField, s.CSRFToken(t, sess)); err != nil {
			t.Fatal(err)
		}
	}
	if data != nil {
		part, err := mw.CreateFormFile("archive", "journal-export.zip")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/journal/archive/import", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return s.Do(t, sess, req)
}

func TestArchiveImportUpload(t *testing.T) {
	s := newServer(t)
	alice, bob := s.Alice.User.ID, s.Bob.User.ID
	write(t, s, alice, localAt(2026, 12, 1, 12, 0), "One", "First.")
	write(t, s, alice, localAt(2026, 12, 2, 12, 0), "", "Second.", "tag")
	mkTemplate(t, s, alice, "Evening", "## Today", "")
	data := s.Do(t, s.Alice, httptest.NewRequest("GET", "/journal/archive/export", nil)).Body.Bytes()

	bobEntries := func() int {
		t.Helper()
		list, _, err := s.Store.List(context.Background(), bob, journal.ListFilter{})
		if err != nil {
			t.Fatal(err)
		}
		return len(list)
	}
	page := func(rec *httptest.ResponseRecorder, status int, sel, want string) {
		t.Helper()
		if rec.Code != status {
			t.Fatalf("status = %d, want %d: %s", rec.Code, status, rec.Body.String())
		}
		doc := htmlassert.Parse(t, rec.Body.String())
		if got := htmlassert.Text(doc.MustHave(sel)); got != want {
			t.Errorf("%s = %q, want %q", sel, got, want)
		}
		doc.MustHave(`form[action="/journal/archive/import"]`)
	}

	// Without the token the platform refuses the POST and nothing is imported.
	if rec := uploadArchive(t, s, s.Bob, data, false); rec.Code != http.StatusForbidden {
		t.Errorf("without CSRF = %d, want 403", rec.Code)
	}
	if n := bobEntries(); n != 0 {
		t.Errorf("Bob has %d entries after a refused POST", n)
	}

	page(uploadArchive(t, s, s.Bob, data, true), http.StatusOK, ".journal-notice", "Imported 2 entries and 1 template.")
	if n := bobEntries(); n != 2 {
		t.Errorf("Bob has %d entries, want 2", n)
	}
	page(uploadArchive(t, s, s.Bob, data, true), http.StatusOK, ".journal-notice",
		"Imported 0 entries and 0 templates. Skipped 3 already in your journal.")
	page(uploadArchive(t, s, s.Bob, nil, true), http.StatusUnprocessableEntity, ".journal-field-error", "Choose a Journal archive to import.")
	page(uploadArchive(t, s, s.Bob, []byte("just some text"), true), http.StatusUnprocessableEntity, ".journal-field-error", "That file isn't a Journal archive.")
}

// A failed export must not leave the browser with an empty download.
func TestArchiveExportFailureIsAnErrorPage(t *testing.T) {
	handle, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = handle.Close() })
	s := apptest.NewServer(t, journal.New(), journal.NewStore, apptest.WithDatabase(handle))
	dropEntries(t, handle)

	rec := s.Do(t, s.Alice, httptest.NewRequest("GET", "/journal/archive/export", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if got := rec.Header().Get("Content-Disposition"); got != "" {
		t.Errorf("Content-Disposition = %q, want none", got)
	}
	if got := rec.Header().Get("Content-Type"); got == "application/zip" {
		t.Errorf("Content-Type = %q", got)
	}
}

func dropEntries(t *testing.T, handle *sql.DB) {
	t.Helper()
	if _, err := handle.Exec(`DROP TABLE journal_entries`); err != nil {
		t.Fatal(err)
	}
}

// A browser sends an empty-filename part when no file was chosen.
func TestArchiveImportNoFileChosen(t *testing.T) {
	s := newServer(t)
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	if err := mw.WriteField(web.CSRFFormField, s.CSRFToken(t, s.Bob)); err != nil {
		t.Fatal(err)
	}
	part, err := mw.CreatePart(map[string][]string{
		"Content-Disposition": {`form-data; name="archive"; filename=""`},
		"Content-Type":        {"application/octet-stream"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = part
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/journal/archive/import", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := s.Do(t, s.Bob, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", rec.Code)
	}
	doc := htmlassert.Parse(t, rec.Body.String())
	if got := htmlassert.Text(doc.MustHave(".journal-field-error")); got != "Choose a Journal archive to import." {
		t.Errorf("error = %q", got)
	}
}
