package journal

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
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
	return st.WriteArchivePayload(ctx, w, userID, payload)
}

// WriteArchivePayload is WriteArchive for a payload already read with Export,
// so a caller can fail before it has written anything.
func (st *Store) WriteArchivePayload(ctx context.Context, w io.Writer, userID int64, payload ExportPayload) error {
	zw := zip.NewWriter(w)
	put := func(name string, write func(io.Writer) error) error {
		f, err := zw.Create(name)
		if err != nil {
			return fmt.Errorf("journal: archive %s: %w", name, err)
		}
		return write(f)
	}
	err := put("journal.json", func(f io.Writer) error {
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
			// A JPEG barely deflates, so it is stored as it is.
			f, err := zw.CreateHeader(&zip.FileHeader{Name: p.File, Method: zip.Store})
			if err != nil {
				return fmt.Errorf("journal: archive %s: %w", p.File, err)
			}
			if _, err := f.Write(data); err != nil {
				return err
			}
		}
	}
	if err := zw.Close(); err != nil {
		return fmt.Errorf("journal: close archive: %w", err)
	}
	return nil
}

// maxArchiveJSON bounds journal.json as read back from an archive.
const maxArchiveJSON = 50 << 20

// archiveBodyLimit is the largest archive upload the import route reads.
const archiveBodyLimit = 200 << 20

// maxArchivePhotoBytes bounds the photo bytes one import reads, all photos
// together, so a small, well-compressed archive can't expand past what an
// upload could carry. A variable only so tests can lower it.
var maxArchivePhotoBytes int64 = archiveBodyLimit

// ReadArchive opens an archive ZIP and checks all of it — journal.json, every
// entry and template as their forms would, and every listed photo — before
// anything is written. Only journal.json and photos/ are read. A problem is
// an *ImportError with the message to show.
func ReadArchive(r io.ReaderAt, size int64) (ArchiveImport, error) {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return ArchiveImport{}, importErr(importNotArchive)
	}
	files := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		if _, seen := files[f.Name]; !seen {
			files[f.Name] = f
		}
	}

	jf := files["journal.json"]
	if jf == nil {
		return ArchiveImport{}, importErr(importNotArchive)
	}
	raw, err := readZipFile(jf, maxArchiveJSON)
	if err != nil {
		return ArchiveImport{}, importErr(importNotArchive)
	}
	var payload ExportPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return ArchiveImport{}, importErr(importNotArchive)
	}
	if payload.Version != exportVersion {
		return ArchiveImport{}, importErr(importNewer)
	}

	out := ArchiveImport{
		Entries:   make([]importEntry, 0, len(payload.Entries)),
		Templates: make([]TemplateFields, 0, len(payload.Templates)),
	}
	// Each photo file may be listed once, and all of them together are read
	// only up to maxArchivePhotoBytes.
	usedPhotos := map[string]bool{}
	photoBudget := maxArchivePhotoBytes
	for i, e := range payload.Entries {
		f, msg := validateEntry(e)
		if msg != "" {
			return ArchiveImport{}, importErr(fmt.Sprintf("Entry %d in the archive isn't valid: %s", i+1, msg))
		}
		ie := importEntry{Fields: f}
		for _, p := range e.Photos {
			pf := files[p.File]
			if pf == nil || !strings.HasPrefix(p.File, "photos/") || usedPhotos[p.File] {
				return ArchiveImport{}, importErr(badArchivePhoto)
			}
			usedPhotos[p.File] = true
			data, err := readZipFile(pf, min(maxStoredBytes, photoBudget))
			if err != nil {
				return ArchiveImport{}, importErr(badArchivePhoto)
			}
			photoBudget -= int64(len(data))
			pp, err := RebuildThumb(data)
			if err != nil {
				return ArchiveImport{}, importErr(badArchivePhoto)
			}
			ie.Photos = append(ie.Photos, importPhoto{Photo: pp, Caption: strings.TrimSpace(p.Caption)})
		}
		out.Entries = append(out.Entries, ie)
	}
	for i, t := range payload.Templates {
		f, msg := validateTemplate(t)
		if msg != "" {
			return ArchiveImport{}, importErr(fmt.Sprintf("Template %d in the archive isn't valid: %s", i+1, msg))
		}
		out.Templates = append(out.Templates, f)
	}
	return out, nil
}

// errZipFileTooBig is a file in the archive longer than its limit.
var errZipFileTooBig = errors.New("journal: archive file too big")

// readZipFile reads one file from the archive, refusing it past limit
// bytes without reading further, whatever its header claims.
func readZipFile(f *zip.File, limit int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errZipFileTooBig
	}
	return data, nil
}
