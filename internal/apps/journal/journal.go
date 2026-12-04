package journal

import (
	"embed"
	"io/fs"
	"math/rand/v2"
	"net/http"

	"github.com/iliafrenkel/on-suite/internal/platform/app"
)

var (
	_ app.App       = (*App)(nil)
	_ app.Scheduler = (*App)(nil)
	_ app.Stater    = (*App)(nil)
	_ app.Exporter  = (*App)(nil)
)

//go:embed templates/*.html
var templateFiles embed.FS

//go:embed static/*.js
var scriptFiles embed.FS

// App is ON Journal.
type App struct {
	store *Store
	deps  app.Deps

	// photoSem limits how many photos are decoded at once.
	photoSem chan struct{}

	// intn picks the prompts; tests replace it.
	intn func(int) int
}

// New returns the app for registration in cmd/onsuite.
func New() *App { return &App{} }

func (a *App) Meta() app.Meta {
	return app.Meta{
		ID:      ID,
		Name:    "ON Journal",
		Summary: "A private daily journal you'll enjoy reading back.",
		Order:   55,
	}
}

func (a *App) Migrations() fs.FS { return Migrations() }

func (a *App) Templates() fs.FS {
	sub, err := fs.Sub(templateFiles, "templates")
	if err != nil {
		panic("journal: embedded templates missing: " + err.Error()) // unreachable
	}
	return sub
}

func (a *App) Mount(r *app.Router, deps app.Deps) {
	a.deps = deps
	a.store = NewStore(deps.DB)
	a.photoSem = make(chan struct{}, 2)
	a.intn = rand.IntN
	if deps.Now != nil {
		a.store.SetClock(deps.Now)
	}
	r.HandleFunc("GET /{$}", a.index)
	r.HandleFunc("POST /quick", a.quick)
	r.HandleFunc("GET /new", a.composeNew)
	r.HandleFunc("POST /continue", a.composeContinue)
	r.HandleFunc("POST /new", a.createEntry)
	r.HandleFunc("GET /edit/{id}", a.composeEdit)
	r.HandleFunc("POST /edit/{id}", a.updateEntry)
	r.HandleFunc("POST /preview", a.preview)
	r.HandleFunc("GET /prompt", a.prompt)
	r.HandleFunc("GET /calendar", a.calendar)
	r.HandleFunc("GET /stats", a.stats)
	r.HandleFunc("GET /templates", a.templatesPage)
	r.HandleFunc("GET /templates/new", a.templateNew)
	r.HandleFunc("POST /templates/new", a.templateCreate)
	r.HandleFunc("GET /templates/edit/{id}", a.templateEdit)
	r.HandleFunc("POST /templates/edit/{id}", a.templateUpdate)
	r.HandleFunc("POST /templates/delete/{id}", a.templateDelete)
	r.HandleFunc("GET /archive", a.archive)
	r.HandleFunc("GET /archive/export", a.archiveExport)
	r.RegisterBodyLimit("POST /archive/import", archiveBodyLimit)
	r.HandleFunc("POST /archive/import", a.archiveImport)
	r.HandleFunc("GET /e/{id}", a.read)
	r.HandleFunc("POST /trash/{id}", a.trashEntry)
	r.HandleFunc("POST /restore/{id}", a.restore)
	r.HandleFunc("GET /trash", a.trash)
	r.HandleFunc("POST /delete/{id}", a.deleteForever)
	r.HandleFunc("POST /empty-trash", a.emptyTrash)
	r.RegisterBodyLimit("POST /photos", maxPhotoBytes+1<<20)
	r.RegisterBodyLimit("POST /quick", maxPhotoBytes+1<<20)
	r.RegisterBodyLimit("POST /continue", maxPhotoBytes+1<<20)
	r.HandleFunc("POST /photos", a.uploadPhoto)
	r.HandleFunc("GET /photo/{id}", a.servePhoto)
	r.HandleFunc("GET /thumb/{id}", a.serveThumb)
	r.HandleFunc("GET /journal.js", a.script("journal.js"))
}

// script serves an embedded script behind the same sign-in requirement as
// every other route, as ON Books' books.js is.
func (a *App) script(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, scriptFiles, "static/"+name)
	}
}
