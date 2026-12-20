package usecase_test

import (
	"context"
	"emojix/model"
	"emojix/repository"
	"emojix/repository/repotest"
	"emojix/service"
	"emojix/service/servicetest"
	"emojix/usecase"
	"sync/atomic"
	"testing"
	"time"
)

func TestWithTimings_PacesLoopAndGap(t *testing.T) {
	want := usecase.Timings{Turn: 4 * time.Second, Pick: 2 * time.Second, Gap: 3 * time.Second}
	clock := servicetest.NewFakeClock()

	var gotTurn, gotPick time.Duration
	loop := &servicetest.MockGameLoop{StartMock: func(_ context.Context, _ string, turn, pick time.Duration) {
		gotTurn, gotPick = turn, pick
	}}
	events := make(chan string, 8)
	notifier := &servicetest.MockGameNotifier{PubAllMock: func(_ string, n service.GameNotification) { events <- n.EventName() }}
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
	words := &repotest.MockWordRepository{GetWordsToOfferMock: func(context.Context, string, string) ([]model.Word, error) {
		return []model.Word{{ID: "w"}}, nil
	}}
	ok := func() error { return nil }
	uow := &repotest.MockUnitOfWorkFactory{NewMock: func(context.Context) (repository.UnitOfWork, error) {
		return &repotest.MockUnitOfWork{GameRepositoryMock: games, CommitMock: ok, RollbackMock: ok}, nil
	}}
	uc := usecase.NewEmojixUsecase(users, games, words, uow, notifier, loop, clock, usecase.WithTimings(want))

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
	for clock.PendingTimers() < 2 {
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

func TestGap_ShortAfterATurnWithNothingToShow(t *testing.T) {
	for name, tc := range map[string]struct {
		turn      model.GameTurn
		gap, want time.Duration
		told      int
	}{
		"told":             {model.GameTurn{WordID: "w"}, 6 * time.Second, 6 * time.Second, 1},
		"told, the last":   {model.GameTurn{WordID: "w"}, 6 * time.Second, 8 * time.Second, 2},
		"nobody picked":    {model.GameTurn{}, 6 * time.Second, 4 * time.Second, 1},
		"idle":             {model.GameTurn{WordID: "w", EndReason: usecase.EndedIdle}, 6 * time.Second, 4 * time.Second, 1},
		"skipped":          {model.GameTurn{EndReason: usecase.EndedSkipped}, 6 * time.Second, 4 * time.Second, 1},
		"idle, quick game": {model.GameTurn{EndReason: usecase.EndedIdle}, time.Second, time.Second, 1},
	} {
		t.Run(name, func(t *testing.T) {
			players := []model.Player{{ID: "a"}, {ID: "b"}}
			var paused atomic.Bool
			for i := range tc.told {
				players[i].RoundsMissed = 1
			}
			games := &repotest.MockGameRepository{
				GetLatestTurnMock: func(context.Context, string) (model.GameTurn, error) { return tc.turn, nil },
				GetPlayersMock: func(context.Context, string) ([]model.Player, error) {
					if paused.Load() {
						return nil, nil
					}
					return players, nil
				},
				FindByIDMock: func(context.Context, string) (model.Game, error) { return model.Game{Rounds: 1}, nil },
			}
			loop, clock := &servicetest.MockGameLoop{}, servicetest.NewFakeClock()
			usecase.NewEmojixUsecase(nil, games, nil, nil, &servicetest.MockGameNotifier{}, loop, clock,
				usecase.WithTimings(usecase.Timings{Gap: tc.gap}))
			done := make(chan struct{})
			go func() { defer close(done); loop.FireOnTurnEnd(ctx, "g") }()
			for clock.PendingTimers() == 0 {
				time.Sleep(time.Millisecond)
			}
			paused.Store(true)
			clock.Advance(tc.want - time.Millisecond)
			if clock.PendingTimers() == 0 {
				t.Fatalf("pause is shorter than %v", tc.want)
			}
			clock.Advance(time.Millisecond)
			if clock.PendingTimers() != 0 {
				t.Errorf("pause is longer than %v", tc.want)
				clock.Advance(time.Minute)
			}
			<-done
		})
	}
}
