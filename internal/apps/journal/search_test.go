package journal_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/iliafrenkel/on-suite/internal/apps/journal"
)

func ids(es []journal.Entry) []int64 {
	out := make([]int64, len(es))
	for i, e := range es {
		out[i] = e.ID
	}
	return out
}

func mk(t *testing.T, st *journal.Store, user int64, body string, when time.Time, tags ...string) journal.Entry {
	t.Helper()
	e, err := st.Create(context.Background(), user, journal.EntryFields{Body: body, At: when, Tags: tags})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestListNewestFirstGroupsByDay(t *testing.T) {
	st, alice, _ := newStore(t)
	pin(st, at(2026, 12, 1, 0))
	old := mk(t, st, alice, "old", at(2026, 11, 28, 5))
	morning := mk(t, st, alice, "morning", at(2026, 11, 30, 1))
	evening := mk(t, st, alice, "evening", at(2026, 11, 30, 3))
	tieA := mk(t, st, alice, "tie a", at(2026, 11, 29, 2))
	tieB := mk(t, st, alice, "tie b", at(2026, 11, 29, 2))

	got, more, err := st.List(context.Background(), alice, journal.ListFilter{})
	if err != nil || more {
		t.Fatalf("List: more=%v err=%v", more, err)
	}
	want := []int64{evening.ID, morning.ID, tieB.ID, tieA.ID, old.ID}
	if fmt.Sprint(ids(got)) != fmt.Sprint(want) {
		t.Errorf("order = %v, want %v", ids(got), want)
	}
}

func TestListPagesWithoutGapsOrRepeats(t *testing.T) {
	st, alice, _ := newStore(t)
	pin(st, at(2026, 12, 1, 0))
	for i := 0; i < 65; i++ {
		mk(t, st, alice, fmt.Sprintf("entry %d", i), at(2026, 11, 1+i%5, i%20))
	}
	seen := map[int64]bool{}
	var before int64
	for page, want := range []struct {
		n    int
		more bool
	}{{30, true}, {30, true}, {5, false}} {
		got, more, err := st.List(context.Background(), alice, journal.ListFilter{Before: before})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != want.n || more != want.more {
			t.Fatalf("page %d: %d entries, more=%v; want %d, %v", page, len(got), more, want.n, want.more)
		}
		for _, e := range got {
			if seen[e.ID] {
				t.Errorf("entry %d repeated", e.ID)
			}
			seen[e.ID] = true
		}
		before = got[len(got)-1].ID
	}
	if len(seen) != 65 {
		t.Errorf("saw %d entries, want 65", len(seen))
	}
}

func TestListSkipsTrashed(t *testing.T) {
	st, handle, alice, _ := newStoreDB(t)
	pin(st, at(2026, 12, 1, 0))
	live := mk(t, st, alice, "train home", at(2026, 11, 30, 1), "reading")
	gone := mk(t, st, alice, "train away", at(2026, 11, 30, 2), "reading")
	if _, err := handle.Exec(`UPDATE journal_entries SET deleted_at = ? WHERE id = ?`, "2026-12-01T00:00:00.000000000Z", gone.ID); err != nil {
		t.Fatal(err)
	}
	for _, f := range []journal.ListFilter{{}, {Q: "train"}, {Tag: "reading"}} {
		got, _, err := st.List(context.Background(), alice, f)
		if err != nil {
			t.Fatal(err)
		}
		if fmt.Sprint(ids(got)) != fmt.Sprint([]int64{live.ID}) {
			t.Errorf("filter %+v: got %v, want [%d]", f, ids(got), live.ID)
		}
	}
}

func TestListSearch(t *testing.T) {
	st, alice, _ := newStore(t)
	pin(st, at(2026, 12, 1, 0))
	c := mk(t, st, alice, "A long commute today", at(2026, 11, 30, 1))
	h := mk(t, st, alice, "שלום עולם", at(2026, 11, 30, 2))

	got, _, err := st.List(context.Background(), alice, journal.ListFilter{Q: "comm"})
	if err != nil || fmt.Sprint(ids(got)) != fmt.Sprint([]int64{c.ID}) {
		t.Errorf("prefix: %v %v", ids(got), err)
	}
	got, _, err = st.List(context.Background(), alice, journal.ListFilter{Q: "שלום"})
	if err != nil || fmt.Sprint(ids(got)) != fmt.Sprint([]int64{h.ID}) {
		t.Errorf("hebrew: %v %v", ids(got), err)
	}
	for _, q := range []string{`\`, "AND", "(x", "a*b", "-", "NEAR", `"`} {
		if _, _, err := st.List(context.Background(), alice, journal.ListFilter{Q: q}); err != nil {
			t.Errorf("Q=%q: %v", q, err)
		}
	}
	got, _, err = st.List(context.Background(), alice, journal.ListFilter{Q: "   "})
	if err != nil || len(got) != 2 {
		t.Errorf("blank Q: %d entries, %v", len(got), err)
	}
}

func TestListTagAndSearchCombine(t *testing.T) {
	st, alice, _ := newStore(t)
	pin(st, at(2026, 12, 1, 0))
	both := mk(t, st, alice, "read on the train", at(2026, 11, 30, 1), "reading")
	mk(t, st, alice, "read at home", at(2026, 11, 30, 2), "reading")
	mk(t, st, alice, "the train again", at(2026, 11, 30, 3), "travel")

	got, _, err := st.List(context.Background(), alice, journal.ListFilter{Q: "train", Tag: "reading"})
	if err != nil || fmt.Sprint(ids(got)) != fmt.Sprint([]int64{both.ID}) {
		t.Errorf("got %v, %v; want [%d]", ids(got), err, both.ID)
	}
	if len(got) == 1 && fmt.Sprint(got[0].Tags) != "[reading]" {
		t.Errorf("tags = %v", got[0].Tags)
	}
}

func TestListIsOwnerScoped(t *testing.T) {
	st, alice, bob := newStore(t)
	pin(st, at(2026, 12, 1, 0))
	a := mk(t, st, alice, "alice entry", at(2026, 11, 30, 1), "shared")
	b := mk(t, st, bob, "bob entry", at(2026, 11, 29, 1), "shared")

	got, _, err := st.List(context.Background(), bob, journal.ListFilter{Before: a.ID})
	if err != nil || fmt.Sprint(ids(got)) != fmt.Sprint([]int64{b.ID}) {
		t.Errorf("foreign Before: %v, %v", ids(got), err)
	}
	for _, f := range []journal.ListFilter{{}, {Q: "entry"}, {Tag: "shared"}} {
		got, _, err := st.List(context.Background(), bob, f)
		if err != nil || fmt.Sprint(ids(got)) != fmt.Sprint([]int64{b.ID}) {
			t.Errorf("filter %+v: %v, %v", f, ids(got), err)
		}
	}
}

func TestSearchFindsPlace(t *testing.T) {
	st, alice, _ := newStore(t)
	pin(st, at(2026, 12, 1, 0))
	hit, err := st.Create(context.Background(), alice, journal.EntryFields{Body: "a quiet day", At: at(2026, 11, 30, 1), Place: "Kyoto"})
	if err != nil {
		t.Fatal(err)
	}
	mk(t, st, alice, "nothing here", at(2026, 11, 30, 2))
	got, _, err := st.List(context.Background(), alice, journal.ListFilter{Q: "kyoto"})
	if err != nil || fmt.Sprint(ids(got)) != fmt.Sprint([]int64{hit.ID}) {
		t.Errorf("search kyoto = %v, %v; want [%d]", ids(got), err, hit.ID)
	}
}
