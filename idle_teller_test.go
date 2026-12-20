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

const idleAfter = 30 * time.Second // three eighths of usecase.DefaultTimings.Turn

// pickOnly picks a word without sending an emoji.
func (g *seatGame) pickOnly() {
	g.t.Helper()
	if err := g.uc.PickWord(context.Background(), g.id, g.players[0], g.option()); err != nil {
		g.t.Fatal(err)
	}
}

func (g *seatGame) skip(player, turnID string) error {
	return g.uc.SkipTurn(context.Background(), g.id, player, turnID)
}

func TestIdleTeller_EndsTheTurnEarly(t *testing.T) {
	g := newSeatGame(t, 3)
	teller, guesser := g.players[0], g.players[1]
	g.pickOnly()
	word := g.state(teller).Word
	if s := g.state(teller); s.IdleAt.Sub(s.TurnStartedAt) != idleAfter || !s.IdleWarnAt.Before(s.IdleAt) {
		t.Errorf("teller is told %v and %v, started %v", s.IdleWarnAt, s.IdleAt, s.TurnStartedAt)
	}
	if !g.state(guesser).IdleAt.IsZero() {
		t.Error("a guesser is told the teller's deadline")
	}
	g.seen()
	g.pass(idleAfter - time.Second)
	if g.state(guesser).TurnEnded {
		t.Fatal("ended too early")
	}
	g.advance(time.Second)
	g.waitFor("turnended")
	if s := g.state(guesser); !s.TurnEnded || s.EndReason != usecase.EndedIdle || s.Word != word {
		t.Errorf("after the idle turn: %+v", s)
	}
	if _, err := g.uc.Guess(context.Background(), g.id, guesser, word); !errors.Is(err, usecase.ErrTurnOver) {
		t.Errorf("guessing the shown word = %v, want ErrTurnOver", err)
	}
	g.pass(usecase.DefaultTimings.Gap)
	g.eventually("the next one tells", func() bool { return g.turns() == 2 && g.state(guesser).IsTeller })
}

func TestIdleTeller_OneEmojiIsEnough(t *testing.T) {
	g := newSeatGame(t, 2)
	ctx, teller := context.Background(), g.players[0]
	g.pickOnly()
	if err := g.uc.AddHint(ctx, g.id, teller, "🍕"); err != nil {
		t.Fatal(err)
	}
	if err := g.uc.ClearHint(ctx, g.id, teller); err != nil {
		t.Fatal(err)
	}
	g.pass(idleAfter + time.Second)
	if s := g.state(teller); s.TurnEnded || !s.IdleAt.IsZero() {
		t.Errorf("a teller who cleared the board is not idle: %+v", s)
	}
	g.seen()
	g.advance(usecase.DefaultTimings.Turn)
	g.waitFor("turnended")
	if s := g.state(teller); s.EndReason != "" {
		t.Errorf("a turn that ran out has reason %q", s.EndReason)
	}
}

// Someone may know the word without any emoji. Their points must stay fair.
func TestIdleTeller_TurnGoesOnOnceSomebodySolvedIt(t *testing.T) {
	g := newSeatGame(t, 3)
	teller, other := g.players[0], g.players[2]
	g.pickOnly()
	g.guess(g.players[1])
	if s := g.state(teller); !s.IdleAt.IsZero() {
		t.Error("the teller is still warned and offered to skip")
	}
	if err := g.skip(teller, g.state(teller).TurnID); !errors.Is(err, usecase.ErrTooLateToSkip) {
		t.Errorf("skip after a right guess = %v, want ErrTooLateToSkip", err)
	}
	g.pass(idleAfter + time.Second)
	if g.state(other).TurnEnded {
		t.Fatal("the turn was cut short for who is still guessing")
	}
	g.seen()
	g.advance(usecase.DefaultTimings.Turn)
	g.waitFor("turnended")
	if s := g.state(other); s.EndReason != "" {
		t.Errorf("a turn that ran out has reason %q", s.EndReason)
	}
}

func TestSkipTurn_OnlyWithAnEmptyBoard(t *testing.T) {
	g := newSeatGame(t, 2)
	ctx, teller := context.Background(), g.players[0]
	g.pick() // sends an emoji
	turn := g.state(teller).TurnID
	if err := g.skip(teller, turn); !errors.Is(err, usecase.ErrTooLateToSkip) {
		t.Errorf("skip with an emoji on the board = %v, want ErrTooLateToSkip", err)
	}
	if err := g.uc.ClearHint(ctx, g.id, teller); err != nil {
		t.Fatal(err)
	}
	if err := g.skip(teller, turn); err != nil {
		t.Errorf("skip after clearing the board = %v", err)
	}
	if s := g.state(g.players[1]); !s.TurnEnded || s.EndReason != usecase.EndedSkipped {
		t.Errorf("after the skip: %+v", s)
	}
}

func TestSkipTurn(t *testing.T) {
	for name, picked := range map[string]bool{"while picking": false, "before the first emoji": true} {
		t.Run(name, func(t *testing.T) {
			g := newSeatGame(t, 2)
			teller, other := g.players[0], g.players[1]
			if picked {
				g.pickOnly()
			}
			turn := g.state(teller).TurnID
			if err := g.skip(other, turn); !errors.Is(err, usecase.ErrNotTeller) {
				t.Errorf("skip by a guesser = %v, want ErrNotTeller", err)
			}
			g.seen()
			for range 2 { // a double tap
				if err := g.skip(teller, turn); err != nil {
					t.Fatal(err)
				}
			}
			g.waitFor("turnended")
			s := g.state(other)
			if !s.TurnEnded || s.EndReason != usecase.EndedSkipped || (s.Word != "") != picked {
				t.Errorf("after the skip: %+v", s)
			}
			for _, e := range s.Leaderboard {
				if e.Score != 0 {
					t.Errorf("a skip changed the score of %s to %d", e.Nickname, e.Score)
				}
			}
			// No longer held back by the options they saw.
			if err := g.uc.UpdateProfile(context.Background(), teller, "Grandma", "🦊"); err != nil {
				t.Errorf("rename between turns: %v", err)
			}
			g.pass(usecase.DefaultTimings.Gap)
			g.eventually("the next one tells", func() bool { return g.turns() == 2 && g.state(other).IsTeller })
			// It was their turn of this round, and a late tap skips no other turn.
			if err := g.skip(other, turn); err != nil {
				t.Errorf("late tap = %v", err)
			}
			if s := g.state(other); s.TurnEnded || s.Round != 1 {
				t.Errorf("after a late tap: %+v", s)
			}
			if events := g.seen(); count(events, "turnended") != 0 {
				t.Errorf("more than one end: %v", events)
			}
		})
	}
}

func TestSkipTurn_RacingTheAutomaticPick(t *testing.T) {
	for range 15 {
		g := newSeatGame(t, 2)
		turn := g.state(g.players[0]).TurnID
		g.seen()
		done := make(chan error, 1)
		go func() { done <- g.skip(g.players[0], turn) }()
		g.clock.Advance(usecase.DefaultTimings.Pick)
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		g.waitFor("turnended")
		time.Sleep(5 * time.Millisecond)
		if s := g.state(g.players[1]); s.EndReason != usecase.EndedSkipped || count(g.seen(), "turnended") != 0 || g.turns() != 1 {
			t.Fatalf("skip was lost or doubled: %+v", s)
		}
	}
}

func TestAutomaticPick_IsToldToTheTellerOnly(t *testing.T) {
	const note = "We picked this word for you"
	w := newRtWorld(t, usecase.Timings{Turn: time.Minute, Pick: 300 * time.Millisecond, Gap: time.Minute, Rejoin: time.Minute})
	host, friend := w.player(), w.player()
	friend.join(host.newGame())
	live := host.connect(host.page())
	live.next("wordpicked")
	if !strings.Contains(host.page(), note) {
		t.Error("the teller is not told")
	}
	if strings.Contains(friend.page(), note) {
		t.Error("a guesser is told")
	}
}

func TestSkipPages(t *testing.T) {
	w := newRtWorld(t, calmTimings)
	host, friend := w.player(), w.player()
	friend.join(host.newGame())
	const button = "Skip my turn"
	if !strings.Contains(host.page(), button) || strings.Contains(friend.page(), button) {
		t.Error("while picking: only the teller gets to skip")
	}
	host.pick(options(host.page())[0])
	page := host.page()
	if !strings.Contains(page, button) || strings.Contains(page, "We picked this word") || strings.Contains(friend.page(), button) {
		t.Error("before the first emoji: only the teller gets to skip, and the pick was theirs")
	}
	_, form, _ := strings.Cut(page, `class="skip-form"`)
	_, id, _ := strings.Cut(form, `name="turn-id" value="`)
	id, _, _ = strings.Cut(id, `"`)
	if code, _, _ := friend.do("POST", host.game+"/skip", url.Values{"turn-id": {id}}); code != http.StatusForbidden {
		t.Errorf("guesser's skip = %d, want 403", code)
	}
	if code, loc, _ := host.do("POST", host.game+"/skip", url.Values{"turn-id": {id}}); code != http.StatusSeeOther || loc != host.game {
		t.Errorf("skip = %d %q", code, loc)
	}
	text := func(p *rtPlayer) string { return strings.Join(strings.Fields(p.page()), " ") }
	if !strings.Contains(text(host), "You skipped this turn") || !strings.Contains(text(friend), "skipped this turn") {
		t.Error("the pages do not say why the turn ended")
	}
}

func TestSkipButton_ShowsWhileTheBoardIsEmpty(t *testing.T) {
	w := newRtWorld(t, calmTimings)
	host, friend := w.player(), w.player()
	friend.join(host.newGame())
	host.pick(options(host.page())[0])
	_, _, board := host.do("POST", host.game+"/hint", url.Values{"emoji": {"🍕"}})
	_, _, cleared := host.do("POST", host.game+"/hint/clear", nil)
	if strings.Contains(board, "Skip my turn") || !strings.Contains(cleared, "Skip my turn") || strings.Contains(cleared, "idle-warning") {
		t.Errorf("boards: %s %s", board, cleared)
	}
}
