package usecase_test

import (
	"emojix/model"
	"fmt"
	"testing"
)

// hint puts emojis on the teller's board.
func (g *endingGame) hint(teller string, emojis ...string) {
	g.t.Helper()
	for _, e := range emojis {
		if err := g.uc.AddHint(ctx, g.id, teller, e); err != nil {
			g.t.Fatal(err)
		}
	}
}

// took makes it look as if player needed that long for the running turn.
func (g *endingGame) took(player string, seconds float64) {
	g.t.Helper()
	g.exec(`UPDATE game_scores SET created_at = (SELECT started_at FROM game_turns WHERE id = turn_id) + ?
		WHERE player_id = ? AND turn_id = (SELECT id FROM game_turns ORDER BY created_at DESC LIMIT 1)`, int64(seconds*1e6), player)
}

func describe(r model.TurnRecap) string {
	s := fmt.Sprintf("%s %v by %s +%d:", r.Word, r.Hints, r.Teller.Nickname, r.TellerPoints)
	for _, p := range r.Solvers {
		s += fmt.Sprintf(" %s %.0fs +%d", p.Nickname, p.Took.Seconds(), p.Points)
		if p.Extra > 0 {
			s += fmt.Sprintf(" +%d first", p.Extra)
		}
		if p.Me {
			s += " (me)"
		}
	}
	return s
}

func TestRecap_AfterATurn(t *testing.T) {
	g := newEndingGame(t, 9, 1, "ann", "bob", "cat")
	word := g.pick("ann")
	g.hint("ann", "🍕", "🚀")
	g.guess("bob", word)
	g.took("bob", 1.2)
	for _, player := range []string{"ann", "bob", "cat"} {
		if s := g.state(player); s.Recap.Word != "" || s.Recap.Teller.ID != "" || s.NextTeller.ID != "" {
			t.Errorf("%s gets a recap of the running turn: %+v", player, s.Recap)
		}
	}
	g.guess("cat", word)
	g.took("cat", 41.2)

	s := g.state("bob")
	// Fastest first.
	if got, want := describe(s.Recap), word+" [🍕 🚀] by ann +10: bob 1s +15 +3 first (me) cat 41s +15"; !s.TurnEnded || got != want {
		t.Errorf("recap = %q, want %q", got, want)
	}
	if s.NextTeller.ID != "bob" {
		t.Errorf("next teller = %+v, want bob", s.NextTeller)
	}
	g.drop("cat")
	if got := len(g.state("bob").Recap.Solvers); got != 2 {
		t.Errorf("%d solvers after one of them left, want 2", got)
	}
}

func TestRecap_NobodyGotItAndNoWord(t *testing.T) {
	g := newEndingGame(t, 9, 1, "ann", "bob")
	word := g.pick("ann")
	g.exec("UPDATE game_turns SET started_at = started_at - 61000000")
	if got := describe(g.state("bob").Recap); got != word+" [] by ann +0:" {
		t.Errorf("recap = %q", got)
	}
	g.endTurn()

	g.exec("UPDATE game_turns SET created_at = created_at - 61000000") // bob does not pick
	s := g.state("ann")
	if !s.TurnEnded || s.Recap.Word != "" || !s.LastTurn || s.NextTeller.ID != "" {
		t.Errorf("after the last turn, skipped: %+v", s)
	}
	g.endTurn()
	if s := g.state("ann"); !s.Finished || len(s.Gallery) != 1 {
		t.Errorf("gallery = %+v, want only the turn with a word", s.Gallery)
	}
}

func TestFinalState_GalleryAndAwards(t *testing.T) {
	g := newEndingGame(t, 9, 1, "ann", "bob", "cat")
	first := g.pick("ann")
	g.hint("ann", "🍕", "🚀")
	g.guess("bob", first)
	g.took("bob", 5)
	g.guess("cat", first)
	g.took("cat", 9)
	g.endTurn()
	second := g.pick("bob")
	g.hint("bob", "🐝")
	g.guess("ann", second)
	g.took("ann", 7)
	g.endTurn()
	third := g.pick("cat")
	g.endTurn()

	for _, viewer := range []string{"ann", "stranger"} {
		s := g.state(viewer)
		got := ""
		for _, r := range s.Gallery {
			got += describe(r) + "\n"
		}
		me := ""
		if viewer == "ann" {
			me = " (me)"
		}
		want := first + " [🍕 🚀] by ann +10: bob 5s +15 +3 first cat 9s +15\n" +
			second + " [🐝] by bob +5: ann 7s +15 +3 first" + me + "\n" +
			third + " [] by cat +0:\n"
		if got != want {
			t.Errorf("gallery for %s:\n%swant:\n%s", viewer, got, want)
		}
		got = ""
		for _, a := range s.Awards {
			got += fmt.Sprintf("%s: %s, %s\n", a.Title, a.Winners[0].Nickname, a.Detail)
		}
		want = "Fastest guess: bob, “" + first + "” in 5.0 s\n" +
			"Fewest emojis: bob, “" + second + "” with 1 emoji\n"
		if got != want {
			t.Errorf("awards:\n%swant:\n%s", got, want)
		}
	}
}

// A word nobody told is no part of the game to look back on.
func TestFinalState_LeavesOutTurnsCutShort(t *testing.T) {
	g := newEndingGame(t, 9, 1, "ann", "bob", "cat")
	g.pick("ann")
	if err := g.uc.SkipTurn(ctx, g.id, "ann", g.state("ann").TurnID); err != nil {
		t.Fatal(err)
	}
	g.endTurn()
	guessed := g.pick("bob")
	g.guess("cat", guessed) // without any emoji
	g.endTurn()
	told := g.pick("cat")
	g.endTurn()

	s := g.state("ann")
	if len(s.Gallery) != 2 || s.Gallery[0].Word != guessed || s.Gallery[1].Word != told {
		t.Errorf("gallery = %+v, want %s and %s", s.Gallery, guessed, told)
	}
}

// While the next teller picks, the others go on reading about the last story.
func TestRecap_StaysWhileTheNextTellerPicks(t *testing.T) {
	g := newEndingGame(t, 9, 1, "ann", "bob", "cat")
	for _, player := range []string{"ann", "bob", "cat"} {
		if s := g.state(player); !s.AwaitingPick || s.Recap.Word != "" {
			t.Errorf("%s, first turn: recap = %+v", player, s.Recap)
		}
	}
	word := g.pick("ann")
	g.hint("ann", "🍕")
	g.guess("cat", word)
	g.took("cat", 4)
	told := g.state("ann").TurnID
	g.endTurn()

	for _, player := range []string{"ann", "cat"} {
		s := g.state(player)
		me := map[string]string{"cat": " (me)"}[player]
		if got, want := describe(s.Recap), word+" [🍕] by ann +5: cat 4s +15 +3 first"+me; got != want || s.Recap.TurnID != told {
			t.Errorf("%s: recap = %q of %q, want %q of %q", player, got, s.Recap.TurnID, want, told)
		}
		if !s.AwaitingPick || s.TurnEnded || s.TurnID == told || s.TellerNickname != "bob" || len(s.WordOptions) != 0 || s.Word != "" || s.LetterCount != 0 {
			t.Errorf("%s: state = %+v", player, s)
		}
	}
	if s := g.state("bob"); len(s.WordOptions) != 3 || s.Recap.Word != "" {
		t.Errorf("who picks: %d options, recap %+v", len(s.WordOptions), s.Recap)
	}

	// Reactions still count for that story, until the next one begins.
	if err := g.uc.React(ctx, g.id, "cat", told, "😂"); err != nil {
		t.Fatal(err)
	}
	if err := g.uc.React(ctx, g.id, "ann", told, "😂"); err != nil {
		t.Fatal(err)
	}
	g.waitFor("reaction")
	if n := g.count("SELECT COUNT(*) FROM reactions WHERE turn_id = '" + told + "' AND player_id = 'cat'"); n != 1 || g.count("SELECT COUNT(*) FROM reactions") != 1 {
		t.Error("want the reaction of cat, and not that of the teller")
	}
	g.pick("bob")
	if s := g.state("cat"); s.Recap.Word != "" {
		t.Errorf("recap during the next turn: %+v", s.Recap)
	}
	if err := g.uc.React(ctx, g.id, "bob", told, "😂"); err != nil || g.count("SELECT COUNT(*) FROM reactions") != 1 {
		t.Errorf("a reaction that came too late counts, err = %v", err)
	}
}

func TestRecap_NotAfterATurnWithoutAStory(t *testing.T) {
	for name, play := range map[string]func(g *endingGame){
		"no word": func(g *endingGame) { g.endTurn() },
		"skipped": func(g *endingGame) {
			g.pick("ann")
			if err := g.uc.SkipTurn(ctx, g.id, "ann", g.state("ann").TurnID); err != nil {
				t.Fatal(err)
			}
			g.endTurn()
		},
		// A restart replaces the running turn: its word may come again.
		"cut off": func(g *endingGame) { g.pick("ann"); g.loop.FireOnTurnEnd(ctx, g.id) },
	} {
		g := newEndingGame(t, 9, 1, "ann", "bob", "cat")
		play(g)
		if s := g.state("cat"); !s.AwaitingPick || s.TellerNickname != "bob" || s.Recap.Word != "" || s.Recap.TurnID != "" {
			t.Errorf("%s: teller = %s, recap = %+v", name, s.TellerNickname, s.Recap)
		}
	}
}
