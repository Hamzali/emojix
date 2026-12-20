package usecase

import (
	"context"
	"emojix/model"
	"emojix/service"
	"errors"
	"log"
	"time"
)

// Reasons for a turn to be cut short, see model.GameTurn.
const (
	EndedIdle    = "idle"    // the teller sent no emoji
	EndedSkipped = "skipped" // the teller gave the turn up
)

// ErrTooLateToSkip is returned once the others have something to guess with, or
// somebody knew the word without: cutting the turn then would be unfair to them.
var ErrTooLateToSkip = errors.New("an emoji is on the board or the word is solved")

// idleAfter is how long the teller may take for the first emoji: 30 of 80 s. That
// is plenty to think and find one, it is before the first letters appear at half
// time, and two thirds of it pass before the teller is warned.
func (e *emojixUsecase) idleAfter(turn model.GameTurn) time.Duration {
	return e.paced(turn.Pace).Turn * 3 / 8
}

// watchIdleTeller ends the turn if no emoji comes in time. A server restart needs
// no new watch: it replaces the turn.
func (e *emojixUsecase) watchIdleTeller(gameID string, turn model.GameTurn) {
	due := e.clock.After(e.idleAfter(turn))
	go func() {
		<-due
		if _, err := e.cutTurn(context.Background(), gameID, turn.ID, EndedIdle); err != nil {
			log.Printf("failed to end an idle turn, it runs its full time: %v", err)
		}
	}()
}

func (e *emojixUsecase) cutTurn(ctx context.Context, gameID, turnID, reason string) (bool, error) {
	cut, err := e.gameRepo.CutTurn(ctx, turnID, reason, reason == EndedSkipped)
	if cut {
		e.gameLoop.EndGameTurn(gameID, turnID)
	}
	return cut, err
}

// SkipTurn lets the teller give up the turn while the board is empty and
// nobody solved the word. It counts as their turn of the round and changes no
// points. Naming the turn keeps a late or second tap from skipping another one.
func (e *emojixUsecase) SkipTurn(ctx context.Context, gameID, userID, turnID string) error {
	ctx = context.WithoutCancel(ctx) // see "Disconnects" in access.go
	turn, err := e.playerTurn(ctx, gameID, userID)
	if err != nil {
		return err
	}
	if turn.ID != turnID {
		return nil
	}
	if turn.TellerID != userID {
		return ErrNotTeller
	}
	if turn.WordID == "" {
		err := e.gameLoop.SkipPick(gameID, turnID, func() error {
			_, err := e.gameRepo.CutTurn(ctx, turnID, EndedSkipped, true)
			return err
		})
		if !errors.Is(err, service.ErrTurnOver) {
			return err
		}
		// Picked just now, skipped already or timed out. Go on with what it is.
	}
	cut, err := e.cutTurn(ctx, gameID, turnID, EndedSkipped)
	if err != nil || cut {
		return err
	}
	if turn, err = e.gameRepo.GetLatestTurn(ctx, gameID); err != nil {
		return err
	}
	if turn.ID == turnID && turn.EndedAt.IsZero() && !e.turnOver(turn) {
		return ErrTooLateToSkip
	}
	return nil
}
