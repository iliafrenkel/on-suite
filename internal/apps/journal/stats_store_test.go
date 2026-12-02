package journal_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/iliafrenkel/on-suite/internal/apps/journal"
)

// writeFields saves an entry with a mood and word count at a local time.
func writeFields(t *testing.T, s *server, user int64, at time.Time, mood string, words int) journal.Entry {
	t.Helper()
	e, err := s.Store.Create(context.Background(), user, journal.EntryFields{
		Body: "x", At: at.UTC(), Date: at.In(time.Local).Format("2006-01-02"), Mood: mood, Words: words,
	})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestDayCounts(t *testing.T) {
	s := newServer(t)
	ctx := context.Background()
	alice, bob := s.Alice.User.ID, s.Bob.User.ID
	write(t, s, alice, localAt(2026, 11, 11, 9, 0), "", "a")
	write(t, s, alice, localAt(2026, 11, 11, 20, 0), "", "b")
	write(t, s, alice, localAt(2026, 11, 28, 12, 0), "", "c")
	write(t, s, alice, localAt(2026, 12, 1, 12, 0), "", "d")
	gone := write(t, s, alice, localAt(2026, 11, 11, 12, 0), "", "trashed")
	write(t, s, bob, localAt(2026, 11, 11, 12, 0), "", "bob")
	if err := s.Store.Trash(ctx, alice, gone.ID); err != nil {
		t.Fatal(err)
	}
	got, err := s.Store.DayCounts(ctx, alice, "2026-11-01", "2026-11-30")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"2026-11-11": 2, "2026-11-28": 1}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("DayCounts = %v, want %v", got, want)
	}
}

func TestDailyWords(t *testing.T) {
	s := newServer(t)
	ctx := context.Background()
	alice := s.Alice.User.ID
	writeFields(t, s, alice, localAt(2026, 12, 1, 12, 0), "", 30)
	writeFields(t, s, alice, localAt(2026, 11, 11, 9, 0), "", 100)
	writeFields(t, s, alice, localAt(2026, 11, 11, 20, 0), "", 20)
	gone := writeFields(t, s, alice, localAt(2026, 11, 20, 12, 0), "", 999)
	writeFields(t, s, s.Bob.User.ID, localAt(2026, 11, 11, 12, 0), "", 5)
	if err := s.Store.Trash(ctx, alice, gone.ID); err != nil {
		t.Fatal(err)
	}
	got, err := s.Store.DailyWords(ctx, alice)
	if err != nil {
		t.Fatal(err)
	}
	want := []journal.DayWords{{Date: "2026-11-11", Words: 120}, {Date: "2026-12-01", Words: 30}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("DailyWords = %v, want %v", got, want)
	}
}

func TestMoodCounts(t *testing.T) {
	s := newServer(t)
	ctx := context.Background()
	alice := s.Alice.User.ID
	writeFields(t, s, alice, localAt(2026, 10, 5, 12, 0), "good", 1)
	writeFields(t, s, alice, localAt(2026, 11, 5, 12, 0), "good", 1)
	writeFields(t, s, alice, localAt(2026, 11, 6, 12, 0), "low", 1)
	writeFields(t, s, alice, localAt(2026, 11, 7, 12, 0), "", 1)
	writeFields(t, s, s.Bob.User.ID, localAt(2026, 11, 7, 12, 0), "good", 1)
	gone := writeFields(t, s, alice, localAt(2026, 11, 8, 12, 0), "low", 1)
	if err := s.Store.Trash(ctx, alice, gone.ID); err != nil {
		t.Fatal(err)
	}
	got, err := s.Store.MoodCounts(ctx, alice, "2026-11-01", "2026-11-30")
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]int{"good": 1, "low": 1}; !reflect.DeepEqual(got, want) {
		t.Errorf("ranged = %v, want %v", got, want)
	}
	got, err = s.Store.MoodCounts(ctx, alice, "", "2026-12-31")
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]int{"good": 2, "low": 1}; !reflect.DeepEqual(got, want) {
		t.Errorf("all = %v, want %v", got, want)
	}
}

func TestEntryTotals(t *testing.T) {
	s := newServer(t)
	ctx := context.Background()
	alice := s.Alice.User.ID
	if got, err := s.Store.EntryTotals(ctx, alice, "2026-11-30"); err != nil || got != (journal.EntryTotals{}) {
		t.Fatalf("empty = %+v, %v", got, err)
	}
	writeFields(t, s, alice, localAt(2026, 11, 5, 12, 0), "", 40)
	writeFields(t, s, alice, localAt(2026, 11, 6, 12, 0), "", 60)
	writeFields(t, s, s.Bob.User.ID, localAt(2026, 11, 6, 12, 0), "", 7)
	gone := writeFields(t, s, alice, localAt(2026, 11, 8, 12, 0), "", 500)
	if err := s.Store.Trash(ctx, alice, gone.ID); err != nil {
		t.Fatal(err)
	}
	writeFields(t, s, alice, localAt(2026, 12, 2, 12, 0), "", 900) // future
	got, err := s.Store.EntryTotals(ctx, alice, "2026-11-30")
	if err != nil || got != (journal.EntryTotals{Entries: 2, Words: 100}) {
		t.Errorf("EntryTotals = %+v, %v", got, err)
	}
}

func TestOnThisDay(t *testing.T) {
	s := newServer(t)
	ctx := context.Background()
	alice := s.Alice.User.ID
	if _, ok, err := s.Store.OnThisDay(ctx, alice, "2026-12-01"); err != nil || ok {
		t.Fatalf("empty = %v, %v", ok, err)
	}
	write(t, s, alice, localAt(2024, 12, 1, 12, 0), "", "old")
	write(t, s, alice, localAt(2025, 12, 1, 9, 0), "", "morning")
	late := write(t, s, alice, localAt(2025, 12, 1, 21, 0), "", "evening", "tagged")
	write(t, s, alice, localAt(2026, 12, 1, 12, 0), "", "today")
	got, ok, err := s.Store.OnThisDay(ctx, alice, "2026-12-01")
	if err != nil || !ok || got.ID != late.ID {
		t.Fatalf("OnThisDay = %+v, %v, %v; want %d", got, ok, err, late.ID)
	}
	if len(got.Tags) != 1 || got.Tags[0] != "tagged" {
		t.Errorf("tags = %v", got.Tags)
	}

	// Only this year's, a trashed one and Bob's: nothing.
	write(t, s, s.Bob.User.ID, localAt(2023, 6, 1, 12, 0), "", "bob")
	gone := write(t, s, alice, localAt(2023, 6, 1, 12, 0), "", "gone")
	write(t, s, alice, localAt(2026, 6, 1, 12, 0), "", "this year")
	if err := s.Store.Trash(ctx, alice, gone.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.Store.OnThisDay(ctx, alice, "2026-06-01"); err != nil || ok {
		t.Errorf("June = %v, %v; want none", ok, err)
	}
}

func TestOnThisDayLeap(t *testing.T) {
	s := newServer(t)
	ctx := context.Background()
	alice := s.Alice.User.ID
	leap := write(t, s, alice, localAt(2024, 2, 29, 12, 0), "", "leap day")
	for today, want := range map[string]bool{
		"2025-02-28": true, "2028-02-29": true, "2028-02-28": false, "2025-03-01": false,
	} {
		got, ok, err := s.Store.OnThisDay(ctx, alice, today)
		if err != nil || ok != want || (ok && got.ID != leap.ID) {
			t.Errorf("today %s: %+v, %v, %v; want found=%v", today, got, ok, err, want)
		}
	}
}

func TestListFiltersByDate(t *testing.T) {
	s := newServer(t)
	ctx := context.Background()
	alice := s.Alice.User.ID
	writeFields(t, s, alice, localAt(2026, 11, 11, 9, 0), "good", 1)
	writeFields(t, s, alice, localAt(2026, 11, 11, 10, 0), "low", 1)
	writeFields(t, s, alice, localAt(2026, 11, 12, 10, 0), "good", 1)
	count := func(f journal.ListFilter) int {
		list, _, err := s.Store.List(ctx, alice, f)
		if err != nil {
			t.Fatal(err)
		}
		return len(list)
	}
	if n := count(journal.ListFilter{Date: "2026-11-11"}); n != 2 {
		t.Errorf("date = %d, want 2", n)
	}
	if n := count(journal.ListFilter{Date: "nope"}); n != 3 {
		t.Errorf("bad date = %d, want 3", n)
	}
	if n := count(journal.ListFilter{Date: "2026-11-11", Mood: "good"}); n != 1 {
		t.Errorf("date+mood = %d, want 1", n)
	}
}
