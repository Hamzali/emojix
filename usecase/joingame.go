package usecase

import (
	"context"
	"database/sql"
	"emojix/model"
	"errors"
	mathRand "math/rand"
	"slices"
)

const maxRoomCapacity = 10

var ErrJoinGameUserAlreadyJoined = errors.New("already joined")
var ErrJoinGameRoomFull = errors.New("room is full")

type GameJoinNotification struct{}

func (gmn *GameJoinNotification) GetType() string { return "join" }
func (gmn *GameJoinNotification) GetData() string { return "" }

func (e *emojixUsecase) JoinGame(ctx context.Context, gameID string, userID string) error {
	ctx = context.WithoutCancel(ctx)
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
	if avatar, ok := freeAvatar(user, players); ok {
		if err := gameRepo.SetFreeAvatar(ctx, userID, avatar); err != nil {
			return err
		}
	}
	if err := uow.Commit(); err != nil {
		return err
	}

	e.seatAbsent(seat{gameID, userID})

	e.tryStartGame(ctx, gameID)

	e.gameNotifier.Pub(gameID, userID, &GameJoinNotification{})

	return nil
}

func freeAvatar(user model.User, players []model.Player) (string, bool) {
	taken := map[string]bool{}
	for _, p := range players {
		if p.ID != user.ID {
			taken[p.Avatar] = true
		}
	}
	if !taken[user.Avatar] {
		return "", false
	}
	free := slices.DeleteFunc(slices.Clone(Avatars), func(a Avatar) bool { return taken[a.Emoji] })
	if len(free) == 0 {
		return "", false
	}
	return free[mathRand.Intn(len(free))].Emoji, true
}
