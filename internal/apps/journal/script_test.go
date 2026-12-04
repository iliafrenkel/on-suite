package journal_test

import (
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/iliafrenkel/on-suite/internal/htmlassert"
)

func TestJournalScriptIsServed(t *testing.T) {
	s := newServer(t)
	rec := s.Do(t, s.Alice, httptest.NewRequest("GET", "/journal/journal.js", nil))
	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/javascript; charset=utf-8" {
		t.Errorf("Content-Type = %q", ct)
	}
	body := rec.Body.String()
	for _, fn := range []string{"autoGrow", "replaceRange", "formattingBar", "fullScreen", "drafts", "savedDraft", "metaLine", "detailsSummary", "preview", "notices", "photos", "quickPhoto", "quickFullEditor", "exifChip", "place", "lightbox", "moodChips", "filterClearLinks", "promptLine", "templatePicker", "onThisDay"} {
		if !strings.Contains(body, "function "+fn) {
			t.Errorf("journal.js lacks function %s", fn)
		}
	}
}

func TestPagesLoadTheScript(t *testing.T) {
	s := newServer(t)
	e := write(t, s, s.Alice.User.ID, localAt(2026, 12, 1, 7, 42), "", "Pillow fort.")
	// The reading view needs it too: that is where a saved draft is dropped.
	for _, p := range []string{"/journal/", "/journal/new", "/journal/e/" + strconv.FormatInt(e.ID, 10)} {
		s.Get(t, s.Alice, p).MustHave(`script[src="/journal/journal.js"]`)
	}
}

func TestComposerHooksForTheScript(t *testing.T) {
	s := newServer(t)
	doc := s.Get(t, s.Alice, "/journal/new")
	if v, _ := htmlassert.Attr(doc.MustHave(`#journal-fs`), "aria-label"); v != "Full screen" {
		t.Errorf("#journal-fs aria-label = %q", v)
	}
	if v, _ := htmlassert.Attr(doc.MustHave(`#journal-time`), "aria-label"); v != "Time" {
		t.Errorf("#journal-time aria-label = %q", v)
	}
	doc.MustHave(`.journal-wordcount`)
	doc.MustHave(`#journal-metaline`)
	if v, _ := htmlassert.Attr(doc.MustHave(`form.journal-compose`), "autocomplete"); v != "off" {
		t.Errorf("form autocomplete = %q", v)
	}
	if v, _ := htmlassert.Attr(doc.MustHave(`.journal-preview-btn`), "hx-trigger"); v != "journal-preview" {
		t.Errorf("preview hx-trigger = %q", v)
	}
}

func TestNoInlineScriptOrStyle(t *testing.T) {
	s := newServer(t)
	e := write(t, s, s.Alice.User.ID, time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local), "T", "Body.", "x")
	for _, p := range []string{"/journal/", "/journal/new", "/journal/e/" + idStr(e.ID), "/journal/trash"} {
		doc := s.Get(t, s.Alice, p)
		for _, n := range doc.QueryAll(`script`) {
			if _, ok := htmlassert.Attr(n, "src"); !ok {
				t.Errorf("%s: inline script", p)
			}
		}
		for _, n := range doc.QueryAll(`*`) {
			if _, ok := htmlassert.Attr(n, "style"); ok {
				t.Errorf("%s: style attribute", p)
			}
			for _, a := range n.Attr {
				if strings.HasPrefix(a.Key, "hx-on") {
					t.Errorf("%s: %s attribute", p, a.Key)
				}
			}
		}
	}
}

// Esc in a date or time field closes its native picker; full screen must
// skip that Esc (#648). The fields keep their picker types, and the Escape
// handler checks for a picker before it leaves full screen.
func TestFullScreenEscSkipsPickers(t *testing.T) {
	s := newServer(t)
	doc := s.Get(t, s.Alice, "/journal/new")
	for sel, want := range map[string]string{"#journal-date": "date", "#journal-time": "time"} {
		if v, _ := htmlassert.Attr(doc.MustHave(sel), "type"); v != want {
			t.Errorf("%s type = %q, want %q", sel, v, want)
		}
	}
	body := s.Do(t, s.Alice, httptest.NewRequest("GET", "/journal/journal.js", nil)).Body.String()
	esc := strings.Index(body, `e.key !== "Escape" || !fs.checked`)
	if esc < 0 {
		t.Fatal("journal.js lacks the full-screen Escape handler")
	}
	picker := strings.Index(body[esc:], "hasPicker(e.target)")
	leave := strings.Index(body[esc:], "fs.checked = false")
	if picker < 0 || leave < 0 || picker > leave {
		t.Error("full-screen Escape handler must skip picker fields before leaving full screen")
	}
	if !strings.Contains(body, `"date", "time", "datetime-local"`) {
		t.Error("PICKER_TYPES lacks the date and time types")
	}
}

// applyDraft tells the date and time fields as well as the body, so the
// meta line follows a draft restored from the template page's offer (#661).
func TestApplyDraftTellsTheMetaLine(t *testing.T) {
	s := newServer(t)
	body := s.Do(t, s.Alice, httptest.NewRequest("GET", "/journal/journal.js", nil)).Body.String()
	start := strings.Index(body, "function applyDraft(")
	if start < 0 {
		t.Fatal("journal.js lacks applyDraft")
	}
	fn := body[start:]
	fn = fn[:strings.Index(fn, "\n\t\t}\n")]
	if !strings.Contains(fn, `["body", "date", "time"]`) || !strings.Contains(fn, `new Event("input"`) {
		t.Errorf("applyDraft doesn't dispatch input on body, date and time:\n%s", fn)
	}
}

// A failed Preview request switches back to the editor (#650).
func TestFailedPreviewShowsTheEditor(t *testing.T) {
	s := newServer(t)
	body := s.Do(t, s.Alice, httptest.NewRequest("GET", "/journal/journal.js", nil)).Body.String()
	start := strings.Index(body, "function preview()")
	if start < 0 {
		t.Fatal("journal.js lacks preview")
	}
	fn := body[start:]
	fn = fn[:strings.Index(fn, "\n\t}\n")]
	for _, want := range []string{`"htmx:responseError"`, `"htmx:sendError"`, `"htmx:timeout"`, "show(false)"} {
		if !strings.Contains(fn, want) {
			t.Errorf("preview lacks %s", want)
		}
	}
}

// The formatting bar edits the body through replaceRange, which keeps the
// browser's undo history; assigning ta.value directly would clear it (#649).
func TestFormattingKeepsUndo(t *testing.T) {
	s := newServer(t)
	body := s.Do(t, s.Alice, httptest.NewRequest("GET", "/journal/journal.js", nil)).Body.String()
	if !strings.Contains(body, `document.execCommand("insertText", false, text)`) {
		t.Error("replaceRange doesn't use insertText")
	}
	for _, fn := range []string{"wrap", "prefixLines", "link"} {
		start := strings.Index(body, "function "+fn+"(ta")
		if start < 0 {
			t.Fatalf("journal.js lacks %s", fn)
		}
		code := body[start:]
		code = code[:strings.Index(code, "\n\t}\n")]
		if !strings.Contains(code, "replaceRange(ta,") {
			t.Errorf("%s doesn't go through replaceRange", fn)
		}
		if strings.Contains(code, "ta.value =") {
			t.Errorf("%s assigns ta.value, which clears undo", fn)
		}
	}
}

// A second declaration of a function hoists over the first and silently
// replaces it, so every function declared in the script's own scope (one tab in) in journal.js needs its own name.
func TestJournalScriptHasNoDuplicateFunctions(t *testing.T) {
	s := newServer(t)
	rec := s.Do(t, s.Alice, httptest.NewRequest("GET", "/journal/journal.js", nil))
	seen := map[string]int{}
	for _, m := range regexp.MustCompile(`(?m)^\tfunction\s+(\w+)\s*\(`).FindAllStringSubmatch(rec.Body.String(), -1) {
		seen[m[1]]++
	}
	for name, n := range seen {
		if n > 1 {
			t.Errorf("journal.js declares function %s %d times", name, n)
		}
	}
}

// filterClearLinks rebuilds the mood and day clear links from the whole
// filter form, so each keeps the other filter. That needs both hidden inputs
// inside the form and both links where the script looks for them.
func TestFilterClearLinksHaveTheirHooks(t *testing.T) {
	s := newServer(t)
	s.Clock.Set(localAt(2026, 12, 1, 12, 0))
	writeMood(t, s, localAt(2026, 11, 11, 10, 0), "Good eleventh.", "good", "x")

	doc := s.Get(t, s.Alice, "/journal/?mood=good&date=2026-11-11&tag=x")
	if v, _ := htmlassert.Attr(doc.MustHave(`.journal-filters input[name="mood"]`), "value"); v != "good" {
		t.Errorf("hidden mood = %q", v)
	}
	if v, _ := htmlassert.Attr(doc.MustHave(`.journal-filters input[name="date"]`), "value"); v != "2026-11-11" {
		t.Errorf("hidden date = %q", v)
	}
	doc.MustHave(`.journal-filters .journal-mood-filter a[aria-label]`)
	doc.MustHave(`.journal-filters .journal-date-filter a[aria-label]`)
	// The links the server bakes in each keep the other filter.
	if h, _ := htmlassert.Attr(doc.MustHave(".journal-mood-filter a"), "href"); h != "/journal/?date=2026-11-11&tag=x" {
		t.Errorf("mood clear = %q", h)
	}
	if h, _ := htmlassert.Attr(doc.MustHave(".journal-date-filter a"), "href"); h != "/journal/?mood=good&tag=x" {
		t.Errorf("date clear = %q", h)
	}

	rec := s.Do(t, s.Alice, httptest.NewRequest("GET", "/journal/journal.js", nil))
	body := rec.Body.String()
	for _, want := range []string{"new FormData(form)", `name: "mood"`, `name: "date"`} {
		if !strings.Contains(body, want) {
			t.Errorf("journal.js lacks %s", want)
		}
	}
}
