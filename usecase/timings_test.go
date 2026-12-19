package usecase_test

import (
	"context"
	"emojix/model"
	"emojix/repository/repotest"
	"emojix/service/servicetest"
	"emojix/usecase"
	"testing"
	"time"
)

func TestWithTimings_DrivesCountdownAndTurnEnd(t *testing.T) {
	clock := servicetest.NewFakeClock()
	turn := model.GameTurn{ID: "t", TellerID: "teller", CreatedAt: clock.Now()}
	games := &repotest.MockGameRepository{
		GetPlayersMock: func(context.Context, string) ([]model.Player, error) {
			return []model.Player{{ID: "teller", State: "active"}, {ID: "u", State: "active"}}, nil
		},
		GetMessagesMock:   func(context.Context, string) ([]model.Message, error) { return nil, nil },
		GetScoresMock:     func(context.Context, string) ([]model.Score, error) { return nil, nil },
		GetLatestTurnMock: func(context.Context, string) (model.GameTurn, error) { return turn, nil },
	}
	words := &repotest.MockWordRepository{FindByIDMock: func(context.Context, string) (model.Word, error) {
		return model.Word{ID: "w", Word: "Heat"}, nil
	}}
	uc := usecase.NewEmojixUsecase(nil, games, words, nil, nil, &servicetest.MockGameLoop{}, clock,
		usecase.WithTimings(usecase.Timings{Turn: 4 * time.Second, Pick: 2 * time.Second}))

	state := func() model.GameState {
		t.Helper()
		s, err := uc.GameState(context.Background(), "g", "u")
		if err != nil {
			t.Fatal(err)
		}
		return s
	}

	if got := state().TurnDuration; got != 2*time.Second {
		t.Errorf("pick countdown = %v, want 2s", got)
	}
	turn.WordID, turn.StartedAt = "w", clock.Now()
	if s := state(); s.TurnDuration != 4*time.Second || s.TurnEnded {
		t.Errorf("running turn: duration=%v ended=%v", s.TurnDuration, s.TurnEnded)
	}
	clock.Advance(5 * time.Second)
	if !state().TurnEnded {
		t.Error("turn should end after the configured duration")
	}
}
