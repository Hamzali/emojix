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
	absent := []string{}
	for _, p := range seated {
		if !slices.Contains(connected, p.ID) {
			absent = append(absent, p.ID)
		}
	}

	if len(absent) > 0 {
		go func() {
			<-e.clock.After(e.timings.Rejoin)
			for _, id := range absent {
				// No-op for those who reconnected meanwhile.
				if err := e.KickInactiveUser(context.Background(), gameID, id); err != nil {
					log.Printf("failed to free the seat of an absent player: %v", err)
				}
			}
		}()
	}
	if len(seated)-len(absent) >= minPlayersToStart {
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
	// The loop goes first because newGameTurn seats the turn in it.
	e.gameLoop.Start(context.Background(), gameID, e.timings.Turn, e.timings.Pick)
	if err := e.newGameTurn(ctx, e.gameRepo, gameID, game.ListID); err != nil {
		log.Printf("tryStartGame newGameTurn: %v", err)
		e.gameLoop.StopGame(gameID)
		return
	}
	e.gameNotifier.PubAll(gameID, &NewTurnNotification{})
}
