package service

import (
	"slices"
	"sync"
)

const maxUnreadEvents = 64

type GameNotifier interface {
	Pub(gameID string, userID string, notif GameNotification)
	PubAll(gameID string, notif GameNotification)
	Sub(gameID string, userID string) (chan GameNotification, func())
	Subs(gameID string) []string
}

type GameNotification interface {
	GetType() string
	GetData() string
}

type gameSub struct {
	gameID, userID string
	events         chan GameNotification
}

type gameNotifier struct {
	mu   sync.Mutex
	subs []gameSub
}

func NewGameNotifier() GameNotifier {
	return &gameNotifier{}
}

func (gn *gameNotifier) Subs(gameID string) []string {
	gn.mu.Lock()
	defer gn.mu.Unlock()
	userIDs := []string{}
	for _, sub := range gn.subs {
		if sub.gameID == gameID && !slices.Contains(userIDs, sub.userID) {
			userIDs = append(userIDs, sub.userID)
		}
	}
	return userIDs
}

func (gn *gameNotifier) Sub(gameID string, userID string) (chan GameNotification, func()) {
	events := make(chan GameNotification, maxUnreadEvents)
	gn.mu.Lock()
	defer gn.mu.Unlock()
	gn.subs = append(gn.subs, gameSub{gameID, userID, events})
	return events, func() {
		gn.mu.Lock()
		defer gn.mu.Unlock()
		gn.subs = slices.DeleteFunc(gn.subs, func(s gameSub) bool { return s.events == events })
	}
}

func (gn *gameNotifier) Pub(gameID string, userID string, notif GameNotification) {
	gn.publish(notif, func(s gameSub) bool { return s.gameID == gameID && s.userID != userID })
}

func (gn *gameNotifier) PubAll(gameID string, notif GameNotification) {
	gn.publish(notif, func(s gameSub) bool { return s.gameID == gameID })
}

func (gn *gameNotifier) publish(notif GameNotification, isFor func(gameSub) bool) {
	gn.mu.Lock()
	defer gn.mu.Unlock()
	gn.subs = slices.DeleteFunc(gn.subs, func(s gameSub) bool { return isFor(s) && !s.deliverOrClose(notif) })
}

func (s gameSub) deliverOrClose(notif GameNotification) (delivered bool) {
	select {
	case s.events <- notif:
		return true
	default:
		close(s.events)
		return false
	}
}
