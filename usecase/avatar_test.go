package usecase_test

import (
	"emojix/model"
	"emojix/repository"
	"emojix/service"
	"emojix/service/servicetest"
	"emojix/usecase"
	"errors"
	"fmt"
	"sync"
	"testing"
)

func (tb *table) newcomer(t *testing.T, id, avatar string) {
	t.Helper()
	err := repository.NewUserRepository(tb.db).CreateOrUpdate(ctx, id, repository.UserCreateOrUpdateParams{Nickname: id, Avatar: avatar})
	if err != nil {
		t.Fatal(err)
	}
}

func (tb *table) join(t *testing.T, gameID, id string) {
	t.Helper()
	if err := tb.uc.JoinGame(ctx, gameID, id); err != nil {
		t.Fatal(err)
	}
}

func (tb *table) leave(t *testing.T, gameID, id string) {
	t.Helper()
	if err := tb.games.SetPlayerState(ctx, gameID, id, model.InactivePlayerState); err != nil {
		t.Fatal(err)
	}
}

func (tb *table) avatar(t *testing.T, id string) string {
	t.Helper()
	u, err := tb.uc.GetUser(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return u.Avatar
}

func (tb *table) wantDifferentMascots(t *testing.T, when, gameID string, seats int) {
	t.Helper()
	players, err := tb.games.GetPlayers(ctx, gameID)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]string{}
	for _, p := range players {
		if p.State != model.ActivePlayerState {
			continue
		}
		if other := seen[p.Avatar]; other != "" || !usecase.IsAvatar(p.Avatar) {
			t.Errorf("%s: %s is %q, like %q", when, p.ID, p.Avatar, other)
		}
		seen[p.Avatar] = p.ID
	}
	if len(seen) != seats {
		t.Errorf("%s: %d different mascots, want %d", when, len(seen), seats)
	}
}

func TestEverybodyInARoomIsAnotherMascot(t *testing.T) {
	tb := newTable(t, "Heat")
	tb.newcomer(t, "host", "limon")
	game, err := tb.uc.InitGame(ctx, "host", "l")
	if err != nil {
		t.Fatal(err)
	}
	guests := []string{}
	for i := range 9 {
		id := fmt.Sprint("guest", i)
		guests = append(guests, id)
		tb.newcomer(t, id, "limon")
		tb.join(t, game.ID, id)
	}
	tb.wantDifferentMascots(t, "full room", game.ID, 10)
	if got := tb.avatar(t, "host"); got != "limon" {
		t.Errorf("the host was there first and became %s", got)
	}

	for i, id := range guests[:5] {
		tb.leave(t, game.ID, id)
		late := fmt.Sprint("late", i)
		tb.newcomer(t, late, tb.avatar(t, id))
		tb.join(t, game.ID, late)
		tb.wantDifferentMascots(t, "after "+late, game.ID, 10)
	}
	for i, id := range guests[:5] {
		tb.leave(t, game.ID, fmt.Sprint("late", i))
		tb.join(t, game.ID, id)
		tb.wantDifferentMascots(t, "back is "+id, game.ID, 10)
	}
}

func TestJoinGame_KeepsAMascotThatIsFree(t *testing.T) {
	tb := newTable(t, "Heat")
	tb.newcomer(t, "ann", "limon")
	tb.newcomer(t, "bob", "tost")
	tb.newcomer(t, "cem", "karpuz")
	tb.newcomer(t, "fay", "corap")
	tb.join(t, tb.gameID, "fay")
	if got := tb.avatar(t, "fay"); got != "corap" {
		t.Errorf("fay became %s", got)
	}
	tb.leave(t, tb.gameID, "cem")
	tb.newcomer(t, "gus", "karpuz")
	tb.join(t, tb.gameID, "gus")
	tb.join(t, tb.gameID, "cem")
	if got := tb.avatar(t, "cem"); got != "karpuz" {
		t.Errorf("cem was away and came back as %s", got)
	}
}

func TestMascotIsFreeInBothGamesOfAPlayer(t *testing.T) {
	tb := newTable(t, "Heat")
	told := make(chan string, 10)
	tb.uc = usecase.NewEmojixUsecase(repository.NewUserRepository(tb.db), tb.games, repository.NewWordRepository(tb.db),
		repository.NewUnitOfWorkFactory(tb.db), &servicetest.MockGameNotifier{
			PubAllMock: func(gameID string, n service.GameNotification) { told <- gameID + " " + n.EventName() },
		}, &servicetest.MockGameLoop{RunningMock: func(string) bool { return true }}, tb.clock)

	room := func(host string, guests ...string) string {
		t.Helper()
		game, err := tb.uc.InitGame(ctx, host, "l")
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range guests {
			tb.join(t, game.ID, id)
		}
		return game.ID
	}
	for i, a := range usecase.Avatars {
		tb.newcomer(t, fmt.Sprint("p", i), a.ID)
	}
	first := room("p0", "p1", "p2", "p3", "p4", "p5")
	tb.newcomer(t, "twin", usecase.Avatars[0].ID)
	second := room("twin", "p6", "p7", "p8", "p9")

	tb.join(t, second, "p0")
	if got := tb.avatar(t, "p0"); got != usecase.Avatars[10].ID && got != usecase.Avatars[11].ID {
		t.Errorf("p0 became %s, which is taken in one of the games", got)
	}
	tb.wantDifferentMascots(t, "first game", first, 6)
	tb.wantDifferentMascots(t, "second game", second, 6)
	if len(told) != 1 || <-told != first+" profile" {
		t.Error("the first game was not told about the new mascot")
	}

	become := func(avatar string) error { return tb.uc.UpdateProfile(ctx, "p0", "p0", avatar) }
	for _, taken := range []string{usecase.Avatars[1].ID, usecase.Avatars[6].ID} {
		if err := become(taken); !errors.Is(err, usecase.ErrAvatarTaken) {
			t.Errorf("becoming %s, taken in a game: %v", taken, err)
		}
	}
	if err := become(usecase.Avatars[0].ID); !errors.Is(err, usecase.ErrAvatarTaken) {
		t.Errorf("becoming the twin of another: %v", err)
	}

	tb.leave(t, first, "p1")
	if err := become(usecase.Avatars[1].ID); err != nil {
		t.Errorf("becoming the mascot of somebody who left: %v", err)
	}
	if err := tb.games.FinishGame(ctx, first); err != nil {
		t.Fatal(err)
	}
	if err := become(usecase.Avatars[2].ID); err != nil {
		t.Errorf("becoming a mascot of a finished game: %v", err)
	}
}

func TestGameForgottenAtARestartHoldsNoMascots(t *testing.T) {
	tb := newTable(t, "Heat")
	tb.newcomer(t, "bob", "tost")
	tb.newcomer(t, "cem", "karpuz")
	if err := tb.uc.UpdateProfile(ctx, "cem", "cem", "tost"); !errors.Is(err, usecase.ErrAvatarTaken) {
		t.Fatalf("before the restart: %v", err)
	}
	restarted := usecase.NewEmojixUsecase(repository.NewUserRepository(tb.db), tb.games, nil, nil,
		&servicetest.MockGameNotifier{}, &servicetest.MockGameLoop{}, tb.clock)
	if err := restarted.UpdateProfile(ctx, "cem", "cem", "tost"); err != nil {
		t.Errorf("after the restart: %v", err)
	}
}

func TestMascotWantedByAllAtOnceGoesToOne(t *testing.T) {
	tb := newTable(t, "Heat")
	for i := range 20 {
		host, guest, late := fmt.Sprint("host", i), fmt.Sprint("guest", i), fmt.Sprint("late", i)
		tb.newcomer(t, host, "jole")
		tb.newcomer(t, guest, "limon")
		tb.newcomer(t, late, "corap")
		game, err := tb.uc.InitGame(ctx, host, "l")
		if err != nil {
			t.Fatal(err)
		}
		tb.join(t, game.ID, guest)

		var all sync.WaitGroup
		for _, id := range []string{host, guest} {
			all.Go(func() {
				if err := tb.uc.UpdateProfile(ctx, id, id, "corap"); err != nil && !errors.Is(err, usecase.ErrAvatarTaken) {
					t.Error(err)
				}
			})
		}
		all.Go(func() {
			if err := tb.uc.JoinGame(ctx, game.ID, late); err != nil {
				t.Error(err)
			}
		})
		all.Wait()
		tb.wantDifferentMascots(t, fmt.Sprint("try ", i), game.ID, 3)
	}
}
