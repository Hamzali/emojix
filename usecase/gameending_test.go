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
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type endingGame struct {
	t      *testing.T
	db     *sql.DB
	uc     usecase.EmojixUsecase
	loop   *servicetest.MockGameLoop
	events chan string
	id     string

	online     atomic.Value
	rejoin     time.Duration
	staysOpen  chan service.GameNotification
	pages      map[string]func()
	failFinish atomic.Bool
	onRelease  func()
}

type hookedRepo struct {
	repository.GameRepository
	g *endingGame
}

func (r hookedRepo) FinishGame(ctx context.Context, gameID string) error {
	if r.g.failFinish.Load() {
		return errors.New("disk full")
	}
	return r.GameRepository.FinishGame(ctx, gameID)
}

var ctx = context.Background()

func (r hookedRepo) SetPlayerState(ctx context.Context, gameID, player string, state model.PlayerState) error {
	if r.g.onRelease != nil {
		r.g.onRelease()
	}
	return r.GameRepository.SetPlayerState(ctx, gameID, player, state)
}

func newEndingGame(t *testing.T, words, rounds int, players ...string) *endingGame {
	t.Helper()
	db := newDB(t)
	g := &endingGame{t: t, db: db, rejoin: time.Hour}
	g.exec("INSERT INTO word_lists (id, title) VALUES ('l', 'List')")
	for i := range words {
		g.exec("INSERT INTO words (id, list_id, word, hint) VALUES (?, 'l', ?, '🔥')", fmt.Sprint("w", i), fmt.Sprint("Word ", i))
	}
	for _, p := range append([]string{"stranger"}, players...) {
		g.exec("INSERT INTO users (id, nickname, created_at, updated_at) VALUES (?, ?, 0, 1)", p, p)
	}
	g.boot()
	game, err := g.uc.InitGame(ctx, players[0], "l", rounds, usecase.PaceNormal)
	if err != nil {
		t.Fatal(err)
	}
	g.id = game.ID
	g.rejoin = time.Millisecond
	g.boot()
	g.open(players[0])
	for _, p := range players[1:] {
		g.join(p)
	}
	if len(players) > 1 {
		if err := g.uc.StartGame(ctx, g.id, players[0]); err != nil {
			t.Fatal(err)
		}
	}
	return g
}

func (g *endingGame) boot() {
	g.online.Store([]string{"ann", "bob", "cat", "stranger"})
	g.pages = map[string]func(){}
	events := make(chan string, 1000)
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
		PubAllMock: func(_ string, n service.GameNotification) { events <- n.EventName() },
		SubMock: func(string, string) (chan service.GameNotification, func()) {
			if g.staysOpen != nil {
				return g.staysOpen, func() {}
			}
			endsAtOnce := make(chan service.GameNotification)
			close(endsAtOnce)
			return endsAtOnce, func() {}
		},
		SubsMock: func(string) []string { return g.online.Load().([]string) },
	}
	g.uc = usecase.NewEmojixUsecase(repository.NewUserRepository(g.db), hookedRepo{repository.NewGameRepository(g.db), g},
		repository.NewWordRepository(g.db), repository.NewUnitOfWorkFactory(g.db), notifier, g.loop,
		service.NewRealClock(), usecase.WithTimings(usecase.Timings{Turn: time.Minute, Pick: time.Minute, Rejoin: g.rejoin}))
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

func (g *endingGame) open(player string) {
	streamCtx, cancel := context.WithCancel(ctx)
	held, settled, done := make(chan service.GameNotification), make(chan struct{}), make(chan struct{})
	g.staysOpen = held
	go func() {
		defer close(done)
		_ = g.uc.GameUpdates(streamCtx, g.id, player, func(n service.GameNotification) error {
			typ := n.EventName()
			if typ != string(usecase.Sync) {
				close(settled)
			}
			return nil
		})
	}()
	held <- usecase.Resync
	<-settled
	g.staysOpen = nil
	g.pages[player] = func() { cancel(); <-done }
}

func (g *endingGame) join(player string) {
	g.t.Helper()
	if g.pages[player] == nil {
		g.open(player)
	}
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
	if result, err := g.uc.Guess(ctx, g.id, player, word); err != nil || result != usecase.GuessCorrect {
		g.t.Fatalf("guess: result=%v err=%v", result, err)
	}
}

func (g *endingGame) endTurn() {
	g.t.Helper()
	g.letTimeRunOut()
	g.loop.FireOnTurnEnd(ctx, g.id)
}

func (g *endingGame) letTimeRunOut() {
	g.t.Helper()
	g.exec("UPDATE game_turns SET created_at = created_at - 61000000, started_at = started_at - 61000000")
	g.exec("UPDATE game_scores SET created_at = created_at - 61000000")
}

func (g *endingGame) connect(player string) {
	g.t.Helper()
	err := g.uc.GameUpdates(ctx, g.id, player, func(service.GameNotification) error { return nil })
	if !errors.Is(err, usecase.ErrFellBehind) {
		g.t.Fatal(err)
	}
	if leave := g.pages[player]; leave != nil {
		delete(g.pages, player)
		leave()
	}
}

func (g *endingGame) drop(player string) {
	g.t.Helper()
	g.connect(player)
	for range 1000 {
		if g.count("SELECT COUNT(*) FROM players WHERE state = 'inactive' AND player_id = '"+player+"'") == 1 {
			time.Sleep(20 * time.Millisecond)
			return
		}
		time.Sleep(time.Millisecond)
	}
	g.t.Fatalf("seat of %s was not released", player)
}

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
			g.endTurn()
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
		want := []model.Standing{
			{LeaderboardEntry: model.LeaderboardEntry{PlayerID: "bob", Nickname: "bob", Avatar: "🙂", Me: true, Score: 41}, Rank: 1, Winner: true},
			{LeaderboardEntry: model.LeaderboardEntry{PlayerID: "ann", Nickname: "ann", Avatar: "🙂", Score: 28}, Rank: 2},
		}
		if !s.Finished || s.Spectator || fmt.Sprint(s.Standings) != fmt.Sprint(want) {
			t.Errorf("%s: finished=%v spectator=%v standings=%+v, want %+v", when, s.Finished, s.Spectator, s.Standings, want)
		}
	}
	check("at the end")
	turns := g.turns()

	for range 2 {
		g.join("stranger")
		g.connect("ann")
		time.Sleep(50 * time.Millisecond)
		g.join("ann")
		select {
		case e := <-g.events:
			t.Errorf("event %q after the end", e)
		default:
		}
		g.boot()
	}
	check("after a restart")
	if g.turns() != turns || g.loop.StartCalled {
		t.Error("finished game was started again")
	}
	if s := g.state("stranger"); !s.Finished || !s.Spectator || len(s.Standings) != 2 {
		t.Errorf("stranger should see the final screen without entering the ranking: %+v", s)
	}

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

func TestGame_OffersWordsAgainWhenTheyRunOut(t *testing.T) {
	players := []string{"ann", "bob", "cat"}
	for i := range 7 {
		players = append(players, fmt.Sprint("p", i))
	}
	g := newEndingGame(t, 4, 5, players...)
	lastPlayed := map[string]int{}
	for turn := range 50 {
		teller := players[turn%10]
		options := g.state(teller).WordOptions
		if len(options) != 3 || options[0].ID == options[1].ID || options[1].ID == options[2].ID {
			t.Fatalf("turn %d: options = %v", turn, options)
		}
		word := g.pick(teller)
		if last, ok := lastPlayed[word]; ok && turn-last < 4 {
			t.Errorf("turn %d: %q was already played in turn %d", turn, word, last)
		}
		lastPlayed[word] = turn
		g.endTurn()
	}
	if !g.state("ann").Finished || g.turns() != 50 {
		t.Errorf("finished = %v after %d turns", g.state("ann").Finished, g.turns())
	}
}

func TestGameEnds_WhenOthersLeft(t *testing.T) {
	t.Run("waits while the one left still has to tell", func(t *testing.T) {
		g := newEndingGame(t, 9, 2, "ann", "bob")
		g.drop("bob")
		g.waitFor("paused")
		if g.state("ann").Finished || g.loop.Running(g.id) {
			t.Fatal("game should pause")
		}
		g.join("bob")
		if s := g.state("ann"); s.TellerNickname != "bob" {
			t.Errorf("teller after the break = %q, want bob", s.TellerNickname)
		}
	})

	t.Run("waits for whoever left with a turn to tell", func(t *testing.T) {
		for name, restart := range map[string]bool{"same server": false, "after a restart": true} {
			t.Run(name, func(t *testing.T) {
				g := newEndingGame(t, 9, 1, "ann", "bob")
				g.drop("bob")
				g.waitFor("paused")
				if s := g.state("ann"); s.Finished || !s.WaitingForPlayers {
					t.Fatalf("finished=%v waiting=%v, want the game to wait", s.Finished, s.WaitingForPlayers)
				}
				if restart {
					g.boot()
				}
				g.join("bob")
				if got := g.tellers(5); got != "bob" {
					t.Errorf("tellers after the break = %q, want bob", got)
				}
				if !g.state("ann").Finished {
					t.Error("game should be over once bob has told")
				}
			})
		}
	})

	t.Run("goes on with someone new instead", func(t *testing.T) {
		g := newEndingGame(t, 9, 1, "ann", "bob")
		g.drop("bob")
		g.join("stranger")
		if got := g.tellers(5); got != "stranger" || !g.state("ann").Finished {
			t.Errorf("tellers = %q, want stranger and then the end", got)
		}
	})

	t.Run("finishes at once when nobody has a turn left", func(t *testing.T) {
		g := newEndingGame(t, 9, 1, "ann", "bob")
		g.endTurn()
		word := g.pick("bob")
		g.connect("bob")
		g.waitFor("gameover")
		if g.loop.Running(g.id) {
			t.Error("loop still runs")
		}
		if _, err := g.uc.Guess(ctx, g.id, "ann", word); err == nil {
			t.Error("guess after the end")
		}
		if s := g.state("ann"); !s.Finished || len(s.Standings) != 2 {
			t.Errorf("finished=%v standings=%v, want the end with both ranked", s.Finished, s.Standings)
		}
	})

	for name, play := range map[string]func(g *endingGame){
		"a third left before telling":                 func(g *endingGame) { g.drop("cat"); g.endTurn(); g.pick("bob") },
		"a third left without telling after two told": func(g *endingGame) { g.endTurn(); g.drop("cat") },
	} {
		t.Run("finishes although "+name, func(t *testing.T) {
			g := newEndingGame(t, 9, 1, "ann", "bob", "cat")
			play(g)
			g.connect("bob")
			g.waitFor("gameover")
			if s := g.state("ann"); !s.Finished || len(s.Standings) != 3 {
				t.Errorf("finished=%v standings=%v", s.Finished, s.Standings)
			}
		})
	}

	t.Run("finishes at the turn cap", func(t *testing.T) {
		g := newEndingGame(t, 9, 1, "ann", "bob")
		for i := range 9 {
			g.exec("INSERT INTO game_turns (id, game_id, teller_id, option_a, option_b, option_c, created_at) SELECT ?, game_id, 'gone', option_a, option_b, option_c, created_at - 1 FROM game_turns LIMIT 1", fmt.Sprint("old", i))
		}
		g.connect("bob")
		g.waitFor("gameover")
	})

	t.Run("two who stay do not wait for a third", func(t *testing.T) {
		g := newEndingGame(t, 9, 1, "ann", "bob", "cat")
		g.drop("cat")
		if got := g.tellers(5); got != "ann bob" || !g.state("ann").Finished {
			t.Errorf("tellers = %q, want ann bob and then the end", got)
		}
	})
}

func TestWordIsRevealedOnlyOnceTheTurnIsOver(t *testing.T) {
	for name, end := range map[string]func(g *endingGame, word string){
		"time is up":       func(g *endingGame, _ string) { g.letTimeRunOut() },
		"everyone guessed": func(g *endingGame, word string) { g.guess("bob", word) },
		"guesser left":     func(g *endingGame, _ string) { g.drop("bob") },
	} {
		t.Run(name, func(t *testing.T) {
			g := newEndingGame(t, 9, 1, "ann", "bob", "cat")
			word := g.pick("ann")
			g.guess("cat", word)
			if s := g.state("bob"); s.TurnEnded || s.Word == word {
				t.Fatalf("running turn: ended=%v word=%q", s.TurnEnded, s.Word)
			}
			end(g, word)
			g.join("stranger")
			if s := g.state("stranger"); !s.TurnEnded || s.Word != word {
				t.Errorf("between turns: ended=%v word=%q, want %q", s.TurnEnded, s.Word, word)
			}
			if _, err := g.uc.Guess(ctx, g.id, "stranger", word); !errors.Is(err, usecase.ErrTurnOver) {
				t.Errorf("guessing the shown word: %v, want ErrTurnOver", err)
			}
		})
	}
}

func TestRestartInTheLastTurnFinishesTheGame(t *testing.T) {
	g := newEndingGame(t, 9, 1, "ann", "bob")
	g.endTurn()
	word := g.pick("bob")
	g.boot()
	g.connect("ann")
	g.waitFor("gameover")
	if s := g.state("ann"); !s.Finished || g.loop.Running(g.id) {
		t.Errorf("finished = %v running = %v", s.Finished, g.loop.Running(g.id))
	}
	if _, err := g.uc.Guess(ctx, g.id, "ann", word); !errors.Is(err, usecase.ErrTurnOver) {
		t.Errorf("guess in the cut off turn: %v, want ErrTurnOver", err)
	}
}

func TestUnsavedEndIsSavedOnReconnect(t *testing.T) {
	t.Run("both still here", func(t *testing.T) {
		g := newEndingGame(t, 9, 1, "ann", "bob")
		g.rejoin = time.Hour
		g.boot()
		g.endTurn()
		turns := g.turns()
		g.failFinish.Store(true)
		g.endTurn()
		g.waitFor("paused")
		g.connect("ann")
		if g.state("ann").Finished || g.loop.Running(g.id) {
			t.Fatalf("finished=%v running=%v after a failed finish", g.state("ann").Finished, g.loop.Running(g.id))
		}
		g.failFinish.Store(false)
		g.connect("ann")
		g.waitFor("gameover")
		if g.turns() != turns {
			t.Error("a turn was added")
		}
	})

	t.Run("only one still here", func(t *testing.T) {
		g := newEndingGame(t, 9, 1, "ann", "bob")
		g.endTurn()
		g.failFinish.Store(true)
		g.connect("bob")
		time.Sleep(50 * time.Millisecond)
		if g.state("ann").Finished {
			t.Fatal("the end was not stored")
		}
		g.boot()
		g.online.Store([]string{"ann"})
		g.failFinish.Store(false)
		g.connect("ann")
		g.waitFor("gameover")
	})
}

func TestWhoPlayedKeepsTheFinalScreenWithoutASeat(t *testing.T) {
	g := newEndingGame(t, 9, 1, "ann", "bob", "cat")
	g.endTurn()
	g.endTurn()
	g.drop("bob")
	if err := g.uc.CheckPlayer(ctx, g.id, "bob"); !errors.Is(err, usecase.ErrUserNotInGame) {
		t.Errorf("before the end: %v, want ErrUserNotInGame", err)
	}
	g.endTurn()
	if s := g.state("bob"); !s.Finished || s.Spectator {
		t.Fatalf("finished=%v spectator=%v", s.Finished, s.Spectator)
	}
	if err := g.uc.CheckPlayer(ctx, g.id, "bob"); err != nil {
		t.Errorf("live updates after the end: %v", err)
	}
	if err := g.uc.CheckPlayer(ctx, g.id, "stranger"); !errors.Is(err, usecase.ErrUserNotInGame) {
		t.Errorf("stranger: %v, want ErrUserNotInGame", err)
	}
	if _, err := g.uc.PlayAgain(ctx, g.id, "bob"); err != nil {
		t.Errorf("PlayAgain: %v", err)
	}
	if _, err := g.uc.PlayAgain(ctx, "nope", "bob"); !errors.Is(err, usecase.ErrGameNotFound) {
		t.Errorf("unknown game: %v, want ErrGameNotFound", err)
	}
}

func TestChatStaysVisibleWithoutAWord(t *testing.T) {
	g := newEndingGame(t, 9, 1, "ann", "bob", "cat")
	if err := g.uc.Message(ctx, g.id, "bob", "hurry up"); err != nil {
		t.Fatal(err)
	}
	check := func(when string) {
		t.Helper()
		if m := g.state("cat").Messages; len(m) != 1 || m[0].Content != "hurry up" || m[0].ID == "" {
			t.Errorf("%s: messages = %+v", when, m)
		}
	}
	check("picking")
	g.letTimeRunOut()
	check("nobody picked")
	g.drop("ann")
	g.drop("bob")
	if !g.state("cat").WaitingForPlayers {
		t.Error("game should wait for players")
	}
	check("waiting for players")
}

func TestLeaderboard(t *testing.T) {
	g := newEndingGame(t, 9, 1, "ann", "bob", "cat", "dan")
	g.guess("cat", g.pick("ann"))
	g.leave("dan")
	entries, err := g.uc.Leaderboard(ctx, g.id, "bob")
	if err != nil {
		t.Fatal(err)
	}
	want := []model.LeaderboardEntry{
		{PlayerID: "cat", Nickname: "cat", Avatar: "🙂", GuessedWord: true, Score: 18, TurnPoints: 18},
		{PlayerID: "ann", Nickname: "ann", Avatar: "🙂", GuessedWord: true, IsTeller: true, Score: 5, TurnPoints: 5},
		{PlayerID: "bob", Nickname: "bob", Avatar: "🙂", Me: true},
	}
	if !slices.Equal(entries, want) {
		t.Errorf("leaderboard = %+v, want %+v", entries, want)
	}
}

func TestJoinWhileTheOthersGamePausesStartsItAgain(t *testing.T) {
	g := newEndingGame(t, 9, 2, "ann", "bob")
	g.open("stranger")
	joined := make(chan error, 1)
	g.onRelease = func() {
		go func() { joined <- g.uc.JoinGame(ctx, g.id, "stranger") }()
		for g.count("SELECT COUNT(*) FROM players WHERE player_id = 'stranger'") == 0 {
			time.Sleep(time.Millisecond)
		}
		time.Sleep(20 * time.Millisecond)
	}
	g.connect("bob")
	if err := <-joined; err != nil {
		t.Fatal(err)
	}
	if s := g.state("ann"); s.WaitingForPlayers || !g.loop.Running(g.id) {
		t.Error("two players wait for each other in a paused game")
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

	g.rejoin = time.Hour
	g.boot()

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
		if _, err := g.uc.InitGame(ctx, "ann", "l", rounds, usecase.PaceNormal); !errors.Is(err, usecase.ErrInvalidRounds) {
			t.Errorf("rounds %d: err = %v, want ErrInvalidRounds", rounds, err)
		}
	}
}

func TestPlayAgain_OnAListHiddenSinceMovesToAnOfferedOne(t *testing.T) {
	g := newEndingGame(t, 9, 1, "ann", "bob")
	g.endTurn()
	g.endTurn()
	g.exec("INSERT INTO word_lists (id, title, position) VALUES ('family', 'Family mix', 1)")
	g.exec("UPDATE word_lists SET hidden = 1 WHERE id = 'l'")
	next, err := g.uc.PlayAgain(ctx, g.id, "ann")
	if err != nil {
		t.Fatal(err)
	}
	if n := g.count("SELECT COUNT(*) FROM games WHERE id = '" + next + "' AND list_id = 'family'"); n != 1 {
		t.Error("the rematch is not on the offered list")
	}
}
