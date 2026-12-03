package journal

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/iliafrenkel/on-suite/internal/platform/web"
)

// userID is the signed-in user; every route is registered with HandleFunc.
func (a *App) userID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	u, ok := web.UserFrom(r.Context())
	if !ok {
		a.deps.Errors.Status(w, r, http.StatusUnauthorized)
		return 0, false
	}
	return u.ID, true
}

// pathID parses the {id} path segment; anything but a positive integer is a
// 404, the same as an entry that isn't there.
func (a *App) pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		a.deps.Errors.Status(w, r, http.StatusNotFound)
		return 0, false
	}
	return id, true
}

// fail maps a store error to its response: someone else's row is a 404,
// bad input a 400, anything else a logged 500.
func (a *App) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		a.deps.Errors.Status(w, r, http.StatusNotFound)
	case errors.Is(err, ErrInvalid):
		a.deps.Errors.Status(w, r, http.StatusBadRequest)
	default:
		a.deps.Errors.Internal(w, r, err)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// today is the local day by the store clock.
func (a *App) today() string { return a.store.Now().In(time.Local).Format("2006-01-02") }

// otdHiddenCookie holds the day the On This Day strip was hidden on.
// journal.js sets it from the strip's Hide button; it lasts for the browser
// session, and the server leaves the strip out while it names today, so a
// hidden strip never shows for a moment before the script runs (#669).
const otdHiddenCookie = "journal_otd_hidden"

// onThisDay is the timeline's On This Day strip for userID, or nil when
// there is no earlier entry for today's date or the strip is hidden today.
func (a *App) onThisDay(r *http.Request, userID int64) (*otdView, error) {
	today := a.today()
	if c, err := r.Cookie(otdHiddenCookie); err == nil && c.Value == today {
		return nil, nil
	}
	e, found, err := a.store.OnThisDay(r.Context(), userID, today)
	if err != nil || !found {
		return nil, err
	}
	return newOTD(e, today), nil
}

// timeline builds the timeline's data for the signed-in user: one page of
// entries under the filters, the tags to filter by and, when the redirect
// from Move to trash names one, the entry to offer Undo for.
func (a *App) timeline(r *http.Request, userID int64, f ListFilter, prevDate string) (indexView, error) {
	ctx := r.Context()
	entries, more, err := a.store.List(ctx, userID, f)
	if err != nil {
		return indexView{}, err
	}
	tags, err := a.store.Tags(ctx, userID)
	if err != nil {
		return indexView{}, err
	}
	mood := f.Mood
	if !validMood(mood) {
		mood = ""
	}
	date := ""
	day, derr := time.ParseInLocation("2006-01-02", f.Date, time.Local)
	if derr == nil {
		date = f.Date
	}
	v := indexView{Q: f.Q, Tag: f.Tag, Tags: tags, Mood: mood, MoodLabel: MoodLabel(mood), Date: date,
		Filtered: f.Q != "" || f.Tag != "" || mood != "" || date != "",
		Months:   groupTimeline(entries, prevDate, a.today())}
	if mood != "" {
		v.MoodClearURL = timelineURL(f.Q, f.Tag, "", date)
	}
	if date != "" {
		v.DateLabel = day.Format("2 Jan 2006")
		v.DateClearURL = timelineURL(f.Q, f.Tag, mood, "")
	}
	if more {
		v.OlderURL = olderURL(f.Q, f.Tag, mood, date, entries[len(entries)-1])
	}
	return v, nil
}

// timelineTitle names the timeline in the browser tab and the breadcrumb.
// Not "Journal": the crumb already starts with "ON Journal" (#651, #530).
const timelineTitle = "Timeline"

func (a *App) renderIndex(w http.ResponseWriter, r *http.Request, status int, v indexView) {
	page := a.deps.Page(r, timelineTitle)
	v.Title, v.Shell = page.Title, page.Shell
	page.Data = v
	if err := a.deps.Render.Page(w, status, "journal/index", page); err != nil {
		a.deps.Errors.Internal(w, r, err)
	}
}

// index is the timeline (spec §5).
func (a *App) index(w http.ResponseWriter, r *http.Request) {
	userID, ok := a.userID(w, r)
	if !ok {
		return
	}
	qs := r.URL.Query()
	f := ListFilter{Q: strings.TrimSpace(qs.Get("q")), Tag: strings.TrimSpace(qs.Get("tag")), Mood: qs.Get("mood"), Date: qs.Get("date")}
	f.Before, _ = strconv.ParseInt(qs.Get("before"), 10, 64)
	prev := ""
	if f.Before > 0 {
		prev = qs.Get("day")
	}
	v, err := a.timeline(r, userID, f, prev)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if !v.Filtered && f.Before == 0 {
		if v.OnThisDay, err = a.onThisDay(r, userID); err != nil {
			a.fail(w, r, err)
			return
		}
	}
	if id, err := strconv.ParseInt(qs.Get("trashed"), 10, 64); err == nil && id > 0 {
		if _, err := a.store.TrashedEntry(r.Context(), userID, id); err == nil {
			v.Trashed = id
		} else if !errors.Is(err, ErrNotFound) {
			a.fail(w, r, err)
			return
		}
	}
	a.renderIndex(w, r, http.StatusOK, v)
}

// quick saves a one-line moment from the timeline: no title, no tags, dated
// now. Without JS it redirects back; with htmx it swaps the stream and
// resets the form out of band.
func (a *App) quick(w http.ResponseWriter, r *http.Request) {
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
	now := a.store.Now().In(time.Local)
	body := r.PostFormValue("body")
	f, err := EntryInput{Body: body, Mood: r.PostFormValue("mood"), Date: now.Format("2006-01-02"), Time: now.Format("15:04")}.Parse(time.Local)
	var photo ProcessedPhoto
	if err == nil && msg == "" && file != nil {
		var pe *PhotoError
		photo, err = a.processPhoto(r.Context(), file)
		if errors.As(err, &pe) {
			msg, err = pe.Message, nil
		}
	}
	if err == nil && msg == "" {
		err = a.store.Do(r.Context(), func(o *Ops) error {
			e, err := o.Create(r.Context(), userID, f)
			if err != nil || file == nil {
				return err
			}
			_, err = o.AddPhoto(r.Context(), userID, e.ID, photo)
			return err
		})
	}
	var verr *ValidationError
	if msg != "" {
		// A photo that can't be used: htmx gets the reason as text for the
		// script to show; plain posts get the timeline with it and the draft.
		if web.IsHTMX(r) {
			a.photoRejected(w, msg)
			return
		}
		err = &ValidationError{Fields: FieldErrors{"body": msg}}
	}
	if errors.As(err, &verr) {
		if web.IsHTMX(r) {
			a.deps.Errors.Status(w, r, http.StatusUnprocessableEntity)
			return
		}
		v, terr := a.timeline(r, userID, ListFilter{}, "")
		if terr == nil {
			v.OnThisDay, terr = a.onThisDay(r, userID)
		}
		if terr != nil {
			a.fail(w, r, terr)
			return
		}
		v.Error, v.Draft, v.DraftMood = firstMessage(verr.Fields), body, r.PostFormValue("mood")
		a.renderIndex(w, r, http.StatusUnprocessableEntity, v)
		return
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if !web.IsHTMX(r) {
		http.Redirect(w, r, "/journal/", http.StatusSeeOther)
		return
	}
	v, err := a.timeline(r, userID, ListFilter{}, "")
	if err != nil {
		a.fail(w, r, err)
		return
	}
	page := a.deps.Page(r, timelineTitle)
	v.Title, v.Shell, v.OOB = page.Title, page.Shell, true
	if err := a.deps.Render.Fragment(w, http.StatusOK, "journal/index", "journal-quick-swap", v); err != nil {
		a.deps.Errors.Internal(w, r, err)
	}
}

// firstMessage is the message of the first field that has one, in the order
// a person reads the form.
func firstMessage(errs FieldErrors) string {
	for _, k := range []string{"body", "mood", "title", "date", "time", "place", "coords"} {
		if m := errs[k]; m != "" {
			return m
		}
	}
	return "Write something first."
}
