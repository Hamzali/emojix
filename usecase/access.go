package usecase

import (
	"context"
	"database/sql"
	"emojix/model"
	"emojix/repository"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"
)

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

func tooManyWords(guess, word string) bool {
	_, want := wordShape(word)
	return len(withoutArticle(strings.Fields(strings.ToLower(guess)))) > want
}

func (e *emojixUsecase) CheckPlayer(ctx context.Context, gameID, userID string) error {
	players, err := e.gameRepo.GetPlayers(ctx, gameID)
	if err != nil {
		return err
	}
	err = e.isPlayerInGame(userID, e.filterActivePlayers(players))
	if err != nil && e.isPlayerInGame(userID, players) == nil && e.isFinished(ctx, gameID) {
		return nil
	}
	return err
}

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

func (e *emojixUsecase) turnOver(turn model.GameTurn) bool {
	if turn.StartedAt.IsZero() {
		return false
	}
	return !turn.EndedAt.IsZero() || e.clock.Now().After(turn.StartedAt.Add(e.paced(turn.Pace).Turn))
}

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

func solvedTurn(scores []model.Score, turnID, userID string) bool {
	return slices.ContainsFunc(scores, func(s model.Score) bool {
		return s.TurnID == turnID && s.PlayerID == userID
	})
}

func anyoneSolved(scores []model.Score, turnID string) bool {
	return slices.ContainsFunc(scores, func(s model.Score) bool { return s.TurnID == turnID })
}

func allGuessed(players []model.Player, scores []model.Score, turn model.GameTurn) bool {
	guessers := slices.DeleteFunc(slices.Clone(players), func(p model.Player) bool { return p.ID == turn.TellerID })
	return len(guessers) > 0 && !slices.ContainsFunc(guessers, func(p model.Player) bool {
		return !solvedTurn(scores, turn.ID, p.ID)
	})
}

func correctGuesses(scores []model.Score) map[string]bool {
	correct := map[string]bool{}
	for _, s := range scores {
		if s.Score > 0 {
			correct[s.MessageID] = true
		}
	}
	return correct
}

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
