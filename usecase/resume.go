package usecase

import (
	"context"
	"errors"
	"log"
	"slices"
)

// SyncEvent is the first event of every GameUpdates stream. It means "you are
// subscribed now": anything that changed before it has to be reloaded.
const SyncEvent = "sync"

// ErrFellBehind ends a GameUpdates stream whose client stopped keeping up and
// missed events. The client recovers by reconnecting.
var ErrFellBehind = errors.New("client fell behind on game updates")

// GamePausedNotification tells clients that the game waits for players again.
type GamePausedNotification struct{}

func (n *GamePausedNotification) GetType() string { return "paused" }
func (n *GamePausedNotification) GetData() string { return "" }

// ResyncNotification makes every page reload.
type ResyncNotification struct{}

func (n *ResyncNotification) GetType() string { return "resync" }
func (n *ResyncNotification) GetData() string { return "" }

// pauseGame stops the game until tryStartGame finds enough players again.
// Callers hold startMu.
func (e *emojixUsecase) pauseGame(gameID string) {
	e.gameLoop.StopGame(gameID)
	e.gameNotifier.PubAll(gameID, &GamePausedNotification{})
}

// playerConnected runs on every new event stream. After a server restart the
// stored seats say nothing about who is still there, so it resumes the game
// once enough seated players are connected and frees the seats of those who
// don't come back.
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
	// Don't queue every stream behind startMu. Should the game pause just now, this
	// one gets the paused event, reloads and comes back here. Joins have no stream
	// yet, so tryStartGame itself must not skip the lock.
	if present >= minPlayersToStart && !e.gameLoop.Running(gameID) {
		e.tryStartGame(ctx, gameID)
	}
}

// tryStartGame starts the loop + first turn when enough players are seated and
// no loop is running yet. Safe to call on every join and reconnect.
func (e *emojixUsecase) tryStartGame(ctx context.Context, gameID string) {
	// The game belongs to everyone: don't abort it if this one request goes away.
	ctx = context.WithoutCancel(ctx)

	e.startMu.Lock()
	defer e.startMu.Unlock()
	if e.gameLoop.Running(gameID) {
		return
	}
	players, err := e.gameRepo.GetPlayers(ctx, gameID)
	if err != nil {
		log.Printf("tryStartGame GetPlayers: %v", err)
		return
	}
	if len(e.filterActivePlayers(players)) < minPlayersToStart {
		return
	}
	game, err := e.gameRepo.FindByID(ctx, gameID)
	if err != nil {
		log.Printf("tryStartGame FindByID: %v", err)
		return
	}
	if !game.FinishedAt.IsZero() {
		return
	}
	// The loop goes first because newGameTurn seats the turn in it.
	e.gameLoop.Start(context.Background(), gameID, e.timings.Turn, e.timings.Pick)
	err = e.newGameTurn(ctx, e.gameRepo, game)
	if errors.Is(err, errGameOver) {
		if err = e.finishGame(ctx, gameID); err == nil {
			return
		}
	}
	if err != nil {
		log.Printf("tryStartGame newGameTurn: %v", err)
		e.gameLoop.StopGame(gameID)
		return
	}
	e.gameNotifier.PubAll(gameID, &NewTurnNotification{})
}
