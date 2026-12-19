package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func TestMigrateFresh(t *testing.T) {
	inEmptyDir(t) // the schema comes from the binary, not the repo

	dbPath := filepath.Join(t.TempDir(), "fresh.db")
	if err := migrate([]string{"fresh", "-db", dbPath}); err != nil {
		t.Fatalf("fresh: %v", err)
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM words").Scan(&n); err != nil {
		t.Fatalf("words table: %v", err)
	}
	if n == 0 {
		t.Fatal("expected seed words")
	}
}

func TestMigrateResetMissingIsOK(t *testing.T) {
	err := migrate([]string{"reset", "-db", filepath.Join(t.TempDir(), "nope.db")})
	if err != nil {
		t.Fatal(err)
	}
}

func TestMigrateSeedTwiceIsSafe(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "seed.db")
	for _, action := range []string{"up", "seed", "seed"} {
		if err := migrate([]string{action, "-db", dbPath}); err != nil {
			t.Fatalf("%s: %v", action, err)
		}
	}
}

// A leftover -wal or -journal from the old database must not be replayed into a new one.
func TestMigrateResetRemovesSidecars(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "x.db")
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		if err := os.WriteFile(dbPath+suffix, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := migrate([]string{"reset", "-db", dbPath}); err != nil {
		t.Fatal(err)
	}
	if left, _ := filepath.Glob(dbPath + "*"); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestMigrateFreshFailsWhenOldDatabaseStays(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "dir.db")
	if err := os.MkdirAll(filepath.Join(dbPath, "child"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := migrate([]string{"fresh", "-db", dbPath}); err == nil {
		t.Fatal("expected an error")
	}
}
