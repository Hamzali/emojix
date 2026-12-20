package usecase

import (
	"errors"
	"testing"
	"time"
)

func TestRateLimiter(t *testing.T) {
	l := rateLimiter{burst: limitBurst, interval: limitInterval}
	now := time.Now()
	allowed := func(user string, tries int) (n int) {
		for range tries {
			if err := l.allow(user, now); err == nil {
				n++
			} else if !errors.Is(err, ErrTooFast) {
				t.Fatal(err)
			}
		}
		return n
	}

	if n := allowed("ann", 500); n != limitBurst {
		t.Errorf("burst of 500: %d allowed, want %d", n, limitBurst)
	}
	if n := allowed("bob", 1); n != 1 {
		t.Error("one user's flood slows down another")
	}
	now = now.Add(time.Second) // refusals must not have made the wait longer
	if n := allowed("ann", 500); n != int(time.Second/limitInterval) {
		t.Errorf("a second later: %d allowed, want %d", n, time.Second/limitInterval)
	}
	for range 100 { // emojis tapped as fast as a thumb can, 10 s long
		now = now.Add(100 * time.Millisecond)
		if allowed("cat", 1) != 1 {
			t.Fatal("ordinary use is refused")
		}
	}

	now = now.Add(2 * time.Minute)
	allowed("dan", 1)
	if len(l.busy) != 1 {
		t.Errorf("%d users remembered, want only the active one", len(l.busy))
	}
}
