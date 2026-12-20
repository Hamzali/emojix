package usecase

import (
	"context"
	"database/sql"
	"emojix/model"
	"emojix/service"
	"errors"
	"log"
	mathRand "math/rand"
	"slices"
)

// ErrNeedPlayers is returned when a game is started with too few players.
var ErrNeedPlayers = errors.New("not enough players to start")

// StartGame ends the waiting room. Any seated player may call it. Once the game
// is started, calling it again changes nothing, so double taps are harmless.
func (e *emojixUsecase) StartGame(ctx context.Context, gameID, userID string) error {
	ctx = context.WithoutCancel(ctx) // see "Disconnects" in access.go
	e.startMu.Lock()
	defer e.startMu.Unlock()

	game, err := e.gameRepo.FindByID(ctx, gameID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrGameNotFound
	}
	if err != nil {
		return err
	}
	players, err := e.gameRepo.GetPlayers(ctx, gameID)
	if err != nil {
		return err
	}
	seated := e.filterActivePlayers(players)
	if err := e.isPlayerInGame(userID, seated); err != nil {
		return err
	}
	if game.StartedAt.IsZero() {
		if len(seated) < minPlayersToStart {
			return ErrNeedPlayers
		}
		if err := e.gameRepo.StartGame(ctx, gameID); err != nil {
			return err
		}
	}
	return e.startLoop(ctx, gameID)
}

// waitingRoom is what players see before anyone pressed Start.
func (e *emojixUsecase) waitingRoom(game model.Game, currentUserID string, seated []model.Player) model.GameState {
	return model.GameState{
		GameID:        game.ID,
		Rounds:        game.Rounds,
		Pace:          game.Pace,
		CurrentUserID: currentUserID,
		WaitingRoom:   true,
		CanStart:      len(seated) >= minPlayersToStart,
		Leaderboard:   e.buildLeaderboard(currentUserID, "", "", nil, seated),
	}
}

// onPickTimeout runs in the game's loop when the time to pick is over. It picks
// for a teller who is there but undecided; without a pick the turn is skipped.
// The teller may still tap meanwhile: beginTurn lets only the first pick through.
func (e *emojixUsecase) onPickTimeout(ctx context.Context, gameID, turnID string) {
	turn, err := e.gameRepo.GetLatestTurn(ctx, gameID)
	if err != nil {
		log.Printf("failed to pick for the teller: %v", err)
		return
	}
	if turn.ID != turnID || !slices.Contains(e.gameNotifier.Subs(gameID), turn.TellerID) {
		return
	}
	options := []string{turn.OptionA, turn.OptionB, turn.OptionC}
	wordID := options[mathRand.Intn(len(options))]
	err = e.beginTurn(gameID, turn, func() error { return e.gameRepo.AutoPickWord(ctx, turn.ID, wordID) })
	if err != nil && !errors.Is(err, service.ErrTurnOver) {
		log.Printf("failed to pick for the teller: %v", err)
	}
}

// beginTurn runs pick, which stores the word, and starts the guessing time.
func (e *emojixUsecase) beginTurn(gameID string, turn model.GameTurn, pick func() error) error {
	if err := e.gameLoop.BeginTurn(gameID, turn.ID, pick); err != nil {
		return err
	}
	e.watchIdleTeller(gameID, turn)
	e.gameNotifier.PubAll(gameID, &WordPickedNotification{})
	return nil
}
