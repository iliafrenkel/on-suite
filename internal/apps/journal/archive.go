package journal

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// captionEscaper backslash-escapes the characters that would end an image's
// alt text early.
var captionEscaper = strings.NewReplacer(`\`, `\\`, `]`, `\]`)

// quote is s as a JSON string, which is also a valid YAML double-quoted one.
func quote(s string) string {
	b, _ := json.Marshal(s) // a string always marshals
	return string(b)
}

// entryMarkdown is the entry as a standalone Markdown file: YAML frontmatter,
// the body as written, then its photos in order.
func entryMarkdown(e ExportEntry) string {
	at := e.EntryAt.In(time.Local)
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("date: " + e.EntryDate + "\n")
	b.WriteString("time: " + quote(at.Format("15:04")) + "\n")
	if e.Title != "" {
		b.WriteString("title: " + quote(e.Title) + "\n")
	}
	if e.Mood != "" {
		b.WriteString("mood: " + e.Mood + "\n")
	}
	if len(e.Tags) > 0 {
		quoted := make([]string, len(e.Tags))
		for i, t := range e.Tags {
			quoted[i] = quote(t)
		}
		b.WriteString("tags: [" + strings.Join(quoted, ", ") + "]\n")
	}
	if e.Location != "" {
		b.WriteString("location: " + quote(e.Location) + "\n")
	}
	if e.Latitude != nil && e.Longitude != nil {
		b.WriteString("coordinates: [" + strconv.FormatFloat(*e.Latitude, 'f', -1, 64) +
			", " + strconv.FormatFloat(*e.Longitude, 'f', -1, 64) + "]\n")
	}
	b.WriteString("---\n\n")
	b.WriteString(e.Body)
	for _, p := range e.Photos {
		fmt.Fprintf(&b, "\n\n![%s](../photos/%d.jpg)", captionEscaper.Replace(p.Caption), p.ID)
	}
	b.WriteString("\n")
	return b.String()
}

// WriteArchive writes userID's journal to w as a ZIP: journal.json, one
// Markdown file per entry and every photo's JPEG. Trashed entries are left
// out. The ZIP is streamed; the database is not held open while it is written.
func (st *Store) WriteArchive(ctx context.Context, w io.Writer, userID int64) error {
	payload, err := st.Export(ctx, userID)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(w)
	put := func(name string, write func(io.Writer) error) error {
		f, err := zw.Create(name)
		if err != nil {
			return fmt.Errorf("journal: archive %s: %w", name, err)
		}
		return write(f)
	}
	err = put("journal.json", func(f io.Writer) error {
		enc := json.NewEncoder(f)
		enc.SetIndent("", "  ")
		return enc.Encode(payload)
	})
	if err != nil {
		return err
	}
	for _, e := range payload.Entries {
		err := put(fmt.Sprintf("entries/%s-%d.md", e.EntryDate, e.ID), func(f io.Writer) error {
			_, err := io.WriteString(f, entryMarkdown(e))
			return err
		})
		if err != nil {
			return err
		}
		for _, p := range e.Photos {
			data, _, err := st.PhotoData(ctx, userID, p.ID, false)
			if err != nil {
				return err
			}
			if err := put(p.File, func(f io.Writer) error {
				_, err := f.Write(data)
				return err
			}); err != nil {
				return err
			}
		}
	}
	if err := zw.Close(); err != nil {
		return fmt.Errorf("journal: close archive: %w", err)
	}
	return nil
}
