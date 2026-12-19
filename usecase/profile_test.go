package usecase_test

import (
	"context"
	"database/sql"
	"emojix/model"
	"emojix/repository"
	"emojix/repository/repotest"
	"emojix/service"
	"emojix/service/servicetest"
	"emojix/usecase"
	"errors"
	"testing"
	"time"
)

func TestUpdateProfile(t *testing.T) {
	now := time.Now()

	// setup returns a usecase for a user seated in game g1 with the given turn.
	setup := func(turn model.GameTurn, turnErr error) (usecase.EmojixUsecase, *repotest.MockUserRepository, chan string) {
		mur := &repotest.MockUserRepository{
			CreateOrUpdateMock: func(_ context.Context, id string, p repository.UserCreateOrUpdateParams) error {
				if id != "u1" || p.Nickname != "Ada L" || p.Avatar != "🦊" {
					t.Errorf("saved %q %+v", id, p)
				}
				return nil
			},
			ActiveGameIDsMock: func(context.Context, string) ([]string, error) { return []string{"g1"}, nil },
		}
		mgr := &repotest.MockGameRepository{
			GetLatestTurnMock: func(context.Context, string) (model.GameTurn, error) { return turn, turnErr },
		}
		published := make(chan string, 1)
		mgn := &servicetest.MockGameNotifier{
			PubAllMock: func(gameID string, n service.GameNotification) { published <- gameID + " " + n.GetType() },
		}
		uc := usecase.NewEmojixUsecase(mur, mgr, nil, nil, mgn, &servicetest.MockGameLoop{}, servicetest.NewFakeClock())
		return uc, mur, published
	}

	t.Run("saves the cleaned name and tells every game", func(t *testing.T) {
		uc, _, published := setup(model.GameTurn{}, sql.ErrNoRows)
		if err := uc.UpdateProfile(context.Background(), "u1", " Ada   L ", "🦊"); err != nil {
			t.Fatal(err)
		}
		select {
		case got := <-published:
			if got != "g1 profile" {
				t.Errorf("published %q", got)
			}
		case <-time.After(time.Second):
			t.Fatal("other players were not told")
		}
	})

	t.Run("rejects bad input without saving", func(t *testing.T) {
		for _, tc := range []struct {
			name, avatar string
			want         error
		}{
			{"", "🦊", usecase.ErrNicknameEmpty},
			{"Ada", "💩", usecase.ErrInvalidAvatar},
			{"Ada", "", usecase.ErrInvalidAvatar},
			{"Ada", "<script>", usecase.ErrInvalidAvatar},
		} {
			uc, mur, _ := setup(model.GameTurn{}, sql.ErrNoRows)
			if err := uc.UpdateProfile(context.Background(), "u1", tc.name, tc.avatar); !errors.Is(err, tc.want) {
				t.Errorf("%q %q: err = %v, want %v", tc.name, tc.avatar, err, tc.want)
			}
			if mur.CreateOrUpdateCalled {
				t.Errorf("%q %q: saved invalid profile", tc.name, tc.avatar)
			}
		}
	})

	// The teller may only send emoji; a rename would be a way to write the word.
	t.Run("teller cannot rename while telling", func(t *testing.T) {
		pick, turn := usecase.DefaultTimings.Pick, usecase.DefaultTimings.Turn
		for name, tc := range map[string]struct {
			turn model.GameTurn
			want error
		}{
			"picking":     {model.GameTurn{TellerID: "u1", CreatedAt: now.Add(-pick / 2)}, usecase.ErrTellerProfile},
			"telling":     {model.GameTurn{TellerID: "u1", WordID: "w", CreatedAt: now.Add(-turn), StartedAt: now.Add(-turn / 2)}, usecase.ErrTellerProfile},
			"turn over":   {model.GameTurn{TellerID: "u1", WordID: "w", StartedAt: now.Add(-turn - time.Second)}, nil},
			"pick missed": {model.GameTurn{TellerID: "u1", CreatedAt: now.Add(-pick - time.Second)}, nil},
			"guesser":     {model.GameTurn{TellerID: "u2", WordID: "w", StartedAt: now}, nil},
		} {
			uc, mur, _ := setup(tc.turn, nil)
			if err := uc.UpdateProfile(context.Background(), "u1", "Ada L", "🦊"); !errors.Is(err, tc.want) {
				t.Errorf("%s: err = %v, want %v", name, err, tc.want)
			}
			if mur.CreateOrUpdateCalled != (tc.want == nil) {
				t.Errorf("%s: saved = %v", name, mur.CreateOrUpdateCalled)
			}
		}
	})
}

func TestDuplicateNamesAreDistinguishable(t *testing.T) {
	at := func(n int64) time.Time { return time.UnixMicro(n) }
	players := []model.Player{ // deliberately not in join order
		{ID: "p3", Nickname: "ada", Avatar: "🐸", State: model.ActivePlayerState, JoinedAt: at(3)},
		{ID: "p1", Nickname: "Ada", Avatar: "🦊", State: model.ActivePlayerState, JoinedAt: at(1)},
		{ID: "p2", Nickname: "Ada (2)", Avatar: "🐱", State: model.ActivePlayerState, JoinedAt: at(2)},
		{ID: "p4", Nickname: "Ada", Avatar: "🐶", State: model.InactivePlayerState, JoinedAt: at(4)},
	}
	want := map[string]string{"p1": "Ada", "p2": "Ada (2)", "p3": "ada (3)", "p4": "Ada (4)"}
	mgr := &repotest.MockGameRepository{
		GetPlayersMock: func(context.Context, string) ([]model.Player, error) { return players, nil },
		GetScoresMock:  func(context.Context, string) ([]model.Score, error) { return nil, nil },
		GetLatestTurnMock: func(context.Context, string) (model.GameTurn, error) {
			return model.GameTurn{ID: "t1", WordID: "w1", TellerID: "p3", StartedAt: time.Now()}, nil
		},
		GetMessagesMock: func(context.Context, string) ([]model.Message, error) {
			return []model.Message{{PlayerID: "p4", Content: "bye"}, {PlayerID: "p2", Content: "apple"}}, nil
		},
	}
	mwr := &repotest.MockWordRepository{FindByIDMock: func(context.Context, string) (model.Word, error) {
		return model.Word{ID: "w1", Word: "Apple"}, nil
	}}
	uc := usecase.NewEmojixUsecase(nil, mgr, mwr, nil, nil, &servicetest.MockGameLoop{}, service.NewRealClock())
	ctx := context.Background()

	for id, name := range want {
		p, err := uc.GamePlayer(ctx, "g1", id)
		if err != nil || p.Nickname != name {
			t.Errorf("GamePlayer(%s) = %q, %v; want %q", id, p.Nickname, err, name)
		}
	}
	if _, err := uc.GamePlayer(ctx, "g1", "stranger"); !errors.Is(err, usecase.ErrUserNotInGame) {
		t.Errorf("stranger: err = %v", err)
	}

	lb, err := uc.Leaderboard(ctx, "g1", "p1")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range lb {
		if e.Nickname != want[e.PlayerID] || e.Avatar == "" {
			t.Errorf("leaderboard entry %+v, want name %q and an avatar", e, want[e.PlayerID])
		}
	}

	gs, err := uc.GameState(ctx, "g1", "p1")
	if err != nil {
		t.Fatal(err)
	}
	if gs.TellerNickname != "ada (3)" || gs.TellerAvatar != "🐸" {
		t.Errorf("teller = %q %q", gs.TellerNickname, gs.TellerAvatar)
	}
	// A player who left keeps their name and avatar in the history.
	if m := gs.Messages[0]; m.Nickname != "Ada (4)" || m.Avatar != "🐶" {
		t.Errorf("message from a player who left = %+v", m)
	}
	if m := gs.Messages[1]; m.Content != "Ada (2) got it!" || !m.IsSystem {
		t.Errorf("system line = %+v", m)
	}
}
