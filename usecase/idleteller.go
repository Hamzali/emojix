package usecase

import (
	"context"
	"emojix/model"
	"emojix/service"
	"errors"
	"log"
	"time"
)

const (
	EndedIdle    = "idle"
	EndedSkipped = "skipped"
)

var ErrTooLateToSkip = errors.New("an emoji is on the board or the word is solved")

func (e *emojixUsecase) idleAfter(turn model.GameTurn) time.Duration {
	return e.paced(turn.Pace).Turn * 3 / 8
}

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
	evenIfBoardWasCleared := reason == EndedSkipped
	cut, err := e.gameRepo.CutTurn(ctx, turnID, reason, evenIfBoardWasCleared)
	if cut {
		e.gameLoop.EndGameTurn(gameID, turnID)
	}
	return cut, err
}

func (e *emojixUsecase) SkipTurn(ctx context.Context, gameID, userID, turnID string) error {
	ctx = context.WithoutCancel(ctx)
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
		pickedMeanwhile := errors.Is(err, service.ErrTurnOver)
		if !pickedMeanwhile {
			return err
		}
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
