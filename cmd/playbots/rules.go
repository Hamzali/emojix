package main

import (
	"fmt"
	"maps"
	"slices"
	"time"
	"unicode"

	"emojix/usecase"
)

// The points of usecase/scoring.go, written down a second time on purpose: the
// bots should notice when the rules change by accident. Changing them for real
// means changing both.
func guessPoints(left, turn time.Duration) int {
	left = min(max(left, 0), turn)
	points := 5
	for bonus := time.Duration(1); bonus <= 10; bonus++ {
		if left*10 > (bonus-1)*turn { // one point per started tenth of the time left
			points++
		}
	}
	return points
}

const (
	pointsForTeller = 5
	pointsForFirst  = 3 // on top, for the first right guess of a turn
)

// When things happen in a turn, in percent of its length. The length itself is
// read from the page, so it may differ from game to game.
const (
	firstLetters = 40
	moreLetters  = 70
)

// idleAfter is how long the teller may take for the first emoji.
func idleAfter(turnTime time.Duration) time.Duration { return turnTime * 3 / 8 }

// lateGuess allows for the moment between the server looking at the clock and
// storing the guess.
const lateGuess = 200 * time.Millisecond

// checkRules looks for broken rules in a stored game. turnTime is how long a
// turn lasts; 0 skips what depends on it.
func checkRules(t *truth, turnTime time.Duration) error {
	turns, played := map[string]turn{}, maps.Clone(t.played)
	if played == nil {
		played = map[string]bool{}
	}
	told := map[string]int{}
	for i, u := range t.turns {
		turns[u.id] = u
		told[u.teller]++
		if _, ok := t.player(u.teller); !ok {
			return fmt.Errorf("turn %d has a teller who is not in the game", i+1)
		}
		// Words come around again, but only once all the others were played.
		if slices.ContainsFunc(u.optionIDs, func(id string) bool { return played[id] }) {
			for _, word := range t.words {
				if !played[word] && !slices.Contains(u.optionIDs, word) {
					return fmt.Errorf("turn %d offers a word again (%q), but the word %s was not played yet", i+1, u.options, word)
				}
			}
		}
		// After clearing the board a teller may still skip, but is not idle.
		if u.endReason != "" && (len(u.hints) > 0 || t.solvedByAny(u.id) || u.endReason == "idle" && !u.hinted.IsZero()) {
			return fmt.Errorf("turn %d was ended as %q, but there was an emoji or a right guess", i+1, u.endReason)
		}
		if u.endReason == "idle" && turnTime > 0 && u.ended.Before(u.started.Add(idleAfter(turnTime))) {
			return fmt.Errorf("turn %d was ended as idle after %v of %v, too early", i+1, u.ended.Sub(u.started), turnTime)
		}
		if u.wordID == "" {
			continue
		}
		played[u.wordID] = true
		if !slices.Contains(u.options, u.word) {
			return fmt.Errorf("turn %d plays %q, which was not on offer", i+1, u.word)
		}
		if i+1 < len(t.turns) && u.ended.IsZero() && turnTime > 0 && t.turns[i+1].created.Before(u.started.Add(turnTime)) {
			return fmt.Errorf("turn %d was cut short: the next one began %v after the pick", i+1, t.turns[i+1].created.Sub(u.started))
		}
	}

	messages := map[string]message{}
	for _, m := range t.messages {
		messages[m.id] = m
	}
	guessers, rewards, solved := map[string]bool{}, map[string]int{}, map[string]bool{}
	for _, s := range t.scores {
		m, u := messages[s.message], turns[s.turn]
		who, _ := t.player(s.player)
		if m.id == "" || m.turn != s.turn || u.wordID == "" {
			return fmt.Errorf("%s has %d points that belong to no guess", who.name, s.points)
		}
		if s.player != m.player {
			if s.player != u.teller || s.points != pointsForTeller {
				return fmt.Errorf("%s got %d points for someone else's guess of %q; only the teller gets any, %d", who.name, s.points, u.word, pointsForTeller)
			}
			rewards[s.message]++
			continue
		}
		if s.player == u.teller {
			return fmt.Errorf("%s got points for guessing the word %q they told", who.name, u.word)
		}
		if !slices.ContainsFunc(u.names, func(name string) bool { return usecase.AnswerMatches(m.text, name) }) {
			return fmt.Errorf("%s got %d points for %q, the word was %q", who.name, s.points, m.text, u.word)
		}
		if guessers[s.turn+s.player] {
			return fmt.Errorf("%s got points twice for %q", who.name, u.word)
		}
		guessers[s.turn+s.player] = true
		if !u.ended.IsZero() && m.created.After(u.ended) || turnTime > 0 && m.created.After(u.started.Add(turnTime+lateGuess)) {
			return fmt.Errorf("%s got %d points for %q after the turn was over", who.name, s.points, u.word)
		}
		if turnTime > 0 {
			// The server took the time somewhere between storing the two rows.
			most := guessPoints(u.started.Add(turnTime).Sub(m.created), turnTime)
			least := guessPoints(u.started.Add(turnTime).Sub(s.created), turnTime)
			if !solved[s.turn] { // scores come in the order they were stored
				most += pointsForFirst
				least += pointsForFirst
			}
			solved[s.turn] = true
			if s.points < least || s.points > most {
				return fmt.Errorf("%s got %d points for guessing after %v of %v, expected %d", who.name, s.points, m.created.Sub(u.started), turnTime, most)
			}
		}
	}
	for _, s := range t.scores {
		if s.player == messages[s.message].player && rewards[s.message] != 1 {
			return fmt.Errorf("the teller of %q was rewarded %d times for one right guess", turns[s.turn].word, rewards[s.message])
		}
	}

	for _, re := range t.reactions {
		if u := turns[re.turn]; u.wordID == "" || u.endReason != "" || u.teller == re.player {
			who, _ := t.player(re.player)
			return fmt.Errorf("a reaction of %s to turn %+v was counted", who.name, u)
		}
	}

	if t.finished.IsZero() {
		return nil
	}
	if u := t.latest(); u.created.After(t.finished) {
		return fmt.Errorf("a turn began after the game was over")
	}
	for _, p := range t.players {
		if told[p.id] > t.rounds {
			return fmt.Errorf("%s told %d times in a game of %d rounds", p.name, told[p.id], t.rounds)
		}
		// 10 seats: a game where players come and go ends after that many turns a round.
		if p.active && told[p.id]+p.missed < t.rounds && len(t.turns) < 10*t.rounds {
			return fmt.Errorf("the game ended after %d turns, but %s told only %d times in %d rounds (joined after %d)", len(t.turns), p.name, told[p.id], t.rounds, p.missed)
		}
	}
	return nil
}

// checkFullGame is for a game everyone played from start to end.
func checkFullGame(t *truth) error {
	if want := len(t.players) * t.rounds; len(t.turns) != want {
		return fmt.Errorf("the game had %d turns, expected %d (%d players, %d rounds)", len(t.turns), want, len(t.players), t.rounds)
	}
	return nil
}

// secrets are the words a player must not know yet.
func (t *truth) secrets(playerID string, turnTime time.Duration, now time.Time) []string {
	u := t.latest()
	switch {
	case u.id == "" || u.teller == playerID || !t.finished.IsZero() || !u.ended.IsZero():
		return nil
	case u.wordID == "":
		return u.options // whoever sees them could guess before the pick is even known
	case t.solved(u.id, playerID) || turnTime == 0 || now.After(u.started.Add(turnTime)):
		return nil
	default:
		return u.names
	}
}

// lettersAllowed is how many letters of the word the guessers see by now: none
// before firstLetters, a third from moreLetters on, half of that in between. Words below 4 letters stay hidden. See usecase/letters.go.
func (u turn) lettersAllowed(turnTime time.Duration, now time.Time) int {
	letters := 0
	for _, r := range u.word {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			letters++
		}
	}
	elapsed := now.Sub(u.started)
	switch {
	case letters < 4 || u.started.IsZero() || elapsed < turnTime*firstLetters/100:
		return 0
	case elapsed < turnTime*moreLetters/100:
		return max(1, letters/3/2)
	default:
		return max(1, letters/3)
	}
}

// uncovered counts the letters that mask shows, and whether they are the ones
// of the word at that place.
func uncovered(mask, word string) (n int, right bool) {
	shown, all := []rune(mask), []rune(word)
	right = len(shown) == len(all)
	for i, r := range shown {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			n++
			right = right && r == all[i]
		}
	}
	return n, right
}

// phase is what a page should show, and since when. ok is false if that can't
// be told from the stored state.
func (t *truth) phase(pickTime, turnTime time.Duration, now time.Time) (phase string, since time.Time, ok bool) {
	u := t.latest()
	var over time.Time
	switch {
	case !t.finished.IsZero():
		return phaseFinished, t.finished, true
	case t.active() < 2 || u.id == "":
		return "", time.Time{}, false
	case !u.ended.IsZero():
		return phaseEnded, u.ended, true
	case u.wordID == "":
		if pickTime == 0 {
			return "", time.Time{}, false
		}
		if over = u.created.Add(pickTime); now.After(over) {
			return phaseEnded, over, true
		}
		return phasePicking, u.created, true
	default:
		if turnTime == 0 {
			return "", time.Time{}, false
		}
		if over = u.started.Add(turnTime); now.After(over) {
			return phaseEnded, over, true
		}
		return phasePlaying, u.started, true
	}
}
