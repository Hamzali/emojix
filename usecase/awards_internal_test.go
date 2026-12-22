package usecase

import (
	"emojix/emoji"
	"emojix/model"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestAwards(t *testing.T) {
	game := func(lines ...string) (turns []model.TurnRecap) {
		for i, line := range lines {
			line, loved, _ := strings.Cut(line, "*")
			told, solved, _ := strings.Cut(line, ":")
			turn := model.TurnRecap{Word: fmt.Sprint("W", i)}
			fmt.Sscan(loved, &turn.Loved)
			var emojis int
			fmt.Sscanf(told, "%s %d", &turn.Teller.ID, &emojis)
			if turn.Teller.ID == "-" {
				turn.Teller.ID = ""
			}
			turn.Hints = slices.Repeat([]string{"🙂"}, emojis)
			for _, s := range strings.Split(solved, ",") {
				var p model.Solver
				var seconds float64
				if n, _ := fmt.Sscanf(s, "%s %f", &p.ID, &seconds); n == 2 {
					p.Took = time.Duration(seconds * float64(time.Second))
					turn.Solvers = append(turn.Solvers, p)
				}
			}
			turns = append(turns, turn)
		}
		return turns
	}
	const loved, fast, few = "Most loved story", "Fastest guess", "Fewest emojis"
	for _, tc := range []struct {
		name  string
		rank  string
		turns []model.TurnRecap
		want  map[string]string
	}{
		{"nothing played", "ann bob cat", nil, nil},
		{"nobody guessed", "ann bob cat", game("ann 3:", "bob 2:", "cat 1:"), nil},
		{"one guess is nothing to compare", "ann bob cat", game("ann 3: bob 5", "bob 2:"), nil},
		{"finer time breaks a tie", "ann bob cat dan", game("ann 3: bob 5.31, cat 5.28", "bob 4: dan 9"), map[string]string{
			fast: "cat / “W0” in 5.3 s", few: "ann / “W0” with 3 emojis"}},
		{"equally short, but more got it", "ann bob cat dan", game("ann 2: bob 5", "bob 2: cat 6, dan 7"), map[string]string{
			fast: "bob / “W0” in 5.0 s", few: "bob / “W1” with 2 emojis"}},
		{"two of four may share", "ann bob cat dan", game("ann 2: bob 5", "bob 2: cat 6"), map[string]string{
			fast: "bob / “W0” in 5.0 s", few: "ann bob / a word with 2 emojis"}},
		{"two of three may not", "ann bob cat", game("ann 2: bob 5", "bob 2: cat 6"), map[string]string{fast: "bob / “W0” in 5.0 s"}},
		{"nor three of many", "a b c d e f g h", game("a 1: b 5", "b 1: c 6", "c 1: d 7"), map[string]string{fast: "b / “W0” in 5.0 s"}},
		{"the same player twice is named once", "ann bob cat", game("ann 3: bob 5", "cat 3: bob 5", "ann 4:"), map[string]string{
			fast: "bob / a word in 5.0 s"}},
		{"loved by most", "ann bob cat", game("ann 2: *1", "bob 1: *2", "cat 3:"), map[string]string{loved: "bob / “W1” 🙂"}},
		{"equally loved: the one further back", "ann bob cat", game("bob 1: *2", "cat 2: *2", "ann 1: *2"), map[string]string{loved: "cat / “W1” 🙂🙂"}},
		{"without emojis or teller", "ann bob cat", game("ann 0: bob 5", "bob 2: ann 6", "- 1: ann 7 *3"), map[string]string{
			fast: "bob / “W0” in 5.0 s"}},
	} {
		got := map[string]string{}
		standings := []model.Standing{}
		for _, id := range strings.Fields(tc.rank) {
			standings = append(standings, model.Standing{LeaderboardEntry: model.LeaderboardEntry{PlayerID: id}})
		}
		for _, a := range awards(tc.turns, standings) {
			ids := []string{}
			for _, w := range a.Winners {
				ids = append(ids, w.ID)
			}
			got[a.Title] = strings.Join(ids, " ") + " / " + strings.TrimSpace(a.Detail+" "+strings.Join(a.Hints, ""))
			if !emoji.Valid(a.Icon) {
				t.Errorf("%s: the icon %s is not drawn", a.Title, a.Icon)
			}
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
