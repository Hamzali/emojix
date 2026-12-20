package usecase_test

import (
	"context"
	"emojix/model"
	"emojix/repository"
	"emojix/repository/repotest"
	"emojix/service"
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

func TestWithTimings_PacesLoopAndGap(t *testing.T) {
	ctx := context.Background()
	want := usecase.Timings{Turn: 4 * time.Second, Pick: 2 * time.Second, Gap: 3 * time.Second}
	clock := servicetest.NewFakeClock()

	var gotTurn, gotPick time.Duration
	loop := &servicetest.MockGameLoop{StartMock: func(_ context.Context, _ string, turn, pick time.Duration) {
		gotTurn, gotPick = turn, pick
	}}
	events := make(chan string, 8)
	notifier := &servicetest.MockGameNotifier{PubAllMock: func(_ string, n service.GameNotification) { events <- n.GetType() }}
	// next returns the next broadcast; joining publishes from a goroutine.
	next := func() string {
		t.Helper()
		select {
		case e := <-events:
			return e
		case <-time.After(time.Second):
			t.Fatal("no broadcast")
			return ""
		}
	}

	players := []model.Player{{ID: "host", State: model.ActivePlayerState}}
	games := &repotest.MockGameRepository{
		FindByIDMock: func(context.Context, string) (model.Game, error) {
			return model.Game{ID: "g", ListID: "l", Rounds: 2, StartedAt: time.Now()}, nil
		},
		GetPlayersMock: func(context.Context, string) ([]model.Player, error) { return players, nil },
		AddPlayerMock: func(_ context.Context, _, id string) error {
			players = append(players, model.Player{ID: id, State: model.ActivePlayerState})
			return nil
		},
		AddTurnMock: func(context.Context, repository.AddTurnParams) (model.GameTurn, error) {
			return model.GameTurn{ID: "t"}, nil
		},
	}
	users := &repotest.MockUserRepository{FindByIDMock: func(_ context.Context, id string) (model.User, error) {
		return model.User{ID: id}, nil
	}}
	words := &repotest.MockWordRepository{GetUnusedByListMock: func(context.Context, string, string) ([]model.Word, error) {
		return []model.Word{{ID: "w"}}, nil
	}}
	uc := usecase.NewEmojixUsecase(users, games, words, uowFor(games), notifier, loop, clock, usecase.WithTimings(want))

	if err := uc.JoinGame(ctx, "g", "friend"); err != nil {
		t.Fatal(err)
	}
	if gotTurn != want.Turn || gotPick != want.Pick {
		t.Errorf("loop started with turn=%v pick=%v, want %v and %v", gotTurn, gotPick, want.Turn, want.Pick)
	}
	if e := next(); e != "newturn" {
		t.Fatalf("broadcast = %q, want newturn", e)
	}

	done := make(chan struct{})
	go func() { defer close(done); loop.FireOnTurnEnd(ctx, "g") }()
	if e := next(); e != "turnended" {
		t.Fatalf("broadcast = %q, want turnended", e)
	}
	for clock.PendingTimers() < 2 { // the gap, and friend has not connected yet
		time.Sleep(time.Millisecond)
	}
	clock.Advance(want.Gap - time.Millisecond)
	if clock.PendingTimers() != 2 {
		t.Fatal("next turn started before the gap was over")
	}
	clock.Advance(time.Millisecond)
	if e := next(); e != "newturn" {
		t.Fatalf("broadcast = %q, want newturn", e)
	}
	<-done
}
