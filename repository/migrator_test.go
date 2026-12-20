package repository

import (
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func newTestMigrator(t *testing.T, db *sql.DB, files map[string]string) (*Migrator, fstest.MapFS) {
	t.Helper()
	fsys := fstest.MapFS{}
	for name, content := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(content)}
	}
	m, err := NewSQLiteMigrator(db, fsys)
	if err != nil {
		t.Fatal(err)
	}
	return m, fsys
}

func appliedMigrations(t *testing.T, db *sql.DB) []string {
	t.Helper()
	names, err := findAll(t.Context(), db, func(name *string) []any { return []any{name} }, "SELECT name FROM migrations ORDER BY rowid")
	if err != nil {
		t.Fatal(err)
	}
	return names
}

func TestMigrationsRunOnceInOrder(t *testing.T) {
	db := newMemoryDB(t)
	m, fsys := newTestMigrator(t, db, map[string]string{
		"migrations/2_fill.sql":   "INSERT INTO a VALUES (1)",
		"migrations/1_create.sql": "CREATE TABLE a (id INTEGER PRIMARY KEY)",
	})
	for range 2 {
		if err := m.UpCmd(); err != nil {
			t.Fatal(err)
		}
	}
	fsys["migrations/3_more.sql"] = &fstest.MapFile{Data: []byte("INSERT INTO a VALUES (2)")}
	if err := m.UpCmd(); err != nil {
		t.Fatal(err)
	}
	if got, want := appliedMigrations(t, db), []string{"1_create.sql", "2_fill.sql", "3_more.sql"}; !slices.Equal(got, want) {
		t.Errorf("applied %v, want %v", got, want)
	}
}

func TestFailedMigrationLeavesNothingBehind(t *testing.T) {
	db := newMemoryDB(t)
	m, _ := newTestMigrator(t, db, map[string]string{
		"migrations/1_good.sql": "CREATE TABLE good (id INTEGER)",
		"migrations/2_bad.sql":  "CREATE TABLE half (id INTEGER); INSERT INTO no_such_table VALUES (1)",
	})
	if err := m.UpCmd(); err == nil || !strings.Contains(err.Error(), "2_bad.sql") {
		t.Errorf("err = %v, want it to name the migration", err)
	}
	if got := appliedMigrations(t, db); !slices.Equal(got, []string{"1_good.sql"}) {
		t.Errorf("applied %v, want only the good one", got)
	}
	var halves int
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE name = 'half'").Scan(&halves); err != nil || halves != 0 {
		t.Errorf("the failed migration left a table behind (%v)", err)
	}
}

func TestMigrationWithoutSQLIsNotRecordedAsDone(t *testing.T) {
	dir := t.TempDir()
	if err := CreateMigration(dir, "add_words"); err != nil {
		t.Fatal(err)
	}
	created, _ := filepath.Glob(filepath.Join(dir, "*_add_words.sql"))
	if len(created) != 1 {
		t.Fatalf("created %v", created)
	}
	untouched, err := os.ReadFile(created[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{string(untouched), "", " \n\n", "-- one\n  -- two\n"} {
		db := newMemoryDB(t)
		m, _ := newTestMigrator(t, db, map[string]string{"migrations/1_a.sql": content})
		if err := m.UpCmd(); err == nil || len(appliedMigrations(t, db)) != 0 {
			t.Errorf("%q: err = %v, applied %v", content, err, appliedMigrations(t, db))
		}
	}
	if err := CreateMigration(dir, ""); err == nil {
		t.Error("a migration without a name was created")
	}
}

func TestMigratorReportsUnavailableDatabase(t *testing.T) {
	db := newMemoryDB(t)
	m, _ := newTestMigrator(t, db, map[string]string{"migrations/1_a.sql": "SELECT 1", "seed.sql": "SELECT 1"})
	db.Close()
	if err := m.UpCmd(); err == nil {
		t.Error("UpCmd: expected an error")
	}
	if err := m.SeedCmd(); err == nil {
		t.Error("SeedCmd: expected an error")
	}
}
