package repository

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// newFileDB opens a migrated on-disk database through InitSqliteDB with its
// default connection pool, i.e. the setup `serve` uses.
func newFileDB(t *testing.T, name string) *sql.DB {
	t.Helper()
	db, err := InitSqliteDB(filepath.Join(t.TempDir(), name))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	m, err := NewSQLiteMigrator(db, name, "../database/migrations")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.UpCmd(); err != nil {
		t.Fatal(err)
	}
	return db
}

func seedGame(t *testing.T, db *sql.DB) {
	t.Helper()
	for _, q := range []string{
		"INSERT INTO users VALUES ('u1', 'Ada', 1, 1)",
		"INSERT INTO games (id, created_at, updated_at) VALUES ('g1', 1, 1)",
		"INSERT INTO game_turns (id, game_id, teller_id, option_a, option_b, option_c, created_at) VALUES ('t1', 'g1', 'u1', '', '', '', 1)",
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
}

func TestInitSqliteDB_EveryConnectionIsConfigured(t *testing.T) {
	// The name must survive being put in a URI.
	name := "my db?x=1#50%.db"
	path := filepath.Join(t.TempDir(), name)
	db, err := InitSqliteDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("database not created at the given path: %v", err)
	}

	// Hold several connections at once so the pool has to open new ones.
	for i := range 3 {
		conn, err := db.Conn(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		for pragma, want := range map[string]string{"foreign_keys": "1", "busy_timeout": "5000", "journal_mode": "wal"} {
			var got string
			if err := conn.QueryRowContext(context.Background(), "PRAGMA "+pragma).Scan(&got); err != nil {
				t.Fatal(err)
			}
			if got != want {
				t.Errorf("conn %d: %s = %s, want %s", i, pragma, got, want)
			}
		}
	}
}

func TestConcurrentWriters(t *testing.T) {
	db := newFileDB(t, "busy.db")
	seedGame(t, db)
	uows := NewUnitOfWorkFactory(db)
	ctx := context.Background()

	const senders, each = 10, 10
	errs := make(chan error, senders*each*2)
	var wg sync.WaitGroup
	for s := range senders {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range each {
				_, err := NewGameRepository(db).SendMessage(ctx, "g1", "t1", "u1", fmt.Sprintf("%d-%d", s, i))
				errs <- err
				// Read first, then write: fails with SQLITE_BUSY in a deferred
				// transaction even with a busy timeout.
				errs <- func() error {
					uow, err := uows.New(ctx)
					if err != nil {
						return err
					}
					defer uow.Rollback()
					if _, err := uow.GameRepository().GetScores(ctx, "g1"); err != nil {
						return err
					}
					if _, err := uow.GameRepository().SendMessage(ctx, "g1", "t1", "u1", "tx"); err != nil {
						return err
					}
					return uow.Commit()
				}()
			}
		}()
	}
	wg.Wait()
	close(errs)
	failed := 0
	for err := range errs {
		if err != nil {
			failed++
			t.Log(err)
		}
	}
	if failed > 0 {
		t.Fatalf("%d of %d writes failed", failed, senders*each*2)
	}
	msgs, err := NewGameRepository(db).GetMessages(ctx, "g1")
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != senders*each*2 {
		t.Errorf("stored %d messages, want %d", len(msgs), senders*each*2)
	}
}

func TestGetMessages_OldestFirst(t *testing.T) {
	db := newTestDB(t)
	seedGame(t, db)
	// Same timestamp for b and a: insertion order breaks the tie.
	_, err := db.Exec(`INSERT INTO messages (id, game_id, turn_id, player_id, content, created_at) VALUES
		('3', 'g1', 't1', 'u1', 'last', 30),
		('2', 'g1', 't1', 'u1', 'b', 10),
		('1', 'g1', 't1', 'u1', 'a', 10)`)
	if err != nil {
		t.Fatal(err)
	}
	msgs, err := NewGameRepository(db).GetMessages(context.Background(), "g1")
	if err != nil {
		t.Fatal(err)
	}
	got := ""
	for _, m := range msgs {
		got += m.Content + " "
	}
	if got != "b a last " {
		t.Errorf("order = %q, want b a last", got)
	}
}

func TestGameTimestampsRoundTrip(t *testing.T) {
	db := newTestDB(t)
	seedList(t, db, "l1", "List")
	repo := NewGameRepository(db)
	game, err := repo.Create(context.Background(), "l1")
	if err != nil {
		t.Fatal(err)
	}
	got, err := repo.FindByID(context.Background(), game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Since(got.CreatedAt); d < 0 || d > time.Minute {
		t.Errorf("created_at read back as %v", got.CreatedAt)
	}
	if d := time.Since(got.UpdatedAt); d < 0 || d > time.Minute {
		t.Errorf("updated_at read back as %v", got.UpdatedAt)
	}
}

// Recreating game_turns must work on a database that has rows pointing at it,
// and must leave foreign keys enforced afterwards.
func TestMigrateTableRecreateWithData(t *testing.T) {
	ctx := context.Background()
	db, err := InitSqliteDB(filepath.Join(t.TempDir(), "old.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1) // so the checks below see the connection that migrated

	m, err := NewSQLiteMigrator(db, "old.db", "../database/migrations")
	if err != nil {
		t.Fatal(err)
	}
	all := m.migrationFiles
	m.migrationFiles = all[:1]
	if err := m.UpCmd(); err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
		INSERT INTO users VALUES ('u1', 'Ada', 1, 1);
		INSERT INTO games VALUES ('g1', 1, 1);
		INSERT INTO words VALUES ('w1', 'Heat', 'h');
		INSERT INTO game_turns VALUES ('t1', 'g1', 'w1', 1);
		INSERT INTO messages VALUES ('m1', 'g1', 'u1', 't1', 'hi', 1);`)
	if err != nil {
		t.Fatal(err)
	}
	m.migrationFiles = all
	if err := m.UpCmd(); err != nil {
		t.Fatalf("migrating a database with data: %v", err)
	}
	if _, err := NewGameRepository(db).SendMessage(ctx, "g1", "t1", "u1", "still works"); err != nil {
		t.Error(err)
	}
	if _, err := NewGameRepository(db).SendMessage(ctx, "g1", "no-such-turn", "u1", "x"); err == nil {
		t.Error("foreign keys are off after migrating")
	}
}

func TestRemoveSqliteDB(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.db")
	for _, f := range []string{path, path + "-wal", path + "-shm"} {
		if err := os.WriteFile(f, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := RemoveSqliteDB(path); err != nil {
		t.Fatal(err)
	}
	if left, _ := filepath.Glob(path + "*"); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
	if err := RemoveSqliteDB(path); err != nil {
		t.Errorf("removing a missing database: %v", err)
	}
}
