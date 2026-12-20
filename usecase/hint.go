package usecase

import (
	"context"
	"errors"

	"emojix/emoji"
	"emojix/model"
)

const MaxHints = 20

var (
	ErrNotEmoji      = errors.New("not an emoji the teller can send")
	ErrHintBoardFull = errors.New("hint board is full")
	ErrSecondFlag    = errors.New("only one country flag at a time")
)

type HintNotification struct{}

func (n *HintNotification) GetType() string { return "hint" }
func (n *HintNotification) GetData() string { return "" }

func (e *emojixUsecase) AddHint(ctx context.Context, gameID, userID, hint string) error {
	if !emoji.Valid(hint) {
		return ErrNotEmoji
	}
	return e.editHints(ctx, gameID, userID, func(ctx context.Context, state model.GameState) (bool, error) {
		added, err := e.gameRepo.AppendTurnHint(ctx, state.TurnID, hint, MaxHints)
		if err != nil || added {
			return added, err
		}
		if emoji.IsCountryFlag(hint) && len(state.Hints) < MaxHints {
			return false, ErrSecondFlag
		}
		return false, ErrHintBoardFull
	})
}

func (e *emojixUsecase) UndoHint(ctx context.Context, gameID, userID string) error {
	return e.editHints(ctx, gameID, userID, func(ctx context.Context, state model.GameState) (bool, error) {
		return e.gameRepo.UndoTurnHint(ctx, state.TurnID)
	})
}

func (e *emojixUsecase) ClearHint(ctx context.Context, gameID, userID string) error {
	return e.editHints(ctx, gameID, userID, func(ctx context.Context, state model.GameState) (bool, error) {
		return e.gameRepo.ClearTurnHint(ctx, state.TurnID)
	})
}

func (e *emojixUsecase) editHints(ctx context.Context, gameID, userID string, edit func(context.Context, model.GameState) (changed bool, err error)) error {
	ctx = context.WithoutCancel(ctx)
	if err := e.actionLimiter.allow(userID, e.clock.Now()); err != nil {
		return err
	}
	state, err := e.GameState(ctx, gameID, userID)
	if err != nil {
		return err
	}
	if !state.IsTeller {
		return ErrNotTeller
	}
	if state.TurnEnded {
		return ErrTurnOver
	}
	if state.AwaitingPick {
		return ErrPickFirst
	}
	changed, err := edit(ctx, state)
	if err != nil {
		return err
	}
	if changed {
		e.gameNotifier.PubAll(gameID, &HintNotification{})
	}
	return nil
}
