package usecase_test

import (
	"emojix/model"
	"strings"
	"testing"
)

// tellers lets every pick time out and returns who told, until the end or max turns.
func (g *endingGame) tellers(max int) string {
	g.t.Helper()
	var order []string
	for range max {
		s := g.state("ann")
		if s.Finished {
			break
		}
		order = append(order, s.TellerNickname)
		g.endTurn()
	}
	return strings.Join(order, " ")
}

func (g *endingGame) leave(player string) {
	g.exec("UPDATE players SET state = ? WHERE game_id = ? AND player_id = ?", model.InactivePlayerState, g.id, player)
}

func TestLateSeat_TellsFromTheCurrentRoundOn(t *testing.T) {
	cases := []struct {
		name   string
		before int // turns over when the third player sits down
		want   string
	}{
		{"first round", 1, "bob stranger ann bob stranger ann bob stranger"},
		{"round under way", 4, "ann bob stranger"},
		{"last turn of a round", 3, "bob stranger ann bob stranger"},
		{"last turn of the game", 5, "bob stranger"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := newEndingGame(t, 30, 3, "ann", "bob")
			g.tellers(tc.before)
			g.join("stranger")
			round := g.state("ann").Round
			if got := g.tellers(20); got != tc.want {
				t.Errorf("tellers = %q, want %q", got, tc.want)
			}
			if want := tc.before/2 + 1; round != want {
				t.Errorf("round shown after joining = %d, want %d", round, want)
			}
		})
	}
}

func TestLateSeat_LeavingAndComingBack(t *testing.T) {
	t.Run("missed rounds are not made up for", func(t *testing.T) {
		g := newEndingGame(t, 30, 5, "ann", "bob", "cat")
		g.leave("cat")
		g.tellers(4)
		g.join("cat")
		if got, want := g.tellers(20), "ann bob cat ann bob cat ann bob cat"; got != want {
			t.Errorf("tellers = %q, want %q", got, want)
		}
	})
	t.Run("also when the seat was freed after a restart", func(t *testing.T) {
		g := newEndingGame(t, 30, 5, "ann", "bob", "cat")
		g.boot()
		g.drop("cat") // resumes the game, so ann's first turn is gone
		g.tellers(3)
		g.boot()
		g.join("cat") // resumes too, in round 3
		if got, want := g.tellers(20), "bob cat ann bob cat ann bob cat"; got != want {
			t.Errorf("tellers = %q, want %q", got, want)
		}
	})
	t.Run("a short absence costs nothing", func(t *testing.T) {
		g := newEndingGame(t, 30, 1, "ann", "bob")
		g.leave("bob")
		g.join("bob") // while ann tells the first word
		if got, want := g.tellers(20), "ann bob"; got != want {
			t.Errorf("tellers = %q, want %q", got, want)
		}
	})
	t.Run("leaving again and again gives no extra turns", func(t *testing.T) {
		g := newEndingGame(t, 30, 3, "ann", "bob", "cat")
		var order []string
		for !g.state("ann").Finished && len(order) < 20 {
			order = append(order, g.tellers(1))
			g.leave("cat")
			g.join("cat")
		}
		if got, want := strings.Join(order, " "), "ann bob cat ann bob cat ann bob cat"; got != want {
			t.Errorf("tellers = %q, want %q", got, want)
		}
	})
}
