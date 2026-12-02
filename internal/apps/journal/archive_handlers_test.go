package journal_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/iliafrenkel/on-suite/internal/apps/journal"
	"github.com/iliafrenkel/on-suite/internal/htmlassert"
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
