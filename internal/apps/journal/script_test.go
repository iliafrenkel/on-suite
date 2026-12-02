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
	for _, fn := range []string{"autoGrow", "formattingBar", "fullScreen", "drafts", "savedDraft", "metaLine", "detailsSummary", "preview", "notices", "photos", "quickPhoto", "exifChip", "place", "lightbox", "moodChips", "promptLine", "templatePicker", "onThisDay"} {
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
