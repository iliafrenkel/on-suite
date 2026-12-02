package journal

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/iliafrenkel/on-suite/internal/platform/render"
)

const (
	importNoFile = "Choose a Journal archive to import."
	importTooBig = "Archives can be up to 200 MB."
)

type archiveView struct {
	Shell render.Shell
	// Notice is what an import did; Error is why it changed nothing.
	Notice, Error string
}

// archive is the Export & import page.
func (a *App) archive(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.userID(w, r); !ok {
		return
	}
	a.renderArchive(w, r, http.StatusOK, archiveView{})
}

func (a *App) renderArchive(w http.ResponseWriter, r *http.Request, status int, v archiveView) {
	page := a.deps.Page(r, "Export & import")
	v.Shell = page.Shell
	page.Data = v
	if err := a.deps.Render.Page(w, status, "journal/archive", page); err != nil {
		a.deps.Errors.Internal(w, r, err)
	}
}

// archiveImport takes an archive in multipart field "archive", checks all
// of it, then writes it in one go. Both outcomes re-render the page: 200
// with what was imported, 422 with why nothing was.
func (a *App) archiveImport(w http.ResponseWriter, r *http.Request) {
	userID, ok := a.userID(w, r)
	if !ok {
		return
	}
	refuse := func(msg string) { a.renderArchive(w, r, http.StatusUnprocessableEntity, archiveView{Error: msg}) }

	// Usually a no-op: the CSRF layer has parsed the form already, spooling
	// the file to disk past 1 MB.
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var tooLarge *http.MaxBytesError
		switch {
		case errors.As(err, &tooLarge):
			refuse(importTooBig)
		case errors.Is(err, http.ErrNotMultipart):
			refuse(importNoFile)
		default:
			refuse(importNotArchive)
		}
		return
	}
	file, header, err := r.FormFile("archive")
	if errors.Is(err, http.ErrMissingFile) {
		refuse(importNoFile)
		return
	}
	if err != nil {
		a.deps.Errors.Internal(w, r, err)
		return
	}
	defer func() { _ = file.Close() }()

	in, err := ReadArchive(file, header.Size)
	var ie *ImportError
	if errors.As(err, &ie) {
		refuse(ie.Message)
		return
	}
	if err != nil {
		a.deps.Errors.Internal(w, r, err)
		return
	}
	res, err := a.store.ImportArchive(r.Context(), userID, in)
	if err != nil {
		a.deps.Errors.Internal(w, r, err)
		return
	}
	a.renderArchive(w, r, http.StatusOK, archiveView{Notice: importNotice(res)})
}

// importNotice says what an import did, e.g. "Imported 12 entries and 2
// templates. Skipped 3 already in your journal."
func importNotice(res ImportResult) string {
	msg := fmt.Sprintf("Imported %s and %s.", plural(res.Entries, "entry", "entries"), plural(res.Templates, "template", "templates"))
	if res.Skipped > 0 {
		msg += fmt.Sprintf(" Skipped %d already in your journal.", res.Skipped)
	}
	return msg
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// archiveExport streams the journal as a ZIP download. The file name is
// fixed, never derived from an entry.
func (a *App) archiveExport(w http.ResponseWriter, r *http.Request) {
	userID, ok := a.userID(w, r)
	if !ok {
		return
	}
	// Read everything first, so a failure is an error page, not an empty ZIP.
	payload, err := a.store.Export(r.Context(), userID)
	if err != nil {
		a.deps.Errors.Internal(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="journal-export.zip"`)
	w.Header().Set("Cache-Control", "no-store")
	if err := a.store.WriteArchivePayload(r.Context(), w, userID, payload); err != nil {
		// The status line is already sent; all that's left is to say so. A
		// reader who went away is not worth an error.
		if r.Context().Err() != nil {
			a.log().Warn("journal: archive export interrupted", "err", err)
			return
		}
		a.log().Error("journal: archive export failed", "err", err)
	}
}
