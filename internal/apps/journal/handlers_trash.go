package journal

import (
	"html/template"
	"net/http"
	"strings"
	"time"

	"github.com/iliafrenkel/on-suite/internal/platform/markdown"
	"github.com/iliafrenkel/on-suite/internal/platform/render"
)

// entryView is the reading view's data.
type entryView struct {
	Title, Day, Time string
	ID               int64
	Heading          string
	Body             template.HTML
	Tags             []string
	Place            string
	Mood, MoodLabel  string
	Photos           []Photo
	Words            string
	Shell            render.Shell
}

// read is the reading view of one live entry (spec §3.3).
func (a *App) read(w http.ResponseWriter, r *http.Request) {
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
	title := e.Title
	if title == "" {
		title = at.Format("Monday 2 Jan 2006")
	}
	page := a.deps.Page(r, title)
	page.Data = entryView{
		ID: e.ID, Heading: e.Title, Day: at.Format("Monday 2 Jan 2006"), Time: at.Format("15:04"),
		Body: markdown.RenderSimple(e.Body), Tags: e.Tags, Place: e.Place, Mood: e.Mood, MoodLabel: MoodLabel(e.Mood), Photos: e.Photos, Words: wordsLabel(e.Words), Shell: page.Shell,
	}
	if err := a.deps.Render.Page(w, http.StatusOK, "journal/entry", page); err != nil {
		a.deps.Errors.Internal(w, r, err)
	}
}

func wordsLabel(n int) string {
	if n == 1 {
		return "1 word"
	}
	return itoa(int64(n)) + " words"
}

// trashEntry moves an entry to the trash; the timeline offers Undo.
func (a *App) trashEntry(w http.ResponseWriter, r *http.Request) {
	a.act(w, r, func(userID, id int64) (string, error) {
		return "/journal/?trashed=" + itoa(id), a.store.Trash(r.Context(), userID, id)
	})
}

// restore takes an entry out of the trash and opens it.
func (a *App) restore(w http.ResponseWriter, r *http.Request) {
	a.act(w, r, func(userID, id int64) (string, error) {
		return "/journal/e/" + itoa(id), a.store.Restore(r.Context(), userID, id)
	})
}

// deleteForever removes a trashed entry for good.
func (a *App) deleteForever(w http.ResponseWriter, r *http.Request) {
	a.act(w, r, func(userID, id int64) (string, error) {
		return "/journal/trash", a.store.DeleteForever(r.Context(), userID, id)
	})
}

// act runs one write on the {id} entry and redirects to where it says.
func (a *App) act(w http.ResponseWriter, r *http.Request, do func(userID, id int64) (string, error)) {
	userID, ok := a.userID(w, r)
	if !ok {
		return
	}
	id, ok := a.pathID(w, r)
	if !ok {
		return
	}
	to, err := do(userID, id)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}

// emptyTrash deletes everything in the signed-in user's trash.
func (a *App) emptyTrash(w http.ResponseWriter, r *http.Request) {
	userID, ok := a.userID(w, r)
	if !ok {
		return
	}
	if _, err := a.store.EmptyTrash(r.Context(), userID); err != nil {
		a.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/journal/trash", http.StatusSeeOther)
}

// daysLeftLabel is the trash countdown: "today" on the last day.
func daysLeftLabel(days int) string {
	switch {
	case days <= 0:
		return "Deleted forever today"
	case days == 1:
		return "Deleted forever in 1 day"
	}
	return "Deleted forever in " + itoa(int64(days)) + " days"
}

// trashRow is one line of the trash page.
type trashRow struct {
	ID      int64
	Date    string
	Title   string
	Excerpt string
	Left    string
}

type trashView struct {
	Rows  []trashRow
	Shell render.Shell
}

// trash lists the signed-in user's trashed entries (spec §3.3).
func (a *App) trash(w http.ResponseWriter, r *http.Request) {
	userID, ok := a.userID(w, r)
	if !ok {
		return
	}
	list, err := a.store.ListTrash(r.Context(), userID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	v := trashView{}
	for _, e := range list {
		left := daysLeftLabel(e.DaysLeft)
		v.Rows = append(v.Rows, trashRow{
			ID: e.ID, Date: strings.ToUpper(e.At.In(time.Local).Format("2 Jan 2006")),
			Title: e.Title, Excerpt: markdown.TitledExcerpt(e.Body, e.Title, 120), Left: left,
		})
	}
	page := a.deps.Page(r, "Trash")
	v.Shell = page.Shell
	page.Data = v
	if err := a.deps.Render.Page(w, http.StatusOK, "journal/trash", page); err != nil {
		a.deps.Errors.Internal(w, r, err)
	}
}
