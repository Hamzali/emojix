package usecase_test

import (
	"context"
	"emojix/model"
	"emojix/repository/repotest"
	"emojix/service"
	"emojix/service/servicetest"
	"emojix/usecase"
	"strings"
	"testing"
	"time"
)

func TestLetters_AppearAsTimeRunsOut(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		word        string
		early, late int // letters shown from 40 % of the turn, and from 70 % on
	}{
		{"Up", 0, 0},
		{"Jaw", 0, 0},
		{"Heat", 1, 1},
		{"Skyfall", 1, 2},
		{"Gone in 60 Seconds", 2, 5},
	} {
		tb := newTable(t, tc.word)
		tb.pick(t)
		turn := usecase.DefaultTimings.Turn
		// shown checks everything a guesser can load, and returns the word they see.
		shown := func(elapsed time.Duration, want int) string {
			t.Helper()
			tb.clock.offset.Store(int64(elapsed))
			var words []string
			for _, player := range []string{"bob", "cem", "bob"} {
				s, err := tb.uc.GameState(ctx, tb.gameID, player)
				if err != nil {
					t.Fatal(err)
				}
				w, err := tb.uc.GameWord(ctx, tb.gameID, player)
				if err != nil {
					t.Fatal(err)
				}
				words = append(words, s.Word, w)
			}
			for _, w := range words {
				if w != words[0] {
					t.Errorf("%s: players see different letters: %q", tc.word, words)
				}
			}
			if len(words[0]) != len(tc.word) {
				t.Fatalf("shown %q for %q", words[0], tc.word)
			}
			n := 0
			for i, r := range tc.word {
				got := rune(words[0][i])
				if got != '*' && got != r {
					t.Errorf("%s shown as %q", tc.word, words[0])
				}
				if got == r && r != ' ' {
					n++
				}
			}
			if n != want {
				t.Errorf("%s after %v: %q shows %d letters, want %d", tc.word, elapsed, words[0], n, want)
			}
			return words[0]
		}
		shown(0, 0)
		shown(turn*4/10-time.Second, 0)
		early := shown(turn*4/10+time.Second, tc.early)
		shown(turn*7/10-time.Second, tc.early)
		late := shown(turn*7/10+time.Second, tc.late)
		for i := range early {
			if early[i] != '*' && late[i] != early[i] {
				t.Errorf("%s: a letter went away: %q then %q", tc.word, early, late)
			}
		}
	}
}

// Every open page is told when to load the next letters.
func TestLetters_AreAnnounced(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	clock := servicetest.NewFakeClock()
	turn := model.GameTurn{ID: "t", TellerID: "ann"}
	games := &repotest.MockGameRepository{
		GetPlayersMock:    seated("ann", "bob"),
		GetLatestTurnMock: func(context.Context, string) (model.GameTurn, error) { return turn, nil },
	}
	live := make(chan service.GameNotification)
	notifier := &servicetest.MockGameNotifier{
		SubMock:  func(string, string) (chan service.GameNotification, func()) { return live, func() {} },
		SubsMock: func(string) []string { return []string{"ann", "bob"} },
	}
	uc := usecase.NewEmojixUsecase(nil, games, nil, nil, notifier, &servicetest.MockGameLoop{
		RunningMock: func(string) bool { return true },
	}, clock,
		usecase.WithTimings(usecase.Timings{Turn: 40 * time.Second}))
	events := make(chan string, 10)
	go uc.GameUpdates(ctx, "g", "bob", func(typ, _ string) error { events <- typ; return nil })

	next := func(want string) {
		t.Helper()
		select {
		case got := <-events:
			if got != want {
				t.Errorf("event %q, want %q", got, want)
			}
		case <-time.After(time.Second):
			t.Fatalf("no event, want %q", want)
		}
	}
	waits := func(n int) {
		t.Helper()
		for range 1000 {
			if clock.PendingTimers() == n {
				return
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatalf("%d timers, want %d", clock.PendingTimers(), n)
	}
	next(usecase.SyncEvent)
	live <- &usecase.GameJoinNotification{} // read once the stream is past its start
	next("join")
	turn.WordID, turn.StartedAt = "w", clock.Now()
	live <- &usecase.WordPickedNotification{}
	next("wordpicked")
	waits(1)
	clock.Advance(16 * time.Second) // 40 %
	next("letters")
	waits(1)
	clock.Advance(12 * time.Second) // 70 %
	next("letters")
	waits(0)
}

func TestGuess_NearMissStaysWithTheGuesserAndTheTeller(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		word, guess string
		want        usecase.GuessResult
		public      bool // the other guessers get to see it
	}{
		{"Skyfall", "skyfal", usecase.GuessClose, false},
		{"Skyfall", "alien", usecase.GuessWrong, true},
		{"Heat", "alien-heat-taken", usecase.GuessWordy, false},
		{"The Matrix", "matrix reloaded", usecase.GuessWordy, false},
		{"Skyfall", "is it alien", usecase.GuessAsChat, true},
		{"Skyfall", "is it skyfal", usecase.GuessClose, false},
		// The answer with a few words around it is as good as right.
		{"Skyfall", "is it skyfall?", usecase.GuessWordy, false},
		{"The Raid", "I think it's the raid", usecase.GuessWordy, false},
		{"The Lord of the Rings", "is it the lord of the rings", usecase.GuessWordy, false},
		// A list of titles gets no answer.
		{"Skyfall", "alien heat taken speed skyfall", usecase.GuessAsChat, false},
		{"Skyfall", "alien heat taken speed skyfal", usecase.GuessAsChat, false},
		{"Skyfall", "alien-heat-taken-speed-skyfall", usecase.GuessWrong, false},
		{"The Raid", "the aid", usecase.GuessClose, false},
		{"Blade Runner", "alien heat taken speed", usecase.GuessAsChat, true},
		{"Blade Runner", "the running man", usecase.GuessWrong, true},
		{"Blade Runner", "the blade runner", usecase.GuessCorrect, true},
		{"Spiderman", "spider man", usecase.GuessCorrect, true},
		{"Con Air", "con-air", usecase.GuessCorrect, true},
	} {
		tb := newTable(t, tc.word)
		tb.pick(t)
		got, err := tb.guess("bob", tc.guess)
		if err != nil || got != tc.want {
			t.Errorf("guess %q for %q = %v, %v, want %v", tc.guess, tc.word, got, err, tc.want)
		}
		s, err := tb.uc.GameState(ctx, tb.gameID, "cem")
		if err != nil {
			t.Fatal(err)
		}
		if shown := len(s.Messages) > 0; shown != tc.public {
			t.Errorf("guess %q for %q: others see it after a reload: %v, want %v", tc.guess, tc.word, shown, tc.public)
		}
		for range 100 { // publishing is asynchronous
			if tb.published.Load()+tb.toTeller.Load() > 0 {
				break
			}
			time.Sleep(time.Millisecond)
		}
		if all, teller := tb.published.Load(), tb.toTeller.Load(); (all == 1) != tc.public || all+teller != 1 {
			t.Errorf("guess %q for %q: %d lines to everyone, %d to the teller", tc.guess, tc.word, all, teller)
		}
	}
}

func TestGameUpdates_LineForOnePlayer(t *testing.T) {
	for user, want := range map[string]string{"ann": "msg join", "bob": "join"} {
		ctx, cancel := context.WithCancel(context.Background())
		live := make(chan service.GameNotification)
		notifier := &servicetest.MockGameNotifier{
			SubMock: func(string, string) (chan service.GameNotification, func()) { return live, func() {} },
		}
		games := &repotest.MockGameRepository{
			GetPlayersMock: func(context.Context, string) ([]model.Player, error) { return nil, nil },
		}
		uc := usecase.NewEmojixUsecase(nil, games, nil, nil, notifier, &servicetest.MockGameLoop{}, service.NewRealClock())
		go func() {
			live <- &usecase.GameMsgNotification{Content: "skyfal", OnlyFor: "ann"}
			live <- &usecase.GameJoinNotification{}
			cancel()
		}()
		var got []string
		_ = uc.GameUpdates(ctx, "g", user, func(typ, _ string) error {
			if typ != usecase.SyncEvent {
				got = append(got, typ)
			}
			return nil
		})
		if s := strings.Join(got, " "); s != want {
			t.Errorf("%s got %q, want %q", user, s, want)
		}
	}
}

// A phone that connects when letters are due has just loaded the word without them.
func TestLetters_AreAnnouncedWhenConnectingRightThen(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	clock := servicetest.NewFakeClock()
	turn := model.GameTurn{ID: "t", TellerID: "ann", WordID: "w", StartedAt: clock.Now()}
	games := &repotest.MockGameRepository{
		GetPlayersMock:    seated("ann", "bob"),
		GetLatestTurnMock: func(context.Context, string) (model.GameTurn, error) { return turn, nil },
	}
	notifier := &servicetest.MockGameNotifier{
		SubMock:  func(string, string) (chan service.GameNotification, func()) { return nil, func() {} },
		SubsMock: func(string) []string { return []string{"ann", "bob"} },
	}
	uc := usecase.NewEmojixUsecase(nil, games, nil, nil, notifier, &servicetest.MockGameLoop{
		RunningMock: func(string) bool { return true },
	}, clock, usecase.WithTimings(usecase.Timings{Turn: 40 * time.Second}))

	got := ""
	_ = uc.GameUpdates(ctx, "g", "bob", func(typ, _ string) error {
		if typ == usecase.SyncEvent { // the page is up to date, and then they are due
			clock.Advance(16 * time.Second)
			return nil
		}
		got = typ
		cancel()
		return nil
	})
	if got != "letters" {
		t.Errorf("event %q, want letters", got)
	}
}
