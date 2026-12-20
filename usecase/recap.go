package usecase

import (
	"cmp"
	"context"
	"database/sql"
	"emojix/model"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// turnRecap tells how a turn went: the word, its emojis and who got it how fast.
// It gives the answer away, so it is only for turns that are over. players
// includes those who left.
func turnRecap(turn model.GameTurn, word string, scores []model.Score, players []model.Player, currentUserID string) model.TurnRecap {
	recap := model.TurnRecap{TurnID: turn.ID, Word: word, Hints: strings.Fields(turn.EmojiHint)}
	recap.Teller, _ = findPlayer(players, turn.TellerID)
	for _, s := range scores {
		switch {
		case s.TurnID != turn.ID:
		case s.PlayerID == turn.TellerID:
			recap.TellerPoints += s.Score
		case s.Score > 0:
			solver, _ := findPlayer(players, s.PlayerID)
			recap.Solvers = append(recap.Solvers, model.Solver{
				Player: solver,
				Me:     s.PlayerID == currentUserID,
				Took:   s.CreatedAt.Sub(turn.StartedAt),
				Points: s.Score,
			})
		}
	}
	slices.SortStableFunc(recap.Solvers, func(a, b model.Solver) int { return cmp.Compare(a.Took, b.Took) })
	if len(recap.Solvers) > 0 {
		recap.Solvers[0].Points -= firstGuessPoints
		recap.Solvers[0].Extra = firstGuessPoints
	}
	return recap
}

// storyBefore returns the turn before the latest one, if its story was told to
// the end. It is still talked about while the next teller picks a word.
func (e *emojixUsecase) storyBefore(ctx context.Context, latest model.GameTurn) (story model.PlayedTurn, ok bool, err error) {
	story, err = e.gameRepo.GetTurnBefore(ctx, latest)
	if errors.Is(err, sql.ErrNoRows) {
		return story, false, nil
	}
	if err != nil || story.Word == "" || story.EndReason != "" {
		return story, false, err
	}
	// After a restart a new turn takes the place of the running one, whose word
	// is to stay a secret.
	over := !story.EndedAt.IsZero() || !latest.CreatedAt.Before(story.StartedAt.Add(e.paced(latest.Pace).Turn))
	return story, over, nil
}

// contender is one try at an award; the lowest value wins, then the lowest tie.
type contender struct {
	player model.Player
	value  int
	tie    int
	word   string
}

// awards honours what the ranking does not show. Each one needs something to
// compare, and is left out if half of the players or a crowd would share it.
// standings lists everyone who played, best first.
func awards(turns []model.TurnRecap, standings []model.Standing) []model.Award {
	list := []model.Award{}
	if loved := mostLoved(turns, standings); loved != nil {
		list = append(list, model.Award{Icon: "💖", Title: "Most loved story", Winners: []model.Player{loved.Teller},
			Detail: strings.TrimSpace("“" + loved.Word + "” " + strings.Join(loved.Hints, ""))})
	}

	var fastest, fewest []contender
	for _, turn := range turns {
		for _, s := range turn.Solvers {
			fastest = append(fastest, contender{player: s.Player, value: int(s.Took), word: turn.Word})
		}
		if turn.Teller.ID != "" && len(turn.Solvers) > 0 && len(turn.Hints) > 0 {
			fewest = append(fewest, contender{turn.Teller, len(turn.Hints), -len(turn.Solvers), turn.Word})
		}
	}
	add := func(icon, title string, contenders []contender, detail func(word string, value int) string) {
		if len(contenders) < 2 {
			return
		}
		compare := func(a, b contender) int { return cmp.Or(cmp.Compare(a.value, b.value), cmp.Compare(a.tie, b.tie)) }
		best := slices.MinFunc(contenders, compare)
		word, winners := "", []model.Player{}
		for _, c := range contenders {
			if compare(c, best) != 0 {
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
		if len(winners) <= 2 && 2*len(winners) <= len(standings) {
			list = append(list, model.Award{Icon: icon, Title: title, Winners: winners, Detail: detail(word, best.value)})
		}
	}
	add("⚡", "Fastest guess", fastest, func(word string, took int) string {
		return fmt.Sprintf("%s in %.1f s", word, time.Duration(took).Seconds())
	})
	add("🤏", "Fewest emojis", fewest, func(word string, emojis int) string {
		return word + " with " + counted(emojis, "emoji", "emojis")
	})
	return list
}

// mostLoved is the story that most players reacted to, nil if there is none. Of
// equally loved ones it takes that of the teller with the fewest points, who has
// the least to be glad about otherwise.
func mostLoved(turns []model.TurnRecap, standings []model.Standing) *model.TurnRecap {
	place := func(turn model.TurnRecap) int {
		return slices.IndexFunc(standings, func(s model.Standing) bool { return s.PlayerID == turn.Teller.ID })
	}
	var best *model.TurnRecap
	for i, turn := range turns {
		if turn.Loved == 0 || turn.Teller.ID == "" {
			continue
		}
		if best == nil || turn.Loved > best.Loved || turn.Loved == best.Loved && place(turn) > place(*best) {
			best = &turns[i]
		}
	}
	return best
}

func counted(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
