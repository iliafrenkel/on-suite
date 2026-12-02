package journal_test

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/iliafrenkel/on-suite/internal/apps/journal"
	"github.com/iliafrenkel/on-suite/internal/apptest"
	"github.com/iliafrenkel/on-suite/internal/platform/app"
)

// toolFixture is a mounted ON Journal with its tools, keyed by name, and the
// store clock pinned to 2026-12-02 12:00 local.
type toolFixture struct {
	s     *server
	tools map[string]app.Tool
}

func newToolFixture(t *testing.T) *toolFixture {
	t.Helper()
	a := journal.New()
	s := apptest.NewServer(t, a, journal.NewStore)
	s.Clock.Set(localAt(2026, 12, 2, 12, 0))
	tf := &toolFixture{s: s, tools: map[string]app.Tool{}}
	for _, tool := range a.Tools(app.Deps{}) {
		tf.tools[tool.Name] = tool
	}
	return tf
}

func (tf *toolFixture) call(t *testing.T, name string, userID int64, args string) (string, error) {
	t.Helper()
	tool, ok := tf.tools[name]
	if !ok {
		t.Fatalf("no tool %q", name)
	}
	return tool.Call(context.Background(), userID, json.RawMessage(args))
}

// ok calls a tool that must succeed and decodes its JSON result.
func (tf *toolFixture) ok(t *testing.T, name string, userID int64, args string) map[string]any {
	t.Helper()
	out, err := tf.call(t, name, userID, args)
	if err != nil {
		t.Fatalf("%s %s: %v", name, args, err)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		t.Fatalf("%s result %q: %v", name, out, err)
	}
	return m
}

func (tf *toolFixture) wantToolErr(t *testing.T, name string, userID int64, args, msg string) {
	t.Helper()
	_, err := tf.call(t, name, userID, args)
	var te app.ToolError
	if !errors.As(err, &te) || te.Msg != msg {
		t.Errorf("%s %s: err = %v, want ToolError %q", name, args, err, msg)
	}
}

// ids are the entry ids in a result's "entries", in order.
func entryIDs(t *testing.T, m map[string]any) []int64 {
	t.Helper()
	list, _ := m["entries"].([]any)
	ids := make([]int64, len(list))
	for i, e := range list {
		ids[i] = int64(e.(map[string]any)["id"].(float64))
	}
	return ids
}

func sameIDs(got []int64, want ...int64) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func TestToolsDeclared(t *testing.T) {
	tf := newToolFixture(t)
	for _, name := range []string{"journal_list", "journal_get", "journal_search", "journal_on_this_day", "journal_stats"} {
		tool, ok := tf.tools[name]
		if !ok {
			t.Fatalf("missing tool %s", name)
		}
		if tool.Scope != "journal:read" || !tool.ReadOnly || tool.Title == "" || tool.Description == "" || tool.Input == nil {
			t.Errorf("%s = %+v, want read-only journal:read with title, description and input", name, tool)
		}
	}
	create, ok := tf.tools["journal_create"]
	if !ok {
		t.Fatal("missing tool journal_create")
	}
	if create.Scope != "journal:write" || create.ReadOnly || create.Idempotent || create.Title == "" || create.Description == "" || create.Input == nil {
		t.Errorf("journal_create = %+v, want journal:write, not read-only, not idempotent", create)
	}
	if len(tf.tools) != 6 {
		t.Errorf("%d tools, want 6", len(tf.tools))
	}
	for name := range tf.tools {
		for _, bad := range []string{"edit", "update", "delete"} {
			if strings.Contains(name, bad) {
				t.Errorf("tool %s: journal must not offer %s", name, bad)
			}
		}
	}
	reg, err := app.NewRegistry(journal.New())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Tools(app.Deps{}); err != nil {
		t.Errorf("Registry.Tools: %v", err)
	}
}

func TestListTool(t *testing.T) {
	tf := newToolFixture(t)
	alice := tf.s.Alice.User.ID
	for i := range 55 {
		write(t, tf.s, alice, localAt(2025, 1, 1, 9, 0).AddDate(0, 0, i), "", "entry "+strconv.Itoa(i))
	}
	count := func(args string) int { return len(entryIDs(t, tf.ok(t, "journal_list", alice, args))) }
	if more := tf.ok(t, "journal_list", alice, `{}`)["more"]; more != true {
		t.Errorf("more with 55 entries, limit 20 = %v, want true", more)
	}
	if more := tf.ok(t, "journal_list", alice, `{"limit":50,"from_date":"2025-02-01"}`)["more"]; more != false {
		t.Errorf("more with fewer than the limit left = %v, want false", more)
	}
	if n := count(`{}`); n != 20 {
		t.Errorf("default = %d, want 20", n)
	}
	if n := count(`{"limit":100}`); n != 50 {
		t.Errorf("limit 100 = %d, want 50", n)
	}
	if n := count(`{"limit":3}`); n != 3 {
		t.Errorf("limit 3 = %d, want 3", n)
	}

	// Day-keyed data, in a fresh fixture.
	tf2 := newToolFixture(t)
	alice, bob := tf2.s.Alice.User.ID, tf2.s.Bob.User.ID
	nov := write(t, tf2.s, alice, localAt(2026, 11, 10, 9, 5), "Autumn", "Walked the **dog** by the river and thought about nothing at all.", "walks", "dogs")
	dec := write(t, tf2.s, alice, localAt(2026, 12, 1, 21, 30), "", "Late reading.", "reading")
	old := write(t, tf2.s, alice, localAt(2026, 10, 1, 8, 0), "", "Old.", "walks")
	write(t, tf2.s, bob, localAt(2026, 11, 20, 8, 0), "", "Bob's secret.", "walks")
	gone := write(t, tf2.s, alice, localAt(2026, 11, 15, 8, 0), "", "Trashed.")
	if err := tf2.s.Store.Trash(context.Background(), alice, gone.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := tf2.s.Store.Update(context.Background(), alice, old.ID, journal.EntryFields{Body: "Old.", At: old.At, Date: old.Date, Mood: "low", Words: 1, Tags: []string{"walks"}}); err != nil {
		t.Fatal(err)
	}

	for _, tt := range []struct {
		args string
		want []int64
	}{
		{`{}`, []int64{dec.ID, nov.ID, old.ID}},
		{`{"from_date":"2026-11-01"}`, []int64{dec.ID, nov.ID}},
		{`{"to_date":"2026-11-10"}`, []int64{nov.ID, old.ID}},
		{`{"from_date":"2026-11-10","to_date":"2026-11-10"}`, []int64{nov.ID}},
		{`{"tag":"walks"}`, []int64{nov.ID, old.ID}},
		{`{"tag":"#Walks"}`, []int64{nov.ID, old.ID}},
		{`{"mood":"low"}`, []int64{old.ID}},
		{`{"tag":"walks","from_date":"2026-11-01"}`, []int64{nov.ID}},
	} {
		if got := entryIDs(t, tf2.ok(t, "journal_list", alice, tt.args)); !sameIDs(got, tt.want...) {
			t.Errorf("list %s = %v, want %v", tt.args, got, tt.want)
		}
	}

	// The item shape.
	list := tf2.ok(t, "journal_list", alice, `{"from_date":"2026-11-10","to_date":"2026-11-10"}`)["entries"].([]any)
	item := list[0].(map[string]any)
	if item["date"] != "2026-11-10" || item["time"] != "09:05" || item["title"] != "Autumn" ||
		item["excerpt"] != "Walked the dog by the river and thought about nothing at all." || item["photos"] != float64(0) {
		t.Errorf("item = %v", item)
	}
	if tags, _ := item["tags"].([]any); len(tags) != 2 || tags[0] != "dogs" {
		t.Errorf("tags = %v", item["tags"])
	}

	tf2.wantToolErr(t, "journal_list", alice, `{"from_date":"2026-13-01"}`, "from_date must be a date like 2026-12-01.")
	tf2.wantToolErr(t, "journal_list", alice, `{"to_date":"yesterday"}`, "to_date must be a date like 2026-12-01.")
	tf2.wantToolErr(t, "journal_list", alice, `{"mood":"happy"}`, "mood must be one of great, good, steady, low or rough.")
	tf2.wantToolErr(t, "journal_list", alice, `{"limit":"x"}`, "The arguments are not valid.")
}

func TestGetTool(t *testing.T) {
	tf := newToolFixture(t)
	alice, bob := tf.s.Alice.User.ID, tf.s.Bob.User.ID
	ctx := context.Background()
	p1, p2 := stage(t, tf.s.Store, alice), stage(t, tf.s.Store, alice)
	lat, lng := -37.8136, 144.9631
	e, err := tf.s.Store.Create(ctx, alice, journal.EntryFields{
		Title: "Market day", Body: "Bought *plums*.\n\nSecond paragraph.", Mood: "good", At: localAt(2026, 12, 1, 21, 12).UTC(),
		Date: "2026-12-01", Tags: []string{"food"}, Words: 5, Place: "Queen Vic Market", Lat: &lat, Lng: &lng,
		Photos: []journal.PhotoInput{{ID: p1, Caption: "Plums"}, {ID: p2}},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := tf.ok(t, "journal_get", alice, `{"id":`+strconv.FormatInt(e.ID, 10)+`}`)
	want := map[string]any{
		"id": float64(e.ID), "date": "2026-12-01", "time": "21:12", "title": "Market day",
		"body": "Bought *plums*.\n\nSecond paragraph.", "mood": "good", "location": "Queen Vic Market",
		"latitude": lat, "longitude": lng, "words": float64(5),
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %v, want %v", k, got[k], v)
		}
	}
	if tags, _ := got["tags"].([]any); len(tags) != 1 || tags[0] != "food" {
		t.Errorf("tags = %v", got["tags"])
	}
	if caps, _ := got["photo_captions"].([]any); len(caps) != 1 || caps[0] != "Plums" {
		t.Errorf("photo_captions = %v", got["photo_captions"])
	}

	other := write(t, tf.s, bob, localAt(2026, 12, 1, 8, 0), "", "Bob's.")
	gone := write(t, tf.s, alice, localAt(2026, 12, 1, 9, 0), "", "Trashed.")
	if err := tf.s.Store.Trash(ctx, alice, gone.ID); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{other.ID, gone.ID, 0} {
		tf.wantToolErr(t, "journal_get", alice, `{"id":`+strconv.FormatInt(id, 10)+`}`, "No journal entry with that id.")
	}
}

func TestSearchTool(t *testing.T) {
	tf := newToolFixture(t)
	alice, bob := tf.s.Alice.User.ID, tf.s.Bob.User.ID
	ctx := context.Background()
	plum := write(t, tf.s, alice, localAt(2026, 12, 1, 9, 0), "Market", "Bought plums and *apricots* today.", "food")
	if _, err := tf.s.Store.Update(ctx, alice, plum.ID, journal.EntryFields{
		Title: "Market", Body: plum.Body, At: plum.At, Date: plum.Date, Words: 1, Tags: []string{"food"}, Place: "Lisbon",
	}); err != nil {
		t.Fatal(err)
	}
	pear := write(t, tf.s, alice, localAt(2026, 11, 1, 9, 0), "", "A pear and plums.", "garden")
	write(t, tf.s, alice, localAt(2026, 11, 2, 9, 0), "", "Nothing relevant.")
	write(t, tf.s, bob, localAt(2026, 11, 3, 9, 0), "", "Bob likes plums too.")
	gone := write(t, tf.s, alice, localAt(2026, 11, 4, 9, 0), "", "Trashed plums.")
	if err := tf.s.Store.Trash(ctx, alice, gone.ID); err != nil {
		t.Fatal(err)
	}

	for _, tt := range []struct {
		args string
		want []int64
	}{
		{`{"query":"plums"}`, []int64{plum.ID, pear.ID}},
		{`{"query":"lisbon"}`, []int64{plum.ID}},
		{`{"query":"plums","tag":"garden"}`, []int64{pear.ID}},
		{`{"query":"zebra"}`, nil},
	} {
		if got := entryIDs(t, tf.ok(t, "journal_search", alice, tt.args)); !sameIDs(got, tt.want...) {
			t.Errorf("search %s = %v, want %v", tt.args, got, tt.want)
		}
	}
	item := tf.ok(t, "journal_search", alice, `{"query":"apricots"}`)["entries"].([]any)[0].(map[string]any)
	if item["snippet"] != "Bought plums and apricots today." || item["title"] != "Market" || item["date"] != "2026-12-01" {
		t.Errorf("item = %v", item)
	}
	for _, args := range []string{`{"query":""}`, `{"query":"  "}`, `{}`} {
		tf.wantToolErr(t, "journal_search", alice, args, "query is required.")
	}
}

func TestOnThisDayTool(t *testing.T) {
	tf := newToolFixture(t)
	alice, bob := tf.s.Alice.User.ID, tf.s.Bob.User.ID
	ctx := context.Background()
	y2025 := write(t, tf.s, alice, localAt(2025, 12, 2, 9, 0), "A year ago", "Last year.")
	am := write(t, tf.s, alice, localAt(2024, 12, 2, 8, 0), "", "Morning, two years ago.")
	pm := write(t, tf.s, alice, localAt(2024, 12, 2, 20, 0), "", "Evening, two years ago.")
	write(t, tf.s, alice, localAt(2026, 12, 2, 7, 0), "", "Today.")
	write(t, tf.s, alice, localAt(2025, 12, 3, 7, 0), "", "Wrong day.")
	write(t, tf.s, bob, localAt(2025, 12, 2, 7, 0), "", "Bob's.")
	gone := write(t, tf.s, alice, localAt(2023, 12, 2, 7, 0), "", "Trashed.")
	if err := tf.s.Store.Trash(ctx, alice, gone.ID); err != nil {
		t.Fatal(err)
	}
	leap := write(t, tf.s, alice, localAt(2024, 2, 29, 12, 0), "", "Leap day.")

	got := tf.ok(t, "journal_on_this_day", alice, `{}`)
	if got["date"] != "2026-12-02" {
		t.Errorf("default date = %v, want today (2026-12-02)", got["date"])
	}
	if ids := entryIDs(t, got); !sameIDs(ids, y2025.ID, pm.ID, am.ID) {
		t.Errorf("ids = %v, want %v", ids, []int64{y2025.ID, pm.ID, am.ID})
	}
	first := got["entries"].([]any)[0].(map[string]any)
	if first["title"] != "A year ago" || first["excerpt"] != "Last year." || first["date"] != "2025-12-02" {
		t.Errorf("first = %v", first)
	}
	if ids := entryIDs(t, tf.ok(t, "journal_on_this_day", alice, `{"date":"2025-02-28"}`)); !sameIDs(ids, leap.ID) {
		t.Errorf("28 Feb 2025 = %v, want the 29 Feb 2024 entry %d", ids, leap.ID)
	}
	if ids := entryIDs(t, tf.ok(t, "journal_on_this_day", alice, `{"date":"2020-06-01"}`)); len(ids) != 0 {
		t.Errorf("nothing = %v", ids)
	}
	tf.wantToolErr(t, "journal_on_this_day", alice, `{"date":"2025-02-30"}`, "date must be a date like 2026-12-01.")
}

func TestStatsTool(t *testing.T) {
	tf := newToolFixture(t)
	alice, bob := tf.s.Alice.User.ID, tf.s.Bob.User.ID
	ctx := context.Background()
	empty := tf.ok(t, "journal_stats", alice, `{}`)
	for _, k := range []string{"current_streak", "longest_streak", "days_written_this_month", "days_written_this_year", "total_entries", "total_words"} {
		if empty[k] != float64(0) {
			t.Errorf("empty %s = %v, want 0", k, empty[k])
		}
	}

	for _, d := range []int{28, 29, 30} {
		writeFields(t, tf.s, alice, localAt(2026, 11, d, 9, 0), "good", 10)
	}
	writeFields(t, tf.s, alice, localAt(2026, 12, 1, 9, 0), "great", 20)
	writeFields(t, tf.s, alice, localAt(2026, 12, 1, 18, 0), "", 5)
	for _, d := range []int{10, 11, 12} {
		writeFields(t, tf.s, alice, localAt(2026, 10, d, 9, 0), "rough", 7)
	}
	writeFields(t, tf.s, alice, localAt(2026, 1, 5, 9, 0), "low", 1)
	// Older than 30 days: counts in the totals, not in the 30-day moods.
	writeFields(t, tf.s, alice, localAt(2025, 6, 1, 9, 0), "steady", 100)
	// Future-dated, trashed and Bob's never count.
	writeFields(t, tf.s, alice, localAt(2026, 12, 5, 9, 0), "great", 999)
	gone := writeFields(t, tf.s, alice, localAt(2026, 12, 2, 8, 0), "great", 999)
	if err := tf.s.Store.Trash(ctx, alice, gone.ID); err != nil {
		t.Fatal(err)
	}
	writeFields(t, tf.s, bob, localAt(2026, 12, 2, 8, 0), "great", 999)

	got := tf.ok(t, "journal_stats", alice, `{}`)
	if got["today"] != "2026-12-02" {
		t.Errorf("today = %v, want 2026-12-02", got["today"])
	}
	want := map[string]float64{
		"current_streak": 4, "longest_streak": 4, "days_written_this_month": 1, "days_written_this_year": 8,
		"total_entries": 10, "total_words": 30 + 25 + 21 + 1 + 100,
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %v, want %v", k, got[k], v)
		}
	}
	moods, _ := got["moods_last_30_days"].(map[string]any)
	wantMoods := map[string]float64{"great": 1, "good": 3, "steady": 0, "low": 0, "rough": 0}
	if len(moods) != 5 {
		t.Errorf("moods = %v, want all five moods", moods)
	}
	for k, v := range wantMoods {
		if moods[k] != v {
			t.Errorf("mood %s = %v, want %v", k, moods[k], v)
		}
	}

	// The Stats page shows the same numbers.
	cards := statCards(t, tf.s.Get(t, tf.s.Alice, "/journal/stats"))
	for card, key := range map[string]string{
		"Day streak": "current_streak", "Longest streak": "longest_streak",
		"Days written in December": "days_written_this_month", "Entries": "total_entries",
	} {
		if cards[card] != strconv.Itoa(int(got[key].(float64))) {
			t.Errorf("page %q = %q, tool %s = %v", card, cards[card], key, got[key])
		}
	}
	if cards["Words"] != "177" {
		t.Errorf("page words = %q", cards["Words"])
	}
}
