package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"emojix/repository"
)

// statsDB stores two games: a finished one with every kind of turn, and one
// that was left while a teller had to pick.
func statsDB(t *testing.T, now time.Time) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "game.db")
	if err := withMigrator(path, upAndSeed); err != nil {
		t.Fatal(err)
	}
	db, err := repository.InitSqliteDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	start := now.Add(-time.Hour)
	at := func(sec float64) int64 { return start.Add(time.Duration(sec * float64(time.Second))).UnixMicro() }

	for _, u := range []string{"ada", "bo", "cy"} {
		exec(`INSERT INTO users (id, nickname, created_at, updated_at) VALUES (?, ?, ?, ?)`, u, "Nick-"+u, at(0), at(0))
	}
	exec(`INSERT INTO games (id, list_id, rounds, created_at, updated_at, finished_at) VALUES ('done', 'action', 1, ?, ?, ?)`, at(0), at(0), at(200))
	exec(`INSERT INTO games (id, list_id, rounds, created_at, updated_at) VALUES ('left', 'action', 2, ?, ?)`, at(300), at(300))
	player := func(game, user, state string, sec float64) {
		exec(`INSERT INTO players (game_id, player_id, state, joined_at) VALUES (?, ?, ?, ?)`, game, user, state, at(sec))
	}
	player("done", "ada", "active", 0)
	player("done", "bo", "active", 5)
	player("done", "cy", "active", 6)
	player("left", "ada", "active", 300)
	player("left", "bo", "inactive", 310)

	turn := func(id, game, teller string, word, started, ended any, hints string, sec float64) {
		exec(`INSERT INTO game_turns (id, game_id, teller_id, word_id, option_a, option_b, option_c, emoji_hint, created_at, started_at, ended_at)
			VALUES (?, ?, ?, ?, 'a01', 'a02', 'a03', ?, ?, ?, ?)`, id, game, teller, word, hints, at(sec), started, ended)
	}
	turn("t1", "done", "ada", nil, nil, nil, "", 10)
	turn("t2", "done", "bo", "a01", at(34), at(60), "🎄 🔫 ", 30) // Die Hard, solved by both
	turn("t3", "done", "cy", "a03", at(72), nil, "", 70)        // The Matrix, nobody
	turn("t4", "left", "ada", nil, nil, nil, "", 320)

	msg := func(id, game, turn, user, text string, sec float64) {
		exec(`INSERT INTO messages (id, game_id, turn_id, player_id, content, created_at) VALUES (?, ?, ?, ?, ?, ?)`, id, game, turn, user, text, at(sec))
	}
	score := func(user, msg, turn string, points int) {
		exec(`INSERT INTO game_scores (game_id, player_id, message_id, turn_id, score, created_at) VALUES ('done', ?, ?, ?, ?, 0)`, user, msg, turn, points)
	}
	msg("m1", "done", "t1", "bo", "hello?", 12)        // nothing to guess yet: chat
	msg("m2", "done", "t2", "ada", "home alone", 40)   // a guess or chat
	msg("m3", "done", "t2", "ada", "die hard", 44)     // right after 10s
	msg("m4", "done", "t2", "ada", "easy", 50)         // solved already: chat
	msg("m5", "done", "t2", "cy", "die hard", 60)      // right after 26s
	msg("m6", "done", "t3", "bo", "secret words", 100) // a guess or chat
	score("ada", "m3", "t2", 10)
	score("bo", "m3", "t2", 5)
	score("cy", "m5", "t2", 6)
	score("bo", "m5", "t2", 5)
	return path
}

func statsOutput(t *testing.T, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	if err := stats(context.Background(), &out, args); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func wantLines(t *testing.T, out string, want ...string) {
	t.Helper()
	squeezed := strings.Join(strings.Fields(out), " ")
	for _, w := range want {
		if !strings.Contains(squeezed, w) {
			t.Errorf("missing %q in:\n%s", w, out)
		}
	}
}

func TestStatsShowWherePlayersGotStuck(t *testing.T) {
	path := statsDB(t, time.Now())
	out := statsOutput(t, "-db", path)
	done, rest, ok := strings.Cut(out, "Game left")
	if !ok {
		t.Fatalf("no second game in:\n%s", out)
	}
	left, total, ok := strings.Cut(rest, "All 2 games")
	if !ok {
		t.Fatalf("no total in:\n%s", out)
	}
	wantLines(t, done, "finished", "players 3", "turns 3",
		"time to the first turn median 10.0s",
		"never picked 1 (33%): 1 pick time ran out",
		"time to pick median 3.0s, slowest 4.0s",
		"no emoji at all 1 of 2 picked turns",
		"solved 1 of 2 picked turns (50%)",
		"time to a right guess median 18.0s, slowest 26.0s",
		"right guesses 2 (1.0 per picked turn)",
		"guesses or chat 2 (1.0 per picked turn)",
		"chat lines 2")
	if strings.Contains(out, "nobody got") {
		t.Errorf("a word that was never told is called too hard:\n%s", out)
	}
	wantLines(t, left, "abandoned", "players 2 (1 left)", "never picked 1 (100%): 1 game stopped while waiting for the pick")
	wantLines(t, total, "turns 4", "never picked 2 (50%)", "abandoned 1 of 2")
}

func TestStatsKeepNamesAndChatPrivate(t *testing.T) {
	path := statsDB(t, time.Now())
	out := statsOutput(t, "-db", path, "-turns")
	for _, private := range []string{"Nick-", "ada", "secret words", "home alone"} {
		if strings.Contains(out, private) {
			t.Errorf("%q is in the output:\n%s", private, out)
		}
	}
	wantLines(t, out, "Die Hard 🎄 🔫", "player 1")
	wantLines(t, statsOutput(t, "-db", path, "-turns", "-names"), "Nick-ada")
}

func TestStatsHideWordsTypedByPlayers(t *testing.T) {
	path := statsDB(t, time.Now())
	change(t, path, `INSERT INTO word_lists (id, title, private) VALUES ('mine', 'Own words', 1)`,
		`INSERT INTO words (id, list_id, word, hint) VALUES ('m-1', 'mine', 'Our cat', '')`,
		`UPDATE game_turns SET word_id = 'm-1', emoji_hint = '🐈 ' WHERE id = 't3'`)
	wantLines(t, statsOutput(t, "-db", path), "nobody got (own word)")
	wantLines(t, statsOutput(t, "-db", path, "-names"), "nobody got Our cat")
}

func TestStatsShowIdleTellers(t *testing.T) {
	path := statsDB(t, time.Now())
	change(t, path, `UPDATE game_turns SET end_reason = 'skipped', ended_at = created_at WHERE id = 't1'`,
		`UPDATE game_turns SET hinted_at = started_at + 3000000 WHERE id = 't2'`,
		`UPDATE game_turns SET end_reason = 'idle', auto_picked = 1, ended_at = started_at + 30000000 WHERE id = 't3'`)
	done, _, _ := strings.Cut(statsOutput(t, "-db", path), "Game left")
	wantLines(t, done, "never picked 1 (33%): 1 teller skipped",
		"time to pick median 4.0s, slowest 4.0s",
		"picked for the teller 1 of 2",
		"time to the first emoji median 3.0s",
		"no emoji at all 1 of 2 picked turns",
		"cut short 1 without an emoji in time, 0 skipped after the pick")

	change(t, path, `ALTER TABLE game_turns DROP COLUMN hinted_at`, `ALTER TABLE game_turns DROP COLUMN end_reason`,
		`ALTER TABLE game_turns DROP COLUMN auto_picked`)
	wantLines(t, statsOutput(t, "-db", path), "from before skipped turns", "no emoji on the board 1 of 2 picked turns")
}

func change(t *testing.T, path string, queries ...string) {
	t.Helper()
	db, err := repository.InitSqliteDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, query := range queries {
		if _, err := db.Exec(query); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
}

func TestStatsShowWordsThatWereTooHard(t *testing.T) {
	path := statsDB(t, time.Now())
	tellMatrix := `UPDATE game_turns SET hinted_at = started_at + 1000000 WHERE id = 't3'`
	change(t, path, tellMatrix) // the board was cleared later
	wantLines(t, statsOutput(t, "-db", path), "nobody got The Matrix")
	change(t, path, `UPDATE game_turns SET end_reason = 'skipped' WHERE id = 't3'`)
	if out := statsOutput(t, "-db", path); strings.Contains(out, "nobody got") {
		t.Errorf("a skipped word is called too hard:\n%s", out)
	}
}

func TestStatsCallAFreshGameRunning(t *testing.T) {
	path := statsDB(t, time.Now().Add(55*time.Minute)) // the last turn was seconds ago
	wantLines(t, statsOutput(t, "-db", path), " running players 2 (1 left)", "waiting for a pick 1", "abandoned 0 of 2")
}

func TestStatsReadWithoutWriting(t *testing.T) {
	path := statsDB(t, time.Now())
	server, err := repository.InitSqliteDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	tx, err := server.Begin() // a server in the middle of a write
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	before, _ := os.ReadFile(path)
	statsOutput(t, "-db", path)
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Error("stats changed the database")
	}

	missing := filepath.Join(t.TempDir(), "none.db")
	if err := stats(context.Background(), &bytes.Buffer{}, []string{"-db", missing}); err == nil {
		t.Error("no error for a missing database")
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Error("stats created the missing database")
	}

	ro, err := repository.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer ro.Close()
	for _, query := range []string{`DELETE FROM games`, `PRAGMA query_only = 0; DELETE FROM games`} {
		if _, err := ro.Exec(query); err == nil {
			t.Errorf("%q worked on a read-only database", query)
		}
	}
	var n int
	if err := ro.QueryRow(`SELECT COUNT(*) FROM games`).Scan(&n); err != nil || n != 2 {
		t.Errorf("games = %d, %v", n, err)
	}
}
