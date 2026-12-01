package journal_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/iliafrenkel/on-suite/internal/apps/journal"
	"github.com/iliafrenkel/on-suite/internal/apptest"
	"github.com/iliafrenkel/on-suite/internal/platform/auth"
	"github.com/iliafrenkel/on-suite/internal/platform/db"
)

// newStore is a migrated database with two users and a store on it.
func newStore(t *testing.T) (*journal.Store, int64, int64) {
	t.Helper()
	st, _, alice, bob := newStoreDB(t)
	return st, alice, bob
}

// newStoreDB is newStore plus the handle, for tests that look at tables.
func newStoreDB(t *testing.T) (*journal.Store, *sql.DB, int64, int64) {
	t.Helper()
	ctx := context.Background()

	handle, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = handle.Close() })

	migrations, err := db.Collect(auth.Namespace, auth.Migrations())
	if err != nil {
		t.Fatal(err)
	}
	appMigrations, err := db.Collect(journal.ID, journal.Migrations())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Apply(ctx, handle, append(migrations, appMigrations...)); err != nil {
		t.Fatal(err)
	}

	users := auth.NewStore(handle)
	alice, err := users.CreateUser(ctx, "alice", apptest.PasswordHash, true)
	if err != nil {
		t.Fatal(err)
	}
	bob, err := users.CreateUser(ctx, "bob", apptest.PasswordHash, false)
	if err != nil {
		t.Fatal(err)
	}
	return journal.NewStore(handle), handle, alice.ID, bob.ID
}

func TestSchemaHasTheJournalTables(t *testing.T) {
	_, handle, _, _ := newStoreDB(t)
	for _, name := range []string{"journal_entries", "journal_tags", "journal_entry_tags", "journal_search"} {
		var got string
		err := handle.QueryRow(`SELECT name FROM sqlite_master WHERE name = ?`, name).Scan(&got)
		if err != nil {
			t.Errorf("table %s: %v", name, err)
		}
	}
}

func TestNowIsTheStoreClock(t *testing.T) {
	st, alice, bob := newStore(t)
	if alice == bob || alice == 0 {
		t.Fatalf("users = %d, %d, want two distinct ids", alice, bob)
	}
	want := time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)
	st.SetClock(func() time.Time { return want })
	if got := st.Now(); !got.Equal(want) {
		t.Errorf("Now() = %v, want %v", got, want)
	}
}
