package emojix

import (
	"context"
	"emojix/usecase"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func newPacedGame(t *testing.T, pace string) *seatGame {
	t.Helper()
	g := newWaitingGame(t, 2)
	mustExec(t, g.db, "UPDATE games SET pace = ?", pace)
	g.start(g.players[0])
	return g
}

func TestPace_SetsEveryDurationOfTheTurn(t *testing.T) {
	for pace, want := range map[string]struct{ turn, pick time.Duration }{
		usecase.PaceRelaxed: {120 * time.Second, 30 * time.Second},
		usecase.PaceNormal:  {80 * time.Second, 20 * time.Second},
		usecase.PaceFast:    {48 * time.Second, 12 * time.Second},
	} {
		t.Run(pace, func(t *testing.T) {
			g := newPacedGame(t, pace)
			teller, guesser := g.players[0], g.players[1]
			if s := g.state(teller); s.TurnDuration != want.pick {
				t.Errorf("time to pick = %v, want %v", s.TurnDuration, want.pick)
			}
			g.pass(want.pick - time.Second)
			if s := g.state(teller); !s.AwaitingPick || s.TurnEnded {
				t.Fatalf("no longer waiting for the pick: %+v", s)
			}
			g.seen()
			g.advance(2 * time.Second)
			g.waitFor("wordpicked")

			const restartInFakeTime = "UPDATE game_turns SET started_at = ?"
			mustExec(t, g.db, restartInFakeTime, g.clock.Now().UnixMicro())
			s := g.state(teller)
			if s.TurnDuration != want.turn || s.IdleAt.Sub(s.TurnStartedAt) != want.turn*3/8 {
				t.Errorf("turn = %v, idle end after %v, want %v and 3/8 of it", s.TurnDuration, s.IdleAt.Sub(s.TurnStartedAt), want.turn)
			}
			if err := g.uc.AddHint(context.Background(), g.id, teller, "🍕"); err != nil {
				t.Fatal(err)
			}
			g.pass(want.turn*4/10 - time.Second)
			if w := g.state(guesser).Word; strings.Trim(w, "*") != "" {
				t.Errorf("letters before 40 %%: %q", w)
			}
			g.pass(2 * time.Second)
			if w := g.state(guesser).Word; strings.Trim(w, "*") == "" {
				t.Errorf("no letters after 40 %%: %q", w)
			}
			g.pass(want.turn*6/10 - 2*time.Second)
			if g.state(guesser).TurnEnded {
				t.Fatal("ended too early")
			}
			g.seen()
			g.advance(2 * time.Second)
			g.waitFor("turnended")
			if !g.state(guesser).TurnEnded {
				t.Error("the turn goes on after its time")
			}
		})
	}
}

func TestPace_SpeedPointsAreRelative(t *testing.T) {
	for _, pace := range usecase.Paces {
		g := newPacedGame(t, pace.ID)
		g.pick()
		turn := g.state(g.players[0]).TurnDuration
		g.pass(turn / 2)
		g.guess(g.players[1])
		for _, e := range g.state(g.players[1]).Leaderboard {
			const base, half, first = 5, 6, 3
			if e.Me && e.Score != base+half+first {
				t.Errorf("%s: %d points at half time", pace.ID, e.Score)
			}
		}
		if solvers := g.state(g.players[0]).Recap.Solvers; len(solvers) != 1 || solvers[0].Points != 11 || solvers[0].Extra != 3 {
			t.Errorf("%s: recap = %+v", pace.ID, solvers)
		}
	}
}

func TestPace_ReactionsWaitForTheEndOfTheTurn(t *testing.T) {
	for pace, tc := range map[string]struct {
		after time.Duration
		want  error
	}{
		usecase.PaceRelaxed: {100 * time.Second, usecase.ErrGuessFirst},
		usecase.PaceFast:    {50 * time.Second, nil},
	} {
		g := newPacedGame(t, pace)
		g.pick()
		turn := g.state(g.players[0]).TurnID
		g.pass(tc.after)
		if err := g.uc.React(context.Background(), g.id, g.players[1], turn, "👏"); !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", pace, err, tc.want)
		}
	}
}

func TestPace_ChosenInTheLobbyAndShownInTheWaitingRoom(t *testing.T) {
	w := newRtWorld(t, calmTimings)
	for pace, label := range map[string]string{"relaxed": "Relaxed pace", "fast": "Fast pace", "": "Normal pace"} {
		p := w.player()
		code, game, _ := p.do("POST", "/game/new", url.Values{"list-id": {"l1"}, "pace": {pace}})
		if code != http.StatusSeeOther {
			t.Fatalf("%q: status %d", pace, code)
		}
		p.game = game
		if !strings.Contains(p.page(), label) {
			t.Errorf("%q: the waiting room does not say %q", pace, label)
		}
	}
	if code, _, _ := w.player().do("POST", "/game/new", url.Values{"list-id": {"l1"}, "pace": {"warp"}}); code != http.StatusBadRequest {
		t.Errorf("unknown pace = %d, want 400", code)
	}
}

func TestPace_KeptWhileFixingOwnWords(t *testing.T) {
	form := url.Values{"list-id": {"own"}, "own-words": {"one"}, "pace": {"fast"}}
	_, _, page := newRtWorld(t, calmTimings).player().do("POST", "/game/new", form)
	if !strings.Contains(page, `<option value="fast" data-chosen-as="Fast pace" selected>`) {
		t.Error("the chosen pace is lost")
	}
}

func TestPace_IsKeptForTheRematch(t *testing.T) {
	ctx := context.Background()
	for _, own := range []bool{false, true} {
		g := newWaitingGame(t, 1)
		host := g.players[0]
		init := func() (string, error) {
			if own {
				game, err := g.uc.InitGameWithWords(ctx, host, "a1,b2,c3,d4,e5,f6,g7,h8,i9,j10", 1, usecase.PaceRelaxed)
				return game.ID, err
			}
			game, err := g.uc.InitGame(ctx, host, "l1", 1, usecase.PaceRelaxed)
			return game.ID, err
		}
		id, err := init()
		if err != nil {
			t.Fatal(err)
		}
		mustExec(t, g.db, "UPDATE games SET started_at = 1, finished_at = 1 WHERE id = ?", id)
		next, err := g.uc.PlayAgain(ctx, id, host)
		if err != nil {
			t.Fatal(err)
		}
		var pace string
		if err := g.db.QueryRow("SELECT pace FROM games WHERE id = ?", next).Scan(&pace); err != nil || pace != usecase.PaceRelaxed {
			t.Errorf("own words %v: rematch pace = %q, %v", own, pace, err)
		}
		if _, err := g.uc.InitGame(ctx, host, "l1", 1, "warp"); !errors.Is(err, usecase.ErrInvalidPace) {
			t.Errorf("unknown pace = %v", err)
		}
	}
}

func TestPace_OptionsSayHowLongATurnIs(t *testing.T) {
	w := newRtWorld(t, usecase.Timings{Turn: 30 * time.Second, Pick: time.Second, Gap: time.Second, Rejoin: time.Minute})
	_, _, page := w.player().do("GET", "/", nil)
	for _, want := range []string{">Relaxed · 45 s</option>", ">Normal · 30 s</option>", ">Fast · 18 s</option>"} {
		if !strings.Contains(page, want) {
			t.Errorf("the lobby lacks %q", want)
		}
	}
}
