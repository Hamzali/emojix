package servicetest

import (
	"emojix/service"
	"sync"
)

type MockGameNotifier struct {
	service.GameNotifier

	mu sync.Mutex

	PubMock    func(gameID string, userID string, notif service.GameNotification)
	PubCalled  bool
	PubAllMock func(gameID string, notif service.GameNotification)

	SubMock  func(gameID string, userID string) (chan service.GameNotification, func())
	SubsMock func(gameID string) []string
}

func (m *MockGameNotifier) Pub(gameID string, userID string, notif service.GameNotification) {
	m.mu.Lock()
	m.PubCalled = true
	m.mu.Unlock()
	if m.PubMock != nil {
		m.PubMock(gameID, userID, notif)
	}
}

func (m *MockGameNotifier) PubAll(gameID string, notif service.GameNotification) {
	if m.PubAllMock != nil {
		m.PubAllMock(gameID, notif)
	}
}

func (m *MockGameNotifier) Sub(gameID string, userID string) (chan service.GameNotification, func()) {
	return m.SubMock(gameID, userID)
}

func (m *MockGameNotifier) Subs(gameID string) []string {
	return m.SubsMock(gameID)
}
