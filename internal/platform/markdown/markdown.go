// Package markdown renders the small Markdown subset ON Journal entries are
// written in (spec docs/superpowers/specs/2026-12-01-on-journal-design.md
// §4.2, §8.2) and produces plain-text excerpts of it.
//
// It is goldmark rather than Notes' own renderer because Notes' is a
// line-oriented outliner format; a journal entry is prose with paragraphs,
// lists and quotes, which is what CommonMark is for. Raw HTML in the source
// is never rendered, and the output goes through an allowlist sanitiser as a
// second line of defence. It is a leaf: it imports nothing from the suite.
package markdown

import (
	"bytes"
	"html/template"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// md is built once; goldmark.Markdown is safe for concurrent use. The default
// CommonMark parser with no html.WithUnsafe drops raw HTML.
var md = goldmark.New()

// policy is built once. Entries may be right-to-left, so block elements carry
// dir="auto" and let the browser pick each block's direction.
var policy = sync.OnceValue(func() *bluemonday.Policy {
	p := bluemonday.NewPolicy()
	p.AllowElements("h1", "h2", "h3", "p", "br", "strong", "em", "ul", "ol", "li",
		"blockquote", "code", "hr")
	p.AllowAttrs("dir").Matching(regexp.MustCompile("^auto$")).
		OnElements("p", "li", "blockquote", "h1", "h2", "h3")
	p.AllowAttrs("href").OnElements("a")
	p.AllowURLSchemes("http", "https", "mailto")
	p.RequireNoFollowOnLinks(true)
	p.RequireNoReferrerOnLinks(true)
	return p
})

// RenderSimple renders src to sanitised HTML. Headings deeper than h3 render
// as h3, so an entry cannot outrank the page's own headings.
func RenderSimple(src string) template.HTML {
	source := []byte(src)
	doc := md.Parser().Parse(text.NewReader(source))
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.Heading:
			if n.Level > 3 {
				n.Level = 3
			}
			n.SetAttributeString("dir", []byte("auto"))
		case *ast.Paragraph, *ast.ListItem, *ast.Blockquote:
			n.SetAttributeString("dir", []byte("auto"))
		}
		return ast.WalkContinue, nil
	})
	var buf bytes.Buffer
	if err := md.Renderer().Render(&buf, source, doc); err != nil {
		return ""
	}
	return template.HTML(policy().SanitizeBytes(buf.Bytes()))
}

// Excerpt returns the plain text of src with markup removed and whitespace
// collapsed, cut to at most max runes at the last space, with … appended only
// when it was cut.
func Excerpt(src string, max int) string {
	source := []byte(src)
	doc := md.Parser().Parse(text.NewReader(source))
	var sb strings.Builder
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		switch n := n.(type) {
		case *ast.Text:
			if entering {
				sb.Write(n.Segment.Value(source))
				if n.SoftLineBreak() || n.HardLineBreak() {
					sb.WriteByte(' ')
				}
			}
		case *ast.String:
			if entering {
				sb.Write(n.Value)
			}
		default:
			// Separate blocks so "# T" and the paragraph after it don't fuse.
			if !entering && n.Type() == ast.TypeBlock {
				sb.WriteByte(' ')
			}
		}
		return ast.WalkContinue, nil
	})
	plain := strings.Join(strings.Fields(sb.String()), " ")
	if utf8.RuneCountInString(plain) <= max {
		return plain
	}
	runes := []rune(plain)
	cut := runes[:max]
	if runes[max] != ' ' {
		if i := lastSpace(cut); i > 0 {
			cut = cut[:i]
		}
	}
	return strings.TrimRight(string(cut), " ") + "…"
}

func lastSpace(r []rune) int {
	for i := len(r) - 1; i >= 0; i-- {
		if r[i] == ' ' {
			return i
		}
	}
	return -1
}
