package usecase

import (
	"context"
	"emojix/model"
	"hash/fnv"
	"math/rand"
	"time"
)

type LettersNotification struct{}

func (n *LettersNotification) GetType() string { return "letters" }
func (n *LettersNotification) GetData() string { return "" }

func (e *emojixUsecase) letterSteps(turn model.GameTurn) [2]time.Duration {
	length := e.paced(turn.Pace).Turn
	return [2]time.Duration{length * 4 / 10, length * 7 / 10}
}

const minLettersToReveal = 4

func (e *emojixUsecase) lettersShown(turn model.GameTurn, letters int) int {
	if letters < minLettersToReveal || turn.StartedAt.IsZero() {
		return 0
	}
	steps, most := e.letterSteps(turn), letters/3
	switch elapsed := e.clock.Now().Sub(turn.StartedAt); {
	case elapsed >= steps[1]:
		return max(1, most)
	case elapsed >= steps[0]:
		return max(1, most/2)
	}
	return 0
}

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

func (e *emojixUsecase) wordShownTo(userID string, turn model.GameTurn, word string, scores []model.Score) string {
	if userID == turn.TellerID || solvedTurn(scores, turn.ID, userID) {
		return word
	}
	return e.guessersWord(turn, word)
}

func (e *emojixUsecase) lettersDue(ctx context.Context, gameID string) bool {
	turn, err := e.gameRepo.GetLatestTurn(ctx, gameID)
	return err == nil && !turn.StartedAt.IsZero() && !e.turnOver(turn) &&
		e.clock.Now().Sub(turn.StartedAt) >= e.letterSteps(turn)[0]
}

func (e *emojixUsecase) nextLetters(ctx context.Context, gameID string) <-chan time.Time {
	turn, err := e.gameRepo.GetLatestTurn(ctx, gameID)
	if err != nil || turn.StartedAt.IsZero() || e.turnOver(turn) {
		return nil
	}
	elapsed := e.clock.Now().Sub(turn.StartedAt)
	for _, step := range e.letterSteps(turn) {
		if elapsed < step {
			return e.clock.After(step - elapsed)
		}
	}
	return nil
}
