package main

import (
	"os"
	"path/filepath"
	"testing"

	"emojix/repository"
)

func TestMigrateResetRemovesTheOldJournalToo(t *testing.T) {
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
	if err := migrate([]string{"reset", "-db", dbPath}); err != nil {
		t.Errorf("reset without a database: %v", err)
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

func TestMigrateAndServeUseTheSameFile(t *testing.T) {
	inEmptyDir(t)
	dbPath := filepath.Join(t.TempDir(), "game?night#1.db")
	if err := migrate([]string{"fresh", "-db", dbPath}); err != nil {
		t.Fatal(err)
	}
	db, err := repository.InitSqliteDB(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if lists, err := repository.NewWordRepository(db).GetLists(t.Context()); err != nil || len(lists) == 0 {
		t.Errorf("the file serve opens has %d word lists: %v", len(lists), err)
	}
}
