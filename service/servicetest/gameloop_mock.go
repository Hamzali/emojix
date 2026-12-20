package servicetest

import (
	"context"
	"emojix/service"
	"time"
)

// MockGameLoop is a mock implementation of service.GameLoop for testing.
// Embeds the service.GameLoop interface for default no-op on unimplemented methods.
type MockGameLoop struct {
	service.GameLoop

	StartMock                 func(ctx context.Context, gameID string, turnDuration, pickDuration time.Duration)
	StartCalled               bool
	RunningMock               func(gameID string) bool
	NextTurnMock              func(gameID, turnID string)
	BeginTurnMock             func(gameID, turnID string) error
	BeginTurnCalled           bool
	EndGameTurnMock           func(gameID, turnID string)
	EndGameTurnCalled         bool
	SetOnTurnEndHandlerMock   func(handler service.OnTurnEndHandler)
	SetOnTurnEndHandlerCalled bool
	OnTurnEndHandler          service.OnTurnEndHandler
	StopGameMock              func(gameID string)
	StopGameCalled            bool
	StopMock                  func()
	StopCalled                bool
}

func (m *MockGameLoop) Start(ctx context.Context, gameID string, turnDuration, pickDuration time.Duration) {
	m.StartCalled = true
	if m.StartMock != nil {
		m.StartMock(ctx, gameID, turnDuration, pickDuration)
	}
}

func (m *MockGameLoop) Running(gameID string) bool {
	if m.RunningMock != nil {
		return m.RunningMock(gameID)
	}
	return false
}

func (m *MockGameLoop) NextTurn(gameID, turnID string) {
	if m.NextTurnMock != nil {
		m.NextTurnMock(gameID, turnID)
	}
}

// BeginTurn runs pick unless BeginTurnMock returns an error.
func (m *MockGameLoop) BeginTurn(gameID, turnID string, pick func() error) error {
	m.BeginTurnCalled = true
	if m.BeginTurnMock != nil {
		if err := m.BeginTurnMock(gameID, turnID); err != nil {
			return err
		}
	}
	return pick()
}

func (m *MockGameLoop) SkipPick(gameID, turnID string, store func() error) error { return store() }

func (m *MockGameLoop) EndGameTurn(gameID, turnID string) {
	m.EndGameTurnCalled = true
	if m.EndGameTurnMock != nil {
		m.EndGameTurnMock(gameID, turnID)
	}
}

func (m *MockGameLoop) SetOnTurnEndHandler(handler service.OnTurnEndHandler) {
	m.SetOnTurnEndHandlerCalled = true
	m.OnTurnEndHandler = handler
	if m.SetOnTurnEndHandlerMock != nil {
		m.SetOnTurnEndHandlerMock(handler)
	}
}

func (m *MockGameLoop) SetOnPickTimeoutHandler(service.OnPickTimeoutHandler) {}

// FireOnTurnEnd invokes the handler captured by SetOnTurnEndHandler, if any.
// It allows tests to drive onTurnEnd deterministically without real timers.
func (m *MockGameLoop) FireOnTurnEnd(ctx context.Context, gameID string) {
	if m.OnTurnEndHandler != nil {
		m.OnTurnEndHandler(ctx, gameID)
	}
}

func (m *MockGameLoop) StopGame(gameID string) {
	m.StopGameCalled = true
	if m.StopGameMock != nil {
		m.StopGameMock(gameID)
	}
}

func (m *MockGameLoop) Stop() {
	m.StopCalled = true
	if m.StopMock != nil {
		m.StopMock()
	}
}
