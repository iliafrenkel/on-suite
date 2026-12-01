package journal_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/iliafrenkel/on-suite/internal/apps/journal"
	"github.com/iliafrenkel/on-suite/internal/apptest"
	"github.com/iliafrenkel/on-suite/internal/platform/auth"
	"github.com/iliafrenkel/on-suite/internal/platform/db"
)

// newStore is a migrated database with two users and a store on it.
func newStore(t *testing.T) (*journal.Store, int64, int64) {
	t.Helper()
	st, _, alice, bob := newStoreDB(t)
	return st, alice, bob
}

// newStoreDB is newStore plus the handle, for tests that look at tables.
func newStoreDB(t *testing.T) (*journal.Store, *sql.DB, int64, int64) {
	t.Helper()
	ctx := context.Background()

	handle, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = handle.Close() })

	migrations, err := db.Collect(auth.Namespace, auth.Migrations())
	if err != nil {
		t.Fatal(err)
	}
	appMigrations, err := db.Collect(journal.ID, journal.Migrations())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Apply(ctx, handle, append(migrations, appMigrations...)); err != nil {
		t.Fatal(err)
	}

	users := auth.NewStore(handle)
	alice, err := users.CreateUser(ctx, "alice", apptest.PasswordHash, true)
	if err != nil {
		t.Fatal(err)
	}
	bob, err := users.CreateUser(ctx, "bob", apptest.PasswordHash, false)
	if err != nil {
		t.Fatal(err)
	}
	return journal.NewStore(handle), handle, alice.ID, bob.ID
}

func TestSchemaHasTheJournalTables(t *testing.T) {
	_, handle, _, _ := newStoreDB(t)
	for _, name := range []string{"journal_entries", "journal_tags", "journal_entry_tags", "journal_search"} {
		var got string
		err := handle.QueryRow(`SELECT name FROM sqlite_master WHERE name = ?`, name).Scan(&got)
		if err != nil {
			t.Errorf("table %s: %v", name, err)
		}
	}
}

func TestNowIsTheStoreClock(t *testing.T) {
	st, alice, bob := newStore(t)
	if alice == bob || alice == 0 {
		t.Fatalf("users = %d, %d, want two distinct ids", alice, bob)
	}
	want := time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)
	st.SetClock(func() time.Time { return want })
	if got := st.Now(); !got.Equal(want) {
		t.Errorf("Now() = %v, want %v", got, want)
	}
}

func at(y int, m time.Month, d, h int) time.Time { return time.Date(y, m, d, h, 0, 0, 0, time.UTC) }

func pin(st *journal.Store, t time.Time) { st.SetClock(func() time.Time { return t }) }

func TestCreateAndReadBack(t *testing.T) {
	st, alice, _ := newStore(t)
	ctx := context.Background()
	now := at(2026, 12, 1, 3)
	pin(st, now)
	// 20:00 UTC on 30 Nov is already 1 Dec in Melbourne.
	f := journal.EntryFields{
		Title: "Hello", Body: "one two three", At: at(2026, 11, 30, 20),
		Date: "2026-12-01", Tags: []string{"a", "b"}, Words: 3,
	}
	made, err := st.Create(ctx, alice, f)
	if err != nil {
		t.Fatal(err)
	}
	got, err := st.Entry(ctx, alice, made.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantDate := f.At.In(time.Local).Format("2006-01-02")
	if got.Title != "Hello" || got.Body != "one two three" || got.Words != 3 ||
		!got.At.Equal(f.At) || got.Date != wantDate || got.UserID != alice ||
		got.DeletedAt != nil || len(got.Tags) != 2 || got.Tags[0] != "a" || got.Tags[1] != "b" {
		t.Errorf("round trip = %+v", got)
	}
	if wantDate != "2026-12-01" {
		t.Errorf("date = %s, want the local day 2026-12-01", wantDate)
	}
	if !got.CreatedAt.Equal(now) || !got.UpdatedAt.Equal(now) {
		t.Errorf("created/updated = %v/%v, want %v", got.CreatedAt, got.UpdatedAt, now)
	}
}

func TestUpdateChangesDayAndTags(t *testing.T) {
	st, alice, _ := newStore(t)
	ctx := context.Background()
	pin(st, at(2026, 12, 1, 3))
	made, err := st.Create(ctx, alice, journal.EntryFields{Body: "x", At: at(2026, 12, 1, 3), Tags: []string{"a", "b"}, Words: 1})
	if err != nil {
		t.Fatal(err)
	}
	later := at(2026, 12, 1, 5)
	pin(st, later)
	earlier := at(2026, 11, 20, 3)
	got, err := st.Update(ctx, alice, made.ID, journal.EntryFields{Body: "y z", At: earlier, Tags: []string{"b", "c"}, Words: 2})
	if err != nil {
		t.Fatal(err)
	}
	if got.Date != earlier.In(time.Local).Format("2006-01-02") || got.Words != 2 || got.Body != "y z" {
		t.Errorf("updated = %+v", got)
	}
	if !got.UpdatedAt.Equal(later) || !got.CreatedAt.Equal(made.CreatedAt) {
		t.Errorf("created/updated = %v/%v", got.CreatedAt, got.UpdatedAt)
	}
	tags, err := st.Tags(ctx, alice)
	if err != nil {
		t.Fatal(err)
	}
	if len(tags) != 2 || tags[0] != "b" || tags[1] != "c" {
		t.Errorf("Tags() = %v, want [b c]", tags)
	}
}

func TestEntryIsOwnerScoped(t *testing.T) {
	st, alice, bob := newStore(t)
	ctx := context.Background()
	pin(st, at(2026, 12, 1, 3))
	made, err := st.Create(ctx, alice, journal.EntryFields{Body: "mine", At: at(2026, 12, 1, 3), Words: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Entry(ctx, bob, made.ID); !errors.Is(err, journal.ErrNotFound) {
		t.Errorf("Entry as bob = %v, want ErrNotFound", err)
	}
	if _, err := st.Update(ctx, bob, made.ID, journal.EntryFields{Body: "x", At: at(2026, 12, 1, 3), Words: 1}); !errors.Is(err, journal.ErrNotFound) {
		t.Errorf("Update as bob = %v, want ErrNotFound", err)
	}
	if got, _ := st.Entry(ctx, alice, made.ID); got.Body != "mine" {
		t.Errorf("body = %q, bob's update leaked", got.Body)
	}
}

func TestTrashedEntryIsNotFound(t *testing.T) {
	st, handle, alice, _ := newStoreDB(t)
	ctx := context.Background()
	pin(st, at(2026, 12, 1, 3))
	made, err := st.Create(ctx, alice, journal.EntryFields{Body: "x", At: at(2026, 12, 1, 3), Words: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := handle.Exec(`UPDATE journal_entries SET deleted_at = ? WHERE id = ?`, "2026-12-01T03:00:00.000000000Z", made.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Entry(ctx, alice, made.ID); !errors.Is(err, journal.ErrNotFound) {
		t.Errorf("Entry = %v, want ErrNotFound", err)
	}
	if _, err := st.Update(ctx, alice, made.ID, journal.EntryFields{Body: "y", At: at(2026, 12, 1, 3), Words: 1}); !errors.Is(err, journal.ErrNotFound) {
		t.Errorf("Update = %v, want ErrNotFound", err)
	}
}

func TestTagsOnlyFromLiveEntries(t *testing.T) {
	st, handle, alice, _ := newStoreDB(t)
	ctx := context.Background()
	pin(st, at(2026, 12, 1, 3))
	live, err := st.Create(ctx, alice, journal.EntryFields{Body: "l", At: at(2026, 12, 1, 3), Tags: []string{"y"}, Words: 1})
	if err != nil {
		t.Fatal(err)
	}
	gone, err := st.Create(ctx, alice, journal.EntryFields{Body: "g", At: at(2026, 12, 1, 3), Tags: []string{"x", "y"}, Words: 1})
	if err != nil {
		t.Fatal(err)
	}
	_ = live
	if _, err := handle.Exec(`UPDATE journal_entries SET deleted_at = ? WHERE id = ?`, "2026-12-01T03:00:00.000000000Z", gone.ID); err != nil {
		t.Fatal(err)
	}
	tags, err := st.Tags(ctx, alice)
	if err != nil {
		t.Fatal(err)
	}
	if len(tags) != 1 || tags[0] != "y" {
		t.Errorf("Tags() = %v, want [y]", tags)
	}
	var n int
	if err := handle.QueryRow(`SELECT COUNT(*) FROM journal_tags WHERE name = 'x'`).Scan(&n); err != nil || n != 1 {
		t.Errorf("journal_tags rows for x = %d (%v), want 1", n, err)
	}
}

func TestTagsAreIndexed(t *testing.T) {
	st, handle, alice, _ := newStoreDB(t)
	ctx := context.Background()
	pin(st, at(2026, 12, 1, 3))
	match := func(word string) []int64 {
		t.Helper()
		rows, err := handle.Query(`SELECT rowid FROM journal_search WHERE journal_search MATCH ?`, word)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = rows.Close() }()
		var ids []int64
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				t.Fatal(err)
			}
			ids = append(ids, id)
		}
		return ids
	}
	made, err := st.Create(ctx, alice, journal.EntryFields{Title: "Sunrise", Body: "walked the dog", At: at(2026, 12, 1, 3), Tags: []string{"commute"}, Words: 3})
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"commute", "sunrise", "walked"} {
		if ids := match(w); len(ids) != 1 || ids[0] != made.ID {
			t.Errorf("match %q = %v, want [%d]", w, ids, made.ID)
		}
	}
	if _, err := st.Update(ctx, alice, made.ID, journal.EntryFields{Title: "Sunrise", Body: "rode the tram", At: at(2026, 12, 1, 3), Tags: []string{"commute"}, Words: 3}); err != nil {
		t.Fatal(err)
	}
	if ids := match("walked"); len(ids) != 0 {
		t.Errorf("old body word still matches: %v", ids)
	}
	if ids := match("tram"); len(ids) != 1 {
		t.Errorf("new body word match = %v, want one", ids)
	}
	if ids := match("commute"); len(ids) != 1 {
		t.Errorf("tag match after update = %v, want one", ids)
	}
	if _, err := handle.Exec(`DELETE FROM journal_entries WHERE id = ?`, made.ID); err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"commute", "sunrise", "tram"} {
		if ids := match(w); len(ids) != 0 {
			t.Errorf("match %q after delete = %v, want none", w, ids)
		}
	}
}

func TestEntryKeepsPlace(t *testing.T) {
	st, alice, _ := newStore(t)
	ctx := context.Background()
	lat, lng := -37.8136, 144.9631
	made, err := st.Create(ctx, alice, journal.EntryFields{
		Body: "x", At: at(2026, 12, 1, 3), Place: "Melbourne", Lat: &lat, Lng: &lng,
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := st.Entry(ctx, alice, made.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Place != "Melbourne" || got.Lat == nil || got.Lng == nil || *got.Lat != lat || *got.Lng != lng {
		t.Errorf("round trip = %q %v %v", got.Place, got.Lat, got.Lng)
	}
	if _, err := st.Update(ctx, alice, made.ID, journal.EntryFields{Body: "x", At: at(2026, 12, 1, 3)}); err != nil {
		t.Fatal(err)
	}
	got, err = st.Entry(ctx, alice, made.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Place != "" || got.Lat != nil || got.Lng != nil {
		t.Errorf("after clearing = %q %v %v", got.Place, got.Lat, got.Lng)
	}
}

func TestEntryKeepsMood(t *testing.T) {
	st, alice, _ := newStore(t)
	ctx := context.Background()
	made, err := st.Create(ctx, alice, journal.EntryFields{Body: "x", At: at(2026, 12, 1, 3), Mood: "steady", Words: 1})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := st.Entry(ctx, alice, made.ID); err != nil || got.Mood != "steady" {
		t.Fatalf("after create: Mood = %q, err = %v", got.Mood, err)
	}
	if _, err := st.Update(ctx, alice, made.ID, journal.EntryFields{Body: "x", At: at(2026, 12, 1, 3), Mood: "", Words: 1}); err != nil {
		t.Fatal(err)
	}
	if got, err := st.Entry(ctx, alice, made.ID); err != nil || got.Mood != "" {
		t.Fatalf("after update: Mood = %q, err = %v", got.Mood, err)
	}
}

func TestListFiltersByMood(t *testing.T) {
	st, alice, _ := newStore(t)
	ctx := context.Background()
	for i, f := range []journal.EntryFields{
		{Body: "a", At: at(2026, 12, 1, 3), Mood: "good", Tags: []string{"work"}, Words: 1},
		{Body: "b", At: at(2026, 12, 1, 4), Mood: "low", Words: 1},
		{Body: "c", At: at(2026, 12, 1, 5), Words: 1},
	} {
		if _, err := st.Create(ctx, alice, f); err != nil {
			t.Fatalf("create %d: %v", i, err)
		}
	}
	list := func(f journal.ListFilter) []journal.Entry {
		t.Helper()
		got, _, err := st.List(ctx, alice, f)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := list(journal.ListFilter{Mood: "good"}); len(got) != 1 || got[0].Body != "a" {
		t.Errorf("good = %+v", got)
	}
	if got := list(journal.ListFilter{Mood: "happy"}); len(got) != 3 {
		t.Errorf("unknown mood returned %d entries, want 3", len(got))
	}
	if got := list(journal.ListFilter{Mood: "good", Tag: "work"}); len(got) != 1 {
		t.Errorf("good+work = %d entries, want 1", len(got))
	}
	if got := list(journal.ListFilter{Mood: "low", Tag: "work"}); len(got) != 0 {
		t.Errorf("low+work = %d entries, want 0", len(got))
	}
}
