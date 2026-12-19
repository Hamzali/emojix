package usecase

import (
	"context"
	"errors"

	"emojix/emoji"
)

// MaxHints caps the board so it stays readable on a phone.
const MaxHints = 20

var (
	ErrNotEmoji       = errors.New("not an emoji the teller can send")
	ErrHintBoardFull  = errors.New("hint board is full")
	ErrTurnNotRunning = errors.New("turn is not running")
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
	return e.editHints(ctx, gameID, userID, func(turnID string) error {
		added, err := e.gameRepo.AppendTurnHint(ctx, turnID, hint, MaxHints)
		if err == nil && !added {
			return ErrHintBoardFull
		}
		return err
	})
}

func (e *emojixUsecase) UndoHint(ctx context.Context, gameID, userID string) error {
	return e.editHints(ctx, gameID, userID, func(turnID string) error {
		return e.gameRepo.UndoTurnHint(ctx, turnID)
	})
}

func (e *emojixUsecase) ClearHint(ctx context.Context, gameID, userID string) error {
	return e.editHints(ctx, gameID, userID, func(turnID string) error {
		return e.gameRepo.ClearTurnHint(ctx, turnID)
	})
}

// editHints runs edit on the running turn if userID is its teller.
func (e *emojixUsecase) editHints(ctx context.Context, gameID, userID string, edit func(turnID string) error) error {
	state, err := e.GameState(ctx, gameID, userID)
	if err != nil {
		return err
	}
	if !state.IsTeller {
		return ErrNotTeller
	}
	if state.AwaitingPick || state.TurnEnded {
		return ErrTurnNotRunning
	}
	if err := edit(state.TurnID); err != nil {
		return err
	}
	go e.gameNotifier.PubAll(gameID, &HintNotification{})
	return nil
}
