package usecase

import (
	"context"
	"emojix/model"
	"hash/fnv"
	"math/rand"
	"time"
)

// LettersNotification tells the players still guessing to reload the word.
type LettersNotification struct{}

func (n *LettersNotification) GetType() string { return "letters" }
func (n *LettersNotification) GetData() string { return "" }

// letterSteps are the moments of a turn at which letters of the word appear, as
// time since its start.
func (e *emojixUsecase) letterSteps() [2]time.Duration {
	return [2]time.Duration{e.timings.Turn / 2, e.timings.Turn * 3 / 4}
}

// lettersShown is how many of a word's letters are shown by now: a few at the
// first step and up to a third at the second. Words below 4 letters stay hidden.
func (e *emojixUsecase) lettersShown(turn model.GameTurn, letters int) int {
	if letters < 4 || turn.StartedAt.IsZero() {
		return 0
	}
	steps, most := e.letterSteps(), letters/3
	switch elapsed := e.clock.Now().Sub(turn.StartedAt); {
	case elapsed >= steps[1]:
		return max(1, most)
	case elapsed >= steps[0]:
		return max(1, most/2)
	}
	return 0
}

// guessersWord is what a player still guessing sees of the word. The letters
// come in an order drawn from the turn's ID, so everyone gets the same ones, on
// every load, and none goes away again.
func (e *emojixUsecase) guessersWord(turn model.GameTurn, word string) string {
	letters, _ := wordShape(word)
	h := fnv.New64a()
	h.Write([]byte(turn.ID))
	order := rand.New(rand.NewSource(int64(h.Sum64()))).Perm(letters)
	shown := map[int]bool{}
	for _, i := range order[:e.lettersShown(turn, letters)] {
		shown[i] = true
	}
	return maskExcept(word, shown)
}

// lettersDue is false if the turn that was waited for is over by now.
func (e *emojixUsecase) lettersDue(ctx context.Context, gameID string) bool {
	turn, err := e.gameRepo.GetLatestTurn(ctx, gameID)
	return err == nil && !turn.StartedAt.IsZero() && !e.turnOver(turn) &&
		e.clock.Now().Sub(turn.StartedAt) >= e.letterSteps()[0]
}

// nextLetters fires when the next letters of the running turn appear. It is nil,
// which never fires, if there are none to come.
func (e *emojixUsecase) nextLetters(ctx context.Context, gameID string) <-chan time.Time {
	turn, err := e.gameRepo.GetLatestTurn(ctx, gameID)
	if err != nil || turn.StartedAt.IsZero() || e.turnOver(turn) {
		return nil
	}
	elapsed := e.clock.Now().Sub(turn.StartedAt)
	for _, step := range e.letterSteps() {
		if elapsed < step {
			return e.clock.After(step - elapsed)
		}
	}
	return nil
}
