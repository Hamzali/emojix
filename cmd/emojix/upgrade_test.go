package main

import (
	"database/sql"
	"emojix"
	"emojix/repository"
	"emojix/usecase"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func databaseWithout(t *testing.T, setup string, migrations ...string) (path string) {
	t.Helper()
	old := fstest.MapFS{}
	err := fs.WalkDir(emojix.DatabaseFS(), "migrations", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || slices.ContainsFunc(migrations, func(m string) bool { return strings.Contains(path, m) }) {
			return err
		}
		content, err := fs.ReadFile(emojix.DatabaseFS(), path)
		old[path] = &fstest.MapFile{Data: content}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	path = filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	m, err := repository.NewSQLiteMigrator(db, old)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.UpCmd(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(setup); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestUpgradeTurnsEveryAvatarIntoAMascot(t *testing.T) {
	old := []string{"🙂", "😎", "🤓", "🥳", "🤠", "😜", "🤖", "👻", "👽", "🤡", "🐱", "🐶", "🦊", "🐻", "🐼", "🐨", "🐯", "🦁", "🐸", "🐵", "🐧", "🦉", "🦄", "🐙", "💩", ""}
	setup := ""
	for i, avatar := range old {
		setup += fmt.Sprintf("INSERT INTO users (id, nickname, avatar, created_at, updated_at) VALUES ('u%d', 'Ada', '%s', 1, 2);", i, avatar)
	}
	path := databaseWithout(t, setup, "_mascots")
	if err := withMigrator(path, upAndSeed); err != nil {
		t.Fatal(err)
	}
	db, err := repository.InitSqliteDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	players := map[string]int{}
	for i, avatar := range old {
		u, err := repository.NewUserRepository(db).FindByID(t.Context(), fmt.Sprint("u", i))
		if err != nil || !usecase.IsAvatar(u.Avatar) || u.Nickname != "Ada" || u.UpdatedAt.UnixMicro() != 2 {
			t.Errorf("%q became %+v, %v", avatar, u, err)
		}
		if i < 24 {
			players[u.Avatar]++
		}
	}
	for _, a := range usecase.Avatars {
		if players[a.ID] != 2 {
			t.Errorf("%d of the 24 old avatars became %s, want 2", players[a.ID], a.Name)
		}
	}
}

func TestUpgradeDatabaseFromBeforeWALEndedAtSpellingAndWaitingRoom(t *testing.T) {
	path := databaseWithout(t, `
		INSERT INTO word_lists (id, title) VALUES ('hp', 'Harry Potter'), ('got', 'Game of Thrones');
		INSERT INTO words (id, list_id, word, hint) VALUES
			('h42', 'hp', 'Philosopher Stone', ''), ('h46', 'hp', 'Azakaban', ''), ('g44', 'got', 'My Own Word', '');
		INSERT INTO users (id, nickname, created_at, updated_at) VALUES ('u1', 'Ada', 1, 1);
		INSERT INTO games (id, list_id, created_at, updated_at) VALUES ('g1', 'hp', 1, 1), ('g2', 'hp', 1, 1);
		INSERT INTO game_turns (id, game_id, word_id, teller_id, option_a, option_b, option_c, created_at, started_at)
			VALUES ('t1', 'g1', 'h46', 'u1', 'h46', 'h46', 'h46', 1, 1);
		INSERT INTO messages VALUES ('m1', 'g1', 'u1', 't1', 'hi', 1);`, "1767100000_", "1768000000_")

	for range 2 {
		if err := withMigrator(path, upAndSeed); err != nil {
			t.Fatalf("upgrade: %v", err)
		}
		db, err := repository.InitSqliteDB(path)
		if err != nil {
			t.Fatal(err)
		}
		var mode string
		if err := db.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
			t.Errorf("journal mode = %q, %v", mode, err)
		}
		games := repository.NewGameRepository(db)
		turn, err := games.GetLatestTurn(t.Context(), "g1")
		if err != nil || turn.ID != "t1" || !turn.EndedAt.IsZero() {
			t.Errorf("turn = %+v, %v", turn, err)
		}
		if _, err := games.SendMessage(t.Context(), "g1", "t1", "u1", "still works"); err != nil {
			t.Error(err)
		}
		for id, started := range map[string]bool{"g1": true, "g2": false} {
			if game, err := games.FindByID(t.Context(), id); err != nil || game.StartedAt.IsZero() == started {
				t.Errorf("game %s: started at %v, %v", id, game.StartedAt, err)
			}
		}
		for id, want := range map[string]string{"h42": "Philosopher's Stone", "h46": "Azkaban", "g44": "My Own Word"} {
			var got string
			if err := db.QueryRow("SELECT word FROM words WHERE id = ?", id).Scan(&got); err != nil || got != want {
				t.Errorf("word %s = %q, %v, want %q", id, got, err, want)
			}
		}
		db.Close()
	}
}

func TestSeededWordsMatchNaturalSpelling(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new.db")
	if err := withMigrator(path, upAndSeed); err != nil {
		t.Fatal(err)
	}
	db, err := repository.InitSqliteDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for id, guesses := range map[string][]string{
		"h42": {"philosopher's stone", "the philosophers stone"},
		"h46": {"azkaban"},
		"g44": {"night's watch", "The Nights Watch"},
	} {
		var word string
		if err := db.QueryRow("SELECT word FROM words WHERE id = ?", id).Scan(&word); err != nil {
			t.Fatal(err)
		}
		for _, guess := range guesses {
			if !usecase.AnswerMatches(guess, word) {
				t.Errorf("%q is not accepted for %q", guess, word)
			}
		}
	}
}
