package journal_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/iliafrenkel/on-suite/internal/apps/journal"
	"github.com/iliafrenkel/on-suite/internal/apptest"
)

type server = apptest.Server[*journal.Store]

// newServer mounts ON Journal with its own store as the test's handle.
func newServer(t *testing.T) *server {
	t.Helper()
	return apptest.NewServer(t, journal.New(), journal.NewStore)
}

func TestJournalRequiresSignIn(t *testing.T) {
	s := newServer(t)
	rec := s.Do(t, nil, httptest.NewRequest("GET", "/journal/", nil))
	if rec.Code != http.StatusSeeOther {
		t.Errorf("GET /journal/ anonymous = %d, want a 303 to the login page", rec.Code)
	}
}

func TestIndexShowsTheEmptyState(t *testing.T) {
	s := newServer(t)
	doc := s.Get(t, s.Alice, "/journal/")
	for _, sel := range []string{".journal-page", ".journal-empty", "form.journal-quick", `a[href="/journal/new"]`} {
		doc.MustHave(sel)
	}
}
