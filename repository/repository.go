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
	GameIDs(ctx context.Context, userID string) ([]string, error)
}

type AddTurnParams struct {
	GameID   string
	TellerID string
	OptionA  string
	OptionB  string
	OptionC  string
}

var ErrLineStored = errors.New("line is stored already")

type GameRepository interface {
	FindByID(ctx context.Context, id string) (model.Game, error)
	Create(ctx context.Context, listID string, rounds int, pace string) (model.Game, error)
	AddPlayer(ctx context.Context, gameID string, userID string) error
	SetPlayerState(ctx context.Context, gameID string, userID string, state model.PlayerState) error
	GetPlayers(ctx context.Context, gameID string) ([]model.Player, error)
	SetFreeAvatar(ctx context.Context, userID, avatar string) error
	SetRoundsMissed(ctx context.Context, gameID, userID string, rounds int) error

	GetLatestTurn(ctx context.Context, gameID string) (model.GameTurn, error)
	AddReaction(ctx context.Context, turnID, playerID string) error
	CountReactions(ctx context.Context, gameID string) (map[string]int, error)
	GetTurnBefore(ctx context.Context, turn model.GameTurn) (model.PlayedTurn, error)
	GetPlayedTurns(ctx context.Context, gameID string) ([]model.PlayedTurn, error)
	AddTurn(ctx context.Context, params AddTurnParams) (model.GameTurn, error)
	SetTurnWord(ctx context.Context, turnID string, wordID string) error
	AutoPickWord(ctx context.Context, turnID string, wordID string) error
	AppendTurnHint(ctx context.Context, turnID string, emoji string, limit int) (bool, error)
	UndoTurnHint(ctx context.Context, turnID string) (bool, error)
	ClearTurnHint(ctx context.Context, turnID string) (bool, error)
	EndTurn(ctx context.Context, turnID string) error
	CutTurn(ctx context.Context, turnID, reason string, evenIfCleared bool) (bool, error)
	CountTurnsByTeller(ctx context.Context, gameID string) (map[string]int, error)
	StartGame(ctx context.Context, gameID string) error
	FinishGame(ctx context.Context, gameID string) error
	SetNextGame(ctx context.Context, gameID, nextGameID string) (bool, error)
	GetMessages(ctx context.Context, gameID string) ([]model.Message, error)
	SendMessage(ctx context.Context, gameID string, turnID string, userID string, content string) (model.Message, error)

	GetScores(ctx context.Context, gameID string) ([]model.Score, error)
	AddScore(ctx context.Context, gameID string, userID string, messageID string, turnID string, score int) error
}

type WordRepository interface {
	GetLists(ctx context.Context) ([]model.WordList, error)
	CreatePrivateList(ctx context.Context, words []string) (listID string, err error)
	GetWordsToOffer(ctx context.Context, listID, gameID string) ([]model.Word, error)
	FindByID(ctx context.Context, id string) (model.Word, error)

	AllLists(ctx context.Context) ([]model.WordList, error)
	FindList(ctx context.Context, id string) (model.WordList, error)
	ListWords(ctx context.Context, listID string) ([]model.Word, error)
	CreateList(ctx context.Context, title string) (listID string, err error)
	UpdateList(ctx context.Context, id, title string, hidden bool) error
	AddWords(ctx context.Context, listID string, words []string) (wordIDs []string, err error)
	UpdateWord(ctx context.Context, id, word string, hidden bool) error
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
