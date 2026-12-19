package main

import (
	"context"
	"database/sql"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"emojix"
)

// bootAndStop runs the real server on dbPath from an empty directory, waits
// until it is healthy, then shuts it down.
func bootAndStop(t *testing.T, dbPath string) {
	t.Helper()
	inEmptyDir(t)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()

	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	done := make(chan error, 1)
	go func() { done <- serve(ctx, []string{"-addr", addr, "-db", dbPath}) }()

	deadline := time.Now().Add(20 * time.Second)
	for {
		resp, err := http.Get("http://" + addr + "/healthz")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				break
			}
		}
		select {
		case err := <-done:
			t.Fatalf("serve exited early: %v", err)
		case <-time.After(20 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			t.Fatal("server never became healthy")
		}
	}

	stop()
	if err := <-done; err != nil {
		t.Fatalf("serve: %v", err)
	}
}

func openDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func count(t *testing.T, db *sql.DB, query string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(query).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

func TestServe_bootsFromNothingAndKeepsDataOnRestart(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "new.db")
	bootAndStop(t, dbPath)

	db := openDB(t, dbPath)
	words := count(t, db, "SELECT COUNT(*) FROM words")
	if words == 0 {
		t.Fatal("first boot loaded no words")
	}
	if _, err := db.Exec(`
		UPDATE words SET word = 'Edited' WHERE id = 'a01';
		INSERT INTO words (id, list_id, word, hint) VALUES ('mine', 'action', 'Mine', '');
		INSERT INTO users (id, nickname, created_at, updated_at) VALUES ('u1', 'ann', 1, 1);`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	bootAndStop(t, dbPath)

	db = openDB(t, dbPath)
	if got := count(t, db, "SELECT COUNT(*) FROM words"); got != words+1 {
		t.Errorf("words after restart: %d, want %d", got, words+1)
	}
	if count(t, db, "SELECT COUNT(*) FROM words WHERE id = 'a01' AND word = 'Edited'") != 1 {
		t.Error("restart overwrote an edited word")
	}
	if count(t, db, "SELECT COUNT(*) FROM users") != 1 {
		t.Error("restart lost a user")
	}
}

// A database from the first release, with turns that messages point at, must
// survive the migration that rebuilds game_turns.
func TestServe_upgradesOldDatabaseWithData(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "old.db")
	const first = "1761420367_init.sql"
	schema, err := fs.ReadFile(emojix.DatabaseFS(), "migrations/"+first)
	if err != nil {
		t.Fatal(err)
	}
	db := openDB(t, dbPath)
	if _, err := db.Exec(string(schema) + `
		CREATE TABLE migrations (name TEXT PRIMARY KEY, applied_at TEXT NOT NULL);
		INSERT INTO migrations VALUES ('` + first + `', 'then');
		INSERT INTO users (id, nickname, created_at, updated_at) VALUES ('u1', 'ann', 1, 1);
		INSERT INTO games VALUES ('g1', 1, 1);
		INSERT INTO words VALUES ('old', 'Old', 'x');
		INSERT INTO game_turns VALUES ('t1', 'g1', 'old', 1);
		INSERT INTO messages VALUES ('m1', 'g1', 'u1', 't1', 'hi', 1);`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	bootAndStop(t, dbPath)

	db = openDB(t, dbPath)
	if count(t, db, "SELECT COUNT(*) FROM messages m JOIN game_turns t ON t.id = m.turn_id") != 1 {
		t.Error("upgrade lost the old turn or its message")
	}
	if count(t, db, "SELECT COUNT(*) FROM pragma_foreign_key_check") != 0 {
		t.Error("upgrade left broken references")
	}
}

// A second copy started by mistake must not touch the database.
func TestServe_claimsPortBeforeDatabase(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	dbPath := filepath.Join(t.TempDir(), "x.db")
	if err := serve(context.Background(), []string{"-addr", ln.Addr().String(), "-db", dbPath}); err == nil {
		t.Fatal("expected an error for a taken port")
	}
	if _, err := os.Stat(dbPath); !os.IsNotExist(err) {
		t.Errorf("database was touched: %v", err)
	}
}

// Another writer (a backup, a second start) must delay the boot, not fail it.
func TestMigrateWaitsForLockedDatabase(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "x.db")
	if err := migrate([]string{"fresh", "-db", dbPath}); err != nil {
		t.Fatal(err)
	}
	db := openDB(t, dbPath)
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec("INSERT INTO users (id, nickname, created_at, updated_at) VALUES ('u1', 'ann', 1, 1)"); err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(200*time.Millisecond, func() { _ = tx.Commit() })
	if err := migrate([]string{"seed", "-db", dbPath}); err != nil {
		t.Errorf("seed while locked: %v", err)
	}
}

func TestServe_failsLoudlyOnUnusableDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(path, []byte("this is certainly not a sqlite database file"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := serve(context.Background(), []string{"-addr", "127.0.0.1:0", "-db", path}); err == nil {
		t.Fatal("expected an error")
	}
}

// inEmptyDir proves that nothing is read from the repo at run time.
func inEmptyDir(t *testing.T) {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
}
