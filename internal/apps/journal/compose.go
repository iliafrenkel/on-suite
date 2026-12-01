package journal

import (
	"errors"
	"html/template"
	"net/http"
	"strings"
	"time"

	"github.com/iliafrenkel/on-suite/internal/platform/markdown"
	"github.com/iliafrenkel/on-suite/internal/platform/render"
)

// composeView is the composer page: the new-entry and edit forms (spec
// §4.1-4.2). ID is 0 for a new entry. Shell carries the CSRF token the form
// needs, on a first render and on a refused one alike.
type composeView struct {
	Shell       render.Shell
	ID          int64
	In          EntryInput
	Errors      FieldErrors
	DetailsOpen bool
	TagOptions  []string
	// MetaLine is the quiet date line under the title, like
	// "TUE 1 DEC 2026 · 21:12".
	MetaLine string
}

// DraftKey is the localStorage key journal.js keeps this form's draft under.
func (v composeView) DraftKey() string {
	if v.ID == 0 {
		return "journal:draft:new"
	}
	return "journal:draft:" + itoa(v.ID)
}

// CancelURL is where Cancel goes: back to the entry, or to the timeline.
func (v composeView) CancelURL() string {
	if v.ID == 0 {
		return "/journal/"
	}
	return "/journal/e/" + itoa(v.ID)
}

// metaLine formats the entry's moment in local time. A date or time that
// doesn't parse (a refused form) falls back to fallback.
func metaLine(in EntryInput, fallback time.Time) string {
	at, err := time.ParseInLocation("2006-01-02 15:04", in.Date+" "+in.Time, time.Local)
	if err != nil {
		at = fallback.In(time.Local)
	}
	return strings.ToUpper(at.Format("Mon 2 Jan 2006")) + " · " + at.Format("15:04")
}

// composeView fills in everything but In and Errors.
func (a *App) composeView(r *http.Request, userID, id int64, in EntryInput, errs FieldErrors) (composeView, error) {
	tags, err := a.store.Tags(r.Context(), userID)
	if err != nil {
		return composeView{}, err
	}
	return composeView{
		ID: id, In: in, Errors: errs, TagOptions: tags,
		DetailsOpen: errs["date"] != "" || errs["time"] != "",
		MetaLine:    metaLine(in, a.store.Now()),
	}, nil
}

func (a *App) renderCompose(w http.ResponseWriter, r *http.Request, status int, v composeView) {
	title := "New entry · ON Journal"
	if v.ID != 0 {
		title = "Edit entry · ON Journal"
	}
	page := a.deps.Page(r, title)
	v.Shell = page.Shell
	page.Data = v
	if err := a.deps.Render.Page(w, status, "journal/compose", page); err != nil {
		a.deps.Errors.Internal(w, r, err)
	}
}

// composeNew is the empty form, dated now.
func (a *App) composeNew(w http.ResponseWriter, r *http.Request) {
	userID, ok := a.userID(w, r)
	if !ok {
		return
	}
	now := a.store.Now().In(time.Local)
	v, err := a.composeView(r, userID, 0, EntryInput{Date: now.Format("2006-01-02"), Time: now.Format("15:04")}, nil)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.renderCompose(w, r, http.StatusOK, v)
}

// createEntry saves the new entry, or shows the form again with what was
// wrong.
func (a *App) createEntry(w http.ResponseWriter, r *http.Request) {
	userID, ok := a.userID(w, r)
	if !ok {
		return
	}
	in, ok := a.formInput(w, r)
	if !ok {
		return
	}
	f, err := in.Parse(time.Local)
	if err == nil {
		var e Entry
		if e, err = a.store.Create(r.Context(), userID, f); err == nil {
			http.Redirect(w, r, "/journal/e/"+itoa(e.ID), http.StatusSeeOther)
			return
		}
	}
	a.composeFailed(w, r, userID, 0, in, err)
}

// composeEdit is the form prefilled from an entry, its moment in local time.
func (a *App) composeEdit(w http.ResponseWriter, r *http.Request) {
	userID, ok := a.userID(w, r)
	if !ok {
		return
	}
	id, ok := a.pathID(w, r)
	if !ok {
		return
	}
	e, err := a.store.Entry(r.Context(), userID, id)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	at := e.At.In(time.Local)
	in := EntryInput{Title: e.Title, Body: e.Body, Date: at.Format("2006-01-02"), Time: at.Format("15:04"), Tags: strings.Join(e.Tags, ", ")}
	v, err := a.composeView(r, userID, id, in, nil)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.renderCompose(w, r, http.StatusOK, v)
}

// updateEntry saves the changes, or shows the form again.
func (a *App) updateEntry(w http.ResponseWriter, r *http.Request) {
	userID, ok := a.userID(w, r)
	if !ok {
		return
	}
	id, ok := a.pathID(w, r)
	if !ok {
		return
	}
	// Someone else's or a trashed entry is a 404 whatever was typed.
	if _, err := a.store.Entry(r.Context(), userID, id); err != nil {
		a.fail(w, r, err)
		return
	}
	in, ok := a.formInput(w, r)
	if !ok {
		return
	}
	f, err := in.Parse(time.Local)
	if err == nil {
		if _, err = a.store.Update(r.Context(), userID, id, f); err == nil {
			http.Redirect(w, r, "/journal/e/"+itoa(id), http.StatusSeeOther)
			return
		}
	}
	a.composeFailed(w, r, userID, id, in, err)
}

func (a *App) formInput(w http.ResponseWriter, r *http.Request) (EntryInput, bool) {
	if err := r.ParseForm(); err != nil {
		a.deps.Errors.Status(w, r, http.StatusBadRequest)
		return EntryInput{}, false
	}
	return EntryInput{
		Title: r.PostFormValue("title"), Body: r.PostFormValue("body"),
		Date: r.PostFormValue("date"), Time: r.PostFormValue("time"), Tags: r.PostFormValue("tags"),
	}, true
}

// composeFailed answers a refused save: a 422 with the form and its
// messages for bad input, the usual mapping for anything else.
func (a *App) composeFailed(w http.ResponseWriter, r *http.Request, userID, id int64, in EntryInput, err error) {
	var verr *ValidationError
	if !errors.As(err, &verr) {
		a.fail(w, r, err)
		return
	}
	v, err := a.composeView(r, userID, id, in, verr.Fields)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.renderCompose(w, r, http.StatusUnprocessableEntity, v)
}

// previewView is the preview block's data: Body is empty for nothing to show.
type previewView struct{ Body template.HTML }

// preview renders the body as it will read, as a fragment for #journal-preview.
func (a *App) preview(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.userID(w, r); !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		a.deps.Errors.Status(w, r, http.StatusBadRequest)
		return
	}
	var v previewView
	if body := strings.TrimSpace(r.PostFormValue("body")); body != "" {
		v.Body = markdown.RenderSimple(body)
	}
	if err := a.deps.Render.Fragment(w, http.StatusOK, "journal/compose", "journal-preview", v); err != nil {
		a.deps.Errors.Internal(w, r, err)
	}
}
