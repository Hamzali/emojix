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
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// endingGame plays on a real database. The loop is a mock, so turns end only
// when the test says so.
type endingGame struct {
	t      *testing.T
	db     *sql.DB
	uc     usecase.EmojixUsecase
	loop   *servicetest.MockGameLoop
	events chan string
	id     string
}

var ctx = context.Background()

func newEndingGame(t *testing.T, words, rounds int, players ...string) *endingGame {
	t.Helper()
	path := filepath.Join(t.TempDir(), "game.db")
	db, err := repository.InitSqliteDB(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	migrator, err := repository.NewSQLiteMigrator(db, path, "../database/migrations")
	if err != nil {
		t.Fatal(err)
	}
	if err := migrator.UpCmd(); err != nil {
		t.Fatal(err)
	}
	g := &endingGame{t: t, db: db}
	g.exec("INSERT INTO word_lists (id, title) VALUES ('l', 'List')")
	for i := range words {
		g.exec("INSERT INTO words (id, list_id, word, hint) VALUES (?, 'l', ?, '🔥')", fmt.Sprint("w", i), fmt.Sprint("Word ", i))
	}
	for _, p := range append([]string{"stranger"}, players...) {
		g.exec("INSERT INTO users (id, nickname, created_at, updated_at) VALUES (?, ?, 0, 0)", p, p)
	}
	g.boot()
	game, err := g.uc.InitGame(ctx, players[0], "l", rounds)
	if err != nil {
		t.Fatal(err)
	}
	g.id = game.ID
	for _, p := range players[1:] {
		g.join(p)
	}
	return g
}

// boot starts a new server process on the same database.
func (g *endingGame) boot() {
	events := make(chan string, 100)
	g.events = events
	var mu sync.Mutex
	running := map[string]bool{}
	set := func(id string, on bool) { mu.Lock(); running[id] = on; mu.Unlock() }
	g.loop = &servicetest.MockGameLoop{
		StartMock:    func(_ context.Context, id string, _, _ time.Duration) { set(id, true) },
		StopGameMock: func(id string) { set(id, false) },
		RunningMock:  func(id string) bool { mu.Lock(); defer mu.Unlock(); return running[id] },
	}
	notifier := &servicetest.MockGameNotifier{
		PubAllMock: func(_ string, n service.GameNotification) { events <- n.GetType() },
		SubsMock:   func(string) []string { return nil },
	}
	g.uc = usecase.NewEmojixUsecase(repository.NewUserRepository(g.db), repository.NewGameRepository(g.db),
		repository.NewWordRepository(g.db), repository.NewUnitOfWorkFactory(g.db), notifier, g.loop,
		service.NewRealClock(), usecase.WithTimings(usecase.Timings{Turn: time.Minute, Pick: time.Minute}))
}

func (g *endingGame) exec(query string, args ...any) {
	g.t.Helper()
	if _, err := g.db.Exec(query, args...); err != nil {
		g.t.Fatal(err)
	}
}

func (g *endingGame) count(query string) (n int) {
	g.t.Helper()
	if err := g.db.QueryRow(query).Scan(&n); err != nil {
		g.t.Fatal(err)
	}
	return n
}

func (g *endingGame) join(player string) {
	g.t.Helper()
	if err := g.uc.JoinGame(ctx, g.id, player); err != nil {
		g.t.Fatal(err)
	}
}

func (g *endingGame) state(player string) model.GameState {
	g.t.Helper()
	s, err := g.uc.GameState(ctx, g.id, player)
	if err != nil {
		g.t.Fatal(err)
	}
	return s
}

// pick lets the teller take the first word, which it returns.
func (g *endingGame) pick(teller string) string {
	g.t.Helper()
	opts := g.state(teller).WordOptions
	if len(opts) == 0 {
		g.t.Fatalf("%s has no words to pick", teller)
	}
	if err := g.uc.PickWord(ctx, g.id, teller, opts[0].ID); err != nil {
		g.t.Fatal(err)
	}
	return opts[0].Word
}

func (g *endingGame) guess(player, word string) {
	g.t.Helper()
	if ok, err := g.uc.Guess(ctx, g.id, player, word); err != nil || !ok {
		g.t.Fatalf("guess: correct=%v err=%v", ok, err)
	}
}

func (g *endingGame) endTurn() { g.loop.FireOnTurnEnd(ctx, g.id) }

func (g *endingGame) waitFor(event string) {
	g.t.Helper()
	for {
		select {
		case e := <-g.events:
			if e == event {
				return
			}
		case <-time.After(time.Second):
			g.t.Fatalf("no %s event", event)
		}
	}
}

func (g *endingGame) turns() int { return g.count("SELECT COUNT(*) FROM game_turns") }

func TestGameEnds_AfterEveryoneToldAllRounds(t *testing.T) {
	g := newEndingGame(t, 9, 2, "ann", "bob")
	for i, teller := range []string{"ann", "bob", "ann", "bob"} {
		guesser := map[string]string{"ann": "bob", "bob": "ann"}[teller]
		s := g.state(guesser)
		if s.Finished || s.TellerNickname != teller || s.Round != i/2+1 || s.Rounds != 2 {
			t.Fatalf("turn %d: teller=%s round=%d/%d finished=%v", i, s.TellerNickname, s.Round, s.Rounds, s.Finished)
		}
		if i == 1 {
			g.endTurn() // bob lets the pick time out, which counts as told
			continue
		}
		word := g.pick(teller)
		g.guess(guesser, word)
		if last := g.state(guesser).LastTurn; last != (i == 3) {
			t.Errorf("turn %d: LastTurn = %v", i, last)
		}
		g.endTurn()
	}
	g.waitFor("gameover")
	if g.loop.Running(g.id) {
		t.Error("loop still runs after the end")
	}

	check := func(when string) {
		t.Helper()
		s := g.state("bob")
		// ann told twice and guessed once, bob the other way round.
		want := []model.Standing{
			{LeaderboardEntry: model.LeaderboardEntry{PlayerID: "bob", Nickname: "bob", Me: true, Score: 35}, Rank: 1, Winner: true},
			{LeaderboardEntry: model.LeaderboardEntry{PlayerID: "ann", Nickname: "ann", Score: 25}, Rank: 2},
		}
		if !s.Finished || s.Spectator || fmt.Sprint(s.Standings) != fmt.Sprint(want) {
			t.Errorf("%s: finished=%v spectator=%v standings=%+v, want %+v", when, s.Finished, s.Spectator, s.Standings, want)
		}
	}
	check("at the end")
	turns := g.turns()

	// Nothing brings it back: not a join, a reconnect or a restart.
	g.join("stranger")
	if err := g.uc.KickInactiveUser(ctx, g.id, "ann"); err != nil {
		t.Fatal(err)
	}
	g.join("ann")
	g.boot()
	g.join("ann")
	g.join("stranger")
	check("after a restart")
	if g.turns() != turns || g.loop.StartCalled {
		t.Error("finished game was started again")
	}
	if s := g.state("stranger"); !s.Finished || !s.Spectator || len(s.Standings) != 2 {
		t.Errorf("stranger should see the final screen without entering the ranking: %+v", s)
	}

	// No playing on, but the last teller can chat like everyone else.
	if _, err := g.uc.Guess(ctx, g.id, "ann", "Word 1"); !errors.Is(err, usecase.ErrTurnOver) {
		t.Errorf("guess after the end: %v", err)
	}
	if err := g.uc.PickWord(ctx, g.id, "bob", "w0"); err == nil {
		t.Error("picking after the end must fail")
	}
	if err := g.uc.Message(ctx, g.id, "bob", "good game"); err != nil {
		t.Errorf("chat after the end: %v", err)
	}
}

func TestGameEnds_WhenWordsRunOut(t *testing.T) {
	g := newEndingGame(t, 1, 5, "ann", "bob")
	g.pick("ann")
	g.endTurn()
	if !g.state("ann").Finished {
		t.Error("a list without unused words must finish the game")
	}
}

func TestGameEnds_WhenOthersLeft(t *testing.T) {
	leave := func(g *endingGame, who string) {
		t.Helper()
		if err := g.uc.KickInactiveUser(ctx, g.id, who); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("waits while the one left still has to tell", func(t *testing.T) {
		g := newEndingGame(t, 9, 2, "ann", "bob")
		leave(g, "bob")
		g.endTurn()
		if g.state("ann").Finished || g.loop.Running(g.id) {
			t.Fatal("game should pause")
		}
		g.join("bob")
		if s := g.state("ann"); s.TellerNickname != "bob" {
			t.Errorf("teller after the break = %q, want bob", s.TellerNickname)
		}
	})

	t.Run("finishes when the one left is done", func(t *testing.T) {
		g := newEndingGame(t, 9, 1, "ann", "bob")
		leave(g, "bob")
		g.endTurn()
		if s := g.state("ann"); !s.Finished || len(s.Standings) != 2 {
			t.Errorf("finished=%v standings=%v, want the end with both ranked", s.Finished, s.Standings)
		}
	})

	t.Run("an empty room is not over", func(t *testing.T) {
		g := newEndingGame(t, 9, 1, "ann", "bob")
		leave(g, "ann")
		leave(g, "bob")
		g.endTurn()
		if n := g.count("SELECT COUNT(*) FROM games WHERE finished_at IS NOT NULL"); n != 0 {
			t.Error("everyone reconnecting must not end the game")
		}
	})
}

func TestWordIsRevealedOnlyOnceTheTurnIsOver(t *testing.T) {
	g := newEndingGame(t, 9, 1, "ann", "bob", "cat")
	word := g.pick("ann")
	g.guess("cat", word)

	if s := g.state("bob"); s.TurnEnded || s.Word == word {
		t.Fatalf("running turn: ended=%v word=%q", s.TurnEnded, s.Word)
	}
	// Look and guess in the pause between the turns.
	done := make(chan struct{})
	paused := make(chan struct{})
	gapClock := servicetest.NewFakeClock()
	notifier := &servicetest.MockGameNotifier{PubAllMock: func(_ string, n service.GameNotification) {
		if n.GetType() == "turnended" {
			close(paused)
		}
	}}
	g.uc = usecase.NewEmojixUsecase(repository.NewUserRepository(g.db), repository.NewGameRepository(g.db),
		repository.NewWordRepository(g.db), repository.NewUnitOfWorkFactory(g.db), notifier, g.loop, gapClock)
	go func() { defer close(done); g.endTurn() }()
	<-paused
	during := g.state("bob")
	_, guessErr := g.uc.Guess(ctx, g.id, "bob", word)
	for gapClock.PendingTimers() == 0 {
		time.Sleep(time.Millisecond)
	}
	gapClock.Advance(usecase.DefaultTimings.Gap)
	<-done

	if !during.TurnEnded || during.Word != word {
		t.Errorf("between turns: ended=%v word=%q, want %q", during.TurnEnded, during.Word, word)
	}
	if !errors.Is(guessErr, usecase.ErrTurnOver) {
		t.Errorf("guessing the shown word: %v, want ErrTurnOver", guessErr)
	}
}

func TestLateGuessIsRejectedEvenBeforeTheLoopNoticed(t *testing.T) {
	g := newEndingGame(t, 9, 1, "ann", "bob")
	word := g.pick("ann")
	g.exec("UPDATE game_turns SET started_at = ?", time.Now().Add(-2*time.Minute).UnixMicro())
	if _, err := g.uc.Guess(ctx, g.id, "bob", word); !errors.Is(err, usecase.ErrTurnOver) {
		t.Errorf("err = %v, want ErrTurnOver", err)
	}
}

func TestLeaderboard_SortedByScoreWithTurnPoints(t *testing.T) {
	g := newEndingGame(t, 9, 1, "ann", "bob", "cat")
	g.guess("cat", g.pick("ann"))
	entries, err := g.uc.Leaderboard(ctx, g.id, "bob")
	if err != nil {
		t.Fatal(err)
	}
	got := ""
	for _, e := range entries {
		got += fmt.Sprintf("%s %d +%d, ", e.Nickname, e.Score, e.TurnPoints)
	}
	if want := "cat 15 +15, ann 5 +5, bob 0 +0, "; got != want {
		t.Errorf("leaderboard = %s want %s", got, want)
	}
}

func TestPlayAgain(t *testing.T) {
	g := newEndingGame(t, 9, 1, "ann", "bob")
	if _, err := g.uc.PlayAgain(ctx, g.id, "ann"); !errors.Is(err, usecase.ErrGameNotOver) {
		t.Fatalf("running game: %v, want ErrGameNotOver", err)
	}
	g.endTurn()
	g.endTurn()
	if _, err := g.uc.PlayAgain(ctx, g.id, "stranger"); !errors.Is(err, usecase.ErrUserNotInGame) {
		t.Fatalf("stranger: %v, want ErrUserNotInGame", err)
	}

	// Everyone presses at once.
	const presses = 8
	ids := make(chan string, presses)
	for i := range presses {
		go func() {
			id, err := g.uc.PlayAgain(ctx, g.id, []string{"ann", "bob"}[i%2])
			if err != nil {
				t.Errorf("PlayAgain: %v", err)
			}
			ids <- id
		}()
	}
	next := <-ids
	for range presses - 1 {
		if id := <-ids; id != next {
			t.Errorf("got rematches %q and %q, want one", next, id)
		}
	}
	if n := g.count("SELECT COUNT(*) FROM games"); n != 2 {
		t.Errorf("%d games stored, want the old one and one rematch", n)
	}
	g.waitFor("playagain")
	if s := g.state("bob"); s.NextGameID != next {
		t.Errorf("old link offers %q, want %q", s.NextGameID, next)
	}

	// The rest arrives at once too; that starts exactly one first turn.
	g.id = next
	var wg sync.WaitGroup
	for _, p := range []string{"ann", "bob", "stranger"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := g.uc.JoinGame(ctx, next, p); err != nil && !errors.Is(err, usecase.ErrJoinGameUserAlreadyJoined) {
				t.Errorf("join: %v", err)
			}
		}()
	}
	wg.Wait()
	if n := g.count("SELECT COUNT(*) FROM game_turns WHERE game_id = '" + next + "'"); n != 1 {
		t.Errorf("%d first turns, want 1", n)
	}
	if s := g.state("ann"); s.Rounds != 1 || s.Finished || len(s.Leaderboard) != 3 || s.Leaderboard[0].Score != 0 {
		t.Errorf("rematch state: %+v", s)
	}
}

func TestInitGame_RejectsOtherRounds(t *testing.T) {
	g := newEndingGame(t, 9, 1, "ann")
	for _, rounds := range []int{-1, 0, 4, 1000} {
		if _, err := g.uc.InitGame(ctx, "ann", "l", rounds); !errors.Is(err, usecase.ErrInvalidRounds) {
			t.Errorf("rounds %d: err = %v, want ErrInvalidRounds", rounds, err)
		}
	}
}
