package emojix

import (
	"context"
	"emojix/usecase"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func (g *seatGame) start(player string) {
	g.t.Helper()
	if err := g.uc.StartGame(context.Background(), g.id, player); err != nil {
		g.t.Fatal(err)
	}
}

func (g *seatGame) turns() (n int) {
	g.t.Helper()
	if err := g.db.QueryRow("SELECT COUNT(*) FROM game_turns").Scan(&n); err != nil {
		g.t.Fatal(err)
	}
	return n
}

func TestStartGame_WaitsUntilSomeonePresses(t *testing.T) {
	g := newWaitingGame(t, 3)
	host, friend := g.players[0], g.players[1]
	if s := g.state(host); !s.WaitingRoom || !s.CanStart || len(s.Leaderboard) != 3 || g.loop.Running(g.id) || g.turns() != 0 {
		t.Fatalf("three players joined: want a waiting room that can start, got %+v", s)
	}
	g.seen()

	g.start(friend) // not only the host may
	if s := g.state(host); s.WaitingRoom || !s.AwaitingPick || !s.IsTeller {
		t.Errorf("after the start: %+v", s)
	}
	if events := g.seen(); !slices.Equal(events, []string{"newturn"}) {
		t.Errorf("events = %v, want one newturn", events)
	}

	late, err := g.uc.InitUser(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := g.uc.JoinGame(context.Background(), g.id, late.ID); err != nil {
		t.Errorf("joining a running game: %v", err)
	}
	if s := g.state(late.ID); s.WaitingRoom || !s.AwaitingPick {
		t.Errorf("late joiner sees %+v, want the running turn", s)
	}
}

func TestStartGame_Refusals(t *testing.T) {
	g := newWaitingGame(t, 1)
	outsider, err := g.uc.InitUser(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		game, user string
		want       error
	}{
		{g.id, g.players[0], usecase.ErrNeedPlayers},
		{g.id, outsider.ID, usecase.ErrUserNotInGame},
		{"nope", g.players[0], usecase.ErrGameNotFound},
	} {
		if err := g.uc.StartGame(context.Background(), tc.game, tc.user); !errors.Is(err, tc.want) {
			t.Errorf("err = %v, want %v", err, tc.want)
		}
	}
	if s := g.state(g.players[0]); !s.WaitingRoom || s.CanStart {
		t.Errorf("alone: %+v", s)
	}
}

func TestStartGame_EveryonePressesAtOnce(t *testing.T) {
	g := newWaitingGame(t, 3)
	g.seen()
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Go(func() {
			if err := g.uc.StartGame(context.Background(), g.id, g.players[i%3]); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if n, events := g.turns(), g.seen(); n != 1 || !slices.Equal(events, []string{"newturn"}) {
		t.Errorf("%d turns and events %v, want one of each", n, events)
	}
	g.pick()
	g.start(g.players[1]) // a press that arrives late changes nothing
	if s := g.state(g.players[0]); g.turns() != 1 || s.AwaitingPick {
		t.Errorf("a late press disturbed the turn: %+v", s)
	}
}

func TestWaitingRoom_LeavingAndComingBackDoesNotStart(t *testing.T) {
	g := newWaitingGame(t, 2)
	p := g.players[1]
	g.close(p)
	g.advance(grace)
	g.waitReleased(p)
	if s := g.state(g.players[0]); !s.WaitingRoom || s.CanStart || len(s.Leaderboard) != 1 {
		t.Errorf("after one left: %+v", s)
	}
	if err := g.uc.JoinGame(context.Background(), g.id, p); err != nil {
		t.Fatal(err)
	}
	g.open(p)
	if s := g.state(p); !s.WaitingRoom || !s.CanStart || g.loop.Running(g.id) {
		t.Errorf("after they came back: %+v", s)
	}
}

func TestWaitingRoom_AcrossRestart(t *testing.T) {
	w := newRtWorld(t, calmTimings)
	host, friend := w.player(), w.player()
	friend.enter(host.newGame())
	connectBoth := func() string {
		w.shutdown()
		w.boot()
		for _, p := range []*rtPlayer{host, friend} {
			p.connect(p.page())
		}
		time.Sleep(50 * time.Millisecond) // for it to go wrong
		return host.page()
	}
	if page := connectBoth(); !strings.Contains(page, host.game+`/start"`) || strings.Contains(page, "Pick a word") {
		t.Fatal("a waiting game must still wait after a restart")
	}
	if code, loc, _ := friend.do("POST", host.game+"/start", nil); code != http.StatusSeeOther || loc != host.game {
		t.Fatalf("start = %d %q, want a redirect to the game", code, loc)
	}
	if page := connectBoth(); strings.Contains(page, `/start"`) {
		t.Error("a started game is back in the waiting room after a restart")
	}
}

func TestStartGame_AloneGoesBackToTheWaitingRoom(t *testing.T) {
	w := newRtWorld(t, calmTimings)
	host := w.player()
	host.newGame()
	if code, loc, _ := host.do("POST", host.game+"/start", nil); code != http.StatusSeeOther || loc != host.game {
		t.Errorf("start = %d %q, want a redirect to the game", code, loc)
	}
	if page := host.page(); !strings.Contains(page, "at least one more player") || !strings.Contains(page, "disabled") {
		t.Error("the page does not say what is missing")
	}
	// Someone without a seat: a stranger, or a phone that was offline for too
	// long. The game page seats them (again); an error page here would be a dead end.
	if code, loc, _ := w.player().do("POST", host.game+"/start", nil); code != http.StatusSeeOther || loc != host.game {
		t.Errorf("start without a seat = %d %q, want a redirect to the game", code, loc)
	}
	if code, _, _ := host.do("POST", "/game/nope/start", nil); code != http.StatusNotFound {
		t.Errorf("starting an unknown game = %d, want 404", code)
	}
}

// Link previews and bots load the page but never open the event stream.
func TestSeats_LoadingThePageAloneHoldsASeatOnlyForAWhile(t *testing.T) {
	ctx := context.Background()
	g := newWaitingGame(t, 1)
	visit := func() string {
		u, err := g.uc.InitUser(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := g.uc.JoinGame(ctx, g.id, u.ID); err != nil {
			t.Fatal(err)
		}
		return u.ID
	}
	bot, friend := visit(), visit()
	g.pass(grace - time.Second)
	if !g.active(bot) {
		t.Fatal("seat released before the grace period was over")
	}
	g.open(friend) // slow, but in time
	g.advance(time.Second)
	g.waitReleased(bot)
	g.pass(2 * grace)
	if !g.active(friend) || !g.active(g.players[0]) {
		t.Error("a connected player lost the seat")
	}

	if err := g.uc.JoinGame(ctx, g.id, bot); err != nil { // the same for a restored seat
		t.Fatal(err)
	}
	g.advance(grace)
	g.waitReleased(bot)
}

func TestSeats_CreatorWhoNeverConnectsIsReleased(t *testing.T) {
	ctx := context.Background()
	g := newSeatGame(t, 2)
	p := g.players[0]
	game, err := g.uc.InitGame(ctx, p, "l", 1, usecase.PaceNormal)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.db.Exec("UPDATE games SET finished_at = 1 WHERE id = ?", g.id); err != nil {
		t.Fatal(err)
	}
	rematch, err := g.uc.PlayAgain(ctx, g.id, p)
	if err != nil {
		t.Fatal(err)
	}
	g.advance(grace)
	for what, id := range map[string]string{"new game": game.ID, "rematch": rematch} {
		g.eventually(what+": the seat is released", func() bool { return g.uc.CheckPlayer(ctx, id, p) != nil })
	}
}

func TestPickTimeout_PicksForAConnectedTeller(t *testing.T) {
	g := newSeatGame(t, 2)
	options := []string{}
	for _, w := range g.state(g.players[0]).WordOptions {
		options = append(options, w.ID)
	}
	g.seen()
	g.advance(usecase.DefaultTimings.Pick)
	g.waitFor("wordpicked")

	var picked string
	if err := g.db.QueryRow("SELECT word_id FROM game_turns").Scan(&picked); err != nil || !slices.Contains(options, picked) {
		t.Errorf("picked %q, %v; want one of %v", picked, err, options)
	}
	if events := g.seen(); len(events) != 0 || g.turns() != 1 {
		t.Errorf("%d turns, more events: %v", g.turns(), events)
	}
	// The tap that came too late: the teller just goes on with the picked word.
	err := g.uc.PickWord(context.Background(), g.id, g.players[0], options[0])
	if !errors.Is(err, usecase.ErrAlreadyPicked) {
		t.Errorf("late tap = %v, want ErrAlreadyPicked", err)
	}
	g.guess(g.players[1]) // and the turn can be won
}

func TestPickTimeout_SkipsADisconnectedTeller(t *testing.T) {
	g := newSeatGame(t, 3)
	teller, other := g.players[0], g.players[1]
	g.close(teller)
	g.advance(usecase.DefaultTimings.Pick + time.Second)
	g.eventually("the turn is skipped", func() bool { return g.state(other).TurnEnded })
	g.pass(usecase.DefaultTimings.Gap)
	g.eventually("the next one tells", func() bool { return g.turns() == 2 && g.state(other).IsTeller })
}

func TestPickTimeout_RacingTapKeepsOneTurn(t *testing.T) {
	for range 15 {
		g := newSeatGame(t, 2)
		option := g.option()
		g.seen()
		tapped := make(chan error, 1)
		go func() { tapped <- g.uc.PickWord(context.Background(), g.id, g.players[0], option) }()
		g.clock.Advance(usecase.DefaultTimings.Pick + time.Millisecond)
		err := <-tapped
		if err != nil && !errors.Is(err, usecase.ErrPickTooLate) && !errors.Is(err, usecase.ErrAlreadyPicked) {
			t.Fatal(err)
		}
		g.waitFor("wordpicked")
		time.Sleep(5 * time.Millisecond)
		events := g.seen()
		var word string
		if qerr := g.db.QueryRow("SELECT word_id FROM game_turns").Scan(&word); qerr != nil {
			t.Fatal(qerr)
		}
		if g.turns() != 1 || len(events) != 0 || (err == nil && word != option) {
			t.Fatalf("turns %d, extra events %v, tap %v, word %s (tapped %s)", g.turns(), events, err, word, option)
		}
		g.guess(g.players[1])
	}
}
