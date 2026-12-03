package markdown

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestRenderSimpleSyntax(t *testing.T) {
	tests := []struct {
		src  string
		want []string
	}{
		{"# A", []string{`<h1 dir="auto">A</h1>`}},
		{"**b** *i* `c`", []string{"<strong>b</strong>", "<em>i</em>", "<code>c</code>"}},
		{"- x", []string{"<ul>", `<li dir="auto">x</li>`}},
		{"1. x", []string{"<ol>"}},
		{"> q", []string{`<blockquote dir="auto">`}},
		{"---", []string{"<hr>"}},
		{"#### d", []string{`<h3 dir="auto">d</h3>`}},
	}
	for _, tt := range tests {
		got := string(RenderSimple(tt.src))
		for _, w := range tt.want {
			if !strings.Contains(got, w) {
				t.Errorf("RenderSimple(%q) = %q, want it to contain %q", tt.src, got, w)
			}
		}
	}
}

func TestRenderSimpleLinks(t *testing.T) {
	got := string(RenderSimple("[a](https://x.test)"))
	if !strings.Contains(got, `href="https://x.test"`) || !strings.Contains(got, "noreferrer") {
		t.Errorf("https link = %q, want href and rel with noreferrer", got)
	}
	if got := string(RenderSimple("[a](mailto:me@x.test)")); !strings.Contains(got, `href="mailto:me@x.test"`) {
		t.Errorf("mailto link = %q, want href kept", got)
	}
	if got := string(RenderSimple("[a](javascript:alert(1))")); strings.Contains(got, "href") {
		t.Errorf("javascript link = %q, want no href", got)
	}
}

func TestRenderSimpleStripsHTML(t *testing.T) {
	srcs := []string{
		"<script>alert(1)</script>",
		"<img src=x onerror=alert(1)>",
		`<div style="x">hi</div>`,
		"<iframe src=x></iframe>",
	}
	for _, src := range srcs {
		got := string(RenderSimple(src))
		for _, bad := range []string{"<script", "<img", "onerror", "<div", "style=", "<iframe"} {
			if strings.Contains(got, bad) {
				t.Errorf("RenderSimple(%q) = %q, contains %q", src, got, bad)
			}
		}
	}
}

func TestRenderSimpleHebrewParagraph(t *testing.T) {
	got := string(RenderSimple("Hello\n\nשלום עולם"))
	if n := strings.Count(got, `<p dir="auto">`); n != 2 {
		t.Errorf("got %d dir=auto paragraphs in %q, want 2", n, got)
	}
	if !strings.Contains(got, "שלום עולם") {
		t.Errorf("Hebrew text altered: %q", got)
	}
}

func TestExcerpt(t *testing.T) {
	if got := Excerpt("**Bold** and [link](https://x.test)", 100); got != "Bold and link" {
		t.Errorf("Excerpt = %q, want %q", got, "Bold and link")
	}

	long := strings.TrimSpace(strings.Repeat("word ", 50))
	got := Excerpt(long, 20)
	if !strings.HasSuffix(got, "…") {
		t.Errorf("Excerpt = %q, want trailing …", got)
	}
	if n := utf8.RuneCountInString(got); n > 21 {
		t.Errorf("Excerpt has %d runes, want <= 21", n)
	}
	for _, w := range strings.Fields(strings.TrimSuffix(got, "…")) {
		if w != "word" {
			t.Errorf("Excerpt %q cut mid-word at %q", got, w)
		}
	}

	if got := Excerpt("short body", 100); got != "short body" {
		t.Errorf("Excerpt = %q, want no ellipsis", got)
	}
	if got := Excerpt("# T\n\nfirst\nsecond", 100); got != "T. first second" {
		t.Errorf("Excerpt = %q, want blocks and soft breaks separated by one space", got)
	}
}

// A heading gets a full stop so it doesn't run into the next sentence,
// unless it already ends in punctuation (#658).
func TestExcerptHeadings(t *testing.T) {
	for src, want := range map[string]string{
		"# Saturday\n\nWent to the market.":           "Saturday. Went to the market.",
		"## Highlights:\n\nA swim.":                   "Highlights: A swim.",
		"### Really?\n\nYes.":                         "Really? Yes.",
		"## Done.\n\nRest.":                           "Done. Rest.",
		"Intro line.\n\n## *Lessons*\n\n- one\n- two": "Intro line. Lessons. one two",
		"Saturday\n========\n\nWent out.":             "Saturday. Went out.",
		"#\n\nEmpty heading.":                         "Empty heading.",
	} {
		if got := Excerpt(src, 100); got != want {
			t.Errorf("Excerpt(%q) = %q, want %q", src, got, want)
		}
	}
}

// TitledExcerpt leaves out a leading heading that repeats the title, and
// only that (#658).
func TestTitledExcerpt(t *testing.T) {
	for _, c := range []struct{ src, title, want string }{
		{"# Saturday\n\nWent to the market.", "Saturday", "Went to the market."},
		{"# saturday \n\nWent out.", " SATURDAY", "Went out."},
		{"# Saturday\n\nWent out.", "Sunday", "Saturday. Went out."},
		{"# Saturday\n\nWent out.", "", "Saturday. Went out."},
		{"Went out.\n\n# Saturday", "Saturday", "Went out. Saturday."},
		{"# **Saturday**\n\nWent out.", "Saturday", "Went out."},
	} {
		if got := TitledExcerpt(c.src, c.title, 100); got != c.want {
			t.Errorf("TitledExcerpt(%q, %q) = %q, want %q", c.src, c.title, got, c.want)
		}
	}
}
