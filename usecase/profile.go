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
	ErrInvalidAvatar = errors.New("avatar is not in the set")
	ErrProfileLocked = errors.New("profile cannot change during a turn")
	ErrNicknameTaken = errors.New("nickname is used in a game of the player")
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
	ctx = context.WithoutCancel(ctx) // see "Disconnects" in access.go
	if err := e.limiter.allow(userID, e.clock.Now()); err != nil {
		return err
	}
	nickname, err := CleanNickname(nickname)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(Avatars, func(a Avatar) bool { return a.Emoji == avatar }) {
		return ErrInvalidAvatar
	}

	user, err := e.userRepo.FindByID(ctx, userID)
	if err != nil {
		return err
	}
	if user.Nickname == nickname && user.Avatar == avatar {
		return nil
	}

	// Every game ever joined: dropping out must not lift any of these rules.
	gameIDs, err := e.userRepo.GameIDs(ctx, userID)
	if err != nil {
		return err
	}
	locked := false
	for _, gameID := range gameIDs {
		// Nothing to give away after the end, and its seats stay taken for good,
		// which would reserve the names in it forever.
		if e.isFinished(ctx, gameID) {
			continue
		}
		gameLocked, err := e.profileLocked(ctx, gameID, userID)
		if err != nil {
			return err
		}
		locked = locked || gameLocked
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
	if locked {
		return ErrProfileLocked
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

// profileLocked reports whether the game has a word to give away through a name:
// for everyone while it is being guessed (a guesser could rename to the answer
// and then solve it), and for the teller from the moment they see the options.
func (e *emojixUsecase) profileLocked(ctx context.Context, gameID, userID string) (bool, error) {
	turn, err := e.gameRepo.GetLatestTurn(ctx, gameID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if turn.WordID == "" {
		return turn.TellerID == userID && turn.EndedAt.IsZero() && !e.clock.Now().After(turn.CreatedAt.Add(e.timings.Pick)), nil
	}
	return !e.turnOver(turn), nil
}

// isNameTaken reports whether someone else in the game goes by nickname, even
// if they left: their chat lines are still there. Deserted games don't count.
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

// withDisplayNames returns the players with repeated nicknames numbered:
// "Ada", "Ada (2)". Whoever joined first keeps the plain name. Pass everyone who
// ever joined, so a number does not move when somebody leaves. CleanNickname
// refuses names ending in a number like that, so the results are unique.
func withDisplayNames(players []model.Player) []model.Player {
	named := slices.Clone(players)
	order := make([]*model.Player, len(named))
	for i := range named {
		order[i] = &named[i]
	}
	slices.SortStableFunc(order, func(a, b *model.Player) int {
		return a.JoinedAt.Compare(b.JoinedAt)
	})

	count := map[string]int{}
	for _, p := range order {
		key := nameKey(p.Nickname)
		count[key]++
		if count[key] > 1 {
			p.Nickname = fmt.Sprintf("%s (%d)", p.Nickname, count[key])
		}
	}
	return named
}
