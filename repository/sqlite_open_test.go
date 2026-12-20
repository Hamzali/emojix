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

func newFileDB(t *testing.T, name string) *sql.DB {
	t.Helper()
	db, err := InitSqliteDB(filepath.Join(t.TempDir(), name))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	applyRealMigrations(t, db)
	return db
}

func TestInitSqliteDB_EveryConnectionIsConfigured(t *testing.T) {
	const nameThatNeedsEscaping = "my db?x=1#50%.db"
	path := filepath.Join(t.TempDir(), nameThatNeedsEscaping)
	db, err := InitSqliteDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("database not created at the given path: %v", err)
	}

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

	readThenWrite := func() error {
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
	}

	const senders, each = 10, 10
	errs := make(chan error, senders*each*2)
	var wg sync.WaitGroup
	for s := range senders {
		wg.Go(func() {
			for i := range each {
				_, err := NewGameRepository(db).SendMessage(ctx, "g1", "t1", "u1", fmt.Sprintf("%d-%d", s, i))
				errs <- err
				errs <- readThenWrite()
			}
		})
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

func TestWritesWorkAfterCancelledRequests(t *testing.T) {
	db := newFileDB(t, "cancel.db")
	db.SetMaxOpenConns(1)
	seedGame(t, db)
	uows := NewUnitOfWorkFactory(db)
	games := NewGameRepository(db)
	const linesToMakeReadsSlow = 200
	for range linesToMakeReadsSlow {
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
	const roundsToCatchARareFailure = 4
	for round := range roundsToCatchARareFailure {
		var wg sync.WaitGroup
		stop := time.Now().Add(time.Second)
		for range 6 {
			wg.Go(func() {
				for time.Now().Before(stop) {
					ctx, cancel := context.WithTimeout(context.Background(), time.Duration(rand.IntN(400))*time.Microsecond)
					if rand.IntN(2) == 0 {
						_, _ = games.GetMessages(ctx, "g1")
					} else {
						_ = write(ctx)
					}
					cancel()
				}
			})
		}
		wg.Wait()
		if err := write(context.Background()); err != nil {
			t.Fatalf("round %d: write after the cancelled requests: %v", round, err)
		}
	}
}
