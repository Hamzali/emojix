package repository

import (
	"context"
	"database/sql"
	"fmt"
	"math/rand/v2"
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
	m, err := NewSQLiteMigrator(db, os.DirFS("../database"))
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
		"INSERT INTO users (id, nickname, created_at, updated_at) VALUES ('u1', 'Ada', 1, 1)",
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
	game, err := repo.Create(context.Background(), "l1", 2, "normal")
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

// Players leave pages mid-request all the time. In modernc.org/sqlite v1.34.4 a
// cancelled query could interrupt the next statement on its connection. When that
// was a COMMIT, the write lock stayed held and every later write failed.
//
// One shared connection makes that likely. A round catches the old driver about
// 6 times out of 10, hence the rounds.
func TestWritesWorkAfterCancelledRequests(t *testing.T) {
	db := newFileDB(t, "cancel.db")
	db.SetMaxOpenConns(1)
	seedGame(t, db)
	uows := NewUnitOfWorkFactory(db)
	games := NewGameRepository(db)
	for range 200 { // makes reads long enough to be cancelled halfway
		if _, err := games.SendMessage(context.Background(), "g1", "t1", "u1", "hello"); err != nil {
			t.Fatal(err)
		}
	}

	write := func(ctx context.Context) error {
		uow, err := uows.New(ctx)
		if err != nil {
			return err
		}
		defer uow.Rollback()
		if err := uow.GameRepository().EndTurn(ctx, "t1"); err != nil {
			return err
		}
		return uow.Commit()
	}
	for round := range 4 {
		var wg sync.WaitGroup
		stop := time.Now().Add(time.Second)
		for range 6 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for time.Now().Before(stop) {
					ctx, cancel := context.WithTimeout(context.Background(), time.Duration(rand.IntN(400))*time.Microsecond)
					if rand.IntN(2) == 0 {
						_, _ = games.GetMessages(ctx, "g1")
					} else {
						_ = write(ctx)
					}
					cancel()
				}
			}()
		}
		wg.Wait()
		if err := write(context.Background()); err != nil {
			t.Fatalf("round %d: write after the cancelled requests: %v", round, err)
		}
	}
}
