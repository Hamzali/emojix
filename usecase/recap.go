package usecase

import (
	"cmp"
	"emojix/model"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

// turnRecap tells how a turn went: the word, its emojis and who got it how fast.
// It gives the answer away, so it is only for turns that are over. players
// includes those who left.
func turnRecap(turn model.GameTurn, word string, scores []model.Score, players []model.Player, currentUserID string) model.TurnRecap {
	recap := model.TurnRecap{Word: word, Hints: strings.Fields(turn.EmojiHint)}
	recap.Teller, _ = findPlayer(players, turn.TellerID)
	for _, s := range scores {
		switch {
		case s.TurnID != turn.ID:
		case s.PlayerID == turn.TellerID:
			recap.TellerPoints += s.Score
		case s.Score > 0:
			solver, _ := findPlayer(players, s.PlayerID)
			recap.Solvers = append(recap.Solvers, model.Solver{
				Player:  solver,
				Me:      s.PlayerID == currentUserID,
				Seconds: wholeSeconds(s.CreatedAt.Sub(turn.StartedAt)),
				Points:  s.Score,
			})
		}
	}
	slices.SortStableFunc(recap.Solvers, func(a, b model.Solver) int { return cmp.Compare(a.Seconds, b.Seconds) })
	return recap
}

func wholeSeconds(d time.Duration) int { return max(1, int(math.Round(d.Seconds()))) }

// contender is one try at an award; the lowest value wins.
type contender struct {
	player model.Player
	value  int
	word   string
}

// maxSharedAward is how many players may share an award before it says nothing.
const maxSharedAward = 3

// awards honours what the ranking does not show. Each one needs something to
// compare, and is left out when everybody or a crowd would get it.
func awards(turns []model.TurnRecap, players int) []model.Award {
	var fastest, storytelling, fewest []contender
	told := map[string]int{} // teller ID -> index in storytelling
	for _, turn := range turns {
		for _, s := range turn.Solvers {
			fastest = append(fastest, contender{s.Player, s.Seconds, turn.Word})
		}
		if turn.Teller.ID == "" {
			continue // games from before turns had a teller
		}
		i, ok := told[turn.Teller.ID]
		if !ok {
			i = len(storytelling)
			told[turn.Teller.ID] = i
			storytelling = append(storytelling, contender{player: turn.Teller})
		}
		storytelling[i].value -= len(turn.Solvers)
		if len(turn.Solvers) > 0 && len(turn.Hints) > 0 {
			fewest = append(fewest, contender{turn.Teller, len(turn.Hints), turn.Word})
		}
	}

	list := []model.Award{}
	add := func(icon, title string, contenders []contender, detail func(word string, value int) string) {
		if len(contenders) < 2 {
			return
		}
		best := slices.MinFunc(contenders, func(a, b contender) int { return cmp.Compare(a.value, b.value) }).value
		word, winners := "", []model.Player{}
		for _, c := range contenders {
			if c.value != best {
				continue
			}
			if word == "" {
				word = "“" + c.word + "”"
			} else {
				word = "a word"
			}
			if !slices.ContainsFunc(winners, func(p model.Player) bool { return p.ID == c.player.ID }) {
				winners = append(winners, c.player)
			}
		}
		if best != 0 && len(winners) <= maxSharedAward && len(winners) < players {
			list = append(list, model.Award{Icon: icon, Title: title, Winners: winners, Detail: detail(word, best)})
		}
	}
	add("⚡", "Fastest guess", fastest, func(word string, seconds int) string {
		return fmt.Sprintf("%s in %d s", word, seconds)
	})
	add("🎭", "Best storytelling", storytelling, func(_ string, guesses int) string {
		return counted(-guesses, "right guess", "right guesses")
	})
	add("🤏", "Fewest emojis", fewest, func(word string, emojis int) string {
		return word + " with " + counted(emojis, "emoji", "emojis")
	})
	return list
}

func counted(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
