package usecase_test

import (
	"context"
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

func TestOnTurnEnd_RetriesFailedReads(t *testing.T) {
	for name, tc := range map[string]struct {
		failures int
		want     string // last event
		stopped  bool
	}{
		"one failure goes on":     {1, "newturn", false},
		"lasting failure is seen": {100, "paused", true},
	} {
		t.Run(name, func(t *testing.T) {
			reads := 0
			games := &repotest.MockGameRepository{
				GetPlayersMock: func(context.Context, string) ([]model.Player, error) {
					if reads++; reads <= tc.failures {
						return nil, errors.New("disk trouble")
					}
					return []model.Player{{ID: "a", State: "active"}, {ID: "b", State: "active"}}, nil
				},
				FindByIDMock: func(context.Context, string) (model.Game, error) {
					return model.Game{Rounds: 2, StartedAt: time.Now()}, nil
				},
				AddTurnMock: func(context.Context, repository.AddTurnParams) (model.GameTurn, error) {
					return model.GameTurn{ID: "t"}, nil
				},
			}
			words := &repotest.MockWordRepository{GetWordsToOfferMock: func(context.Context, string, string) ([]model.Word, error) {
				return []model.Word{{ID: "w"}}, nil
			}}
			last := ""
			notifier := &servicetest.MockGameNotifier{PubAllMock: func(_ string, n service.GameNotification) { last = n.GetType() }}
			loop, clock := &servicetest.MockGameLoop{}, servicetest.NewFakeClock()
			usecase.NewEmojixUsecase(nil, games, words, nil, notifier, loop, clock)

			done := make(chan struct{})
			go func() { defer close(done); loop.FireOnTurnEnd(context.Background(), "g") }()
			driveClock(t, clock, done)
			if last != tc.want || loop.StopGameCalled != tc.stopped {
				t.Errorf("last event = %q stopped = %v, want %q %v", last, loop.StopGameCalled, tc.want, tc.stopped)
			}
		})
	}
}
