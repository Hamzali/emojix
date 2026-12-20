package emojix

import (
	"emojix/usecase"
	"net/url"
	"strings"
	"testing"
	"time"
)

// reactions returns what arrived until a chat line, which everyone gets, with text.
func (s *rtStream) reactions(until string) (got []string) {
	s.t.Helper()
	for {
		select {
		case e, ok := <-s.events:
			if !ok {
				s.t.Fatal("stream ended")
			}
			if e.typ == "reaction" {
				got = append(got, e.data)
			}
			if e.typ == "msg" && strings.Contains(e.data, until) {
				return got
			}
		case <-time.After(5 * time.Second):
			s.t.Fatalf("no line %q", until)
		}
	}
}

func TestReactions_OnlyForThoseWhoKnowTheWord(t *testing.T) {
	w := newRtWorld(t, usecase.Timings{Turn: time.Minute, Pick: time.Minute, Gap: time.Minute, Rejoin: time.Minute})
	if _, err := w.db.Exec(`UPDATE words SET word = 'Skyfall'`); err != nil {
		t.Fatal(err)
	}
	teller, solver, guesser := w.player(), w.player(), w.player()
	solver.join(teller.newGame())
	guesser.join(teller.game)
	teller.pick(options(teller.page())[0])
	turn := turnOnPage(t, teller.page())
	react := func(p *rtPlayer, emoji string) int {
		code, _, _ := p.do("POST", p.game+"/react", url.Values{"emoji": {emoji}, "turn-id": {turn}})
		return code
	}

	if got := react(guesser, "😂"); got != 409 {
		t.Errorf("reaction of someone still guessing: %d", got)
	}
	if got := react(teller, "😂"); got != 403 {
		t.Errorf("reaction of the teller while telling: %d", got)
	}
	solver.do("POST", solver.game+"/guess", url.Values{"content": {"Skyfall"}})
	if page := solver.page(); !strings.Contains(page, `value="🤯"`) {
		t.Error("no reactions on the page of the solver")
	}
	for who, p := range map[string]*rtPlayer{"teller": teller, "guesser": guesser} {
		if strings.Contains(p.page(), `value="🤯"`) {
			t.Errorf("the %s is offered reactions during the turn", who)
		}
	}
	tellerSees, solverSees, guesserSees := teller.connect(teller.page()), solver.connect(solver.page()), guesser.connect(guesser.page())
	if got := react(solver, "🤯"); got != 204 {
		t.Errorf("reaction of the solver: %d", got)
	}
	if got := react(solver, "🤔"); got != 422 {
		t.Errorf("an emoji that is not offered: %d", got)
	}
	solver.do("POST", solver.game+"/message", url.Values{"content": {"mark one"}})
	if got := tellerSees.reactions("mark one"); len(got) != 1 || !strings.Contains(got[0], "🤯") || strings.Contains(got[0], solver.id) {
		t.Errorf("the teller got %q", got)
	}
	if got := guesserSees.reactions("mark one"); len(got) != 0 {
		t.Errorf("someone still guessing got %q", got)
	}

	guesser.do("POST", guesser.game+"/guess", url.Values{"content": {"Skyfall"}}) // ends the turn
	for name, p := range map[string]*rtPlayer{"teller": teller, "solver": solver, "guesser": guesser} {
		if !strings.Contains(p.page(), `value="❤️"`) {
			t.Errorf("no reactions in the recap of the %s", name)
		}
	}
	react(guesser, "❤️")
	react(teller, "👏")
	for name, s := range map[string]*rtStream{"teller": tellerSees, "solver": solverSees, "guesser": guesserSees} {
		a, b := s.next("reaction"), s.next("reaction")
		if name == "solver" {
			a, b = b, s.next("reaction") // the first was its own, from before
		}
		if !strings.Contains(a.data, "❤️") || !strings.Contains(b.data, "👏") {
			t.Errorf("the %s got %q and %q", name, a.data, b.data)
		}
	}
	var fans int
	if err := w.db.QueryRow(`SELECT COUNT(*) FROM reactions`).Scan(&fans); err != nil || fans != 2 {
		t.Errorf("%d stored, %v, want one each of the solver and the guesser", fans, err)
	}
}

func TestReactions_HaveALimit(t *testing.T) {
	w := newRtWorld(t, usecase.Timings{Turn: time.Minute, Pick: time.Minute, Gap: time.Minute, Rejoin: time.Minute})
	if _, err := w.db.Exec(`UPDATE words SET word = 'Skyfall'`); err != nil {
		t.Fatal(err)
	}
	teller, solver := w.player(), w.player()
	solver.join(teller.newGame())
	teller.pick(options(teller.page())[0])
	turn := turnOnPage(t, teller.page())
	solver.do("POST", solver.game+"/guess", url.Values{"content": {"Skyfall"}})
	sent := 0
	for range 30 {
		if code, _, _ := solver.do("POST", solver.game+"/react", url.Values{"emoji": {"👏"}, "turn-id": {turn}}); code == 204 {
			sent++
		}
	}
	if sent < 3 || sent > 8 {
		t.Errorf("%d of 30 quick reactions went through, want a handful", sent)
	}
	// It does not use up what the player may say.
	if code, _, _ := solver.do("POST", solver.game+"/message", url.Values{"content": {"hi"}}); code != 200 {
		t.Errorf("message after many reactions: %d", code)
	}
}

func turnOnPage(t *testing.T, page string) string {
	t.Helper()
	_, rest, ok := strings.Cut(page, `data-turn="`)
	turn, _, _ := strings.Cut(rest, `"`)
	if !ok || turn == "" {
		t.Fatal("no turn on the page")
	}
	return turn
}
