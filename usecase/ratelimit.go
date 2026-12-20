package usecase

import (
	"errors"
	"sync"
	"time"
)

var ErrTooFast = errors.New("too many requests from this user")

const (
	actionBurst    = 60
	actionInterval = 80 * time.Millisecond
)

const (
	newGameBurst    = 10
	newGameInterval = 30 * time.Second
)

type rateLimiter struct {
	burst    int
	interval time.Duration

	mu          sync.Mutex
	fullAgainAt map[string]time.Time
	pruned      time.Time
}

func (l *rateLimiter) allow(userID string, now time.Time) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.fullAgainAt == nil {
		l.fullAgainAt = map[string]time.Time{}
	}
	if now.Sub(l.pruned) > time.Minute {
		l.pruned = now
		for id, until := range l.fullAgainAt {
			if !until.After(now) {
				delete(l.fullAgainAt, id)
			}
		}
	}

	until := l.fullAgainAt[userID]
	if until.Before(now) {
		until = now
	}
	until = until.Add(l.interval)
	if until.Sub(now) > time.Duration(l.burst)*l.interval {
		return ErrTooFast
	}
	l.fullAgainAt[userID] = until
	return nil
}

func (l *rateLimiter) full(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.fullAgainAt[key].Sub(now)+l.interval > time.Duration(l.burst)*l.interval
}
