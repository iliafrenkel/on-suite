package journal_test

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/iliafrenkel/on-suite/internal/apps/journal"
	"github.com/iliafrenkel/on-suite/internal/platform/app"
)

func TestExportPayload(t *testing.T) {
	st, alice, bob := newStore(t)
	ctx := context.Background()
	now := at(2026, 12, 5, 3)
	pin(st, now)

	lat, lng := -37.8136, 144.9631
	p1, p2 := stage(t, st, alice), stage(t, st, alice)
	// Created first but dated later, so oldest-first ordering is by entry_at.
	late, err := st.Create(ctx, alice, journal.EntryFields{
		Title: "Late", Body: "later body", Mood: "good", At: at(2026, 12, 3, 3), Date: "2026-12-03",
		Tags: []string{"work", "home"}, Words: 2, Place: "Melbourne", Lat: &lat, Lng: &lng,
		Photos: []journal.PhotoInput{{ID: p2, Caption: "second shown first"}, {ID: p1, Caption: "then this"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	early, err := st.Create(ctx, alice, journal.EntryFields{Body: "early body", At: at(2026, 12, 1, 3), Date: "2026-12-01", Words: 2})
	if err != nil {
		t.Fatal(err)
	}
	gone, err := st.Create(ctx, alice, journal.EntryFields{Body: "trashed", At: at(2026, 12, 2, 3), Date: "2026-12-02", Words: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Trash(ctx, alice, gone.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Create(ctx, bob, journal.EntryFields{Body: "bob", At: at(2026, 12, 1, 3), Date: "2026-12-01", Words: 1}); err != nil {
		t.Fatal(err)
	}
	for _, f := range []journal.TemplateFields{
		{Name: "Zebra", Body: "z"},
		{Name: "Evening", Body: "## Day", Tags: []string{"daily"}},
	} {
		if _, err := st.CreateTemplate(ctx, alice, f); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.CreateTemplate(ctx, bob, journal.TemplateFields{Name: "Bobs", Body: "b"}); err != nil {
		t.Fatal(err)
	}

	got, err := st.Export(ctx, alice)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != 1 || !got.ExportedAt.Equal(now) {
		t.Errorf("version/exported_at = %d, %v", got.Version, got.ExportedAt)
	}
	if len(got.Entries) != 2 {
		t.Fatalf("entries = %+v, want 2", got.Entries)
	}
	e0, e1 := got.Entries[0], got.Entries[1]
	if e0.ID != early.ID || e1.ID != late.ID {
		t.Fatalf("order = %d, %d; want %d, %d", e0.ID, e1.ID, early.ID, late.ID)
	}
	if e0.Body != "early body" || len(e0.Tags) != 0 || len(e0.Photos) != 0 || e0.Latitude != nil {
		t.Errorf("early = %+v", e0)
	}
	if e1.Title != "Late" || e1.Body != "later body" || e1.Mood != "good" || e1.EntryDate != "2026-12-03" ||
		!e1.EntryAt.Equal(at(2026, 12, 3, 3)) || e1.Location != "Melbourne" ||
		e1.Latitude == nil || *e1.Latitude != lat || e1.Longitude == nil || *e1.Longitude != lng ||
		!e1.CreatedAt.Equal(now) || !e1.UpdatedAt.Equal(now) {
		t.Errorf("late = %+v", e1)
	}
	if !reflect.DeepEqual(e1.Tags, []string{"home", "work"}) {
		t.Errorf("tags = %v", e1.Tags)
	}
	wantPhotos := []journal.ExportPhoto{
		{ID: p2, File: "photos/" + itoa(p2) + ".jpg", Caption: "second shown first", Position: 0},
		{ID: p1, File: "photos/" + itoa(p1) + ".jpg", Caption: "then this", Position: 1},
	}
	if !reflect.DeepEqual(e1.Photos, wantPhotos) {
		t.Errorf("photos = %+v, want %+v", e1.Photos, wantPhotos)
	}
	wantTemplates := []journal.ExportTemplate{
		{Name: "Evening", Body: "## Day", Tags: []string{"daily"}},
		{Name: "Zebra", Body: "z", Tags: []string{}},
	}
	if !reflect.DeepEqual(got.Templates, wantTemplates) {
		t.Errorf("templates = %+v, want %+v", got.Templates, wantTemplates)
	}
}

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestExportJSONShape(t *testing.T) {
	st, alice, _ := newStore(t)
	ctx := context.Background()
	pin(st, at(2026, 12, 5, 3))
	if _, err := st.Create(ctx, alice, journal.EntryFields{Body: "plain", At: at(2026, 12, 1, 3), Date: "2026-12-01", Words: 1}); err != nil {
		t.Fatal(err)
	}
	p, err := st.Export(ctx, alice)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"version", "exported_at", "entries", "templates"} {
		if _, ok := top[k]; !ok {
			t.Errorf("missing top-level key %q in %s", k, raw)
		}
	}
	var entries []map[string]json.RawMessage
	if err := json.Unmarshal(top["entries"], &entries); err != nil || len(entries) != 1 {
		t.Fatalf("entries = %s, err %v", top["entries"], err)
	}
	e := entries[0]
	for _, k := range []string{"latitude", "longitude"} {
		if _, ok := e[k]; ok {
			t.Errorf("entry has %q without coordinates", k)
		}
	}
	for _, k := range []string{"id", "title", "body", "mood", "entry_at", "entry_date", "location_name", "created_at", "updated_at"} {
		if _, ok := e[k]; !ok {
			t.Errorf("entry missing %q", k)
		}
	}
	if string(e["tags"]) != "[]" || string(e["photos"]) != "[]" {
		t.Errorf("tags = %s, photos = %s; want []", e["tags"], e["photos"])
	}
	if string(top["templates"]) != "[]" {
		t.Errorf("templates = %s, want []", top["templates"])
	}
}

func TestAppIsExporter(t *testing.T) {
	var a app.App = journal.New()
	ex, ok := a.(app.Exporter)
	if !ok {
		t.Fatal("journal.App is not an app.Exporter")
	}
	_, db, alice, _ := newStoreDB(t)
	v, err := ex.Export(context.Background(), db, alice)
	if err != nil {
		t.Fatal(err)
	}
	p, ok := v.(journal.ExportPayload)
	if !ok {
		t.Fatalf("Export returned %T", v)
	}
	if p.Version != 1 || p.Entries == nil || len(p.Entries) != 0 || p.Templates == nil || len(p.Templates) != 0 {
		t.Errorf("payload = %+v, want empty non-nil slices", p)
	}
	if time.Since(p.ExportedAt) > time.Minute {
		t.Errorf("ExportedAt = %v, want about now", p.ExportedAt)
	}
}
