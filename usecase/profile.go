package usecase

import (
	"context"
	"database/sql"
	"emojix/model"
	"emojix/repository"
	"errors"
	"fmt"
	"slices"
)

var (
	ErrProfileLocked = errors.New("profile cannot change during a turn")
	ErrNicknameTaken = errors.New("nickname is used in a game of the player")
)

func (e *emojixUsecase) UpdateProfile(ctx context.Context, userID, nickname, avatar string) error {
	ctx = context.WithoutCancel(ctx)
	e.avatarMu.Lock()
	defer e.avatarMu.Unlock()
	if err := e.actionLimiter.allow(userID, e.clock.Now()); err != nil {
		return err
	}
	nickname, err := CleanNickname(nickname)
	if err != nil {
		return err
	}
	if !IsAvatar(avatar) {
		return ErrInvalidAvatar
	}

	user, err := e.userRepo.FindByID(ctx, userID)
	if err != nil {
		return err
	}
	if user.Nickname == nickname && user.Avatar == avatar {
		return nil
	}

	if avatar != user.Avatar {
		taken, err := e.avatarsAround(ctx, e.gameRepo, userID)
		if err != nil {
			return err
		}
		if slices.Contains(taken, avatar) {
			return ErrAvatarTaken
		}
	}

	gameIDs, err := e.userRepo.GameIDs(ctx, userID)
	if err != nil {
		return err
	}
	anyFrozen := false
	for _, gameID := range gameIDs {
		if e.isFinished(ctx, gameID) {
			continue
		}
		frozen, err := e.profileFrozen(ctx, gameID, userID)
		if err != nil {
			return err
		}
		anyFrozen = anyFrozen || frozen
		if nickname == user.Nickname {
			continue
		}
		taken, err := e.isNameTaken(ctx, gameID, userID, nickname)
		if err != nil {
			return err
		}
		if taken {
			return ErrNicknameTaken
		}
	}
	if anyFrozen {
		return ErrProfileLocked
	}

	err = e.userRepo.CreateOrUpdate(ctx, userID, repository.UserCreateOrUpdateParams{Nickname: nickname, Avatar: avatar})
	if err != nil {
		return err
	}
	for _, gameID := range gameIDs {
		e.gameNotifier.PubAll(gameID, ProfileChanged)
	}
	return nil
}

func (e *emojixUsecase) profileFrozen(ctx context.Context, gameID, userID string) (bool, error) {
	turn, err := e.gameRepo.GetLatestTurn(ctx, gameID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if turn.WordID == "" {
		return turn.TellerID == userID && turn.EndedAt.IsZero() && !e.pickExpired(turn), nil
	}
	return !e.turnOver(turn), nil
}

func (e *emojixUsecase) isNameTaken(ctx context.Context, gameID, userID, nickname string) (bool, error) {
	players, err := e.gameRepo.GetPlayers(ctx, gameID)
	if err != nil || len(e.filterActivePlayers(players)) == 0 {
		return false, err
	}
	return slices.ContainsFunc(players, func(p model.Player) bool {
		return p.ID != userID && nameKey(p.Nickname) == nameKey(nickname)
	}), nil
}

func (e *emojixUsecase) GamePlayer(ctx context.Context, gameID, userID string) (model.Player, error) {
	players, err := e.gameRepo.GetPlayers(ctx, gameID)
	if err != nil {
		return model.Player{}, err
	}
	return findPlayer(withDisplayNames(players), userID)
}

func findPlayer(players []model.Player, userID string) (model.Player, error) {
	for _, p := range players {
		if p.ID == userID {
			return p, nil
		}
	}
	return model.Player{}, ErrUserNotInGame
}

func withDisplayNames(players []model.Player) []model.Player {
	named := byJoinOrder(players)
	count := map[string]int{}
	for i, p := range named {
		key := nameKey(p.Nickname)
		count[key]++
		if count[key] > 1 {
			named[i].Nickname = fmt.Sprintf("%s (%d)", p.Nickname, count[key])
		}
	}
	return named
}
