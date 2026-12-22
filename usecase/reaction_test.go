package usecase_test

import (
	"context"
	"emojix/repository"
	"emojix/service"
	"emojix/service/servicetest"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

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
	react("bob", firstTurn, "😂")
	react("bob", firstTurn, "👏")
	g.guess("cat", first)
	react("ann", firstTurn, "🥳")
	g.endTurn()

	second := g.pick("bob")
	g.hint("bob", "🐝", "🚀")
	secondTurn := g.state("bob").TurnID
	react("cat", firstTurn, "😂")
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
	react("ann", g.state("ann").TurnID, "😂")
	g.endTurn()
	react("cat", firstTurn, "😂")

	s := g.state("ann")
	if !s.Finished || len(s.Awards) == 0 {
		t.Fatalf("finished = %v, awards = %+v", s.Finished, s.Awards)
	}
	a := s.Awards[0]
	if got, want := fmt.Sprint(a.Title, ": ", a.Winners[0].Nickname, ", ", a.Detail+" "+strings.Join(a.Hints, "")), "Most loved story: bob, “"+second+"” 🐝🚀"; got != want {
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

var errSawReaction = errors.New("saw the reaction")

func TestReactions_DuringTheTurnReachOnlyThoseWhoKnowTheWord(t *testing.T) {
	tb := newTable(t, "Heat")
	tb.pick(t)
	notifier := service.NewGameNotifier()
	uc := usecase.NewEmojixUsecase(repository.NewUserRepository(tb.db), tb.games, repository.NewWordRepository(tb.db),
		repository.NewUnitOfWorkFactory(tb.db), notifier, &servicetest.MockGameLoop{RunningMock: func(string) bool { return true }}, tb.clock)
	watch, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()

	guessing, cemSynced := make(chan []string, 1), make(chan struct{})
	go func() {
		var seen []string
		uc.GameUpdates(watch, tb.gameID, "cem", func(n service.GameNotification) error {
			typ := n.EventName()
			if typ == string(usecase.Sync) {
				close(cemSynced)
				return nil
			}
			if seen = append(seen, typ); typ == "join" {
				return errors.New("done")
			}
			return nil
		})
		guessing <- seen
	}()
	<-cemSynced

	got := ""
	err := uc.GameUpdates(watch, tb.gameID, "ann", func(n service.GameNotification) error {
		typ := n.EventName()
		if typ == string(usecase.Sync) {
			if _, err := uc.Guess(ctx, tb.gameID, "bob", "heat"); err != nil {
				return err
			}
			turn, err := tb.games.GetLatestTurn(ctx, tb.gameID)
			if err != nil {
				return err
			}
			return uc.React(ctx, tb.gameID, "bob", turn.ID, "😂")
		}
		if typ == "reaction" {
			got = typ
			notifier.PubAll(tb.gameID, usecase.Joined)
			return errSawReaction
		}
		return nil
	})
	if !errors.Is(err, errSawReaction) || got == "" {
		t.Errorf("the teller saw no reaction: err = %v", err)
	}
	if seen := <-guessing; slices.Contains(seen, "reaction") || !slices.Contains(seen, "join") {
		t.Errorf("cem, still guessing, saw %v", seen)
	}
}
