package usecase_test

import (
	"errors"
	"fmt"
	"testing"

	"emojix/usecase"
)

func TestReactions_DecideTheMostLovedStory(t *testing.T) {
	g := newEndingGame(t, 9, 1, "ann", "bob", "cat")
	react := func(player, turn, emoji string) {
		t.Helper()
		if err := g.uc.React(ctx, g.id, player, turn, emoji); err != nil {
			t.Errorf("%s: %v", player, err)
		}
	}

	first := g.pick("ann")
	g.hint("ann", "🍕")
	g.guess("bob", first)
	firstTurn := g.state("ann").TurnID
	react("bob", firstTurn, "😂") // during the turn
	react("bob", firstTurn, "👏")
	g.guess("cat", first)
	react("ann", firstTurn, "🥳") // her own story
	g.endTurn()

	second := g.pick("bob")
	g.hint("bob", "🐝", "🚀")
	secondTurn := g.state("bob").TurnID
	react("cat", firstTurn, "😂") // a late tap, for neither
	if err := g.uc.React(ctx, g.id, "cat", secondTurn, "😂"); !errors.Is(err, usecase.ErrGuessFirst) {
		t.Errorf("while guessing: err = %v", err)
	}
	g.guess("ann", second)
	g.guess("cat", second)
	react("ann", secondTurn, "❤️")
	react("cat", secondTurn, "❤️")
	g.endTurn()

	if err := g.uc.SkipTurn(ctx, g.id, "cat", g.state("cat").TurnID); err != nil {
		t.Fatal(err)
	}
	react("ann", g.state("ann").TurnID, "😂") // nothing was told
	g.endTurn()
	react("cat", firstTurn, "😂")

	s := g.state("ann")
	if !s.Finished || len(s.Awards) == 0 {
		t.Fatalf("finished = %v, awards = %+v", s.Finished, s.Awards)
	}
	a := s.Awards[0]
	if got, want := fmt.Sprint(a.Title, ": ", a.Winners[0].Nickname, ", ", a.Detail), "Most loved story: bob, “"+second+"” 🐝🚀"; got != want {
		t.Errorf("award %q, want %q", got, want)
	}
	if n := g.count("SELECT COUNT(*) FROM reactions"); n != 3 {
		t.Errorf("%d reactions stored, want 3", n)
	}
	if err := g.uc.React(ctx, g.id, "stranger", secondTurn, "😂"); !errors.Is(err, usecase.ErrUserNotInGame) {
		t.Errorf("stranger: err = %v", err)
	}
}

func TestGuess_OnlyTheFirstGetsTheExtra(t *testing.T) {
	g := newEndingGame(t, 9, 1, "ann", "bob", "cat")
	word := g.pick("ann")
	g.guess("bob", word)
	g.guess("cat", word)
	points := map[string]int{}
	for _, entry := range g.state("ann").Leaderboard {
		points[entry.Nickname] = entry.Score
	}
	if points["bob"] != 18 || points["cat"] != 15 || points["ann"] != 10 {
		t.Errorf("points = %v", points)
	}
}
