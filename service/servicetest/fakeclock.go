package servicetest

import (
	"slices"
	"sync"
	"time"
)

type FakeClock struct {
	mu     sync.Mutex
	now    time.Time
	timers []fakeTimer
}

type fakeTimer struct {
	firesAt time.Time
	ch      chan time.Time
}

func NewFakeClock() *FakeClock {
	return &FakeClock{now: time.Now()}
}

func (fc *FakeClock) After(d time.Duration) <-chan time.Time {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	t := fakeTimer{firesAt: fc.now.Add(d), ch: make(chan time.Time, 1)}
	fc.timers = append(fc.timers, t)
	return t.ch
}

func (fc *FakeClock) Advance(d time.Duration) {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	fc.now = fc.now.Add(d)
	fc.timers = slices.DeleteFunc(fc.timers, func(t fakeTimer) bool {
		due := !fc.now.Before(t.firesAt)
		if due {
			t.ch <- t.firesAt
		}
		return due
	})
}

func (fc *FakeClock) Now() time.Time {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	return fc.now
}

func (fc *FakeClock) PendingTimers() int {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	return len(fc.timers)
}
