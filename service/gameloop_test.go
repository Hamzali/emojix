package service_test

import (
	"context"
	"testing"
	"time"

	"emojix/service"
	"emojix/service/servicetest"
)

const (
	testTurn = 60 * time.Second
	testPick = 30 * time.Second
)

func TestGameLoop_Timeout(t *testing.T) {
	fc := servicetest.NewFakeClock()
	calls := make(chan string, 1)

	gl := service.NewGameLoop(fc)
	gl.SetOnTurnEndHandler(func(ctx context.Context, gameID string) {
		calls <- gameID
	})

	gl.Start(context.Background(), "g1", testTurn, testPick)
	gl.NextTurn("g1", "t1")
	begin(t, gl, "t1")
	fc.Advance(61 * time.Second)

	select {
	case id := <-calls:
		if id != "g1" {
			t.Fatalf("expected g1, got %s", id)
		}
	case <-time.After(time.Second):
		t.Fatal("OnTurnEnd not called after timeout")
	}
}

func TestGameLoop_NoPlayTimerUntilBeginTurn(t *testing.T) {
	fc := servicetest.NewFakeClock()
	calls := make(chan string, 1)

	gl := service.NewGameLoop(fc)
	gl.SetOnTurnEndHandler(func(ctx context.Context, gameID string) {
		calls <- gameID
	})

	// Long pick window so we can prove play timer is not running yet.
	gl.Start(context.Background(), "g1", testTurn, 5*time.Minute)
	gl.NextTurn("g1", "t1")
	fc.Advance(120 * time.Second)

	select {
	case <-calls:
		t.Fatal("OnTurnEnd fired before BeginTurn / pick timeout")
	case <-time.After(20 * time.Millisecond):
	}
}

func TestGameLoop_PickTimeoutSkipsTeller(t *testing.T) {
	fc := servicetest.NewFakeClock()
	calls := make(chan string, 1)

	gl := service.NewGameLoop(fc)
	gl.SetOnTurnEndHandler(func(ctx context.Context, gameID string) {
		calls <- gameID
	})

	gl.Start(context.Background(), "g1", testTurn, testPick)
	gl.NextTurn("g1", "t1")
	fc.Advance(testPick + time.Second)

	select {
	case id := <-calls:
		if id != "g1" {
			t.Fatalf("expected g1, got %s", id)
		}
	case <-time.After(time.Second):
		t.Fatal("OnTurnEnd not called after pick timeout")
	}
}

func noPick() error { return nil }

func begin(t *testing.T, gl service.GameLoop, turnID string) {
	t.Helper()
	if err := gl.BeginTurn("g1", turnID, noPick); err != nil {
		t.Fatalf("BeginTurn(%s): %v", turnID, err)
	}
}

func TestGameLoop_EndGameTurn(t *testing.T) {
	fc := servicetest.NewFakeClock()
	calls := make(chan string, 1)

	gl := service.NewGameLoop(fc)
	gl.SetOnTurnEndHandler(func(ctx context.Context, gameID string) {
		calls <- gameID
	})

	gl.Start(context.Background(), "g1", testTurn, testPick)
	gl.NextTurn("g1", "t1")
	begin(t, gl, "t1")
	gl.EndGameTurn("g1", "t1") // signal early

	select {
	case id := <-calls:
		if id != "g1" {
			t.Fatalf("expected g1, got %s", id)
		}
	case <-time.After(time.Second):
		t.Fatal("OnTurnEnd not called after EndGameTurn")
	}
}

func TestGameLoop_TimeoutBeforeAllGuessed(t *testing.T) {
	fc := servicetest.NewFakeClock()
	calls := make(chan string, 1)

	gl := service.NewGameLoop(fc)
	gl.SetOnTurnEndHandler(func(ctx context.Context, gameID string) {
		calls <- gameID
	})

	gl.Start(context.Background(), "g1", testTurn, testPick)
	gl.NextTurn("g1", "t1")
	begin(t, gl, "t1")
	fc.Advance(30 * time.Second) // advance partway
	gl.EndGameTurn("g1", "t1")   // all guessed
	fc.Advance(31 * time.Second) // past original timeout

	select {
	case id := <-calls:
		if id != "g1" {
			t.Fatalf("expected g1, got %s", id)
		}
	case <-time.After(time.Second):
		t.Fatal("OnTurnEnd not called")
	}

	// Should be called exactly once
	select {
	case <-calls:
		t.Fatal("OnTurnEnd called twice")
	default:
	}
}

func TestGameLoop_DoubleEndGameTurn(t *testing.T) {
	fc := servicetest.NewFakeClock()
	calls := make(chan struct{}, 4)

	gl := service.NewGameLoop(fc)
	gl.SetOnTurnEndHandler(func(ctx context.Context, gameID string) {
		calls <- struct{}{}
	})

	gl.Start(context.Background(), "g1", testTurn, testPick)
	gl.NextTurn("g1", "t1")
	begin(t, gl, "t1")
	gl.EndGameTurn("g1", "t1")
	gl.EndGameTurn("g1", "t1") // second send should be dropped (buffered ch + default)

	// Expect exactly one call: wait for it, then ensure no second call arrives.
	select {
	case <-calls:
	case <-time.After(time.Second):
		t.Fatal("OnTurnEnd not called")
	}

	select {
	case <-calls:
		t.Fatal("OnTurnEnd called twice")
	default:
	}
}

func TestGameLoop_StartDuplicateNoOp(t *testing.T) {
	fc := servicetest.NewFakeClock()
	calls := make(chan string, 1)

	gl := service.NewGameLoop(fc)
	gl.SetOnTurnEndHandler(func(ctx context.Context, gameID string) {
		calls <- gameID
	})

	gl.Start(context.Background(), "g1", testTurn, testPick)
	gl.NextTurn("g1", "t1")
	gl.Start(context.Background(), "g1", 30*time.Second, testPick) // no-op
	begin(t, gl, "t1")

	fc.Advance(31 * time.Second) // past 30s, but NOT past 60s
	// OnTurnEnd should NOT fire yet

	select {
	case <-calls:
		t.Fatal("OnTurnEnd called at 30s, but Start was a no-op")
	default:
	}

	fc.Advance(30 * time.Second) // now past 60s total

	select {
	case id := <-calls:
		if id != "g1" {
			t.Fatalf("expected g1, got %s", id)
		}
	case <-time.After(time.Second):
		t.Fatal("OnTurnEnd not called after 60s")
	}
}

func TestGameLoop_AllGuessedAfterStop(t *testing.T) {
	fc := servicetest.NewFakeClock()
	calls := make(chan string, 1)

	gl := service.NewGameLoop(fc)
	gl.SetOnTurnEndHandler(func(ctx context.Context, gameID string) {
		calls <- gameID
	})

	gl.Start(context.Background(), "g1", testTurn, testPick)
	gl.NextTurn("g1", "t1")
	gl.StopGame("g1")
	if err := gl.BeginTurn("g1", "t1", noPick); err != service.ErrTurnOver {
		t.Fatalf("BeginTurn after StopGame = %v, want ErrTurnOver", err)
	}
	gl.EndGameTurn("g1", "t1") // no-op, should not trigger callback

	select {
	case <-calls:
		t.Fatal("OnTurnEnd called after StopGame")
	case <-time.After(10 * time.Millisecond):
	}
}

func TestGameLoop_AllGuessedWrongGameID(t *testing.T) {
	fc := servicetest.NewFakeClock()
	calls := make(chan string, 1)

	gl := service.NewGameLoop(fc)
	gl.SetOnTurnEndHandler(func(ctx context.Context, gameID string) {
		calls <- gameID
	})

	gl.Start(context.Background(), "g1", testTurn, testPick)
	gl.NextTurn("g1", "t1")
	begin(t, gl, "t1")
	gl.EndGameTurn("nonexistent", "t1") // wrong gameID, no-op

	fc.Advance(61 * time.Second) // should still fire from timeout

	select {
	case id := <-calls:
		if id != "g1" {
			t.Fatalf("expected g1, got %s", id)
		}
	case <-time.After(time.Second):
		t.Fatal("OnTurnEnd not called")
	}
}

func TestGameLoop_StopAll(t *testing.T) {
	fc := servicetest.NewFakeClock()
	calls := make(chan string, 2)

	gl := service.NewGameLoop(fc)
	gl.SetOnTurnEndHandler(func(ctx context.Context, gameID string) {
		calls <- gameID
	})

	gl.Start(context.Background(), "g1", testTurn, testPick)
	gl.NextTurn("g1", "t1")
	gl.Start(context.Background(), "g2", testTurn, testPick)
	gl.NextTurn("g2", "t1")
	gl.Stop()

	// No callbacks should fire after Stop
	select {
	case <-calls:
		t.Fatal("OnTurnEnd called after Stop")
	case <-time.After(10 * time.Millisecond):
	}
}

func TestGameLoop_MultipleTurns(t *testing.T) {
	// One Start call, multiple turn cycles via EndGameTurn and timeout.
	fc := servicetest.NewFakeClock()
	calls := make(chan string, 3)

	gl := service.NewGameLoop(fc)
	gl.SetOnTurnEndHandler(func(ctx context.Context, gameID string) {
		calls <- gameID
	})

	gl.Start(context.Background(), "g1", testTurn, testPick)
	gl.NextTurn("g1", "t1")

	// Turn 1: end early
	begin(t, gl, "t1")
	gl.EndGameTurn("g1", "t1")
	<-calls

	// Turn 2: let it timeout
	gl.NextTurn("g1", "t2")
	begin(t, gl, "t2")
	fc.Advance(61 * time.Second)
	<-calls

	// Turn 3: end early again
	gl.NextTurn("g1", "t3")
	begin(t, gl, "t3")
	gl.EndGameTurn("g1", "t3")
	<-calls

	// No extra calls
	select {
	case <-calls:
		t.Fatal("too many OnTurnEnd calls")
	default:
	}
}
