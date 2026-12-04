package apptest_test

import (
	"context"
	"testing"

	"github.com/iliafrenkel/on-suite/internal/apptest"
	"github.com/iliafrenkel/on-suite/internal/platform/auth"
	"github.com/iliafrenkel/on-suite/internal/platform/db"
)

// Every MigratedDB comes back fully migrated, and two of them are separate
// databases: the template is shared, a database never is.
func TestMigratedDBIsMigratedAndPrivate(t *testing.T) {
	ctx := context.Background()
	ms, err := db.Collect(auth.Namespace, auth.Migrations())
	if err != nil {
		t.Fatal(err)
	}

	a := apptest.MigratedDB(t, ms)
	b := apptest.MigratedDB(t, ms)

	if n, err := db.Apply(ctx, a, ms); err != nil || n != 0 {
		t.Fatalf("Apply on a MigratedDB ran %d migrations (err %v), want 0", n, err)
	}
	var journal string
	if err := a.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&journal); err != nil || journal != "wal" {
		t.Fatalf("journal_mode = %q (err %v), want wal", journal, err)
	}

	if _, err := auth.NewStore(a).CreateUser(ctx, "alice", apptest.PasswordHash, false); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := b.QueryRowContext(ctx, "SELECT count(*) FROM users").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("a user created in one MigratedDB shows up in another (%d rows)", count)
	}
}
