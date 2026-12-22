package emojix

import (
	"net/url"
	"strings"
	"testing"
)

func (s *rtStream) reactionsBefore(chatLine string) (got []string) {
	s.t.Helper()
	for {
		e := s.any()
		if e.typ == "reaction" {
			got = append(got, e.data)
		}
		if e.typ == "msg" && strings.Contains(e.data, chatLine) {
			return got
		}
	}
}

func TestReactions_OnlyForThoseWhoKnowTheWord(t *testing.T) {
	w := newRtWorld(t, calmTimings)
	w.onlyWord("Skyfall")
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
	solver.guess("Skyfall")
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
	solver.say("mark one")
	if got := tellerSees.reactionsBefore("mark one"); len(got) != 1 || !strings.Contains(got[0], "🤯") || !strings.Contains(got[0], `mascots.svg#`) || strings.Contains(got[0], solver.id) {
		t.Errorf("the teller got %q", got)
	}
	if got := guesserSees.reactionsBefore("mark one"); len(got) != 0 {
		t.Errorf("someone still guessing got %q", got)
	}

	guesser.guess("Skyfall")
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
			ownFromBefore := a
			a, b = b, s.next("reaction")
			if !strings.Contains(ownFromBefore.data, "🤯") {
				t.Errorf("the solver does not see their own: %q", ownFromBefore.data)
			}
		}
		if !strings.Contains(a.data, "❤️") || !strings.Contains(b.data, "👏") {
			t.Errorf("the %s got %q and %q", name, a.data, b.data)
		}
	}
	if fans := queryInt(t, w.db, `SELECT COUNT(*) FROM reactions`); fans != 2 {
		t.Errorf("%d stored, want one each of the solver and the guesser", fans)
	}
}

func TestReactions_HaveALimit(t *testing.T) {
	w := newRtWorld(t, calmTimings)
	w.onlyWord("Skyfall")
	teller, solver := w.player(), w.player()
	solver.join(teller.newGame())
	teller.pick(options(teller.page())[0])
	turn := turnOnPage(t, teller.page())
	solver.guess("Skyfall")
	sent := 0
	for range 30 {
		if code, _, _ := solver.do("POST", solver.game+"/react", url.Values{"emoji": {"👏"}, "turn-id": {turn}}); code == 204 {
			sent++
		}
	}
	if sent < 3 || sent > 8 {
		t.Errorf("%d of 30 quick reactions went through, want a handful", sent)
	}
	if resp, _ := solver.say("hi"); resp.StatusCode != 200 {
		t.Errorf("message after many reactions: %d, want its own limit", resp.StatusCode)
	}
}
