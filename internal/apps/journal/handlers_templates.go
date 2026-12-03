package journal

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/iliafrenkel/on-suite/internal/platform/render"
)

// templateRow is one line of the Templates page.
type templateRow struct {
	Key       string // a built-in's key, or the stored id as text
	Name      string
	FirstLine string
	Tags      []string
	Builtin   bool
}

type templatesView struct {
	Builtin []templateRow
	Yours   []templateRow
	Shell   render.Shell
}

// firstLine is a template's first non-blank line without its heading mark.
func firstLine(body string) string {
	for _, l := range strings.Split(body, "\n") {
		if l = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(l), "#")); l != "" {
			return l
		}
	}
	return ""
}

// templatesPage lists the built-in templates and the user's own.
func (a *App) templatesPage(w http.ResponseWriter, r *http.Request) {
	userID, ok := a.userID(w, r)
	if !ok {
		return
	}
	mine, err := a.store.ListTemplates(r.Context(), userID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	var v templatesView
	for _, s := range Starters() {
		v.Builtin = append(v.Builtin, templateRow{Key: s.Key, Name: s.Name, FirstLine: firstLine(s.Body), Builtin: true})
	}
	for _, t := range mine {
		v.Yours = append(v.Yours, templateRow{Key: itoa(t.ID), Name: t.Name, FirstLine: firstLine(t.Body), Tags: t.Tags})
	}
	page := a.deps.Page(r, "Templates")
	v.Shell = page.Shell
	page.Data = v
	if err := a.deps.Render.Page(w, http.StatusOK, "journal/templates", page); err != nil {
		a.deps.Errors.Internal(w, r, err)
	}
}

// templateFormView is the new and edit template form. ID is 0 for a new one.
type templateFormView struct {
	Shell      render.Shell
	ID         int64
	In         TemplateInput
	Errors     FieldErrors
	TagOptions []string
}

func (a *App) renderTemplateForm(w http.ResponseWriter, r *http.Request, status int, userID int64, v templateFormView) {
	tags, err := a.store.Tags(r.Context(), userID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	v.TagOptions = tags
	title := "New template"
	if v.ID != 0 {
		title = "Edit template"
	}
	page := a.deps.Page(r, title)
	v.Shell = page.Shell
	page.Data = v
	if err := a.deps.Render.Page(w, status, "journal/template_form", page); err != nil {
		a.deps.Errors.Internal(w, r, err)
	}
}

// templateNew is the empty form, or one filled from ?from=<key or id>.
func (a *App) templateNew(w http.ResponseWriter, r *http.Request) {
	userID, ok := a.userID(w, r)
	if !ok {
		return
	}
	var in TemplateInput
	if from := r.URL.Query().Get("from"); from != "" {
		if s, ok := StarterByKey(from); ok {
			in = TemplateInput{Name: s.Name + " (copy)", Body: s.Body}
		} else {
			id, err := strconv.ParseInt(from, 10, 64)
			if err != nil || id <= 0 {
				a.fail(w, r, ErrNotFound)
				return
			}
			t, err := a.store.Template(r.Context(), userID, id)
			if err != nil {
				a.fail(w, r, err)
				return
			}
			in = TemplateInput{Name: t.Name + " (copy)", Body: t.Body, Tags: strings.Join(t.Tags, ", ")}
		}
	}
	a.renderTemplateForm(w, r, http.StatusOK, userID, templateFormView{In: in})
}

func templateInput(r *http.Request) (TemplateInput, error) {
	if err := r.ParseForm(); err != nil {
		return TemplateInput{}, err
	}
	return TemplateInput{Name: r.PostFormValue("name"), Body: r.PostFormValue("body"), Tags: r.PostFormValue("tags")}, nil
}

// templateCreate saves a new template, or shows the form again.
func (a *App) templateCreate(w http.ResponseWriter, r *http.Request) {
	userID, ok := a.userID(w, r)
	if !ok {
		return
	}
	in, err := templateInput(r)
	if err != nil {
		a.deps.Errors.Status(w, r, http.StatusBadRequest)
		return
	}
	f, err := in.Parse()
	if err != nil {
		a.templateFailed(w, r, userID, 0, in, err)
		return
	}
	if _, err := a.store.CreateTemplate(r.Context(), userID, f); err != nil {
		a.templateFailed(w, r, userID, 0, in, err)
		return
	}
	http.Redirect(w, r, "/journal/templates", http.StatusSeeOther)
}

// templateEdit is the form prefilled from one of the user's templates.
func (a *App) templateEdit(w http.ResponseWriter, r *http.Request) {
	userID, ok := a.userID(w, r)
	if !ok {
		return
	}
	id, ok := a.pathID(w, r)
	if !ok {
		return
	}
	t, err := a.store.Template(r.Context(), userID, id)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.renderTemplateForm(w, r, http.StatusOK, userID, templateFormView{ID: id, In: TemplateInput{Name: t.Name, Body: t.Body, Tags: strings.Join(t.Tags, ", ")}})
}

// templateUpdate saves the changes, or shows the form again.
func (a *App) templateUpdate(w http.ResponseWriter, r *http.Request) {
	userID, ok := a.userID(w, r)
	if !ok {
		return
	}
	id, ok := a.pathID(w, r)
	if !ok {
		return
	}
	// Someone else's template is a 404 whatever was typed.
	if _, err := a.store.Template(r.Context(), userID, id); err != nil {
		a.fail(w, r, err)
		return
	}
	in, err := templateInput(r)
	if err != nil {
		a.deps.Errors.Status(w, r, http.StatusBadRequest)
		return
	}
	f, err := in.Parse()
	if err != nil {
		a.templateFailed(w, r, userID, id, in, err)
		return
	}
	if _, err := a.store.UpdateTemplate(r.Context(), userID, id, f); err != nil {
		a.templateFailed(w, r, userID, id, in, err)
		return
	}
	http.Redirect(w, r, "/journal/templates", http.StatusSeeOther)
}

func (a *App) templateFailed(w http.ResponseWriter, r *http.Request, userID, id int64, in TemplateInput, err error) {
	var verr *ValidationError
	if !errors.As(err, &verr) {
		a.fail(w, r, err)
		return
	}
	a.renderTemplateForm(w, r, http.StatusUnprocessableEntity, userID, templateFormView{ID: id, In: in, Errors: verr.Fields})
}

// templateDelete removes one of the user's templates.
func (a *App) templateDelete(w http.ResponseWriter, r *http.Request) {
	userID, ok := a.userID(w, r)
	if !ok {
		return
	}
	id, ok := a.pathID(w, r)
	if !ok {
		return
	}
	if err := a.store.DeleteTemplate(r.Context(), userID, id); err != nil {
		a.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/journal/templates", http.StatusSeeOther)
}

// pickerOption is one choice in the composer's template picker.
type pickerOption struct{ Value, Name, Body, Tags string }

// starterOption is the picker's choice for a built-in template.
func starterOption(s Starter) pickerOption {
	return pickerOption{Value: s.Key, Name: s.Name, Body: s.Body}
}

// customOption is the picker's choice for one of the user's templates.
func customOption(t Template) pickerOption {
	return pickerOption{Value: itoa(t.ID), Name: t.Name, Body: t.Body, Tags: strings.Join(t.Tags, ", ")}
}

// templateOption resolves ?template=: a built-in's key, or the id of one of
// the user's templates. Anything else is ErrNotFound.
func (a *App) templateOption(r *http.Request, userID int64, key string) (pickerOption, error) {
	if s, ok := StarterByKey(key); ok {
		return starterOption(s), nil
	}
	id, err := strconv.ParseInt(key, 10, 64)
	if err != nil || id <= 0 {
		return pickerOption{}, ErrNotFound
	}
	t, err := a.store.Template(r.Context(), userID, id)
	if err != nil {
		return pickerOption{}, err
	}
	return customOption(t), nil
}

// fillPicker adds the template picker's options to the composer.
func (a *App) fillPicker(r *http.Request, userID int64, v *composeView) error {
	mine, err := a.store.ListTemplates(r.Context(), userID)
	if err != nil {
		return err
	}
	for _, s := range Starters() {
		v.Starters = append(v.Starters, starterOption(s))
	}
	for _, t := range mine {
		v.Custom = append(v.Custom, customOption(t))
	}
	return nil
}
