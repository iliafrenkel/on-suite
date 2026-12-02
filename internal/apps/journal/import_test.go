package journal_test

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"testing"
	"time"

	"github.com/iliafrenkel/on-suite/internal/apps/journal"
)

// archiveOf is user's journal as an archive ZIP.
func archiveOf(t *testing.T, st *journal.Store, user int64) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := st.WriteArchive(context.Background(), &buf, user); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// zipOf packs files into a ZIP.
func zipOf(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range files {
		f, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// importInto reads data as an archive and imports it for user.
func importInto(st *journal.Store, user int64, data []byte) (journal.ImportResult, error) {
	in, err := journal.ReadArchive(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return journal.ImportResult{}, err
	}
	return st.ImportArchive(context.Background(), user, in)
}

// rowCounts is how many entries, templates and photos the database holds,
// everybody's together.
func rowCounts(t *testing.T, handle *sql.DB) [3]int {
	t.Helper()
	var out [3]int
	for i, table := range []string{"journal_entries", "journal_templates", "journal_photos"} {
		if err := handle.QueryRow(`SELECT count(*) FROM ` + table).Scan(&out[i]); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// stagePhoto stores a w x h photo for user and returns its id.
func stagePhoto(t *testing.T, st *journal.Store, user int64, w, h int) int64 {
	t.Helper()
	p, err := journal.ProcessPhoto(quadrantJPEG(t, w, h), time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	ph, err := st.AddPhoto(context.Background(), user, p)
	if err != nil {
		t.Fatal(err)
	}
	return ph.ID
}

// aliceJournal fills alice's journal: three entries (one with two captioned
// photos, one with a mood, place and coordinates), a trashed one and two
// templates. It returns the number of live entries.
func aliceJournal(t *testing.T, st *journal.Store, alice int64) int {
	t.Helper()
	ctx := context.Background()
	lat, lng := -37.8136, 144.9631
	p1, p2 := stagePhoto(t, st, alice, 64, 48), stagePhoto(t, st, alice, 30, 90)
	entries := []journal.EntryFields{
		{Title: "Pier", Body: "Walked to the pier.\n\nCold wind.", Mood: "good",
			At: time.Date(2026, 11, 28, 12, 30, 15, 0, time.Local).UTC(), Tags: []string{"walks", "sea"}, Words: 6,
			Place: "St Kilda", Lat: &lat, Lng: &lng,
			Photos: []journal.PhotoInput{{ID: p2, Caption: "Gulls"}, {ID: p1, Caption: "The [pier]"}}},
		{Body: "Quiet day.", At: time.Date(2026, 11, 29, 12, 0, 0, 0, time.Local).UTC(), Words: 2},
		{Title: "Rain", Body: "It rained.", Mood: "low", At: time.Date(2026, 11, 30, 12, 5, 0, 0, time.Local).UTC(),
			Tags: []string{"weather"}, Words: 2, Place: "Home"},
	}
	for _, f := range entries {
		f.Date = f.At.In(time.Local).Format("2006-01-02")
		if _, err := st.Create(ctx, alice, f); err != nil {
			t.Fatal(err)
		}
	}
	gone, err := st.Create(ctx, alice, journal.EntryFields{Body: "Trashed.", At: at(2026, 11, 27, 3), Date: "2026-11-27", Words: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Trash(ctx, alice, gone.ID); err != nil {
		t.Fatal(err)
	}
	for _, f := range []journal.TemplateFields{
		{Name: "Evening", Body: "## Today", Tags: []string{"daily"}},
		{Name: "Gratitude", Body: "Three things:"},
	} {
		if _, err := st.CreateTemplate(ctx, alice, f); err != nil {
			t.Fatal(err)
		}
	}
	return len(entries)
}

func TestImportRoundTrip(t *testing.T) {
	st, handle, alice, bob := newStoreDB(t)
	ctx := context.Background()
	pin(st, at(2026, 12, 2, 3))
	n := aliceJournal(t, st, alice)
	before, err := st.Export(ctx, alice)
	if err != nil {
		t.Fatal(err)
	}
	beforeRows := rowCounts(t, handle)

	res, err := importInto(st, bob, archiveOf(t, st, alice))
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if want := (journal.ImportResult{Entries: n, Templates: 2}); res != want {
		t.Errorf("result = %+v, want %+v", res, want)
	}

	after, err := st.Export(ctx, alice)
	if err != nil {
		t.Fatal(err)
	}
	if !jsonEqual(t, before, after) {
		t.Error("Alice's journal changed")
	}
	got, err := st.Export(ctx, bob)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Entries) != n {
		t.Fatalf("Bob has %d entries, want %d", len(got.Entries), n)
	}
	for i, w := range before.Entries {
		g := got.Entries[i]
		if g.ID == w.ID {
			t.Errorf("entry %d kept its id %d", i+1, g.ID)
		}
		if g.Title != w.Title || g.Body != w.Body || g.Mood != w.Mood || g.Location != w.Location ||
			!g.EntryAt.Equal(w.EntryAt) || g.EntryDate != w.EntryDate ||
			!jsonEqual(t, g.Tags, w.Tags) || !jsonEqual(t, g.Latitude, w.Latitude) || !jsonEqual(t, g.Longitude, w.Longitude) {
			t.Errorf("entry %d = %+v, want %+v", i+1, g, w)
		}
		if len(g.Photos) != len(w.Photos) {
			t.Errorf("entry %d has %d photos, want %d", i+1, len(g.Photos), len(w.Photos))
			continue
		}
		for j, wp := range w.Photos {
			gp := g.Photos[j]
			if gp.ID == wp.ID || gp.Caption != wp.Caption || gp.Position != j {
				t.Errorf("entry %d photo %d = %+v, want caption %q at %d with a new id", i+1, j, gp, wp.Caption, j)
			}
			wantBytes, _, err := st.PhotoData(ctx, alice, wp.ID, false)
			if err != nil {
				t.Fatal(err)
			}
			gotBytes, _, err := st.PhotoData(ctx, bob, gp.ID, false)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(gotBytes, wantBytes) {
				t.Errorf("entry %d photo %d bytes differ", i+1, j)
			}
			thumb, _, err := st.PhotoData(ctx, bob, gp.ID, true)
			if err != nil {
				t.Fatal(err)
			}
			decodeJPEG(t, thumb)
		}
	}
	if !jsonEqual(t, got.Templates, before.Templates) {
		t.Errorf("templates = %+v, want %+v", got.Templates, before.Templates)
	}
	if rows := rowCounts(t, handle); rows[0] != beforeRows[0]+n || rows[1] != beforeRows[1]+2 || rows[2] != beforeRows[2]+2 {
		t.Errorf("rows = %v, before %v", rows, beforeRows)
	}
}

func jsonEqual(t *testing.T, a, b any) bool {
	t.Helper()
	ja, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	jb, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	return bytes.Equal(ja, jb)
}

func TestImportTwiceSkips(t *testing.T) {
	st, handle, alice, bob := newStoreDB(t)
	ctx := context.Background()
	pin(st, at(2026, 12, 2, 3))
	n := aliceJournal(t, st, alice)
	data := archiveOf(t, st, alice)
	if _, err := importInto(st, bob, data); err != nil {
		t.Fatal(err)
	}
	rows := rowCounts(t, handle)

	res, err := importInto(st, bob, data)
	if err != nil {
		t.Fatal(err)
	}
	if want := (journal.ImportResult{Skipped: n + 2}); res != want {
		t.Errorf("second import = %+v, want %+v", res, want)
	}
	if got := rowCounts(t, handle); got != rows {
		t.Errorf("rows = %v after a second import, want %v", got, rows)
	}

	// A trashed copy is not a duplicate.
	list, _, err := st.List(ctx, bob, journal.ListFilter{})
	if err != nil || len(list) != n {
		t.Fatalf("Bob's list = %d entries, %v", len(list), err)
	}
	if err := st.Trash(ctx, bob, list[0].ID); err != nil {
		t.Fatal(err)
	}
	res, err = importInto(st, bob, data)
	if err != nil {
		t.Fatal(err)
	}
	if want := (journal.ImportResult{Entries: 1, Skipped: n + 1}); res != want {
		t.Errorf("import after trashing one = %+v, want %+v", res, want)
	}
}

func TestImportRejects(t *testing.T) {
	st, handle, alice, bob := newStoreDB(t)
	ctx := context.Background()
	pin(st, at(2026, 12, 2, 3))
	aliceJournal(t, st, alice)
	base := unzip(t, archiveOf(t, st, alice))
	var payload journal.ExportPayload
	if err := json.Unmarshal(base["journal.json"], &payload); err != nil {
		t.Fatal(err)
	}
	photo := payload.Entries[0].Photos[0].File

	// with is the archive with name replaced by data (nil removes it).
	with := func(name string, data []byte) []byte {
		files := map[string][]byte{}
		for k, v := range base {
			files[k] = v
		}
		if data == nil {
			delete(files, name)
		} else {
			files[name] = data
		}
		return zipOf(t, files)
	}
	// edited is the archive with journal.json changed by edit.
	edited := func(edit func(*journal.ExportPayload)) []byte {
		var p journal.ExportPayload
		if err := json.Unmarshal(base["journal.json"], &p); err != nil {
			t.Fatal(err)
		}
		edit(&p)
		data, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		return with("journal.json", data)
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}

	const (
		notArchive = "That file isn't a Journal archive."
		badPhoto   = "A photo in the archive is missing or isn't valid."
	)
	cases := []struct {
		name  string
		data  []byte
		want  string
		limit int64 // total photo budget, when not 0
	}{
		// The budget fits the first photo but not the second.
		{name: "photos over the total budget", data: with("unused", nil), want: badPhoto, limit: int64(len(base[photo]))},
		{"not a zip", []byte("hello, not a zip"), notArchive, 0},
		{"no journal.json", with("journal.json", nil), notArchive, 0},
		{"broken json", with("journal.json", []byte("{")), notArchive, 0},
		{"newer version", edited(func(p *journal.ExportPayload) { p.Version = 2 }), "This archive was made by a newer version of ON Journal.", 0},
		{"empty body", edited(func(p *journal.ExportPayload) { p.Entries[1].Body = "  " }), "Entry 2 in the archive isn't valid: Write something first.", 0},
		{"zero entry_at", edited(func(p *journal.ExportPayload) { p.Entries[1].EntryAt = time.Time{} }), "Entry 2 in the archive isn't valid: Pick a valid date.", 0},
		{"bad mood", edited(func(p *journal.ExportPayload) { p.Entries[0].Mood = "meh" }), "Entry 1 in the archive isn't valid: Pick one of the moods.", 0},
		{"first bad field wins", edited(func(p *journal.ExportPayload) { p.Entries[2].Body = ""; p.Entries[2].Mood = "meh" }), "Entry 3 in the archive isn't valid: Write something first.", 0},
		{"template without a name", edited(func(p *journal.ExportPayload) { p.Templates[0].Name = "" }), "Template 1 in the archive isn't valid: Give the template a name.", 0},
		{"photo missing", with(photo, nil), badPhoto, 0},
		{"photo outside photos/", edited(func(p *journal.ExportPayload) { p.Entries[0].Photos[0].File = "journal.json" }), badPhoto, 0},
		{"png photo", with(photo, pngBuf.Bytes()), badPhoto, 0},
		{"3 MB photo", with(photo, append(quadrantJPEG(t, 8, 8), make([]byte, 3<<20)...)), badPhoto, 0},
		{"photo listed twice", edited(func(p *journal.ExportPayload) {
			p.Entries[0].Photos[1].File = p.Entries[0].Photos[0].File
		}), badPhoto, 0},
	}
	rows := rowCounts(t, handle)
	for _, c := range cases {
		restore := func() {}
		if c.limit != 0 {
			restore = journal.SetArchivePhotoLimit(c.limit)
		}
		_, err := importInto(st, bob, c.data)
		restore()
		var ie *journal.ImportError
		if !errors.As(err, &ie) {
			t.Errorf("%s: err = %v, want *ImportError", c.name, err)
			continue
		}
		if ie.Message != c.want {
			t.Errorf("%s: message = %q, want %q", c.name, ie.Message, c.want)
		}
		if !errors.Is(err, journal.ErrInvalid) {
			t.Errorf("%s: error does not wrap ErrInvalid", c.name)
		}
		if got := rowCounts(t, handle); got != rows {
			t.Errorf("%s: rows = %v, want %v unchanged", c.name, got, rows)
		}
	}
	if list, _, _ := st.List(ctx, bob, journal.ListFilter{}); len(list) != 0 {
		t.Errorf("Bob has %d entries after refused imports", len(list))
	}
}
