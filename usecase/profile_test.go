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

// profileFixture is a user "u1" (Old 🙂) who once joined game g1.
type profileFixture struct {
	turn    model.GameTurn
	turnErr error
	scores  []model.Score
	players []model.Player
}

func (f profileFixture) update(t *testing.T, name, avatar string) (saved *repository.UserCreateOrUpdateParams, published chan string, err error) {
	t.Helper()
	mur := &repotest.MockUserRepository{
		FindByIDMock: func(_ context.Context, id string) (model.User, error) {
			return model.User{ID: id, Nickname: "Old", Avatar: "🙂"}, nil
		},
		CreateOrUpdateMock: func(_ context.Context, _ string, p repository.UserCreateOrUpdateParams) error {
			saved = &p
			return nil
		},
		GameIDsMock: func(context.Context, string) ([]string, error) { return []string{"g1"}, nil },
	}
	mgr := &repotest.MockGameRepository{
		GetLatestTurnMock: func(context.Context, string) (model.GameTurn, error) { return f.turn, f.turnErr },
		GetScoresMock:     func(context.Context, string) ([]model.Score, error) { return f.scores, nil },
		GetPlayersMock:    func(context.Context, string) ([]model.Player, error) { return f.players, nil },
	}
	published = make(chan string, 1)
	mgn := &servicetest.MockGameNotifier{
		PubAllMock: func(gameID string, n service.GameNotification) { published <- gameID + " " + n.GetType() },
	}
	uc := usecase.NewEmojixUsecase(mur, mgr, nil, nil, mgn, &servicetest.MockGameLoop{}, servicetest.NewFakeClock())
	err = uc.UpdateProfile(context.Background(), "u1", name, avatar)
	return saved, published, err
}

func TestUpdateProfile(t *testing.T) {
	noTurn := profileFixture{turnErr: sql.ErrNoRows}

	t.Run("saves the cleaned name and tells every game", func(t *testing.T) {
		saved, published, err := noTurn.update(t, " Ada   L ", "🦊")
		if err != nil {
			t.Fatal(err)
		}
		if saved == nil || saved.Nickname != "Ada L" || saved.Avatar != "🦊" {
			t.Errorf("saved %+v", saved)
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

	t.Run("no change saves and publishes nothing", func(t *testing.T) {
		saved, published, err := noTurn.update(t, " Old ", "🙂")
		if err != nil || saved != nil {
			t.Errorf("saved %+v, err %v", saved, err)
		}
		select {
		case got := <-published:
			t.Errorf("published %q", got)
		case <-time.After(50 * time.Millisecond):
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
			saved, _, err := noTurn.update(t, tc.name, tc.avatar)
			if !errors.Is(err, tc.want) || saved != nil {
				t.Errorf("%q %q: err = %v, want %v; saved %+v", tc.name, tc.avatar, err, tc.want, saved)
			}
		}
	})

	t.Run("whoever knows the running word is locked, seated or not", func(t *testing.T) {
		now := time.Now()
		pick, turn := usecase.DefaultTimings.Pick, usecase.DefaultTimings.Turn
		running := model.GameTurn{ID: "t2", TellerID: "u2", WordID: "w", StartedAt: now}
		for name, tc := range map[string]struct {
			fixture profileFixture
			want    error
		}{
			"picking":            {profileFixture{turn: model.GameTurn{TellerID: "u1", CreatedAt: now.Add(-pick / 2)}}, usecase.ErrProfileLocked},
			"telling":            {profileFixture{turn: model.GameTurn{TellerID: "u1", WordID: "w", CreatedAt: now.Add(-turn), StartedAt: now.Add(-turn / 2)}}, usecase.ErrProfileLocked},
			"solved":             {profileFixture{turn: running, scores: []model.Score{{PlayerID: "u1", TurnID: "t2"}}}, usecase.ErrProfileLocked},
			"turn over":          {profileFixture{turn: model.GameTurn{TellerID: "u1", WordID: "w", StartedAt: now.Add(-turn - time.Second)}}, nil},
			"everyone solved it": {profileFixture{turn: model.GameTurn{ID: "t2", TellerID: "u1", WordID: "w", StartedAt: now, EndedAt: now}}, nil},
			"pick missed":        {profileFixture{turn: model.GameTurn{TellerID: "u1", CreatedAt: now.Add(-pick - time.Second)}}, nil},
			"still at it":        {profileFixture{turn: running, scores: []model.Score{{PlayerID: "u3", TurnID: "t2"}}}, nil},
			"solved before":      {profileFixture{turn: running, scores: []model.Score{{PlayerID: "u1", TurnID: "t1"}}}, nil},
		} {
			saved, _, err := tc.fixture.update(t, "Ada", "🦊")
			if !errors.Is(err, tc.want) || (saved != nil) != (tc.want == nil) {
				t.Errorf("%s: err = %v, want %v; saved %+v", name, err, tc.want, saved)
			}
		}
	})

	t.Run("names in use cannot be taken over", func(t *testing.T) {
		room := func(other string, me, them model.PlayerState) profileFixture {
			return profileFixture{turnErr: sql.ErrNoRows, players: []model.Player{
				{ID: "u1", Nickname: "Old", State: me}, {ID: "u2", Nickname: other, State: them},
			}}
		}
		active, inactive := model.ActivePlayerState, model.InactivePlayerState
		for name, tc := range map[string]struct {
			fixture profileFixture
			pick    string
			want    error
		}{
			"same name":          {room("Ada", active, active), "Ada", usecase.ErrNicknameTaken},
			"other case":         {room("ÇAĞRI", active, active), "çağri", usecase.ErrNicknameTaken},
			"other encoding":     {room("Zoë", active, active), "Zoe\u0308", usecase.ErrNicknameTaken},
			"hidden joiner":      {room("Ada", active, active), "A\u200dda", usecase.ErrNicknameTaken},
			"vietnamese":         {room("Nguyễn", active, active), "Nguye\u0302\u0303n", usecase.ErrNicknameTaken},
			"I dropped out":      {room("Ada", inactive, active), "Ada", usecase.ErrNicknameTaken},
			"they dropped out":   {room("Ada", active, inactive), "Ada", usecase.ErrNicknameTaken},
			"deserted game":      {room("Ada", inactive, inactive), "Ada", nil},
			"free":               {room("Ada", active, active), "Eve", nil},
			"only avatar, dupes": {room("Old", active, active), "Old", nil},
		} {
			saved, _, err := tc.fixture.update(t, tc.pick, "🦊")
			if !errors.Is(err, tc.want) || (saved != nil) != (tc.want == nil) {
				t.Errorf("%s: err = %v, want %v; saved %+v", name, err, tc.want, saved)
			}
		}
	})
}

func TestDuplicateNamesAreDistinguishable(t *testing.T) {
	at := func(n int64) time.Time { return time.UnixMicro(n) }
	players := []model.Player{ // deliberately not in join order
		{ID: "p3", Nickname: "ada", Avatar: "🐸", State: model.ActivePlayerState, JoinedAt: at(3)},
		{ID: "p1", Nickname: "Ada", Avatar: "🦊", State: model.ActivePlayerState, JoinedAt: at(1)},
		{ID: "p2", Nickname: "ADA", Avatar: "🐱", State: model.ActivePlayerState, JoinedAt: at(2)},
		{ID: "p4", Nickname: "Ada", Avatar: "🐶", State: model.InactivePlayerState, JoinedAt: at(4)},
	}
	want := map[string]string{"p1": "Ada", "p2": "ADA (2)", "p3": "ada (3)", "p4": "Ada (4)"}
	mgr := &repotest.MockGameRepository{
		GetPlayersMock: func(context.Context, string) ([]model.Player, error) { return players, nil },
		GetScoresMock: func(context.Context, string) ([]model.Score, error) {
			return []model.Score{{PlayerID: "p2", MessageID: "m2", TurnID: "t1", Score: 10}}, nil
		},
		GetLatestTurnMock: func(context.Context, string) (model.GameTurn, error) {
			return model.GameTurn{ID: "t1", WordID: "w1", TellerID: "p3", StartedAt: time.Now()}, nil
		},
		GetMessagesMock: func(context.Context, string) ([]model.Message, error) {
			return []model.Message{{PlayerID: "p4", Content: "bye"}, {ID: "m2", PlayerID: "p2", Content: "apple"}}, nil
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
	if m := gs.Messages[1]; m.Content != "ADA (2) got it!" || !m.IsSystem {
		t.Errorf("system line = %+v", m)
	}
}
