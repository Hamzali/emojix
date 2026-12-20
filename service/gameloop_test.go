package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"emojix/service"
	"emojix/service/servicetest"
)

const (
	testTurn = 60 * time.Second
	testPick = 30 * time.Second
)

func noPick() error { return nil }

func begin(t *testing.T, gl service.GameLoop, turnID string) {
	t.Helper()
	if err := gl.BeginTurn("g1", turnID, noPick); err != nil {
		t.Fatalf("BeginTurn(%s): %v", turnID, err)
	}
}

func startGame(t *testing.T) (gl service.GameLoop, fc *servicetest.FakeClock, ends chan struct{}) {
	t.Helper()
	fc = servicetest.NewFakeClock()
	ends = make(chan struct{}, 4)
	gl = service.NewGameLoop(fc)
	gl.SetOnTurnEndHandler(func(context.Context, string) { ends <- struct{}{} })
	t.Cleanup(gl.Stop)
	gl.Start(context.Background(), "g1", testTurn, testPick)
	gl.NextTurn("g1", "t1")
	return gl, fc, ends
}

func startGameWithGap(t *testing.T) (gl service.GameLoop, fc *servicetest.FakeClock, ended, finishGap chan struct{}) {
	t.Helper()
	gl, fc, ended = startGame(t)
	finishGap = make(chan struct{})
	gl.SetOnTurnEndHandler(func(context.Context, string) {
		ended <- struct{}{}
		<-finishGap
		gl.NextTurn("g1", "t2")
		ended <- struct{}{}
	})
	return gl, fc, ended, finishGap
}

func wait(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(time.Second):
		t.Fatalf("timed out waiting for %s", what)
	}
}

func assertNotEnded(t *testing.T, ended <-chan struct{}, msg string) {
	t.Helper()
	select {
	case <-ended:
		t.Fatal(msg)
	case <-time.After(30 * time.Millisecond):
	}
}

func TestGameLoop_EveryTurnEndsOnce(t *testing.T) {
	gl, fc, ends := startGame(t)

	begin(t, gl, "t1")
	fc.Advance(testTurn - time.Second)
	assertNotEnded(t, ends, "the turn ended before its time")
	fc.Advance(time.Second)
	wait(t, ends, "the end of the play time")

	gl.NextTurn("g1", "t2")
	begin(t, gl, "t2")
	gl.EndGameTurn("g1", "t2")
	gl.EndGameTurn("g1", "t2")
	wait(t, ends, "the early end")
	fc.Advance(testTurn)
	assertNotEnded(t, ends, "the turn ended twice")

	gl.NextTurn("g1", "t3")
	gl.EndGameTurn("g1", "t3")
	assertNotEnded(t, ends, "a turn nobody picked yet was ended early")
	fc.Advance(testPick)
	wait(t, ends, "the end of the pick time")
}

func TestGameLoop_SecondStartChangesNothing(t *testing.T) {
	gl, fc, ends := startGame(t)
	gl.Start(context.Background(), "g1", testTurn/2, testPick)
	begin(t, gl, "t1")
	fc.Advance(testTurn / 2)
	assertNotEnded(t, ends, "the second start changed the play time")
	fc.Advance(testTurn / 2)
	wait(t, ends, "the end of the first play time")
}

func TestGameLoop_StoppedGameEndsNoTurns(t *testing.T) {
	for name, stop := range map[string]func(service.GameLoop){
		"one game":  func(gl service.GameLoop) { gl.StopGame("g1") },
		"all games": service.GameLoop.Stop,
	} {
		t.Run(name, func(t *testing.T) {
			gl, fc, ends := startGame(t)
			stop(gl)
			if gl.Running("g1") {
				t.Error("still running")
			}
			if err := gl.BeginTurn("g1", "t1", noPick); err != service.ErrTurnOver {
				t.Errorf("BeginTurn = %v, want ErrTurnOver", err)
			}
			gl.EndGameTurn("g1", "t1")
			fc.Advance(testPick + testTurn)
			assertNotEnded(t, ends, "a turn of a stopped game ended")
		})
	}
}

func TestGameLoop_LatePickRejectedAndNextTurnUnaffected(t *testing.T) {
	gl, fc, ended, finishGap := startGameWithGap(t)
	fc.Advance(testPick)
	wait(t, ended, "pick timeout")

	late := func() error {
		return gl.BeginTurn("g1", "t1", func() error { t.Error("late pick was stored"); return nil })
	}
	if err := late(); err != service.ErrTurnOver {
		t.Errorf("pick during the gap = %v, want ErrTurnOver", err)
	}
	close(finishGap)
	wait(t, ended, "next turn")
	if err := late(); err != service.ErrTurnOver {
		t.Errorf("stale pick during the next turn = %v, want ErrTurnOver", err)
	}

	fc.Advance(testPick / 2)
	begin(t, gl, "t2")
	fc.Advance(testTurn - time.Second)
	assertNotEnded(t, ended, "next turn was cut short")
	fc.Advance(time.Second)
	wait(t, ended, "next turn to run its full time")
}

func TestGameLoop_StaleEndDoesNotEndNextTurn(t *testing.T) {
	gl, fc, ended, finishGap := startGameWithGap(t)
	begin(t, gl, "t1")
	fc.Advance(testTurn)
	wait(t, ended, "turn timeout")
	gl.EndGameTurn("g1", "t1")
	close(finishGap)
	wait(t, ended, "next turn")
	begin(t, gl, "t2")
	gl.EndGameTurn("g1", "t1")
	assertNotEnded(t, ended, "stale EndGameTurn ended the next turn")
}

func TestGameLoop_FailedPickCanBeRetried(t *testing.T) {
	gl, _, _ := startGame(t)
	failed := errors.New("disk full")
	if err := gl.BeginTurn("g1", "t1", func() error { return failed }); err != failed {
		t.Fatalf("err = %v, want the one from storing", err)
	}
	begin(t, gl, "t1")
	if err := gl.BeginTurn("g1", "t1", noPick); err != service.ErrTurnOver {
		t.Errorf("second pick = %v, want ErrTurnOver", err)
	}
}

func TestGameLoop_PickBeingStoredBeatsTimeout(t *testing.T) {
	gl, fc, ended := startGame(t)
	err := gl.BeginTurn("g1", "t1", func() error {
		fc.Advance(testPick)
		letTheLoopNoticeTheTimeout := 20 * time.Millisecond
		time.Sleep(letTheLoopNoticeTheTimeout)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	assertNotEnded(t, ended, "turn was skipped although the pick succeeded")
}

func TestGameLoop_PickTimeoutHandlerCanBeginTheTurn(t *testing.T) {
	for name, tapFirst := range map[string]bool{"nobody taps": false, "a tap gets in first": true} {
		t.Run(name, func(t *testing.T) {
			gl, fc, ends := startGame(t)
			begun := make(chan error, 1)
			gl.SetOnPickTimeoutHandler(func(_ context.Context, gameID, turnID string) {
				if tapFirst {
					begin(t, gl, "t1")
				}
				begun <- gl.BeginTurn(gameID, turnID, noPick)
			})
			fc.Advance(testPick)
			if err := <-begun; (err != nil) != tapFirst {
				t.Fatalf("BeginTurn in the handler = %v", err)
			}
			assertNotEnded(t, ends, "the turn ended instead of being played")
			fc.Advance(testTurn)
			wait(t, ends, "the end of the turn")
		})
	}
}

func TestGameLoop_SkipPick(t *testing.T) {
	gl, fc, ends := startGame(t)
	failed := errors.New("disk full")
	if err := gl.SkipPick("g1", "t1", func() error { return failed }); err != failed {
		t.Fatalf("err = %v, want the one from storing", err)
	}
	if err := gl.SkipPick("g1", "t1", noPick); err != nil {
		t.Fatal(err)
	}
	wait(t, ends, "the skipped turn to end")
	for name, late := range map[string]error{
		"skip": gl.SkipPick("g1", "t1", noPick), "pick": gl.BeginTurn("g1", "t1", noPick), "other turn": gl.SkipPick("g1", "t0", noPick),
	} {
		if late != service.ErrTurnOver {
			t.Errorf("%s after the skip = %v, want ErrTurnOver", name, late)
		}
	}
	fc.Advance(testPick + testTurn)
	assertNotEnded(t, ends, "the turn ended twice")
}
