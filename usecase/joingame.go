package usecase

import (
	"context"
	"database/sql"
	"emojix/model"
	"errors"
)

const maxRoomCapacity = 10

var ErrJoinGameUserAlreadyJoined = errors.New("already joined")
var ErrJoinGameRoomFull = errors.New("room is full")

func (e *emojixUsecase) JoinGame(ctx context.Context, gameID string, userID string) error {
	ctx = context.WithoutCancel(ctx)
	e.avatarMu.Lock()
	defer e.avatarMu.Unlock()
	user, err := e.userRepo.FindByID(ctx, userID)
	if err != nil {
		return err
	}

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
		return nil
	}

	seated := e.filterActivePlayers(players)
	if e.isPlayerInGame(userID, seated) == nil {
		return ErrJoinGameUserAlreadyJoined
	}
	if len(seated) >= maxRoomCapacity {
		return ErrJoinGameRoomFull
	}

	if playedBefore := e.isPlayerInGame(userID, players) == nil; playedBefore {
		err = gameRepo.SetPlayerState(ctx, gameID, userID, model.ActivePlayerState)
	} else {
		err = gameRepo.AddPlayer(ctx, gameID, userID)
	}
	if err != nil {
		return err
	}

	turns, err := gameRepo.CountTurnsByTeller(ctx, gameID)
	if err != nil {
		return err
	}
	if err := gameRepo.SetRoundsMissed(ctx, gameID, userID, roundsMissed(userID, players, seated, turns)); err != nil {
		return err
	}
	elsewhere, err := e.avatarsAround(ctx, gameRepo, userID)
	if err != nil {
		return err
	}
	avatar := freeAvatar(user.Avatar, append(elsewhere, avatarsOfOthers(players, userID)...), avatarsOfOthers(seated, userID))
	if avatar != user.Avatar {
		if err := gameRepo.SetAvatar(ctx, userID, avatar); err != nil {
			return err
		}
	}
	if err := uow.Commit(); err != nil {
		return err
	}

	if avatar != user.Avatar {
		for _, other := range e.seats.gamesOf(userID) {
			e.gameNotifier.PubAll(other, ProfileChanged)
		}
	}
	e.seatAbsent(seat{gameID, userID})

	e.tryStartGame(gameID)

	e.gameNotifier.Pub(gameID, userID, Joined)

	return nil
}
