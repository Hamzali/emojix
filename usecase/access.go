package usecase

import (
	"context"
	"database/sql"
	"emojix/model"
	"emojix/repository"
	"errors"
	"strings"
	"unicode/utf8"
)

// MaxMessageRunes limits a chat message or a guess.
const MaxMessageRunes = 200

var (
	ErrGameNotFound      = errors.New("game not found")
	ErrTurnNotStarted    = errors.New("turn has not started yet")
	ErrTurnOver          = errors.New("turn is over")
	ErrTellerCannotGuess = errors.New("teller cannot guess")
	ErrAlreadyGuessed    = errors.New("word already guessed by this player")
	ErrMessageTooLong    = errors.New("message is too long")
	ErrSpoiler           = errors.New("message contains the answer")
)

// CheckPlayer returns ErrUserNotInGame unless userID is an active player of gameID.
func (e *emojixUsecase) CheckPlayer(ctx context.Context, gameID, userID string) error {
	players, err := e.gameRepo.GetPlayers(ctx, gameID)
	if err != nil {
		return err
	}
	return e.isPlayerInGame(userID, e.filterActivePlayers(players))
}

// playerTurn returns the latest turn of a game that userID is playing.
func (e *emojixUsecase) playerTurn(ctx context.Context, gameID, userID string) (model.GameTurn, error) {
	if err := e.CheckPlayer(ctx, gameID, userID); err != nil {
		return model.GameTurn{}, err
	}
	turn, err := e.gameRepo.GetLatestTurn(ctx, gameID)
	if errors.Is(err, sql.ErrNoRows) {
		return turn, ErrTurnNotStarted
	}
	return turn, err
}

// turnOver reports whether the word of a turn can no longer be guessed.
func (e *emojixUsecase) turnOver(turn model.GameTurn) bool {
	return !turn.EndedAt.IsZero() || e.clock.Now().After(turn.StartedAt.Add(e.timings.Turn))
}

// checkTurnOpen re-reads the turn inside the guess transaction, so a guess can't
// slip in after another one ended the turn.
func (e *emojixUsecase) checkTurnOpen(ctx context.Context, gameRepo repository.GameRepository, gameID, turnID string) error {
	turn, err := gameRepo.GetLatestTurn(ctx, gameID)
	if err != nil {
		return err
	}
	if turn.ID != turnID || e.turnOver(turn) {
		return ErrTurnOver
	}
	return nil
}

// checkContent trims player input and rejects what is empty or too long.
func checkContent(content string) (string, error) {
	content = strings.TrimSpace(content)
	if content == "" {
		return "", ErrEmptyMessage
	}
	if utf8.RuneCountInString(content) > MaxMessageRunes {
		return "", ErrMessageTooLong
	}
	return content, nil
}
