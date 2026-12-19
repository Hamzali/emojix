package usecase_test

import (
	"context"
	"testing"
	"time"

	"emojix/model"
	"emojix/repository"
	"emojix/repository/repotest"
	"emojix/service"
	"emojix/service/servicetest"
	"emojix/usecase"
)

// boardRepo answers undo and clear with a fixed "changed".
type boardRepo struct {
	repository.GameRepository
	changed bool
}

func (r boardRepo) UndoTurnHint(context.Context, string) (bool, error)  { return r.changed, nil }
func (r boardRepo) ClearTurnHint(context.Context, string) (bool, error) { return r.changed, nil }

func TestHintEditsNotifyOnlyOnChange(t *testing.T) {
	for _, changed := range []bool{true, false} {
		repo := boardRepo{changed: changed, GameRepository: &repotest.MockGameRepository{
			GetPlayersMock: func(context.Context, string) ([]model.Player, error) {
				return []model.Player{{ID: "teller"}, {ID: "guesser"}}, nil
			},
			GetMessagesMock: func(context.Context, string) ([]model.Message, error) { return nil, nil },
			GetScoresMock:   func(context.Context, string) ([]model.Score, error) { return nil, nil },
			GetLatestTurnMock: func(context.Context, string) (model.GameTurn, error) {
				return model.GameTurn{ID: "t", TellerID: "teller", WordID: "w", StartedAt: time.Now()}, nil
			},
		}}
		words := &repotest.MockWordRepository{FindByIDMock: func(context.Context, string) (model.Word, error) {
			return model.Word{ID: "w", Word: "Apple"}, nil
		}}
		pubs := make(chan string, 2)
		notifier := &servicetest.MockGameNotifier{PubAllMock: func(_ string, n service.GameNotification) { pubs <- n.GetType() }}
		uc := usecase.NewEmojixUsecase(nil, repo, words, nil, notifier, &servicetest.MockGameLoop{}, service.NewRealClock())

		for name, edit := range map[string]func(context.Context, string, string) error{"undo": uc.UndoHint, "clear": uc.ClearHint} {
			if err := edit(context.Background(), "g", "teller"); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			select {
			case kind := <-pubs:
				if !changed || kind != "hint" {
					t.Errorf("%s: unexpected %q notification, changed = %v", name, kind, changed)
				}
			case <-time.After(100 * time.Millisecond):
				if changed {
					t.Errorf("%s: no notification for a changed board", name)
				}
			}
		}
	}
}
