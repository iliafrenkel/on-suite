package journal_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/iliafrenkel/on-suite/internal/apps/journal"
)

func TestPromptsList(t *testing.T) {
	ps := journal.Prompts()
	if len(ps) != 60 {
		t.Fatalf("len = %d, want 60", len(ps))
	}
	seen := map[string]bool{}
	for i, p := range ps {
		if p == "" || p != strings.TrimSpace(p) {
			t.Errorf("prompt %d is empty or untrimmed: %q", i, p)
		}
		if n := utf8.RuneCountInString(p); n > 90 {
			t.Errorf("prompt %d is %d runes: %q", i, n, p)
		}
		if !strings.HasSuffix(p, "?") && !strings.HasSuffix(p, ".") {
			t.Errorf("prompt %d does not end in ? or .: %q", i, p)
		}
		if seen[p] {
			t.Errorf("prompt %d is a duplicate: %q", i, p)
		}
		seen[p] = true
	}
	ps[0] = "changed"
	if journal.Prompts()[0] == "changed" {
		t.Error("Prompts returns the shared list, not a copy")
	}
}

func TestPickPrompt(t *testing.T) {
	zero := func(int) int { return 0 }
	if got := journal.PickPrompt([]int{0, 1}, zero); got != 2 {
		t.Errorf("exclude 0,1 → %d, want 2", got)
	}
	var all []int
	for i := 0; i < 60; i++ {
		if i != 7 {
			all = append(all, i)
		}
	}
	for r := 0; r < 5; r++ {
		if got := journal.PickPrompt(all, func(n int) int { return r % n }); got != 7 {
			t.Errorf("all but 7 → %d", got)
		}
	}
	every := make([]int, 60)
	for i := range every {
		every[i] = i
	}
	for r := 0; r < 60; r++ {
		if got := journal.PickPrompt(every, func(n int) int { return r % n }); got == 59 || got < 0 || got > 59 {
			t.Errorf("all excluded → %d", got)
		}
	}
	if got := journal.PickPrompt([]int{-3, 99}, zero); got != 0 {
		t.Errorf("out-of-range excludes → %d, want 0", got)
	}
}

func TestStarters(t *testing.T) {
	want := []journal.Starter{
		{Key: "evening", Name: "Evening Check-in", Body: "## What went well\n\n\n## What challenged me\n\n\n## One thing for tomorrow\n"},
		{Key: "morning", Name: "Morning Pages", Body: "## What's on my mind\n\n\n## Top focus for today\n"},
		{Key: "three-good-things", Name: "Three Good Things", Body: "Three good things from today, and why they happened.\n\n1. \n2. \n3. \n"},
		{Key: "weekly", Name: "Weekly Reflection", Body: "## Highlights\n\n\n## Lessons\n\n\n## Looking ahead\n"},
	}
	got := journal.Starters()
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("starter %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	got[0].Name = "changed"
	if journal.Starters()[0].Name == "changed" {
		t.Error("Starters returns the shared list, not a copy")
	}
	if s, ok := journal.StarterByKey("weekly"); !ok || s.Name != "Weekly Reflection" {
		t.Errorf("StarterByKey(weekly) = %+v, %v", s, ok)
	}
	if _, ok := journal.StarterByKey("nope"); ok {
		t.Error("StarterByKey(nope) found something")
	}
}
