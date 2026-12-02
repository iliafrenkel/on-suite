package journal

import (
	"net/http"

	"github.com/iliafrenkel/on-suite/internal/platform/render"
)

type archiveView struct {
	Shell render.Shell
}

// archive is the Export & import page.
func (a *App) archive(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.userID(w, r); !ok {
		return
	}
	page := a.deps.Page(r, "Export & import")
	page.Data = archiveView{Shell: page.Shell}
	if err := a.deps.Render.Page(w, http.StatusOK, "journal/archive", page); err != nil {
		a.deps.Errors.Internal(w, r, err)
	}
}

// archiveExport streams the journal as a ZIP download. The file name is
// fixed, never derived from an entry.
func (a *App) archiveExport(w http.ResponseWriter, r *http.Request) {
	userID, ok := a.userID(w, r)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="journal-export.zip"`)
	w.Header().Set("Cache-Control", "no-store")
	if err := a.store.WriteArchive(r.Context(), w, userID); err != nil {
		// The status line is already sent; all that's left is to say so.
		a.log().Error("journal: archive export failed", "err", err)
	}
}
