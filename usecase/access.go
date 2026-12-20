package usecase

import (
	"context"
	"database/sql"
	"emojix/model"
	"emojix/repository"
	"errors"
	"fmt"
	"slices"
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

// Disconnects: an action that arrived is carried out in full even if the player
// is gone by then. Stopping halfway could store a message nobody is told about,
// or a pick that never starts the turn. Waiting is bounded by the busy timeout.

// TooManyWordsError refuses a guess that can't be the answer by its length. The
// word count is already on the page, so this tells the player nothing new.
type TooManyWordsError struct{ Want int }

func (e TooManyWordsError) Error() string {
	return fmt.Sprintf("guess has more than %d words", e.Want)
}

// checkGuessLength counts words like the page does, ignoring a leading article.
func checkGuessLength(guess string, word model.Word) error {
	fits := func(guess, answer string) bool {
		_, want := wordShape(answer)
		return len(withoutArticle(strings.Fields(strings.ToLower(guess)))) <= want
	}
	if !anyAnswer(word, guess, fits) {
		_, want := wordShape(word.Word)
		return TooManyWordsError{want}
	}
	return nil
}

// CheckPlayer returns ErrUserNotInGame unless userID is an active player of gameID.
// Once the game is finished, everyone who played counts, also without a seat.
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

// turnOver reports whether the word of a turn can no longer be guessed. A turn
// still waiting for the pick is not over.
func (e *emojixUsecase) turnOver(turn model.GameTurn) bool {
	if turn.StartedAt.IsZero() {
		return false
	}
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

// solvedTurn reports whether userID already guessed the word of a turn.
func solvedTurn(scores []model.Score, turnID, userID string) bool {
	return slices.ContainsFunc(scores, func(s model.Score) bool {
		return s.TurnID == turnID && s.PlayerID == userID
	})
}

// correctGuesses returns the IDs of the messages that scored as a guess. Text is
// never compared with the word: that would point out the answer in older chat.
// The teller also gets rows: a bonus on the guesser's message, and a negative
// one on their own chat in games from before the hint board.
func correctGuesses(messages []model.Message, scores []model.Score) map[string]bool {
	author := map[string]string{}
	for _, m := range messages {
		author[m.ID] = m.PlayerID
	}
	correct := map[string]bool{}
	for _, s := range scores {
		if s.Score > 0 && author[s.MessageID] == s.PlayerID {
			correct[s.MessageID] = true
		}
	}
	return correct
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
