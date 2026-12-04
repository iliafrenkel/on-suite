package journal

import (
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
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
	// Photos are the entry's photos as tiles, in order; Coords is the
	// place's "lat, lng" for display, blank when there are none.
	Photos []photoTile
	Coords string
	// Prompt is the quiet line above the title, set only on a new entry.
	Prompt *promptView
	// Starters and Custom fill the template picker: the built-ins and the
	// user's own.
	Starters, Custom []pickerOption
	// TemplateKey is the picker option to preselect: the ?template= the
	// form was filled from, "" for None.
	TemplateKey string
	// Prefilled marks a form already filled, "template" from ?template= or
	// "quick" from the quick capture box's Full editor, so script offers a
	// leftover draft instead of restoring it over what is there.
	Prefilled string
}

// promptView is the rotating prompt. Exclude is the comma-separated indexes
// already shown, this one included, for the next shuffle.
type promptView struct {
	Index   int
	Text    string
	Exclude string
}

// newPrompt picks a prompt that is not in exclude and records it in Exclude,
// keeping at most the last 59 indexes so a shuffle always has somewhere to go.
func (a *App) newPrompt(exclude []int) *promptView {
	i := PickPrompt(exclude, a.intn)
	shown := append(append([]int(nil), exclude...), i)
	if len(shown) > len(prompts)-1 {
		shown = shown[len(shown)-(len(prompts)-1):]
	}
	parts := make([]string, len(shown))
	for k, n := range shown {
		parts[k] = strconv.Itoa(n)
	}
	return &promptView{Index: i, Text: prompts[i], Exclude: strings.Join(parts, ",")}
}

// prompt answers the shuffle button with another prompt.
func (a *App) prompt(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.userID(w, r); !ok {
		return
	}
	var exclude []int
	for _, f := range strings.Split(r.URL.Query().Get("exclude"), ",") {
		if len(exclude) == len(prompts) {
			break
		}
		// Junk and out-of-range values would take some of newPrompt's 59
		// slots of history without excluding anything (#663).
		if n, err := strconv.Atoi(f); err == nil && n >= 0 && n < len(prompts) {
			exclude = append(exclude, n)
		}
	}
	if err := a.deps.Render.Fragment(w, http.StatusOK, "journal/compose", "journal-prompt", a.newPrompt(exclude)); err != nil {
		a.deps.Errors.Internal(w, r, err)
	}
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
	ids := make([]int64, len(in.Photos))
	captions := make(map[int64]string, len(in.Photos))
	for i, p := range in.Photos {
		ids[i] = p.ID
		captions[p.ID] = p.Caption
	}
	attachable, err := a.store.Attachable(r.Context(), userID, id, ids)
	if err != nil {
		return composeView{}, err
	}
	tiles := make([]photoTile, len(attachable))
	for i, p := range attachable {
		tiles[i] = newPhotoTile(p, captions[p.ID])
	}
	v := composeView{
		ID: id, In: in, Errors: errs, TagOptions: tags,
		DetailsOpen: errs["date"] != "" || errs["time"] != "" || errs["place"] != "" || errs["coords"] != "" || errs["photos"] != "" || errs["mood"] != "",
		MetaLine:    metaLine(in, a.store.Now()),
		Photos:      tiles,
		Coords:      coordsText(in.Lat, in.Lng),
	}
	if err := a.fillPicker(r, userID, &v); err != nil {
		return composeView{}, err
	}
	return v, nil
}

// coordsText is "lat, lng" to four places, or "" when either is blank or
// not a number.
func coordsText(lat, lng string) string {
	la, err1 := strconv.ParseFloat(strings.TrimSpace(lat), 64)
	ln, err2 := strconv.ParseFloat(strings.TrimSpace(lng), 64)
	if err1 != nil || err2 != nil {
		return ""
	}
	return fmt.Sprintf("%.4f, %.4f", la, ln)
}

func (a *App) renderCompose(w http.ResponseWriter, r *http.Request, status int, v composeView) {
	title := "New entry"
	if v.ID != 0 {
		title = "Edit entry"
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
	in := EntryInput{Date: now.Format("2006-01-02"), Time: now.Format("15:04")}
	key := r.URL.Query().Get("template")
	if key != "" {
		o, err := a.templateOption(r, userID, key)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		in.Body, in.Tags = o.Body, o.Tags
	}
	v, err := a.composeView(r, userID, 0, in, nil)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if key == "" {
		v.Prompt = a.newPrompt(nil)
	} else {
		v.Prefilled, v.TemplateKey = "template", key
	}
	a.renderCompose(w, r, http.StatusOK, v)
}

// composeContinue is the quick capture box's Full editor (#694): the new-entry
// form filled with what was in the box, its text as the body and its mood,
// and its photo staged as a tile, so nothing typed is lost on the way. It
// saves no entry. An empty box goes to the empty form, as a link would.
func (a *App) composeContinue(w http.ResponseWriter, r *http.Request) {
	userID, ok := a.userID(w, r)
	if !ok {
		return
	}
	file, msg := readPhotoPart(r)
	if file != nil {
		defer func() { _ = file.Close() }()
	}
	if err := r.ParseForm(); err != nil {
		a.deps.Errors.Status(w, r, http.StatusBadRequest)
		return
	}
	body, mood := r.PostFormValue("body"), r.PostFormValue("mood")
	if strings.TrimSpace(body) == "" && mood == "" && file == nil && msg == "" {
		http.Redirect(w, r, "/journal/new", http.StatusSeeOther)
		return
	}
	now := a.store.Now().In(time.Local)
	in := EntryInput{Body: body, Mood: mood, Date: now.Format("2006-01-02"), Time: now.Format("15:04")}
	if file != nil && msg == "" {
		p, err := a.processPhoto(r.Context(), file)
		var pe *PhotoError
		switch {
		case errors.As(err, &pe):
			msg = pe.Message
		case err != nil:
			a.fail(w, r, err)
			return
		default:
			ph, err := a.store.AddPhoto(r.Context(), userID, p)
			if err != nil {
				a.fail(w, r, err)
				return
			}
			in.Photos = []PhotoInput{{ID: ph.ID}}
		}
	}
	var errs FieldErrors
	if msg != "" {
		errs = FieldErrors{"photos": msg}
	}
	v, err := a.composeView(r, userID, 0, in, errs)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	v.Prefilled = "quick"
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
	in := EntryInput{Title: e.Title, Body: e.Body, Date: at.Format("2006-01-02"), Time: at.Format("15:04"), Tags: strings.Join(e.Tags, ", "), Place: e.Place, Mood: e.Mood}
	if e.Lat != nil && e.Lng != nil {
		in.Lat = strconv.FormatFloat(*e.Lat, 'f', -1, 64)
		in.Lng = strconv.FormatFloat(*e.Lng, 'f', -1, 64)
	}
	v, err := a.composeView(r, userID, id, in, nil)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	v.Photos = make([]photoTile, len(e.Photos))
	for i, p := range e.Photos {
		v.Photos[i] = newPhotoTile(p, p.Caption)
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
	in := EntryInput{
		Title: r.PostFormValue("title"), Body: r.PostFormValue("body"),
		Date: r.PostFormValue("date"), Time: r.PostFormValue("time"), Tags: r.PostFormValue("tags"),
		Place: r.PostFormValue("place"), Mood: r.PostFormValue("mood"), Lat: r.PostFormValue("lat"), Lng: r.PostFormValue("lng"),
	}
	seen := map[int64]bool{}
	for _, raw := range r.PostForm["photo"] {
		id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
		if err != nil || id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		in.Photos = append(in.Photos, PhotoInput{ID: id, Caption: r.PostFormValue("caption-" + itoa(id))})
	}
	return in, true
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
