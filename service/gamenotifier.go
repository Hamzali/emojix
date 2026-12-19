package service

import (
	"crypto/rand"
	"encoding/hex"
	"log"
	"slices"
	"sync"
)

// subBuffer is how many events a subscriber may lag behind before it is dropped.
const subBuffer = 64

// GameNotifier fans events out to a game's subscribers. Publishing never
// blocks: a subscriber that falls too far behind is unsubscribed and its
// channel closed, so it has to reconnect and reload the state.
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

func generateRandomID() string {
	// Create a byte slice of size 16 (128 bits)
	bytes := make([]byte, 16)

	// Fill the byte slice with random values
	_, err := rand.Read(bytes)
	if err != nil {
		log.Println("failed to gen rand bytes")
		return ""
	}

	// Encode the bytes to a hexadecimal string
	id := hex.EncodeToString(bytes)

	return id
}

type gameSub struct {
	SubID     string
	UserID    string
	GameID    string
	NotifChan chan GameNotification
}
type gameNotifier struct {
	mu   sync.RWMutex
	subs []gameSub
}

func (gn *gameNotifier) Subs(gameID string) []string {
	gn.mu.RLock()
	defer gn.mu.RUnlock()

	subs := []string{}

	for _, sub := range gn.subs {
		if sub.GameID != gameID {
			continue
		}

		hasUserID := slices.Contains(subs, sub.UserID)

		if hasUserID {
			continue
		}

		subs = append(subs, sub.UserID)

	}

	return subs
}

func NewGameNotifier() GameNotifier {
	// we need to listen for channel in order to sub/unsub people as well
	// also think about one channel to funnel all the messages and filter at the sub side
	return &gameNotifier{subs: []gameSub{}}
}

func (gn *gameNotifier) Sub(gameID string, userID string) (chan GameNotification, func()) {
	ch := make(chan GameNotification, subBuffer)
	subID := generateRandomID()
	gs := gameSub{subID, userID, gameID, ch}

	gn.mu.Lock()
	gn.subs = append(gn.subs, gs)
	gn.mu.Unlock()

	return ch, func() {
		gn.mu.Lock()
		defer gn.mu.Unlock()
		gn.subs = slices.DeleteFunc(gn.subs, func(s gameSub) bool {
			return s.SubID == subID
		})
	}
}

func (gn *gameNotifier) Pub(gameID string, userID string, notif GameNotification) {
	gn.publish(notif, func(s gameSub) bool { return s.GameID == gameID && s.UserID != userID })
}

func (gn *gameNotifier) PubAll(gameID string, notif GameNotification) {
	gn.publish(notif, func(s gameSub) bool { return s.GameID == gameID })
}

// publish holds the lock while sending, which keeps events in the same order
// for every subscriber. The sends never block.
func (gn *gameNotifier) publish(notif GameNotification, match func(gameSub) bool) {
	gn.mu.Lock()
	defer gn.mu.Unlock()
	gn.subs = slices.DeleteFunc(gn.subs, func(s gameSub) bool {
		if !match(s) {
			return false
		}
		select {
		case s.NotifChan <- notif:
			return false
		default:
			close(s.NotifChan)
			return true
		}
	})
}
