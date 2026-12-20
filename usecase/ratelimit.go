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

// The same for new games, which are rare and can bring a whole word list.
const (
	gameBurst    = 10
	gameInterval = 30 * time.Second
)

// rateLimiter slows down scripts. One is shared by everything that stores
// something and tells the whole room about it, another one by new games.
type rateLimiter struct {
	burst    int
	interval time.Duration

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
	until = until.Add(l.interval)
	if until.Sub(now) > time.Duration(l.burst)*l.interval {
		return ErrTooFast
	}
	l.busy[userID] = until
	return nil
}
