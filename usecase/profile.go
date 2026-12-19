package usecase

import (
	"context"
	"database/sql"
	"emojix/model"
	"emojix/repository"
	"errors"
	"fmt"
	mathRand "math/rand"
	"slices"
	"strings"
)

// ProfileUsecase lets players choose how others see them.
type ProfileUsecase interface {
	// UpdateProfile validates and saves the name and avatar, then tells the
	// games the user is playing in.
	UpdateProfile(ctx context.Context, userID, nickname, avatar string) error
	// GamePlayer returns a player, past or present, as the room sees them: the
	// nickname carries a suffix when someone else in the game has the same one.
	GamePlayer(ctx context.Context, gameID, userID string) (model.Player, error)
}

var (
	ErrInvalidAvatar = errors.New("Pick one of the avatars.")
	ErrTellerProfile = errors.New("You're the teller right now. Change this after your turn.")
)

type Avatar struct {
	Emoji string
	Label string // for screen readers
}

// Avatars is the curated set players choose from. Keep 🙂: it is the default
// the migration gave to existing users.
var Avatars = []Avatar{
	{"🙂", "Smile"}, {"😎", "Sunglasses"}, {"🤓", "Nerd"}, {"🥳", "Party"},
	{"🤠", "Cowboy"}, {"😜", "Wink"}, {"🤖", "Robot"}, {"👻", "Ghost"},
	{"👽", "Alien"}, {"🤡", "Clown"}, {"🐱", "Cat"}, {"🐶", "Dog"},
	{"🦊", "Fox"}, {"🐻", "Bear"}, {"🐼", "Panda"}, {"🐨", "Koala"},
	{"🐯", "Tiger"}, {"🦁", "Lion"}, {"🐸", "Frog"}, {"🐵", "Monkey"},
	{"🐧", "Penguin"}, {"🦉", "Owl"}, {"🦄", "Unicorn"}, {"🐙", "Octopus"},
}

func randomAvatar() string {
	return Avatars[mathRand.Intn(len(Avatars))].Emoji
}

// ProfileNotification tells a room that someone's name or avatar changed.
type ProfileNotification struct{}

func (n *ProfileNotification) GetType() string { return "profile" }
func (n *ProfileNotification) GetData() string { return "" }

func (e *emojixUsecase) UpdateProfile(ctx context.Context, userID, nickname, avatar string) error {
	nickname, err := CleanNickname(nickname)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(Avatars, func(a Avatar) bool { return a.Emoji == avatar }) {
		return ErrInvalidAvatar
	}

	gameIDs, err := e.userRepo.ActiveGameIDs(ctx, userID)
	if err != nil {
		return err
	}
	for _, gameID := range gameIDs {
		telling, err := e.isTelling(ctx, gameID, userID)
		if err != nil {
			return err
		}
		if telling {
			return ErrTellerProfile
		}
	}

	err = e.userRepo.CreateOrUpdate(ctx, userID, repository.UserCreateOrUpdateParams{Nickname: nickname, Avatar: avatar})
	if err != nil {
		return err
	}
	for _, gameID := range gameIDs {
		go e.gameNotifier.PubAll(gameID, &ProfileNotification{})
	}
	return nil
}

// isTelling reports whether the user is the teller of a running turn. Tellers
// may only send emoji, so a rename must not become a way to write the word.
func (e *emojixUsecase) isTelling(ctx context.Context, gameID, userID string) (bool, error) {
	turn, err := e.gameRepo.GetLatestTurn(ctx, gameID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil || turn.TellerID != userID {
		return false, err
	}
	end := turn.StartedAt.Add(e.timings.Turn)
	if turn.WordID == "" {
		end = turn.CreatedAt.Add(e.timings.Pick)
	}
	return e.clock.Now().Before(end), nil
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

// withDisplayNames returns the players with repeated nicknames numbered:
// "Ada", "Ada (2)". Whoever joined first keeps the plain name. Pass everyone who
// ever joined, so a suffix does not move when somebody leaves.
func withDisplayNames(players []model.Player) []model.Player {
	named := slices.Clone(players)
	order := make([]int, len(named))
	chosen := map[string]bool{} // names players picked themselves
	for i, p := range named {
		order[i] = i
		chosen[nameKey(p.Nickname)] = true
	}
	slices.SortStableFunc(order, func(a, b int) int {
		return named[a].JoinedAt.Compare(named[b].JoinedAt)
	})

	used := map[string]bool{}
	for _, i := range order {
		name := named[i].Nickname
		for n := 2; used[nameKey(name)] || (n > 2 && chosen[nameKey(name)]); n++ {
			name = fmt.Sprintf("%s (%d)", named[i].Nickname, n)
		}
		used[nameKey(name)] = true
		named[i].Nickname = name
	}
	return named
}

// nameKey is equal for names that look alike: it ignores case and the joiners
// CleanNickname allows.
func nameKey(name string) string {
	name = strings.Map(func(r rune) rune {
		if r == zwj || r == zwnj || r == emojiSelector {
			return -1
		}
		return r
	}, name)
	return strings.ToLower(name)
}
