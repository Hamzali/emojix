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

// The pick timeout handler may still begin the turn. A tap that gets in first
// wins, and either way the turn is played once.
func TestGameLoop_PickTimeoutHandlerCanBeginTheTurn(t *testing.T) {
	for name, tapFirst := range map[string]bool{"nobody taps": false, "a tap gets in first": true} {
		t.Run(name, func(t *testing.T) {
			fc := servicetest.NewFakeClock()
			gl := service.NewGameLoop(fc)
			defer gl.Stop()
			ends, begun := make(chan string, 5), make(chan error, 5)
			gl.SetOnTurnEndHandler(func(_ context.Context, id string) { ends <- id })
			gl.SetOnPickTimeoutHandler(func(_ context.Context, gameID, turnID string) {
				if tapFirst {
					begin(t, gl, "t1")
				}
				begun <- gl.BeginTurn(gameID, turnID, noPick)
			})
			gl.Start(context.Background(), "g1", testTurn, testPick)
			gl.NextTurn("g1", "t1")
			fc.Advance(testPick)
			if err := <-begun; (err != nil) != tapFirst {
				t.Fatalf("BeginTurn in the handler = %v", err)
			}
			select {
			case <-ends:
				t.Fatal("the turn ended instead of being played")
			case <-time.After(20 * time.Millisecond):
			}
			fc.Advance(testTurn)
			select {
			case <-ends:
			case <-time.After(time.Second):
				t.Fatal("the turn never ended")
			}
			if len(ends) != 0 {
				t.Error("the turn ended twice")
			}
		})
	}
}

func TestGameLoop_SkipPick(t *testing.T) {
	fc := servicetest.NewFakeClock()
	gl := service.NewGameLoop(fc)
	defer gl.Stop()
	ends := make(chan string, 5)
	gl.SetOnTurnEndHandler(func(_ context.Context, id string) { ends <- id })
	gl.Start(context.Background(), "g1", testTurn, testPick)
	gl.NextTurn("g1", "t1")

	failed := errors.New("disk full")
	if err := gl.SkipPick("g1", "t1", func() error { return failed }); !errors.Is(err, failed) {
		t.Fatalf("err = %v, want the one from storing", err)
	}
	if err := gl.SkipPick("g1", "t1", noPick); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ends:
	case <-time.After(time.Second):
		t.Fatal("the skipped turn did not end")
	}
	for name, late := range map[string]error{
		"skip": gl.SkipPick("g1", "t1", noPick), "pick": gl.BeginTurn("g1", "t1", noPick), "other turn": gl.SkipPick("g1", "t0", noPick),
	} {
		if !errors.Is(late, service.ErrTurnOver) {
			t.Errorf("%s after the skip = %v, want ErrTurnOver", name, late)
		}
	}
	fc.Advance(testPick + testTurn)
	time.Sleep(10 * time.Millisecond)
	if len(ends) != 0 {
		t.Error("the turn ended twice")
	}
}
