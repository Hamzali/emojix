package usecase

import (
	"errors"
	"sync"
	"time"
)

var ErrTooFast = errors.New("too many requests from this user")

// A user may do this many things at once, then one per interval. Tapping
// emojis as fast as possible is about 10 a second and must always work.
const (
	limitBurst    = 60
	limitInterval = 80 * time.Millisecond
)

// rateLimiter slows down scripts that flood a room. It is shared by everything
// that stores something and tells the whole room about it.
type rateLimiter struct {
	mu     sync.Mutex
	busy   map[string]time.Time // when the user's allowance is full again
	pruned time.Time
}

func (l *rateLimiter) allow(userID string, now time.Time) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.busy == nil {
		l.busy = map[string]time.Time{}
	}
	if now.Sub(l.pruned) > time.Minute {
		l.pruned = now
		for id, until := range l.busy {
			if !until.After(now) {
				delete(l.busy, id)
			}
		}
	}

	until := l.busy[userID]
	if until.Before(now) {
		until = now
	}
	until = until.Add(limitInterval)
	if until.Sub(now) > limitBurst*limitInterval {
		return ErrTooFast
	}
	l.busy[userID] = until
	return nil
}
