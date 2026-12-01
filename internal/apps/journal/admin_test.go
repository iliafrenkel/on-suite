package journal_test

import (
	"context"
	"strings"
	"testing"

	"github.com/iliafrenkel/on-suite/internal/apps/journal"
)

func TestAdminStatsCountsOnly(t *testing.T) {
	st, alice, bob := newStore(t)
	ctx := context.Background()
	pin(st, at(2026, 12, 1, 3))
	mk := func(user int64, title, body string, words int) journal.Entry {
		e, err := st.Create(ctx, user, journal.EntryFields{Title: title, Body: body, At: at(2026, 12, 1, 3), Words: words})
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	mk(alice, "Secret title one", "confidential body alpha", 10)
	mk(alice, "Secret title two", "confidential body beta", 20)
	mk(bob, "Secret title three", "confidential body gamma", 5)
	gone := mk(bob, "Secret title four", "confidential body delta", 100)
	if err := st.Trash(ctx, bob, gone.ID); err != nil {
		t.Fatal(err)
	}

	stats, err := st.AdminStats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, s := range stats {
		got[s.Label] = s.Value
		for _, text := range []string{s.Value, s.Hint} {
			if strings.Contains(strings.ToLower(text), "secret") || strings.Contains(text, "confidential") {
				t.Errorf("stat %q leaks content: %q", s.Label, text)
			}
		}
	}
	want := map[string]string{"Users writing": "2", "Entries": "3", "In trash": "1", "Words": "35"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q (all: %v)", k, got[k], v, got)
		}
	}
}

func TestAdminStatsCountsPhotos(t *testing.T) {
	st, handle, alice, bob := newStoreDB(t)
	ctx := context.Background()
	pin(st, at(2026, 12, 1, 3))
	createWithPhotos(t, st, alice, journal.PhotoInput{ID: stage(t, st, alice)}, journal.PhotoInput{ID: stage(t, st, alice)})
	stage(t, st, bob)

	// Make the stored size known: 3 x 512 KiB images plus 3 x ~85 KiB thumbnails.
	if _, err := handle.Exec(`UPDATE journal_photos SET bytes = zeroblob(524288), thumb = zeroblob(87382)`); err != nil {
		t.Fatal(err)
	}
	stats, err := st.AdminStats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range stats {
		if s.Label == "Photos" {
			if s.Value != "3" || s.Hint != "1.8 MB stored" {
				t.Errorf("Photos = %q, %q; want 3, 1.8 MB stored", s.Value, s.Hint)
			}
			return
		}
	}
	t.Errorf("no Photos stat in %v", stats)
}

func TestAdminStatsCountsTemplates(t *testing.T) {
	st, alice, bob := newStore(t)
	ctx := context.Background()
	pin(st, at(2026, 12, 1, 3))
	for _, u := range []int64{alice, alice, bob} {
		if _, err := st.CreateTemplate(ctx, u, journal.TemplateFields{Name: "Secret name", Body: "confidential text"}); err != nil {
			t.Fatal(err)
		}
	}
	stats, err := st.AdminStats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for i, s := range stats {
		if s.Label == "Custom templates" {
			if s.Value != "3" || i == 0 || stats[i-1].Label != "Photos" {
				t.Errorf("Custom templates = %q after %q, want 3 after Photos", s.Value, stats[i-1].Label)
			}
			return
		}
	}
	t.Errorf("no Custom templates stat in %v", stats)
}
