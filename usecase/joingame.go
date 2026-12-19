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
	ctx = context.WithoutCancel(ctx) // see "Disconnects" in access.go
	// TODO: in the future there can be multiple users joined the game but only 10 of them can be active at the same time
	// this repository call only get full list of players who joined the game, after addign activity logic with realtime features
	// update this call as well
	player, err := e.userRepo.FindByID(ctx, userID)
	if err != nil {
		return err
	}

	// Read the roster and take the seat in one transaction: simultaneous joins
	// must not seat a player twice or go over the room capacity.
	uow, err := e.unitOfWorkFactory.New(ctx)
	if err != nil {
		return err
	}
	defer uow.Rollback()
	gameRepo := uow.GameRepository()

	players, err := gameRepo.GetPlayers(ctx, gameID)
	if err != nil {
		return err
	}

	game, err := gameRepo.FindByID(ctx, gameID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrGameNotFound
	}
	if err != nil {
		return err
	}
	if !game.FinishedAt.IsZero() {
		return nil // nothing to join, the final screen is open to everyone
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
		err = gameRepo.SetPlayerState(ctx, gameID, player.ID, model.ActivePlayerState)
	} else {
		err = gameRepo.AddPlayer(ctx, gameID, player.ID)
	}

	if err != nil {
		return err
	}
	turns, err := gameRepo.CountTurnsByTeller(ctx, gameID)
	if err != nil {
		return err
	}
	if err := gameRepo.SetRoundsMissed(ctx, gameID, player.ID, roundsMissed(player.ID, players, activePlayers, turns)); err != nil {
		return err
	}
	if err := uow.Commit(); err != nil {
		return err
	}

	// First/second seat may unstick a waiting room or resume a paused game.
	e.tryStartGame(ctx, gameID)

	e.gameNotifier.Pub(gameID, player.ID, &GameJoinNotification{})

	return nil
}
