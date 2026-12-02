package journal

import (
	"testing"
	"time"
)

func TestEntryMarkdown(t *testing.T) {
	lat, lng := -37.8136, 144.9631
	e := ExportEntry{
		ID: 3, Title: `On the "train"`, Body: "Line one\n\nLine two", Mood: "steady",
		EntryAt:   time.Date(2026, 12, 1, 21, 12, 0, 0, time.Local).UTC(),
		EntryDate: "2026-12-01", Location: "Train home", Latitude: &lat, Longitude: &lng,
		Tags: []string{"reading", "commute"},
		Photos: []ExportPhoto{
			{ID: 7, File: "photos/7.jpg", Caption: "Sea"},
			{ID: 8, File: "photos/8.jpg", Caption: "a [b]"},
		},
	}
	want := "---\n" +
		"date: 2026-12-01\n" +
		"time: \"21:12\"\n" +
		"title: \"On the \\\"train\\\"\"\n" +
		"mood: steady\n" +
		"tags: [\"reading\", \"commute\"]\n" +
		"location: \"Train home\"\n" +
		"coordinates: [-37.8136, 144.9631]\n" +
		"---\n\n" +
		"Line one\n\nLine two\n\n" +
		"![Sea](../photos/7.jpg)\n\n" +
		"![a [b\\]](../photos/8.jpg)\n"
	if got := entryMarkdown(e); got != want {
		t.Errorf("entryMarkdown =\n%q\nwant\n%q", got, want)
	}

	bare := ExportEntry{ID: 4, Body: "Just words.", EntryAt: time.Date(2026, 12, 2, 7, 5, 0, 0, time.Local).UTC(), EntryDate: "2026-12-02"}
	wantBare := "---\ndate: 2026-12-02\ntime: \"07:05\"\n---\n\nJust words.\n"
	if got := entryMarkdown(bare); got != wantBare {
		t.Errorf("bare entryMarkdown = %q, want %q", got, wantBare)
	}
}
