package usecase

import (
	"context"
	"emojix/model"
	"emojix/repository"
	"errors"
	mathRand "math/rand"
	"slices"
)

var (
	ErrInvalidAvatar = errors.New("avatar is not in the set")
	ErrAvatarTaken   = errors.New("avatar is used in a game of the player")
)

type Avatar struct {
	ID   string
	Name string
}

var Avatars = []Avatar{
	{"jole", "Jöle"}, {"limon", "Limon"}, {"boncuk", "Boncuk"}, {"pofuduk", "Pofuduk"},
	{"yayli", "Yaylı"}, {"kopru", "Köprü"}, {"karpuz", "Karpuz"}, {"zipzip", "Zıpzıp"},
	{"komur", "Kömür"}, {"tost", "Tost"}, {"ponpon", "Ponpon"}, {"corap", "Çorap"},
}

func IsAvatar(id string) bool {
	return slices.ContainsFunc(Avatars, func(a Avatar) bool { return a.ID == id })
}

func randomAvatar() string {
	return Avatars[mathRand.Intn(len(Avatars))].ID
}

func freeAvatar(own string, everyone, seated []string) string {
	for _, taken := range [][]string{everyone, seated} {
		if !slices.Contains(taken, own) {
			return own
		}
		free := slices.DeleteFunc(slices.Clone(Avatars), func(a Avatar) bool { return slices.Contains(taken, a.ID) })
		if len(free) > 0 {
			return free[mathRand.Intn(len(free))].ID
		}
	}
	return own
}

func (e *emojixUsecase) avatarsAround(ctx context.Context, games repository.GameRepository, userID string) (avatars []string, err error) {
	for _, gameID := range e.seats.gamesOf(userID) {
		game, err := games.FindByID(ctx, gameID)
		if err != nil {
			return nil, err
		}
		if !game.FinishedAt.IsZero() {
			continue
		}
		players, err := games.GetPlayers(ctx, gameID)
		if err != nil {
			return nil, err
		}
		avatars = append(avatars, avatarsOfOthers(e.filterActivePlayers(players), userID)...)
	}
	return avatars, nil
}

func avatarsOfOthers(players []model.Player, userID string) (avatars []string) {
	for _, p := range players {
		if p.ID != userID {
			avatars = append(avatars, p.Avatar)
		}
	}
	return avatars
}
