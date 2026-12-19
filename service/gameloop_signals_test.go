package service_test

import (
	"context"
	"emojix/service"
	"emojix/service/servicetest"
	"errors"
	"testing"
	"time"
)

// newSignalLoop starts g1/t1. The handler reports on ended and then waits for
// release, so tests can act during the gap between turns.
func newSignalLoop(t *testing.T) (gl service.GameLoop, fc *servicetest.FakeClock, ended, release chan struct{}) {
	t.Helper()
	fc = servicetest.NewFakeClock()
	ended, release = make(chan struct{}, 4), make(chan struct{})
	gl = service.NewGameLoop(fc)
	gl.SetOnTurnEndHandler(func(context.Context, string) {
		ended <- struct{}{}
		<-release
		gl.NextTurn("g1", "t2")
		ended <- struct{}{}
	})
	t.Cleanup(gl.Stop)
	gl.Start(context.Background(), "g1", testTurn, testPick)
	gl.NextTurn("g1", "t1")
	return gl, fc, ended, release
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

func TestGameLoop_LatePickRejectedAndNextTurnUnaffected(t *testing.T) {
	gl, fc, ended, release := newSignalLoop(t)
	fc.Advance(testPick)
	wait(t, ended, "pick timeout")

	late := func() error {
		return gl.BeginTurn("g1", "t1", func() error { t.Error("late pick was stored"); return nil })
	}
	if err := late(); err != service.ErrTurnOver {
		t.Errorf("pick during the gap = %v, want ErrTurnOver", err)
	}
	close(release)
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
	gl, fc, ended, release := newSignalLoop(t)
	begin(t, gl, "t1")
	fc.Advance(testTurn)
	wait(t, ended, "turn timeout")
	gl.EndGameTurn("g1", "t1") // last guess lands right after the timeout
	close(release)
	wait(t, ended, "next turn")
	begin(t, gl, "t2")
	gl.EndGameTurn("g1", "t1")
	assertNotEnded(t, ended, "stale EndGameTurn ended the next turn")
}

func TestGameLoop_FailedPickCanBeRetried(t *testing.T) {
	gl, _, _, release := newSignalLoop(t)
	defer close(release)
	boom := errors.New("boom")
	if err := gl.BeginTurn("g1", "t1", func() error { return boom }); err != boom {
		t.Fatalf("err = %v, want boom", err)
	}
	begin(t, gl, "t1")
	if err := gl.BeginTurn("g1", "t1", noPick); err != service.ErrTurnOver {
		t.Errorf("second pick = %v, want ErrTurnOver", err)
	}
}

func TestGameLoop_PickBeingStoredBeatsTimeout(t *testing.T) {
	gl, fc, ended, release := newSignalLoop(t)
	defer close(release)
	err := gl.BeginTurn("g1", "t1", func() error {
		fc.Advance(testPick)              // timeout fires mid-write
		time.Sleep(20 * time.Millisecond) // let the loop notice it
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	assertNotEnded(t, ended, "turn was skipped although the pick succeeded")
}
