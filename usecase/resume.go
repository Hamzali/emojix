package usecase

import (
	"context"
	"errors"
	"log"
	"slices"
)

const SyncEvent = "sync"

var ErrFellBehind = errors.New("client fell behind on game updates")

type GamePausedNotification struct{}

func (n *GamePausedNotification) GetType() string { return "paused" }
func (n *GamePausedNotification) GetData() string { return "" }

type ResyncNotification struct{}

func (n *ResyncNotification) GetType() string { return "resync" }
func (n *ResyncNotification) GetData() string { return "" }

func (e *emojixUsecase) pauseGameLocked(gameID string) {
	e.gameLoop.StopGame(gameID)
	e.gameNotifier.PubAll(gameID, &GamePausedNotification{})
}

func (e *emojixUsecase) playerConnected(ctx context.Context, gameID string) {
	players, err := e.gameRepo.GetPlayers(ctx, gameID)
	if err != nil {
		log.Printf("playerConnected GetPlayers: %v", err)
		return
	}
	seated := e.filterActivePlayers(players)
	if len(seated) == 0 {
		return
	}

	connected := e.gameNotifier.Subs(gameID)
	present := 0
	for _, p := range seated {
		if slices.Contains(connected, p.ID) {
			present++
		} else {
			e.seatAbsent(seat{gameID, p.ID})
		}
	}
	if present >= minPlayersToStart && !e.gameLoop.Running(gameID) {
		e.tryStartGame(ctx, gameID)
	}
}

func (e *emojixUsecase) tryStartGame(ctx context.Context, gameID string) {
	ctx = context.WithoutCancel(ctx)

	e.startMu.Lock()
	defer e.startMu.Unlock()
	if err := e.startLoopLocked(ctx, gameID); err != nil {
		log.Printf("tryStartGame: %v", err)
	}
}

func (e *emojixUsecase) startLoopLocked(ctx context.Context, gameID string) error {
	if e.gameLoop.Running(gameID) {
		return nil
	}
	players, err := e.gameRepo.GetPlayers(ctx, gameID)
	if err != nil {
		return err
	}
	if len(e.filterActivePlayers(players)) < minPlayersToStart {
		return nil
	}
	game, err := e.gameRepo.FindByID(ctx, gameID)
	if err != nil {
		return err
	}
	if game.StartedAt.IsZero() || !game.FinishedAt.IsZero() {
		return nil
	}
	timings := e.paced(game.Pace)
	e.gameLoop.Start(context.Background(), gameID, timings.Turn, timings.Pick)
	err = e.newGameTurn(ctx, game)
	if errors.Is(err, errGameOver) {
		if err = e.finishGameLocked(ctx, gameID); err == nil {
			return nil
		}
	}
	if err != nil {
		e.gameLoop.StopGame(gameID)
		return err
	}
	e.gameNotifier.PubAll(gameID, &NewTurnNotification{})
	return nil
}
