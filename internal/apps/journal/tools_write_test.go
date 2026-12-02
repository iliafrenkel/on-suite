package journal_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/iliafrenkel/on-suite/internal/apps/journal"
)

// liveEntries are userID's entries as the timeline lists them.
func (tf *toolFixture) liveEntries(t *testing.T, userID int64) []journal.Entry {
	t.Helper()
	list, _, err := tf.s.Store.List(context.Background(), userID, journal.ListFilter{})
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func TestCreateToolNow(t *testing.T) {
	tf := newToolFixture(t)
	alice, bob := tf.s.Alice.User.ID, tf.s.Bob.User.ID
	out := tf.ok(t, "journal_create", alice, `{"body":"Tea and a chapter."}`)
	if out["entry_date"] != "2026-12-02" || out["time"] != "12:00" || out["words"] != float64(4) {
		t.Errorf("result = %v, want 2026-12-02 12:00 and 4 words", out)
	}
	list := tf.liveEntries(t, alice)
	if len(list) != 1 || !list[0].At.Equal(localAt(2026, 12, 2, 12, 0)) || list[0].Body != "Tea and a chapter." {
		t.Fatalf("alice's entries = %+v", list)
	}
	if !strings.Contains(tf.s.Get(t, tf.s.Alice, "/journal/").Text(), "Tea and a chapter.") {
		t.Error("timeline lacks the new entry")
	}
	if strings.Contains(tf.s.Get(t, tf.s.Bob, "/journal/").Text(), "Tea and a chapter.") || len(tf.liveEntries(t, bob)) != 0 {
		t.Error("another user sees the entry")
	}
}

func TestCreateToolOptionalFields(t *testing.T) {
	tf := newToolFixture(t)
	alice := tf.s.Alice.User.ID
	out := tf.ok(t, "journal_create", alice,
		`{"body":"Long walk.","title":"Walk","mood":"good","tags":["#Work","work","home"],"location_name":"Fitzroy"}`)
	e, err := tf.s.Store.Entry(context.Background(), alice, int64(out["id"].(float64)))
	if err != nil {
		t.Fatal(err)
	}
	if out["title"] != "Walk" || e.Mood != "good" || e.Place != "Fitzroy" || !slices.Equal(e.Tags, []string{"home", "work"}) {
		t.Errorf("entry = %+v, result = %v", e, out)
	}
}

func TestCreateToolDates(t *testing.T) {
	tf := newToolFixture(t)
	alice := tf.s.Alice.User.ID

	out := tf.ok(t, "journal_create", alice, `{"body":"Sea day.","entry_date":"2026-11-28"}`)
	if out["entry_date"] != "2026-11-28" || out["time"] != "12:00" {
		t.Errorf("past day result = %v", out)
	}
	e, err := tf.s.Store.Entry(context.Background(), alice, int64(out["id"].(float64)))
	if err != nil || !e.At.Equal(localAt(2026, 11, 28, 12, 0)) || e.Date != "2026-11-28" {
		t.Errorf("past day entry = %+v, %v", e, err)
	}

	tf.s.Clock.Set(localAt(2026, 12, 2, 15, 37))
	out = tf.ok(t, "journal_create", alice, `{"body":"Same day.","entry_date":"2026-12-02"}`)
	if out["entry_date"] != "2026-12-02" || out["time"] != "15:37" {
		t.Errorf("today result = %v, want now", out)
	}

	before := len(tf.liveEntries(t, alice))
	tf.wantToolErr(t, "journal_create", alice, `{"body":"Soon.","entry_date":"2026-12-03"}`, "entry_date can't be in the future.")
	for _, bad := range []string{"tomorrow", "2026-13-01"} {
		tf.wantToolErr(t, "journal_create", alice, `{"body":"x","entry_date":"`+bad+`"}`, "entry_date must be a date like 2026-12-01.")
	}
	if got := len(tf.liveEntries(t, alice)); got != before {
		t.Errorf("entries = %d after refusals, want %d", got, before)
	}
}

func TestCreateToolValidation(t *testing.T) {
	tf := newToolFixture(t)
	alice := tf.s.Alice.User.ID
	long := strings.Repeat("é", 201)
	for _, c := range []struct{ name, args, msg string }{
		{"empty body", `{"body":"  "}`, "body is required."},
		{"missing body", `{}`, "body is required."},
		{"bad mood", `{"body":"x","mood":"happy"}`, "mood must be one of great, good, steady, low or rough."},
		{"long title", `{"body":"x","title":"` + long + `"}`, "Keep the title to 200 characters or fewer."},
		{"long place", `{"body":"x","location_name":"` + strings.Repeat("p", 121) + `"}`, "Keep the place to 120 characters or fewer."},
		{"title before body", `{"body":"","title":"` + long + `"}`, "Keep the title to 200 characters or fewer."},
		{"body before mood", `{"body":"","mood":"happy"}`, "body is required."},
		{"mood before date", `{"body":"x","mood":"happy","entry_date":"nope"}`, "mood must be one of great, good, steady, low or rough."},
		{"bad date before future", `{"body":"x","entry_date":"2026-12-03","mood":"happy"}`, "mood must be one of great, good, steady, low or rough."},
	} {
		t.Run(c.name, func(t *testing.T) { tf.wantToolErr(t, "journal_create", alice, c.args, c.msg) })
	}
	if got := tf.liveEntries(t, alice); len(got) != 0 {
		t.Errorf("%d entries created by refused calls", len(got))
	}
}

// The platform lists and runs a tool only for a grant holding its scope
// (internal/platform/mcp), and apps may not import that layer (arch test), so
// as ON Books' tests do this checks what the platform acts on: journal_create
// needs journal:write, which a journal:read grant doesn't hold, and no tool
// that needs only journal:read can change anything.
func TestReadScopeCannotCreate(t *testing.T) {
	tf := newToolFixture(t)
	if got := tf.tools["journal_create"].Scope; got != "journal:write" {
		t.Errorf("journal_create scope = %q, want journal:write", got)
	}
	for name, tool := range tf.tools {
		if tool.Scope == "journal:read" && !tool.ReadOnly {
			t.Errorf("%s needs only journal:read but isn't read-only", name)
		}
	}
}
