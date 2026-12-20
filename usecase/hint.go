package usecase

import (
	"context"
	"errors"

	"emojix/emoji"
	"emojix/model"
)

// MaxHints caps the board so it stays readable on a phone.
const MaxHints = 20

var (
	ErrNotEmoji      = errors.New("not an emoji the teller can send")
	ErrHintBoardFull = errors.New("hint board is full")
	ErrSecondFlag    = errors.New("only one country flag at a time")
)

// HintNotification tells clients to reload the board. It carries no content, so
// late or reordered notifications cannot show an outdated board.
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

// editHints runs edit on the running turn if userID is its teller, and tells
// the players when the board changed.
func (e *emojixUsecase) editHints(ctx context.Context, gameID, userID string, edit func(context.Context, model.GameState) (changed bool, err error)) error {
	ctx = context.WithoutCancel(ctx) // see "Disconnects" in access.go
	if err := e.limiter.allow(userID, e.clock.Now()); err != nil {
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
