package apptest

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/iliafrenkel/on-suite/internal/platform/db"
)

// MigratedDB opens a fresh database file in t.TempDir() with every migration
// in ms already applied, and closes it when the test ends.
//
// Why: under -race, the pure-Go SQLite driver makes running migrations the
// most expensive thing a test does — about 130ms of the 145ms NewServer took
// for flash, which ran it once for each of its ~420 tests. MigratedDB runs ms
// once per test binary, keeps the resulting database file in memory, and
// copies it into each test's own file. Each test still gets its own real
// SQLite file, with WAL and the same pragmas db.Open always sets: only the
// work of building the schema is shared, never a database.
//
// The cache is keyed by every migration's key and SQL, so two callers with
// different migration sets never share a template.
//
// A test of migrations themselves (that they apply, are recorded, run once)
// must call db.Apply directly rather than this.
func MigratedDB(t testing.TB, ms []db.Migration) *sql.DB {
	t.Helper()
	image, err := templateFor(ms)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "test.db")
	if err := os.WriteFile(path, image, 0o600); err != nil {
		t.Fatal(err)
	}
	handle, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = handle.Close() })
	return handle
}

type template struct {
	once  sync.Once
	image []byte
	err   error
}

var templates sync.Map // migration-set hash -> *template

func templateFor(ms []db.Migration) ([]byte, error) {
	h := sha256.New()
	for _, m := range ms {
		fmt.Fprintf(h, "%s\x00%s\x00%s\x00", m.Key(), m.Name, m.SQL)
	}
	key := hex.EncodeToString(h.Sum(nil))

	v, _ := templates.LoadOrStore(key, &template{})
	tpl := v.(*template)
	tpl.once.Do(func() { tpl.image, tpl.err = buildTemplate(ms) })
	return tpl.image, tpl.err
}

// buildTemplate migrates a scratch database and returns its file's bytes.
// The checkpoint and close fold the WAL into the main file, so the main file
// alone is the whole database.
func buildTemplate(ms []db.Migration) ([]byte, error) {
	dir, err := os.MkdirTemp("", "apptest-template-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()

	path := filepath.Join(dir, "template.db")
	handle, err := db.Open(path)
	if err != nil {
		return nil, err
	}
	ctx := context.Background()
	if _, err := db.Apply(ctx, handle, ms); err != nil {
		_ = handle.Close()
		return nil, fmt.Errorf("migrate template: %w", err)
	}
	if err := db.Checkpoint(ctx, handle); err != nil {
		_ = handle.Close()
		return nil, fmt.Errorf("checkpoint template: %w", err)
	}
	if err := handle.Close(); err != nil {
		return nil, fmt.Errorf("close template: %w", err)
	}
	return os.ReadFile(path)
}
