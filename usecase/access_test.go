package usecase_test

import (
	"context"
	"database/sql"
	"emojix/model"
	"emojix/repository"
	"emojix/service"
	"emojix/service/servicetest"
	"emojix/usecase"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// seated is a GetPlayers mock with the given users as active players.
func seated(ids ...string) func(context.Context, string) ([]model.Player, error) {
	return func(context.Context, string) ([]model.Player, error) {
		players := []model.Player{}
		for _, id := range ids {
			players = append(players, model.Player{ID: id, State: model.ActivePlayerState})
		}
		return players, nil
	}
}

// shiftedClock is the real clock moved forward by offset.
type shiftedClock struct {
	service.RealClock
	offset time.Duration
}

func (c *shiftedClock) Now() time.Time { return time.Now().Add(c.offset) }

// table is a game on a real database: ann tells, bob and cem guess, and eve has
// a session but never joined.
type table struct {
	uc     usecase.EmojixUsecase
	db     *sql.DB
	games  repository.GameRepository
	clock  *shiftedClock
	gameID string
}

func newTable(t *testing.T, word string) *table {
	t.Helper()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "game.db")
	db, err := repository.InitSqliteDB(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	m, err := repository.NewSQLiteMigrator(db, path, "../database/migrations")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.UpCmd(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO word_lists VALUES ('l', 'List')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO words (id, list_id, word, hint) VALUES ('w', 'l', ?, '🎬')", word); err != nil {
		t.Fatal(err)
	}

	users := repository.NewUserRepository(db)
	for _, id := range []string{"ann", "bob", "cem", "dan", "eve"} {
		if err := users.CreateOrUpdate(ctx, id, repository.UserCreateOrUpdateParams{Nickname: id}); err != nil {
			t.Fatal(err)
		}
	}
	tb := &table{db: db, games: repository.NewGameRepository(db), clock: &shiftedClock{}}
	tb.uc = usecase.NewEmojixUsecase(users, tb.games, repository.NewWordRepository(db),
		repository.NewUnitOfWorkFactory(db), &servicetest.MockGameNotifier{}, &servicetest.MockGameLoop{
			RunningMock: func(string) bool { return tb.gameID != "" },
		}, tb.clock)

	game, err := tb.uc.InitGame(ctx, "ann", "l")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"bob", "cem"} {
		if err := tb.uc.JoinGame(ctx, game.ID, id); err != nil {
			t.Fatal(err)
		}
		tb.gameID = game.ID // the loop "runs" from the second player on
	}
	return tb
}

func (tb *table) pick(t *testing.T) {
	t.Helper()
	if err := tb.uc.PickWord(context.Background(), tb.gameID, "ann", "w"); err != nil {
		t.Fatal(err)
	}
}

func (tb *table) guess(user, content string) (bool, error) {
	return tb.uc.Guess(context.Background(), tb.gameID, user, content)
}

func (tb *table) count(t *testing.T, tableName string) int {
	t.Helper()
	var n int
	if err := tb.db.QueryRow("SELECT COUNT(*) FROM " + tableName).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestOnlyActivePlayersMayAct(t *testing.T) {
	ctx := context.Background()
	tb := newTable(t, "Die Hard")
	act := func(user string) map[string]error {
		_, guessErr := tb.guess(user, "Die Hard")
		_, wordErr := tb.uc.GameWord(ctx, tb.gameID, user)
		return map[string]error{
			"pick":    tb.uc.PickWord(ctx, tb.gameID, user, "w"),
			"message": tb.uc.Message(ctx, tb.gameID, user, "hi"),
			"guess":   guessErr,
			"word":    wordErr,
			"check":   tb.uc.CheckPlayer(ctx, tb.gameID, user),
		}
	}
	// cem was kicked, eve never joined.
	if err := tb.games.SetPlayerState(ctx, tb.gameID, "cem", model.InactivePlayerState); err != nil {
		t.Fatal(err)
	}
	for _, picked := range []bool{false, true} {
		if picked {
			tb.pick(t)
		}
		for _, user := range []string{"cem", "eve"} {
			for action, err := range act(user) {
				if !errors.Is(err, usecase.ErrUserNotInGame) {
					t.Errorf("picked=%v %s by %s: err = %v, want ErrUserNotInGame", picked, action, user, err)
				}
			}
		}
	}
	if n := tb.count(t, "messages") + tb.count(t, "game_scores"); n != 0 {
		t.Errorf("outsiders wrote %d rows", n)
	}
	if err := tb.uc.CheckPlayer(ctx, tb.gameID, "bob"); err != nil {
		t.Errorf("active player: %v", err)
	}
	// Rejoining makes a kicked player a player again.
	if err := tb.uc.JoinGame(ctx, tb.gameID, "cem"); err != nil {
		t.Fatal(err)
	}
	if err := tb.uc.CheckPlayer(ctx, tb.gameID, "cem"); err != nil {
		t.Errorf("after rejoining: %v", err)
	}
}

func TestJoinGame_UnknownGame(t *testing.T) {
	tb := newTable(t, "Heat")
	if err := tb.uc.JoinGame(context.Background(), "nope", "eve"); !errors.Is(err, usecase.ErrGameNotFound) {
		t.Errorf("err = %v, want ErrGameNotFound", err)
	}
}

func TestGuess_VariantSpellingScoresWithoutLeaking(t *testing.T) {
	tb := newTable(t, "The Amélie-Story")
	tb.pick(t)
	correct, err := tb.guess("bob", " amelie   STORY ")
	if err != nil || !correct {
		t.Fatalf("correct=%v err=%v", correct, err)
	}
	s, err := tb.uc.GameState(context.Background(), tb.gameID, "cem")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Messages) != 1 || !s.Messages[0].IsSystem || s.Messages[0].Content != "bob got it!" {
		t.Errorf("history leaks the answer: %+v", s.Messages)
	}
	if s.Word != "*** ******-*****" {
		t.Errorf("mask = %q", s.Word)
	}
}

func TestGuess_RejectedInput(t *testing.T) {
	tb := newTable(t, "Die Hard")
	tb.pick(t)
	for content, want := range map[string]error{
		"":                       usecase.ErrEmptyMessage,
		" \t\n ":                 usecase.ErrEmptyMessage,
		strings.Repeat("é", 201): usecase.ErrMessageTooLong,
		"is it die hard?":        usecase.ErrSpoiler,
	} {
		if _, err := tb.guess("bob", content); !errors.Is(err, want) {
			t.Errorf("guess %.20q: err = %v, want %v", content, err, want)
		}
	}
	if _, err := tb.guess("bob", strings.Repeat("é", 200)); err != nil {
		t.Errorf("200 characters: %v", err)
	}
	if n := tb.count(t, "messages"); n != 1 {
		t.Errorf("%d messages stored, want 1", n)
	}
}

func TestGuess_AfterTurnIsOver(t *testing.T) {
	ctx := context.Background()
	t.Run("time is up", func(t *testing.T) {
		tb := newTable(t, "Heat")
		tb.pick(t)
		tb.clock.offset = usecase.DefaultTimings.Turn + time.Second
		for _, content := range []string{"heat", "wrong"} {
			if _, err := tb.guess("bob", content); !errors.Is(err, usecase.ErrTurnOver) {
				t.Errorf("guess %q: err = %v, want ErrTurnOver", content, err)
			}
		}
	})
	t.Run("everyone guessed and someone joins in the gap", func(t *testing.T) {
		tb := newTable(t, "Heat")
		tb.pick(t)
		for _, user := range []string{"bob", "cem"} {
			if _, err := tb.guess(user, "heat"); err != nil {
				t.Fatal(err)
			}
		}
		if err := tb.uc.JoinGame(ctx, tb.gameID, "dan"); err != nil {
			t.Fatal(err)
		}
		scores := tb.count(t, "game_scores")
		if _, err := tb.guess("dan", "heat"); !errors.Is(err, usecase.ErrTurnOver) {
			t.Errorf("err = %v, want ErrTurnOver", err)
		}
		if n := tb.count(t, "game_scores"); n != scores {
			t.Errorf("score rows went from %d to %d", scores, n)
		}
		s, err := tb.uc.GameState(ctx, tb.gameID, "dan")
		if err != nil {
			t.Fatal(err)
		}
		if !s.TurnEnded {
			t.Error("late joiner sees a running turn")
		}
	})
}

func TestGuess_SimultaneousCorrectGuessesScoreOnce(t *testing.T) {
	tb := newTable(t, "Heat")
	tb.pick(t)
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = tb.guess("bob", "heat")
		}()
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
		} else if !errors.Is(err, usecase.ErrAlreadyGuessed) {
			t.Errorf("err = %v, want ErrAlreadyGuessed", err)
		}
	}
	// one row for bob, one for the teller, one chat line
	if scores, msgs := tb.count(t, "game_scores"), tb.count(t, "messages"); ok != 1 || scores != 2 || msgs != 1 {
		t.Errorf("accepted=%d scores=%d messages=%d, want 1, 2, 1", ok, scores, msgs)
	}
}

func TestMessage_Spoilers(t *testing.T) {
	ctx := context.Background()
	tb := newTable(t, "Die Hard")
	send := func(user, content string) error { return tb.uc.Message(ctx, tb.gameID, user, content) }

	if err := send("bob", "die hard is great"); err != nil {
		t.Errorf("before the pick: %v", err)
	}
	tb.pick(t)
	for _, content := range []string{"Die Hard", "it's DIE-HARD!!", "diehard"} {
		if err := send("bob", content); !errors.Is(err, usecase.ErrSpoiler) {
			t.Errorf("chat %q: err = %v, want ErrSpoiler", content, err)
		}
	}
	if err := send("bob", "that was hard"); err != nil {
		t.Errorf("harmless chat: %v", err)
	}
	if err := send("bob", strings.Repeat("x", 201)); !errors.Is(err, usecase.ErrMessageTooLong) {
		t.Errorf("long chat: err = %v", err)
	}
	tb.clock.offset = usecase.DefaultTimings.Turn + time.Second
	if err := send("bob", "ah, die hard"); err != nil {
		t.Errorf("after the turn: %v", err)
	}
}
