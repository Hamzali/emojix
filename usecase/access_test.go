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
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func seated(ids ...string) func(context.Context, string) ([]model.Player, error) {
	return func(context.Context, string) ([]model.Player, error) {
		players := []model.Player{}
		for _, id := range ids {
			players = append(players, model.Player{ID: id, State: model.ActivePlayerState})
		}
		return players, nil
	}
}

type shiftedClock struct {
	service.RealClock
	offset atomic.Int64
}

func (c *shiftedClock) Now() time.Time { return time.Now().Add(time.Duration(c.offset.Load())) }

type table struct {
	uc        usecase.EmojixUsecase
	db        *sql.DB
	games     repository.GameRepository
	clock     *shiftedClock
	gameID    string
	started   bool
	published atomic.Int32
	toTeller  atomic.Int32
	mu        sync.Mutex
	toldIDs   []string
}

func newDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := repository.InitSqliteDB(filepath.Join(t.TempDir(), "game.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	m, err := repository.NewSQLiteMigrator(db, os.DirFS("../database"))
	if err != nil {
		t.Fatal(err)
	}
	if err := m.UpCmd(); err != nil {
		t.Fatal(err)
	}
	return db
}

func newTable(t *testing.T, word string) *table {
	t.Helper()
	db := newDB(t)
	if _, err := db.Exec("INSERT INTO word_lists (id, title) VALUES ('l', 'List')"); err != nil {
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
		repository.NewUnitOfWorkFactory(db), &servicetest.MockGameNotifier{
			PubMock: func(_, _ string, n service.GameNotification) {
				if m, ok := n.(*usecase.GameMsgNotification); ok {
					switch m.OnlyFor {
					case "":
						tb.published.Add(1)
					case "ann":
						tb.toTeller.Add(1)
						tb.mu.Lock()
						tb.toldIDs = append(tb.toldIDs, m.ID)
						tb.mu.Unlock()
					}
				}
			},
		}, &servicetest.MockGameLoop{
			RunningMock: func(string) bool { return tb.started },
		}, tb.clock)

	game, err := tb.uc.InitGame(ctx, "ann", "l", 2, usecase.PaceNormal)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"bob", "cem"} {
		if err := tb.uc.JoinGame(ctx, game.ID, id); err != nil {
			t.Fatal(err)
		}
	}
	if err := tb.uc.StartGame(ctx, game.ID, "ann"); err != nil {
		t.Fatal(err)
	}
	tb.gameID, tb.started = game.ID, true
	return tb
}

func (tb *table) pick(t *testing.T) {
	t.Helper()
	if err := tb.uc.PickWord(ctx, tb.gameID, "ann", "w"); err != nil {
		t.Fatal(err)
	}
}

func (tb *table) guess(user, content string) (usecase.GuessResult, error) {
	return tb.uc.Guess(ctx, tb.gameID, user, content)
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
	tb := newTable(t, "Die Hard")
	act := func(user string) map[string]error {
		_, guessErr := tb.guess(user, "Die Hard")
		_, wordErr := tb.uc.GameWord(ctx, tb.gameID, user)
		_, pageErr := tb.uc.GameState(ctx, tb.gameID, user)
		_, scoresErr := tb.uc.Leaderboard(ctx, tb.gameID, user)
		return map[string]error{
			"pick":    tb.uc.PickWord(ctx, tb.gameID, user, "w"),
			"message": tb.uc.Message(ctx, tb.gameID, user, "hi"),
			"guess":   guessErr,
			"word":    wordErr,
			"check":   tb.uc.CheckPlayer(ctx, tb.gameID, user),
			"page":    pageErr,
			"scores":  scoresErr,
		}
	}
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
	if err := tb.uc.JoinGame(ctx, tb.gameID, "cem"); err != nil {
		t.Fatal(err)
	}
	if err := tb.uc.CheckPlayer(ctx, tb.gameID, "cem"); err != nil {
		t.Errorf("after rejoining: %v", err)
	}
}

func TestJoinGame_UnknownGame(t *testing.T) {
	tb := newTable(t, "Heat")
	if err := tb.uc.JoinGame(ctx, "nope", "eve"); !errors.Is(err, usecase.ErrGameNotFound) {
		t.Errorf("err = %v, want ErrGameNotFound", err)
	}
}

func TestGuess_VariantSpellingScoresWithoutLeaking(t *testing.T) {
	tb := newTable(t, "The Amélie-Story")
	tb.pick(t)
	result, err := tb.guess("bob", " amelie   STORY ")
	if err != nil || result != usecase.GuessCorrect {
		t.Fatalf("result=%v err=%v", result, err)
	}
	s, err := tb.uc.GameState(ctx, tb.gameID, "cem")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Messages) != 1 || !s.Messages[0].IsSystem || s.Messages[0].Content != "bob got it!" {
		t.Errorf("history leaks the answer: %+v", s.Messages)
	}
	const mask = "*** ******-*****"
	if s.Word != mask || s.LetterCount != 14 || s.WordCount != 2 {
		t.Errorf("mask = %q for %d letters in %d words", s.Word, s.LetterCount, s.WordCount)
	}
	for player, want := range map[string]string{"ann": "The Amélie-Story", "bob": "The Amélie-Story", "cem": mask} {
		if got, err := tb.uc.GameWord(ctx, tb.gameID, player); err != nil || got != want {
			t.Errorf("%s sees %q, %v, want %q", player, got, err, want)
		}
	}
}

func TestGuess_RejectedInput(t *testing.T) {
	tb := newTable(t, "Die Hard")
	tb.pick(t)
	for content, want := range map[string]error{
		"":                       usecase.ErrEmptyMessage,
		" \t\n ":                 usecase.ErrEmptyMessage,
		strings.Repeat("é", 201): usecase.ErrMessageTooLong,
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
	t.Run("time is up", func(t *testing.T) {
		tb := newTable(t, "Heat")
		tb.pick(t)
		tb.clock.offset.Store(int64(usecase.DefaultTimings.Turn + time.Second))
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
	if scores, msgs := tb.count(t, "game_scores"), tb.count(t, "messages"); ok != 1 || scores != 2 || msgs != 1 {
		t.Errorf("accepted=%d scores=%d messages=%d, want 1, 2, 1", ok, scores, msgs)
	}
}

func TestMessage_Spoilers(t *testing.T) {
	tb := newTable(t, "Die Hard")
	send := func(user, content string) error { return tb.uc.Message(ctx, tb.gameID, user, content) }

	if err := send("bob", "die hard is great"); err != nil {
		t.Errorf("before the pick: %v", err)
	}
	tb.pick(t)
	stored := tb.count(t, "messages")
	for _, content := range []string{"Die Hard", "it's DIE-HARD!!", "diehard"} {
		if err := send("bob", content); err != nil {
			t.Errorf("chat %q: err = %v, want none", content, err)
		}
	}
	if n := tb.count(t, "messages"); n != stored {
		t.Errorf("%d spoilers stored", n-stored)
	}
	if n := tb.published.Load(); n != 1 {
		t.Errorf("%d messages published, want only the one before the pick", n)
	}
	if err := send("bob", "that was hard"); err != nil {
		t.Errorf("harmless chat: %v", err)
	}
	if n := tb.count(t, "messages"); n != stored+1 {
		t.Error("harmless chat was not stored")
	}
	if _, err := tb.guess("bob", "die hard"); err != nil {
		t.Fatal(err)
	}
	if err := send("bob", "it is die hard"); !errors.Is(err, usecase.ErrSpoiler) {
		t.Errorf("chat by a solver: err = %v, want ErrSpoiler", err)
	}
	if err := send("bob", strings.Repeat("x", 201)); !errors.Is(err, usecase.ErrMessageTooLong) {
		t.Errorf("long chat: err = %v", err)
	}
	if err := send("bob", " "); !errors.Is(err, usecase.ErrEmptyMessage) {
		t.Errorf("empty chat: err = %v", err)
	}
	tb.clock.offset.Store(int64(usecase.DefaultTimings.Turn + time.Second))
	if err := send("bob", "ah, die hard"); err != nil {
		t.Errorf("after the turn: %v", err)
	}
}

func TestGameState_HistoryDoesNotRevealTheWord(t *testing.T) {
	tb := newTable(t, "Heat")
	posted := []string{"Alien", "heat", "Die Hard"}
	for _, title := range posted {
		if err := tb.uc.Message(ctx, tb.gameID, "bob", title); err != nil {
			t.Fatal(err)
		}
	}
	tb.pick(t)
	s, err := tb.uc.GameState(ctx, tb.gameID, "bob")
	if err != nil {
		t.Fatal(err)
	}
	for i, m := range s.Messages {
		if m.IsSystem || m.Content != posted[i] {
			t.Errorf("message %d became %+v, want %q", i, m, posted[i])
		}
	}
}

func TestGameState_OldTellerPenaltyLeavesTheLineAsChat(t *testing.T) {
	tb := newTable(t, "Heat")
	tb.pick(t)
	if err := tb.uc.Message(ctx, tb.gameID, "bob", "warm"); err != nil {
		t.Fatal(err)
	}
	if _, err := tb.db.Exec(`INSERT INTO game_scores (game_id, player_id, message_id, turn_id, score, created_at)
		SELECT game_id, player_id, id, turn_id, -1, created_at FROM messages`); err != nil {
		t.Fatal(err)
	}
	s, err := tb.uc.GameState(ctx, tb.gameID, "cem")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Messages) != 1 || s.Messages[0].IsSystem || s.Messages[0].Content != "warm" {
		t.Errorf("history = %+v", s.Messages)
	}
}

func TestGameState_GotItSurvivesTheTurnAndThePlayer(t *testing.T) {
	tb := newTable(t, "Heat")
	tb.pick(t)
	if _, err := tb.guess("bob", "heat"); err != nil {
		t.Fatal(err)
	}
	if err := tb.uc.Message(ctx, tb.gameID, "cem", "🔥"); err != nil {
		t.Fatal(err)
	}
	if err := tb.games.SetPlayerState(ctx, tb.gameID, "bob", model.InactivePlayerState); err != nil {
		t.Fatal(err)
	}
	if _, err := tb.db.Exec("INSERT INTO words (id, list_id, word, hint) VALUES ('w2', 'l', 'Alien', '👽')"); err != nil {
		t.Fatal(err)
	}
	turn, err := tb.games.AddTurn(ctx, repository.AddTurnParams{GameID: tb.gameID, TellerID: "ann", OptionA: "w2"})
	if err != nil {
		t.Fatal(err)
	}
	if err := tb.games.SetTurnWord(ctx, turn.ID, "w2"); err != nil {
		t.Fatal(err)
	}
	s, err := tb.uc.GameState(ctx, tb.gameID, "cem")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Messages) != 2 || s.Messages[0].Content != "bob got it!" || !s.Messages[0].IsSystem ||
		s.Messages[1].Content != "🔥" || s.Messages[1].IsSystem {
		t.Errorf("history = %+v", s.Messages)
	}
}

func TestGuess_PlayersWhoLeftDoNotDecideTheEnd(t *testing.T) {
	tb := newTable(t, "Heat")
	for _, id := range []string{"dan", "eve"} {
		if err := tb.uc.JoinGame(ctx, tb.gameID, id); err != nil {
			t.Fatal(err)
		}
	}
	if err := tb.games.SetPlayerState(ctx, tb.gameID, "eve", model.InactivePlayerState); err != nil {
		t.Fatal(err)
	}
	tb.pick(t)
	if _, err := tb.guess("bob", "heat"); err != nil {
		t.Fatal(err)
	}
	if err := tb.games.SetPlayerState(ctx, tb.gameID, "bob", model.InactivePlayerState); err != nil {
		t.Fatal(err)
	}
	if _, err := tb.guess("cem", "heat"); err != nil {
		t.Fatal(err)
	}
	if result, err := tb.guess("dan", "heat"); err != nil || result != usecase.GuessCorrect {
		t.Errorf("last guesser: result=%v err=%v", result, err)
	}
	if _, err := tb.guess("dan", "x"); !errors.Is(err, usecase.ErrTurnOver) {
		t.Errorf("all active guessers are done: err = %v, want ErrTurnOver", err)
	}
}

func TestActionsFinishAfterDisconnect(t *testing.T) {
	gone, cancel := context.WithCancel(ctx)
	cancel()
	tb := newTable(t, "Heat")
	turnID := func() string {
		t.Helper()
		turn, err := tb.games.GetLatestTurn(ctx, tb.gameID)
		if err != nil {
			t.Fatal(err)
		}
		return turn.ID
	}
	for _, action := range []struct {
		name string
		do   func() error
	}{
		{"new user", func() error { _, err := tb.uc.InitUser(gone); return err }},
		{"profile", func() error { return tb.uc.UpdateProfile(gone, "eve", "Eve", "🦊") }},
		{"new game", func() error { _, err := tb.uc.InitGame(gone, "eve", "l", 2, usecase.PaceNormal); return err }},
		{"own words", func() error {
			_, err := tb.uc.InitGameWithWords(gone, "eve", tenWords, 2, usecase.PaceNormal)
			return err
		}},
		{"join", func() error { return tb.uc.JoinGame(gone, tb.gameID, "dan") }},
		{"start", func() error { return tb.uc.StartGame(gone, tb.gameID, "ann") }},
		{"late skip", func() error { return tb.uc.SkipTurn(gone, tb.gameID, "ann", "an older turn") }},
		{"pick", func() error { return tb.uc.PickWord(gone, tb.gameID, "ann", "w") }},
		{"hint", func() error { return tb.uc.AddHint(gone, tb.gameID, "ann", "🔥") }},
		{"message", func() error { return tb.uc.Message(gone, tb.gameID, "bob", "hello") }},
		{"guess", func() error { _, err := tb.uc.Guess(gone, tb.gameID, "bob", "heat"); return err }},
		{"reaction", func() error { return tb.uc.React(gone, tb.gameID, "bob", turnID(), "😂") }},
		{"rematch", func() error {
			if err := tb.games.FinishGame(ctx, tb.gameID); err != nil {
				return err
			}
			_, err := tb.uc.PlayAgain(gone, tb.gameID, "ann")
			return err
		}},
	} {
		if err := action.do(); err != nil {
			t.Errorf("%s: %v", action.name, err)
		}
	}
	if n := tb.published.Load(); n != 2 {
		t.Errorf("%d chat lines published, want the message and the guess", n)
	}
}

func TestJoinGame_SimultaneousJoins(t *testing.T) {
	join := func(tb *table, ids []string) []error {
		errs := make([]error, len(ids))
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i, id := range ids {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				errs[i] = tb.uc.JoinGame(ctx, tb.gameID, id)
			}()
		}
		close(start)
		wg.Wait()
		return errs
	}

	t.Run("one player gets one seat", func(t *testing.T) {
		for range 10 {
			tb := newTable(t, "Heat")
			joined := 0
			for _, err := range join(tb, []string{"dan", "dan", "dan", "dan", "dan", "dan"}) {
				if err == nil {
					joined++
				} else if !errors.Is(err, usecase.ErrJoinGameUserAlreadyJoined) {
					t.Errorf("join: %v", err)
				}
			}
			if seats := tb.count(t, "players"); joined != 1 || seats != 4 {
				t.Fatalf("%d joins succeeded and %d seats are taken, want 1 and 4", joined, seats)
			}
		}
	})

	t.Run("the room never goes over capacity", func(t *testing.T) {
		tb := newTable(t, "Heat")
		var ids []string
		for i := range 20 {
			id := fmt.Sprintf("guest-%d", i)
			ids = append(ids, id)
			if err := repository.NewUserRepository(tb.db).CreateOrUpdate(ctx, id, repository.UserCreateOrUpdateParams{Nickname: id}); err != nil {
				t.Fatal(err)
			}
		}
		for _, err := range join(tb, ids) {
			if err != nil && !errors.Is(err, usecase.ErrJoinGameRoomFull) {
				t.Errorf("join: %v", err)
			}
		}
		if seats := tb.count(t, "players"); seats != 10 {
			t.Errorf("%d seats taken, want 10", seats)
		}
	})
}

func TestGuess_WaitingBehindTheEndOfTheTurn(t *testing.T) {
	tb := newTable(t, "Heat")
	tb.pick(t)
	turn, err := tb.games.GetLatestTurn(ctx, tb.gameID)
	if err != nil {
		t.Fatal(err)
	}
	ending, err := repository.NewUnitOfWorkFactory(tb.db).New(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer ending.Rollback()

	result := make(chan error, 1)
	go func() {
		_, err := tb.guess("bob", "heat")
		result <- err
	}()
	time.Sleep(200 * time.Millisecond)
	if err := ending.GameRepository().EndTurn(ctx, turn.ID); err != nil {
		t.Fatal(err)
	}
	if err := ending.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := <-result; !errors.Is(err, usecase.ErrTurnOver) {
		t.Errorf("err = %v, want ErrTurnOver", err)
	}
}

func TestMessage_NearMissIsKeptBackLikeTheAnswer(t *testing.T) {
	for _, tc := range []struct{ word, line string }{
		{"Skyfall", "skyfal"},
		{"Skyfall", "it was skyfal, easy"},
		{"Skyfall", "yes-skyfal"},
		{"The Dark Knight Rises", "dark knight"},
		{"Skyfall", "skyfall"},
	} {
		tb := newTable(t, tc.word)
		tb.pick(t)
		if _, err := tb.guess("bob", tc.word); err != nil {
			t.Fatal(err)
		}
		stored := tb.count(t, "messages")
		if err := tb.uc.Message(ctx, tb.gameID, "bob", tc.line); !errors.Is(err, usecase.ErrSpoiler) {
			t.Errorf("%q by a solver: err = %v, want ErrSpoiler", tc.line, err)
		}
		if err := tb.uc.Message(ctx, tb.gameID, "cem", tc.line); err != nil {
			t.Errorf("%q by a guesser: err = %v, want none", tc.line, err)
		}
		if n := tb.count(t, "messages"); n != stored {
			t.Errorf("%q was stored %d times", tc.line, n-stored)
		}
		if err := tb.uc.Message(ctx, tb.gameID, "bob", "that was a nice one"); err != nil {
			t.Errorf("harmless chat: %v", err)
		}
	}
}

func TestGameState_TellerSeesOnlyTheRunningTurn(t *testing.T) {
	tb := newTable(t, "Skyfall")
	if err := tb.uc.Message(ctx, tb.gameID, "bob", "before"); err != nil {
		t.Fatal(err)
	}
	tb.pick(t)
	lines := func(player string) string {
		t.Helper()
		s, err := tb.uc.GameState(ctx, tb.gameID, player)
		if err != nil {
			t.Fatal(err)
		}
		var all []string
		for _, m := range s.Messages {
			all = append(all, m.Content)
		}
		return strings.Join(all, ", ")
	}
	if got := lines("ann"); got != "" {
		t.Errorf("teller starts with %q", got)
	}
	if _, err := tb.guess("bob", "alien"); err != nil {
		t.Fatal(err)
	}
	if got := lines("ann"); got != "alien" {
		t.Errorf("teller sees %q, want the guess", got)
	}
	if got := lines("cem"); got != "before, alien" {
		t.Errorf("guesser sees %q, want everything", got)
	}
	tb.clock.offset.Store(int64(usecase.DefaultTimings.Turn + time.Second))
	if got := lines("ann"); got != "before, alien" {
		t.Errorf("after the turn the teller sees %q, want everything", got)
	}
}
