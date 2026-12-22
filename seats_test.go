package emojix

import (
	"context"
	"database/sql"
	"emojix/model"
	"emojix/repository"
	"emojix/service"
	"emojix/service/servicetest"
	"emojix/usecase"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"
)

var grace = usecase.DefaultTimings.Rejoin

type seatGame struct {
	t               *testing.T
	db              *sql.DB
	clock           *servicetest.FakeClock
	loop            service.GameLoop
	uc              usecase.EmojixUsecase
	id              string
	players         []string
	streams         map[string]func()
	firstPlayerGets chan string

	beforeReleaseIsWritten func(player string)
}

type repoWithReleaseHook struct {
	repository.GameRepository
	g *seatGame
}

func (h repoWithReleaseHook) SetPlayerState(ctx context.Context, gameID, player string, state model.PlayerState) error {
	if h.g.beforeReleaseIsWritten != nil {
		h.g.beforeReleaseIsWritten(player)
	}
	return h.GameRepository.SetPlayerState(ctx, gameID, player, state)
}

func newSeatGame(t *testing.T, players int) *seatGame {
	t.Helper()
	g := newWaitingGame(t, players)
	if players > 1 {
		g.start(g.players[0])
	}
	return g
}

func newWaitingGame(t *testing.T, players int) *seatGame {
	t.Helper()
	db := newTestDB(t)
	clock := servicetest.NewFakeClock()
	g := &seatGame{t: t, db: db, clock: clock, loop: service.NewGameLoop(clock), streams: map[string]func(){}, firstPlayerGets: make(chan string, 1000)}
	t.Cleanup(g.loop.Stop)
	g.uc = usecase.NewEmojixUsecase(repository.NewUserRepository(db), repoWithReleaseHook{repository.NewGameRepository(db), g},
		repository.NewWordRepository(db), repository.NewUnitOfWorkFactory(db), service.NewGameNotifier(), g.loop, clock)

	ctx := context.Background()
	for i := range players {
		u, err := g.uc.InitUser(ctx)
		if err != nil {
			t.Fatal(err)
		}
		g.players = append(g.players, u.ID)
		if i == 0 {
			game, err := g.uc.InitGame(ctx, u.ID, "l1")
			if err != nil {
				t.Fatal(err)
			}
			g.id = game.ID
		} else if err := g.uc.JoinGame(ctx, g.id, u.ID); err != nil {
			t.Fatal(err)
		}
		g.open(u.ID)
	}
	return g
}

func (g *seatGame) rename(ctx context.Context, player, name string) error {
	g.t.Helper()
	u, err := g.uc.GetUser(context.Background(), player)
	if err != nil {
		g.t.Fatal(err)
	}
	return g.uc.UpdateProfile(ctx, player, name, u.Avatar)
}

func (g *seatGame) open(player string) {
	g.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	synced, done := make(chan struct{}), make(chan struct{})
	first := player == g.players[0]
	go func() {
		defer close(done)
		_ = g.uc.GameUpdates(ctx, g.id, player, func(n service.GameNotification) error {
			typ := n.EventName()
			if typ == string(usecase.Sync) {
				close(synced)
			} else if first {
				g.firstPlayerGets <- typ
			}
			return nil
		})
	}()
	<-synced
	g.streams[player] = func() { cancel(); <-done }
	g.t.Cleanup(cancel)
}

func (g *seatGame) close(player string) { g.streams[player]() }

func (g *seatGame) advance(d time.Duration) {
	const untilGoroutinesSetTheirTimers = 10 * time.Millisecond
	time.Sleep(untilGoroutinesSetTheirTimers)
	g.clock.Advance(d)
}

func (g *seatGame) pass(d time.Duration) {
	const timeToGoWrong = 50 * time.Millisecond
	g.advance(d)
	time.Sleep(timeToGoWrong)
}

func (g *seatGame) eventually(what string, ok func() bool) {
	g.t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			g.t.Fatalf("still waiting: %s", what)
		}
	}
}

func (g *seatGame) waitPaused(player string) {
	g.t.Helper()
	g.eventually("the game pauses", func() bool {
		return !g.loop.Running(g.id) && g.state(player).WaitingForPlayers
	})
}

func (g *seatGame) waitReleased(player string) {
	g.t.Helper()
	g.eventually("the seat is released", func() bool { return !g.active(player) })
}

func (g *seatGame) active(player string) bool {
	return g.uc.CheckPlayer(context.Background(), g.id, player) == nil
}

func (g *seatGame) seen() []string {
	time.Sleep(10 * time.Millisecond)
	got := []string{}
	for len(g.firstPlayerGets) > 0 {
		got = append(got, <-g.firstPlayerGets)
	}
	return got
}

func count(events []string, typ string) (n int) {
	for _, e := range events {
		if e == typ {
			n++
		}
	}
	return n
}

func (g *seatGame) state(player string) model.GameState {
	g.t.Helper()
	gs, err := g.uc.GameState(context.Background(), g.id, player)
	if err != nil {
		g.t.Fatal(err)
	}
	return gs
}

func (g *seatGame) option() string { return g.state(g.players[0]).WordOptions[0].ID }

func (g *seatGame) pick() {
	g.t.Helper()
	g.pickWithoutHint()
	if err := g.uc.AddHint(context.Background(), g.id, g.players[0], "🍕"); err != nil {
		g.t.Fatal(err)
	}
}

func (g *seatGame) guess(player string) {
	g.t.Helper()
	if result, err := g.uc.Guess(context.Background(), g.id, player, g.state(g.players[0]).Word); result != usecase.GuessCorrect || err != nil {
		g.t.Fatalf("guess = %v, %v", result, err)
	}
}

func (g *seatGame) start(player string) {
	g.t.Helper()
	if err := g.uc.StartGame(context.Background(), g.id, player); err != nil {
		g.t.Fatal(err)
	}
}

func (g *seatGame) turns() int {
	g.t.Helper()
	return queryInt(g.t, g.db, "SELECT COUNT(*) FROM game_turns")
}

func TestSeats_PageSwapsNeverReleaseButAbsenceDoes(t *testing.T) {
	g := newSeatGame(t, 3)
	g.pick()
	p := g.players[2]
	const swap = 50 * time.Millisecond

	for range 5 {
		g.close(p)
		g.pass(swap)
		g.open(p)
		g.pass(grace - 2*swap)
	}
	if !g.active(p) || count(g.seen(), "left") != 0 {
		t.Fatal("a connected player lost the seat")
	}

	g.close(p)
	g.pass(grace - time.Second)
	if !g.active(p) {
		t.Fatal("seat released before the grace period was over")
	}
	for range 20 {
		g.close(g.players[1])
		g.open(g.players[1])
	}
	g.advance(time.Second)
	g.waitReleased(p)
	g.pass(2 * grace)
	if n := count(g.seen(), "left"); n != 1 {
		t.Errorf("left events = %d, want 1", n)
	}
}

func TestSeats_LastOpponentLeavingPausesAtOnce(t *testing.T) {
	g := newSeatGame(t, 2)
	g.pick()
	g.close(g.players[1])
	g.pass(grace - time.Second)
	if g.state(g.players[0]).WaitingForPlayers || !g.loop.Running(g.id) {
		t.Fatal("a short drop must not stop the turn")
	}
	g.advance(time.Second)
	g.waitFor("paused")
	g.waitPaused(g.players[0])
	if events := g.seen(); len(events) != 0 {
		t.Errorf("events after the pause: %v", events)
	}

	if err := g.uc.JoinGame(context.Background(), g.id, g.players[1]); err != nil {
		t.Fatal(err)
	}
	if !g.loop.Running(g.id) {
		t.Error("game did not resume when the player came back")
	}
}

func TestSeats_NoGuessScoresAfterTellerLeft(t *testing.T) {
	g := newSeatGame(t, 2)
	g.pick()
	word := g.state(g.players[0]).Word
	g.close(g.players[0])
	g.advance(grace)
	g.waitPaused(g.players[1])
	if _, err := g.uc.Guess(context.Background(), g.id, g.players[1], word); !errors.Is(err, usecase.ErrTurnOver) {
		t.Errorf("guess in a paused game = %v, want ErrTurnOver", err)
	}
}

func TestSeats_OldLoopLeavesResumedGameAlone(t *testing.T) {
	g := newSeatGame(t, 2)
	g.pick()
	g.close(g.players[1])
	g.pass(grace - time.Second)
	g.guess(g.players[1])
	g.advance(time.Second)
	g.waitPaused(g.players[0])
	if err := g.uc.JoinGame(context.Background(), g.id, g.players[1]); err != nil {
		t.Fatal(err)
	}
	turn := g.state(g.players[0]).TurnID
	g.seen()
	g.pass(usecase.DefaultTimings.Gap - time.Second)
	if got := g.state(g.players[0]).TurnID; got != turn || !g.loop.Running(g.id) {
		t.Error("the old loop replaced the new turn")
	}
	if events := g.seen(); len(events) != 0 {
		t.Errorf("events from the old loop: %v", events)
	}
}

func TestSeats_TurnEndsWhenOnlySolversRemain(t *testing.T) {
	g := newSeatGame(t, 4)
	g.pick()
	g.guess(g.players[1])
	g.close(g.players[2])
	g.pass(time.Second)
	g.close(g.players[3])
	g.seen()
	g.pass(grace - time.Second)
	g.waitReleased(g.players[2])
	if count(g.seen(), "turnended") != 0 {
		t.Fatal("turn must go on while someone still has to guess")
	}
	g.advance(time.Second)
	g.waitFor("turnended")
	if !g.state(g.players[0]).TurnEnded {
		t.Error("page still shows a running turn")
	}
}

func (g *seatGame) holdRelease() (reached, goOn chan struct{}) {
	reached, goOn = make(chan struct{}), make(chan struct{})
	var once sync.Once
	g.beforeReleaseIsWritten = func(string) {
		once.Do(func() { close(reached); <-goOn })
	}
	return reached, goOn
}

func (g *seatGame) waitFor(typ string) {
	g.t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case e := <-g.firstPlayerGets:
			if e == typ {
				return
			}
		case <-timeout:
			g.t.Fatalf("no %q event", typ)
		}
	}
}

func TestSeats_ReturnWhileReleaseIsQueuedKeepsTheSeat(t *testing.T) {
	g := newSeatGame(t, 4)
	g.pick()
	p, other := g.players[0], g.players[3]
	reached, goOn := g.holdRelease()
	g.close(other)
	g.pass(time.Second)
	g.close(p)
	g.advance(grace - time.Second)
	<-reached
	g.pass(time.Second)

	g.open(p)
	g.seen()
	if err := g.uc.Message(context.Background(), g.id, g.players[1], "hi"); err != nil {
		t.Fatal(err)
	}
	g.waitFor("msg")
	close(goOn)
	g.waitFor("left")
	if events := g.seen(); count(events, "left") != 0 || !g.active(p) {
		t.Errorf("player lost the seat although connected, events %v", events)
	}
}

func TestSeats_ReturnDuringReleaseIsToldToReload(t *testing.T) {
	g := newSeatGame(t, 3)
	g.pick()
	p := g.players[0]
	reached, goOn := g.holdRelease()
	g.close(p)
	g.advance(grace)
	<-reached
	g.open(p)
	g.seen()
	close(goOn)
	g.waitFor("resync")
	if g.active(p) {
		t.Fatal("test is pointless: the seat was never released")
	}
}

func TestAbortedRequestsStillTakeEffect(t *testing.T) {
	g := newSeatGame(t, 2)
	aborted, cancel := context.WithCancel(context.Background())
	cancel()
	g.seen()

	if err := g.uc.PickWord(aborted, g.id, g.players[0], g.option()); err != nil {
		t.Errorf("pick: %v", err)
	}
	if err := g.uc.Message(aborted, g.id, g.players[1], "hello"); err != nil {
		t.Errorf("message: %v", err)
	}
	if result, err := g.uc.Guess(aborted, g.id, g.players[1], g.state(g.players[0]).Word); result != usecase.GuessCorrect || err != nil {
		t.Errorf("guess = %v, %v", result, err)
	}
	u, err := g.uc.InitUser(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := g.uc.JoinGame(aborted, g.id, u.ID); err != nil {
		t.Errorf("join: %v", err)
	}
	if err := g.rename(aborted, u.ID, "Newcomer"); err != nil {
		t.Errorf("profile: %v", err)
	}
	got := g.seen()
	for _, want := range []string{"wordpicked", "msg", "guessed", "turnended", "join", "profile"} {
		if !slices.Contains(got, want) {
			t.Errorf("no %q event in %v", want, got)
		}
	}
}
