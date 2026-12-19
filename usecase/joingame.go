package usecase

import (
	"context"
	"database/sql"
	"emojix/model"
	"errors"
)

var maxRoomCapacity = 10

var ErrJoinGameUserAlreadyJoined = errors.New("already joined")
var ErrJoinGameRoomFull = errors.New("room is full")

type GameJoinNotification struct{}

func (gmn *GameJoinNotification) GetType() string { return "join" }
func (gmn *GameJoinNotification) GetData() string { return "" }

func (e *emojixUsecase) JoinGame(ctx context.Context, gameID string, userID string) error {
	// What gets stored must also be announced: finish even if the request is aborted.
	ctx = context.WithoutCancel(ctx)
	// TODO: in the future there can be multiple users joined the game but only 10 of them can be active at the same time
	// this repository call only get full list of players who joined the game, after addign activity logic with realtime features
	// update this call as well
	player, err := e.userRepo.FindByID(ctx, userID)
	if err != nil {
		return err
	}

	players, err := e.gameRepo.GetPlayers(ctx, gameID)
	if err != nil {
		return err
	}

	// Every game has its creator as a player, so no players: maybe no game.
	if len(players) == 0 {
		if _, err := e.gameRepo.FindByID(ctx, gameID); errors.Is(err, sql.ErrNoRows) {
			return ErrGameNotFound
		} else if err != nil {
			return err
		}
	}

	activePlayers := []model.Player{}
	prevInactiveUser := false
	for _, p := range players {
		if p.State == model.ActivePlayerState {
			activePlayers = append(activePlayers, p)
		}

		if p.ID == player.ID && p.State == model.InactivePlayerState {
			prevInactiveUser = true
		}
		if p.ID == player.ID && p.State == model.ActivePlayerState {
			return ErrJoinGameUserAlreadyJoined
		}
	}

	if len(activePlayers) >= maxRoomCapacity {
		return ErrJoinGameRoomFull
	}

	if prevInactiveUser {
		err = e.gameRepo.SetPlayerState(ctx, gameID, player.ID, model.ActivePlayerState)
	} else {
		err = e.gameRepo.AddPlayer(ctx, gameID, player.ID)
	}

	if err != nil {
		return err
	}

	// First/second seat may unstick a waiting room or resume a paused game.
	e.tryStartGame(ctx, gameID)

	e.gameNotifier.Pub(gameID, player.ID, &GameJoinNotification{})

	return nil
}
