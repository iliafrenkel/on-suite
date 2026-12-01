package journal_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/iliafrenkel/on-suite/internal/apps/journal"
	"github.com/iliafrenkel/on-suite/internal/platform/app"
)

func mustCreate(t *testing.T, st *journal.Store, user int64, body string, tags ...string) journal.Entry {
	t.Helper()
	e, err := st.Create(context.Background(), user, journal.EntryFields{Body: body, At: at(2026, 12, 1, 3), Tags: tags, Words: 1})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestTrashAndRestore(t *testing.T) {
	st, alice, _ := newStore(t)
	ctx := context.Background()
	pin(st, at(2026, 12, 1, 3))
	e := mustCreate(t, st, alice, "quietly walking")
	if err := st.Trash(ctx, alice, e.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Entry(ctx, alice, e.ID); !errors.Is(err, journal.ErrNotFound) {
		t.Errorf("Entry after trash = %v, want ErrNotFound", err)
	}
	if err := st.Trash(ctx, alice, e.ID); !errors.Is(err, journal.ErrNotFound) {
		t.Errorf("second Trash = %v, want ErrNotFound", err)
	}
	trash, err := st.ListTrash(ctx, alice)
	if err != nil || len(trash) != 1 || trash[0].ID != e.ID || trash[0].DaysLeft != 20 {
		t.Fatalf("ListTrash = %+v, %v", trash, err)
	}
	if got, err := st.TrashedEntry(ctx, alice, e.ID); err != nil || got.Body != "quietly walking" {
		t.Errorf("TrashedEntry = %+v, %v", got, err)
	}
	if err := st.Restore(ctx, alice, e.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Entry(ctx, alice, e.ID); err != nil {
		t.Errorf("Entry after restore = %v", err)
	}
	if err := st.Restore(ctx, alice, e.ID); !errors.Is(err, journal.ErrNotFound) {
		t.Errorf("Restore of a live entry = %v, want ErrNotFound", err)
	}
	found, _, err := st.List(ctx, alice, journal.ListFilter{Q: "walking"})
	if err != nil || len(found) != 1 {
		t.Errorf("List after restore = %d entries, %v", len(found), err)
	}
	if _, err := st.TrashedEntry(ctx, alice, e.ID); !errors.Is(err, journal.ErrNotFound) {
		t.Errorf("TrashedEntry of a live entry = %v, want ErrNotFound", err)
	}
}

func TestTrashActionsAreOwnerScoped(t *testing.T) {
	st, alice, bob := newStore(t)
	ctx := context.Background()
	pin(st, at(2026, 12, 1, 3))
	live := mustCreate(t, st, alice, "live")
	gone := mustCreate(t, st, alice, "gone")
	if err := st.Trash(ctx, alice, gone.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.Trash(ctx, bob, live.ID); !errors.Is(err, journal.ErrNotFound) {
		t.Errorf("bob Trash = %v", err)
	}
	if err := st.Restore(ctx, bob, gone.ID); !errors.Is(err, journal.ErrNotFound) {
		t.Errorf("bob Restore = %v", err)
	}
	if err := st.DeleteForever(ctx, bob, gone.ID); !errors.Is(err, journal.ErrNotFound) {
		t.Errorf("bob DeleteForever = %v", err)
	}
	if _, err := st.TrashedEntry(ctx, bob, gone.ID); !errors.Is(err, journal.ErrNotFound) {
		t.Errorf("bob TrashedEntry = %v", err)
	}
	if n, err := st.EmptyTrash(ctx, bob); err != nil || n != 0 {
		t.Errorf("bob EmptyTrash = %d, %v", n, err)
	}
	if _, err := st.Entry(ctx, alice, live.ID); err != nil {
		t.Errorf("alice's live entry changed: %v", err)
	}
	if tr, _ := st.ListTrash(ctx, alice); len(tr) != 1 {
		t.Errorf("alice's trash = %d, want 1", len(tr))
	}
	if tr, _ := st.ListTrash(ctx, bob); len(tr) != 0 {
		t.Errorf("bob's trash = %d, want 0", len(tr))
	}
}

func TestDeleteForeverOnlyFromTrash(t *testing.T) {
	st, handle, alice, _ := newStoreDB(t)
	ctx := context.Background()
	pin(st, at(2026, 12, 1, 3))
	e := mustCreate(t, st, alice, "sunrise swim", "solo")
	if err := st.DeleteForever(ctx, alice, e.ID); !errors.Is(err, journal.ErrNotFound) {
		t.Fatalf("DeleteForever on live = %v, want ErrNotFound", err)
	}
	if err := st.Trash(ctx, alice, e.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteForever(ctx, alice, e.ID); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`SELECT count(*) FROM journal_entries`,
		`SELECT count(*) FROM journal_search`,
		`SELECT count(*) FROM journal_entry_tags`,
		`SELECT count(*) FROM journal_tags`,
	} {
		var n int
		if err := handle.QueryRow(q).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s = %d (%v), want 0", q, n, err)
		}
	}
}

func TestEmptyTrashPrunesTags(t *testing.T) {
	st, handle, alice, _ := newStoreDB(t)
	ctx := context.Background()
	pin(st, at(2026, 12, 1, 3))
	keep := mustCreate(t, st, alice, "keep", "shared")
	a := mustCreate(t, st, alice, "a", "shared", "only-a")
	b := mustCreate(t, st, alice, "b")
	for _, id := range []int64{a.ID, b.ID} {
		if err := st.Trash(ctx, alice, id); err != nil {
			t.Fatal(err)
		}
	}
	n, err := st.EmptyTrash(ctx, alice)
	if err != nil || n != 2 {
		t.Fatalf("EmptyTrash = %d, %v, want 2", n, err)
	}
	if _, err := st.Entry(ctx, alice, keep.ID); err != nil {
		t.Error(err)
	}
	var names int
	if err := handle.QueryRow(`SELECT count(*) FROM journal_tags WHERE name = 'only-a'`).Scan(&names); err != nil || names != 0 {
		t.Errorf("only-a tag rows = %d (%v), want 0", names, err)
	}
	if err := handle.QueryRow(`SELECT count(*) FROM journal_tags WHERE name = 'shared'`).Scan(&names); err != nil || names != 1 {
		t.Errorf("shared tag rows = %d (%v), want 1", names, err)
	}
}

func TestDaysLeftCountsDown(t *testing.T) {
	st, alice, _ := newStore(t)
	ctx := context.Background()
	t0 := at(2026, 12, 1, 3)
	pin(st, t0)
	e := mustCreate(t, st, alice, "x")
	if err := st.Trash(ctx, alice, e.ID); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		after time.Duration
		want  int
	}{
		{19*24*time.Hour + time.Hour, 1},
		{20*24*time.Hour + time.Hour, 0},
	} {
		pin(st, t0.Add(c.after))
		tr, err := st.ListTrash(ctx, alice)
		if err != nil || len(tr) != 1 || tr[0].DaysLeft != c.want {
			t.Errorf("after %v: %+v, %v, want DaysLeft %d", c.after, tr, err, c.want)
		}
	}
}

func TestPurgeTrashBoundary(t *testing.T) {
	st, handle, alice, bob := newStoreDB(t)
	ctx := context.Background()
	t0 := at(2026, 12, 1, 3)
	pin(st, t0)
	old := mustCreate(t, st, alice, "old", "orphan")
	oldBob := mustCreate(t, st, bob, "old bob", "orphan")
	if err := st.Trash(ctx, alice, old.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.Trash(ctx, bob, oldBob.ID); err != nil {
		t.Fatal(err)
	}
	pin(st, t0.Add(19*24*time.Hour))
	recent := mustCreate(t, st, alice, "recent", "fresh")
	live := mustCreate(t, st, alice, "live", "fresh")
	if err := st.Trash(ctx, alice, recent.ID); err != nil {
		t.Fatal(err)
	}

	pin(st, t0.Add(20*24*time.Hour-time.Minute))
	if n, err := st.PurgeTrash(ctx); err != nil || n != 0 {
		t.Fatalf("before the boundary: %d, %v, want 0", n, err)
	}
	pin(st, t0.Add(20*24*time.Hour+time.Minute))
	if n, err := st.PurgeTrash(ctx); err != nil || n != 2 {
		t.Fatalf("after the boundary: %d, %v, want 2", n, err)
	}
	var n int
	if err := handle.QueryRow(`SELECT count(*) FROM journal_entries WHERE id IN (?, ?)`, old.ID, oldBob.ID).Scan(&n); err != nil || n != 0 {
		t.Errorf("old entries left = %d (%v)", n, err)
	}
	if err := handle.QueryRow(`SELECT count(*) FROM journal_tags WHERE name = 'orphan'`).Scan(&n); err != nil || n != 0 {
		t.Errorf("orphan tags left = %d (%v)", n, err)
	}
	if _, err := st.Entry(ctx, alice, live.ID); err != nil {
		t.Errorf("live entry: %v", err)
	}
	if tr, _ := st.ListTrash(ctx, alice); len(tr) != 1 || tr[0].ID != recent.ID {
		t.Errorf("recent trashed entry lost: %+v", tr)
	}
}

func TestJobsDescribesThePurges(t *testing.T) {
	jobs := journal.New().Jobs(app.Deps{})
	want := []struct{ name, desc string }{
		{"purge journal trash", "Permanently deletes journal entries that have been in the trash for more than 20 days."},
		{"purge unsaved journal photos", "Deletes photos added in the journal composer but never saved with an entry, a day after they were added."},
	}
	if len(jobs) != len(want) {
		t.Fatalf("jobs = %d, want %d", len(jobs), len(want))
	}
	for i, w := range want {
		j := jobs[i]
		if j.Name != w.name || j.Description != w.desc || j.Every != 24*time.Hour || j.Run == nil {
			t.Errorf("job %d = %+v", i, j)
		}
	}
}
