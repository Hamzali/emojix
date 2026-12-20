package repository

import (
	"context"
	"emojix/model"
	"errors"
)

type UserCreateOrUpdateParams struct {
	Nickname string
	Avatar   string
}

type UserRepository interface {
	FindByID(ctx context.Context, id string) (model.User, error)
	CreateOrUpdate(ctx context.Context, id string, params UserCreateOrUpdateParams) error
	// GameIDs returns every game the user ever joined.
	GameIDs(ctx context.Context, userID string) ([]string, error)
}

type AddTurnParams struct {
	GameID   string
	TellerID string
	OptionA  string
	OptionB  string
	OptionC  string
}

// ErrLineStored means that this line was sent before: the same player stored the
// same text with the same id, maybe in an earlier turn.
var ErrLineStored = errors.New("line is stored already")

type GameRepository interface {
	FindByID(ctx context.Context, id string) (model.Game, error)
	Create(ctx context.Context, listID string, rounds int, pace string) (model.Game, error)

	// Players/Users
	AddPlayer(ctx context.Context, gameID string, userID string) error
	SetPlayerState(ctx context.Context, gameID string, userID string, state model.PlayerState) error
	GetPlayers(ctx context.Context, gameID string) ([]model.Player, error)
	// SetFreeAvatar replaces the random avatar of a user who never saved a profile.
	SetFreeAvatar(ctx context.Context, userID, avatar string) error
	SetRoundsMissed(ctx context.Context, gameID, userID string, rounds int) error

	GetLatestTurn(ctx context.Context, gameID string) (model.GameTurn, error)
	// AddReaction notes that a player reacted to a turn, once.
	AddReaction(ctx context.Context, turnID, playerID string) error
	// CountReactions returns for each turn ID how many players reacted, if any.
	CountReactions(ctx context.Context, gameID string) (map[string]int, error)
	// GetTurnBefore returns the turn before another one of the same game, without a
	// word if none was picked, or sql.ErrNoRows.
	GetTurnBefore(ctx context.Context, turn model.GameTurn) (model.PlayedTurn, error)
	// GetPlayedTurns returns the turns that had a word, oldest first.
	GetPlayedTurns(ctx context.Context, gameID string) ([]model.PlayedTurn, error)
	AddTurn(ctx context.Context, params AddTurnParams) (model.GameTurn, error)
	// SetTurnWord assigns the picked word and starts the turn.
	SetTurnWord(ctx context.Context, turnID string, wordID string) error
	// AutoPickWord is SetTurnWord for a teller who did not choose.
	AutoPickWord(ctx context.Context, turnID string, wordID string) error
	// AppendTurnHint adds one emoji to the turn's board. It reports false when
	// the board already holds max emoji, when it would hold a second country
	// flag, or when the turn is not the running one.
	AppendTurnHint(ctx context.Context, turnID string, emoji string, max int) (bool, error)
	// UndoTurnHint removes the last emoji from the turn's board and
	// ClearTurnHint removes all. Both report whether the board changed.
	UndoTurnHint(ctx context.Context, turnID string) (bool, error)
	ClearTurnHint(ctx context.Context, turnID string) (bool, error)
	// EndTurn marks a turn as over before its time is up.
	EndTurn(ctx context.Context, turnID string) error
	// CutTurn ends the game's latest turn, for a reason, unless it is over, has an
	// emoji on the board or somebody solved it. A board that was cleared counts as
	// empty only if cleared is set. It reports whether it ended the turn.
	CutTurn(ctx context.Context, turnID, reason string, cleared bool) (bool, error)
	CountTurnsByTeller(ctx context.Context, gameID string) (map[string]int, error)

	// StartGame marks the waiting room as left. No-op if it was already.
	StartGame(ctx context.Context, gameID string) error
	FinishGame(ctx context.Context, gameID string) error
	SetNextGame(ctx context.Context, gameID, nextGameID string) (bool, error)

	// Message/Content
	GetMessages(ctx context.Context, gameID string) ([]model.Message, error)
	// SendMessage stores a line with the id in ctx (see model.WithLineID). It makes
	// a new id if there is none or another line has it, and returns ErrLineStored
	// for a line sent again.
	SendMessage(ctx context.Context, gameID string, turnID string, userID string, content string) (model.Message, error)

	GetScores(ctx context.Context, gameID string) ([]model.Score, error)
	AddScore(ctx context.Context, gameID string, userID string, messageID string, turnID string, score int) error
}

type WordRepository interface {
	// GetLists returns the lists everyone can choose, in display order.
	GetLists(ctx context.Context) ([]model.WordList, error)
	// CreatePrivateList stores words as a list that GetLists leaves out.
	CreatePrivateList(ctx context.Context, words []string) (listID string, err error)
	// GetWordsToOffer returns the words of listID (or of every list in it, for a
	// mix) in the order a teller should get them: first those never played, in
	// random order, then the ones played longest ago. That counts gameID and the
	// games it is a rematch of.
	GetWordsToOffer(ctx context.Context, listID, gameID string) ([]model.Word, error)
	FindByID(ctx context.Context, id string) (model.Word, error)
}

type UnitOfWorkFactory interface {
	New(ctx context.Context) (UnitOfWork, error)
}

type UnitOfWork interface {
	GameRepository() GameRepository
	WordRepository() WordRepository

	Rollback() error
	Commit() error
}
