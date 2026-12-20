package servicetest

import (
	"context"
	"emojix/service"
	"time"
)

type MockGameLoop struct {
	service.GameLoop

	StartMock         func(ctx context.Context, gameID string, turnDuration, pickDuration time.Duration)
	StartCalled       bool
	RunningMock       func(gameID string) bool
	BeginTurnMock     func(gameID, turnID string) error
	EndGameTurnMock   func(gameID, turnID string)
	EndGameTurnCalled bool
	StopGameMock      func(gameID string)
	StopGameCalled    bool

	onTurnEnd service.OnTurnEndHandler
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

func (m *MockGameLoop) NextTurn(gameID, turnID string) {}

func (m *MockGameLoop) BeginTurn(gameID, turnID string, pick func() error) error {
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
	m.onTurnEnd = handler
}

func (m *MockGameLoop) SetOnPickTimeoutHandler(service.OnPickTimeoutHandler) {}

func (m *MockGameLoop) FireOnTurnEnd(ctx context.Context, gameID string) {
	m.onTurnEnd(ctx, gameID)
}

func (m *MockGameLoop) StopGame(gameID string) {
	m.StopGameCalled = true
	if m.StopGameMock != nil {
		m.StopGameMock(gameID)
	}
}
