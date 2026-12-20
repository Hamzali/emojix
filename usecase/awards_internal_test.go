package usecase

import (
	"emojix/model"
	"fmt"
	"strings"
	"testing"
)

func TestAwards(t *testing.T) {
	// "ann 3: bob 5, cat 7" is a word told by ann with 3 emojis, guessed after 5 s and 7 s.
	game := func(lines ...string) (turns []model.TurnRecap) {
		for i, line := range lines {
			told, solved, _ := strings.Cut(line, ":")
			turn := model.TurnRecap{Word: fmt.Sprint("W", i)}
			var emojis int
			fmt.Sscanf(told, "%s %d", &turn.Teller.ID, &emojis)
			if turn.Teller.ID == "-" {
				turn.Teller.ID = ""
			}
			turn.Hints = make([]string, emojis)
			for _, s := range strings.Split(solved, ",") {
				var p model.Solver
				if n, _ := fmt.Sscanf(s, "%s %d", &p.ID, &p.Seconds); n == 2 {
					turn.Solvers = append(turn.Solvers, p)
				}
			}
			turns = append(turns, turn)
		}
		return turns
	}
	const fast, told, few = "Fastest guess", "Best storytelling", "Fewest emojis"
	for _, tc := range []struct {
		name    string
		players int
		turns   []model.TurnRecap
		want    map[string]string
	}{
		{"nothing played", 3, nil, nil},
		{"nobody guessed", 3, game("ann 3:", "bob 2:", "cat 1:"), nil},
		{"one guess is nothing to compare", 3, game("ann 3: bob 5", "bob 2:"), map[string]string{told: "ann / 1 right guess"}},
		{"a shared time is shared", 4, game("ann 3: bob 5, cat 5, dan 9", "bob 4:"), map[string]string{
			fast: "bob cat / a word in 5 s", told: "ann / 3 right guesses"}},
		{"the same player twice is named once", 3, game("ann 3: bob 5", "cat 3: bob 5"), map[string]string{
			fast: "bob / a word in 5 s", told: "ann cat / 1 right guess", few: "ann cat / a word with 3 emojis"}},
		{"what everybody has is no award", 2, game("ann 2: bob 5", "bob 2: ann 5"), nil},
		{"nor what half the room has", 9, game("ann 1: bob 5", "bob 1: cat 5", "cat 1: dan 5", "dan 1: ann 5"), nil},
		{"told without emojis or teller", 3, game("ann 0: bob 5", "bob 2: ann 6", "- 1: ann 7"), map[string]string{
			fast: "bob / “W0” in 5 s", told: "ann bob / 1 right guess"}},
	} {
		got := map[string]string{}
		for _, a := range awards(tc.turns, tc.players) {
			ids := []string{}
			for _, w := range a.Winners {
				ids = append(ids, w.ID)
			}
			got[a.Title] = strings.Join(ids, " ") + " / " + a.Detail
		}
		if len(got) != len(tc.want) {
			t.Errorf("%s: awards = %v, want %v", tc.name, got, tc.want)
		}
		for title, want := range tc.want {
			if got[title] != want {
				t.Errorf("%s: %s = %q, want %q", tc.name, title, got[title], want)
			}
		}
	}
}
