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
	"slices"
	"strings"
	"testing"
	"time"
)

func TestGameUpdates(t *testing.T) {
	boom := errors.New("boom")
	for name, tc := range map[string]struct {
		handlerErr error
		wantErr    error
	}{
		"an event during the first reload is not lost": {nil, nil},
		"a page that cannot be written to is dropped":  {boom, boom},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(ctx, time.Second)
			defer cancel()
			games := &repotest.MockGameRepository{GetPlayersMock: seated()}
			notifier := service.NewGameNotifier()
			uc := usecase.NewEmojixUsecase(nil, games, nil, nil, notifier, &servicetest.MockGameLoop{}, service.NewRealClock())

			var got []string
			err := uc.GameUpdates(ctx, "g", "bob", func(n service.GameNotification) error {
				typ := n.EventName()
				got = append(got, typ)
				if typ == string(usecase.Sync) {
					notifier.PubAll("g", usecase.Joined)
					return nil
				}
				cancel()
				return tc.handlerErr
			})
			if !errors.Is(err, tc.wantErr) || !slices.Equal(got, []string{string(usecase.Sync), "join"}) {
				t.Errorf("events = %v, err = %v, want %v", got, err, tc.wantErr)
			}
			if subs := notifier.Subs("g"); len(subs) != 0 {
				t.Errorf("still subscribed: %v", subs)
			}
		})
	}
}

func TestGetUser_OnlyAMissingUserIsNotFound(t *testing.T) {
	tb := newTable(t, "Heat")
	if u, err := tb.uc.GetUser(ctx, "bob"); err != nil || u.ID != "bob" {
		t.Errorf("bob = %+v, %v", u, err)
	}
	if _, err := tb.uc.GetUser(ctx, "nobody"); !errors.Is(err, usecase.ErrUserNotFound) {
		t.Errorf("err = %v, want ErrUserNotFound", err)
	}
	tb.db.Close()
	if _, err := tb.uc.GetUser(ctx, "bob"); err == nil || errors.Is(err, usecase.ErrUserNotFound) {
		t.Errorf("broken database: err = %v, which would cost bob his session", err)
	}
}

func TestLinesThatCannotBeStoredAreNotShown(t *testing.T) {
	tb := newTable(t, "Heat")
	tb.pick(t)
	if _, err := tb.db.Exec(`
		CREATE TABLE broken (id TEXT REFERENCES games(id) DEFERRABLE INITIALLY DEFERRED);
		CREATE TRIGGER fail_on_commit AFTER INSERT ON messages BEGIN INSERT INTO broken VALUES ('x'); END`); err != nil {
		t.Fatal(err)
	}
	if err := tb.uc.Message(ctx, tb.gameID, "bob", "hello"); err == nil {
		t.Error("no error for a message")
	}
	for _, content := range []string{"wrong", "heat"} {
		if _, err := tb.guess("bob", content); err == nil {
			t.Errorf("no error for the guess %q", content)
		}
	}
	if shown := tb.published.Load() + tb.toTeller.Load(); shown != 0 {
		t.Errorf("%d lines shown", shown)
	}
}

func TestTellerSpeaksOnlyThroughTheBoard(t *testing.T) {
	tb := newTable(t, "Heat")
	for _, picked := range []bool{false, true} {
		if picked {
			tb.pick(t)
			if _, err := tb.guess("ann", "heat"); !errors.Is(err, usecase.ErrTellerCannotGuess) {
				t.Errorf("guess: %v", err)
			}
		}
		if err := tb.uc.Message(ctx, tb.gameID, "ann", "it is hot"); !errors.Is(err, usecase.ErrTellerNoChat) {
			t.Errorf("picked = %v, message: %v", picked, err)
		}
	}
	if n := tb.count(t, "messages") + tb.count(t, "game_scores"); n != 0 {
		t.Errorf("the teller wrote %d rows", n)
	}
}

func TestPickWord(t *testing.T) {
	tb := newTable(t, "Heat")
	if _, err := tb.guess("bob", "heat"); !errors.Is(err, usecase.ErrTurnNotStarted) {
		t.Errorf("guess before the pick: %v", err)
	}
	if err := tb.uc.SkipTurn(ctx, tb.gameID, "bob", "the turn bob told"); err != nil {
		t.Errorf("a skip from an older page: %v", err)
	}
	if err := tb.uc.PickWord(ctx, tb.gameID, "bob", "w"); !errors.Is(err, usecase.ErrNotTeller) {
		t.Errorf("by a guesser: %v", err)
	}
	if err := tb.uc.PickWord(ctx, tb.gameID, "ann", "other"); !errors.Is(err, usecase.ErrInvalidOption) {
		t.Errorf("a word that was not offered: %v", err)
	}
	tb.clock.offset.Store(int64(usecase.DefaultTimings.Pick + time.Millisecond))
	if err := tb.uc.PickWord(ctx, tb.gameID, "ann", "w"); err != nil {
		t.Errorf("late, but the loop still waits: %v", err)
	}
	if err := tb.uc.PickWord(ctx, tb.gameID, "ann", "w"); !errors.Is(err, usecase.ErrAlreadyPicked) {
		t.Errorf("twice: %v", err)
	}
}

func TestHintEditsAreAnnouncedOnlyOnChange(t *testing.T) {
	g := newEndingGame(t, 9, 1, "ann", "bob")
	g.pick("ann")
	g.waitFor("wordpicked")
	hints := func() (n int) {
		for len(g.events) > 0 {
			if <-g.events == "hint" {
				n++
			}
		}
		return n
	}
	for name, edit := range map[string]func(context.Context, string, string) error{"undo": g.uc.UndoHint, "clear": g.uc.ClearHint} {
		g.hint("ann", "🍕")
		for _, want := range []int{2, 0} {
			if err := edit(ctx, g.id, "ann"); err != nil {
				t.Fatal(err)
			}
			if got := hints(); got != want {
				t.Errorf("%s: %d announcements, want %d", name, got, want)
			}
		}
	}
}

func runToEnd(t *testing.T, clock *servicetest.FakeClock, done <-chan struct{}) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case <-done:
			return
		case <-deadline:
			t.Fatal("not finished in time")
		case <-time.After(time.Millisecond):
			clock.Advance(time.Hour)
		}
	}
}

func TestOnTurnEnd_RetriesFailedReads(t *testing.T) {
	for name, tc := range map[string]struct {
		failures   int
		stopsAfter int
		cancelled  bool
		want       string
		stopped    bool
	}{
		"one failure goes on":                  {1, 0, false, "turnended newturn", false},
		"lasting failure is seen":              {100, 0, false, "turnended paused", true},
		"a game stopped meanwhile stays as is": {100, 2, false, "turnended", false},
		"a stopped game gets no next turn":     {0, 0, true, "turnended", false},
	} {
		t.Run(name, func(t *testing.T) {
			attempts := 0
			loopCtx, stop := context.WithCancel(ctx)
			defer stop()
			if tc.cancelled {
				stop()
			}
			games := &repotest.MockGameRepository{
				GetPlayersMock: seated("a", "b"),
				AddTurnMock: func(context.Context, repository.AddTurnParams) (model.GameTurn, error) {
					if attempts++; attempts == tc.stopsAfter {
						stop()
					}
					if attempts <= tc.failures {
						return model.GameTurn{}, errors.New("disk trouble")
					}
					return model.GameTurn{ID: "t"}, nil
				},
			}
			words := &repotest.MockWordRepository{GetWordsToOfferMock: func(context.Context, string, string) ([]model.Word, error) {
				return []model.Word{{ID: "w"}}, nil
			}}
			var events []string
			notifier := &servicetest.MockGameNotifier{PubAllMock: func(_ string, n service.GameNotification) { events = append(events, n.EventName()) }}
			loop, clock := &servicetest.MockGameLoop{}, servicetest.NewFakeClock()
			usecase.NewEmojixUsecase(nil, games, words, nil, notifier, loop, clock)

			done := make(chan struct{})
			go func() { defer close(done); loop.FireOnTurnEnd(loopCtx, "g") }()
			runToEnd(t, clock, done)
			if got := strings.Join(events, " "); got != tc.want || loop.StopGameCalled != tc.stopped {
				t.Errorf("events = %q stopped = %v, want %q %v", got, loop.StopGameCalled, tc.want, tc.stopped)
			}
		})
	}
}

func TestPlayAgain_TheSecondPressJoinsTheFirstRematch(t *testing.T) {
	setOnce := false
	games := &repotest.MockGameRepository{
		FindByIDMock: func(context.Context, string) (model.Game, error) {
			game := model.Game{ID: "g", FinishedAt: time.Now()}
			if setOnce {
				game.NextGameID = "first"
			}
			return game, nil
		},
		GetPlayersMock: seated("ann", "bob"),
		CreateMock: func(context.Context, string, int, string) (model.Game, error) {
			return model.Game{ID: "second"}, nil
		},
		SetNextGameMock: func(context.Context, string, string) (bool, error) {
			setOnce = true
			return false, nil
		},
		AddPlayerMock: func(context.Context, string, string) error {
			t.Error("bob was seated in a rematch nobody else sees")
			return nil
		},
	}
	ok := func() error { return nil }
	uow := &repotest.MockUnitOfWorkFactory{NewMock: func(context.Context) (repository.UnitOfWork, error) {
		return &repotest.MockUnitOfWork{GameRepositoryMock: games, CommitMock: ok, RollbackMock: ok}, nil
	}}
	uc := usecase.NewEmojixUsecase(nil, games, &repotest.MockWordRepository{}, uow, &servicetest.MockGameNotifier{}, &servicetest.MockGameLoop{}, servicetest.NewFakeClock())
	if next, err := uc.PlayAgain(ctx, "g", "bob"); err != nil || next != "first" {
		t.Errorf("next = %q, %v, want the first rematch", next, err)
	}
}

func TestStartGame_AgainOnAStartedGameJustWaits(t *testing.T) {
	tb := newTable(t, "Heat")
	for _, id := range []string{"bob", "cem"} {
		if err := tb.games.SetPlayerState(ctx, tb.gameID, id, model.InactivePlayerState); err != nil {
			t.Fatal(err)
		}
	}
	if err := tb.uc.StartGame(ctx, tb.gameID, "ann"); err != nil {
		t.Errorf("err = %v", err)
	}
}

func TestGuess_EachGiveAwayLineHasItsOwnID(t *testing.T) {
	tb := newTable(t, "Heat")
	tb.pick(t)
	for _, line := range []string{"is it heat", "heat maybe"} {
		if _, err := tb.guess("bob", line); err != nil {
			t.Fatal(err)
		}
	}
	if len(tb.toldIDs) != 2 || tb.toldIDs[0] == tb.toldIDs[1] {
		t.Errorf("the teller got the ids %q, so one line would replace the other", tb.toldIDs)
	}
}

func TestReactions_NotForATurnThatWasCutShort(t *testing.T) {
	tb := newTable(t, "Heat")
	tb.pick(t)
	turn, err := tb.games.GetLatestTurn(ctx, tb.gameID)
	if err != nil {
		t.Fatal(err)
	}
	if cut, err := tb.games.CutTurn(ctx, turn.ID, usecase.EndedIdle, false); err != nil || !cut {
		t.Fatalf("cut = %v, %v", cut, err)
	}
	if err := tb.uc.React(ctx, tb.gameID, "bob", turn.ID, "😂"); err != nil {
		t.Fatal(err)
	}
	if n := tb.count(t, "reactions"); n != 0 {
		t.Errorf("%d reactions stored for a turn with no story", n)
	}
}
