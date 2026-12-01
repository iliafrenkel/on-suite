// Package journal implements ON Journal, a private daily journal. Spec:
// docs/superpowers/specs/2026-12-01-on-journal-design.md.
package journal

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/iliafrenkel/on-suite/internal/platform/db"
)

// ID is the app id: URL prefix, migration namespace, table prefix.
const ID = "journal"

//go:embed migrations/*.sql
var migrationFiles embed.FS

// Migrations is this app's schema, for the platform and for store tests.
func Migrations() fs.FS {
	sub, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		panic("journal: embedded migrations missing: " + err.Error()) // unreachable
	}
	return sub
}

var (
	// ErrNotFound is a missing row or somebody else's — indistinguishable
	// on purpose, so a handler answers 404 for both.
	ErrNotFound = errors.New("journal: not found")
	// ErrInvalid is a request the store refuses.
	ErrInvalid = errors.New("journal: invalid")
)

// Store is every SQL query ON Journal runs.
type Store struct {
	db  *sql.DB
	now func() time.Time
}

// NewStore returns a store on handle reading the real clock in UTC.
func NewStore(handle *sql.DB) *Store {
	return &Store{db: handle, now: func() time.Time { return time.Now().UTC() }}
}

// SetClock replaces the time source, for tests.
func (st *Store) SetClock(now func() time.Time) { st.now = now }

// Now is the store clock, for handlers that default a date or time: they
// never call time.Now themselves.
func (st *Store) Now() time.Time { return st.now() }

//lint:ignore U1000 first called by the entry writes (J1, Task 3)
func formatTime(t time.Time) string { return db.FormatTime(t) }

//lint:ignore U1000 first called by the entry reads (J1, Task 3)
func parseTime(s string) (time.Time, error) { return db.ParseTime(s) }

// Ops is the store's write API bound to a single transaction, as ON Notes'
// is (internal/apps/notes/tree.go): an entry and its tags are saved as one
// write. It holds no *Store, so code inside Do cannot reach st.db while the
// transaction holds the only connection.
type Ops struct {
	tx *sql.Tx
	// now is the store clock, copied at Do time.
	now func() time.Time
}

// Do runs fn inside one transaction, committing if it returns nil and
// rolling back otherwise. fn must reach the database only through the Ops
// it is handed: the platform opens SQLite with one connection, so a Store
// method called inside fn waits for ever.
func (st *Store) Do(ctx context.Context, fn func(*Ops) error) error {
	handle, err := st.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("journal: begin transaction: %w", err)
	}
	defer func() { _ = handle.Rollback() }() // a no-op after a successful Commit

	if err := fn(&Ops{tx: handle, now: st.now}); err != nil {
		return err
	}
	if err := handle.Commit(); err != nil {
		return fmt.Errorf("journal: commit: %w", err)
	}
	return nil
}
