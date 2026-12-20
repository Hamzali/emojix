package service

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"
)

type OnTurnEndHandler func(ctx context.Context, gameID string)

type OnPickTimeoutHandler func(ctx context.Context, gameID, turnID string)

type Clock interface {
	After(d time.Duration) <-chan time.Time
	Now() time.Time
}

type RealClock struct{}

func (RealClock) After(d time.Duration) <-chan time.Time { return time.After(d) }

func (RealClock) Now() time.Time { return time.Now() }

func NewRealClock() Clock { return RealClock{} }

var ErrTurnOver = errors.New("turn is no longer waiting for a pick")

type GameLoop interface {
	SetOnTurnEndHandler(handler OnTurnEndHandler)
	SetOnPickTimeoutHandler(handler OnPickTimeoutHandler)

	Start(ctx context.Context, gameID string, turnDuration, pickDuration time.Duration)
	Running(gameID string) bool
	StopGame(gameID string)
	Stop()

	NextTurn(gameID, turnID string)
	BeginTurn(gameID, turnID string, storePick func() error) error
	SkipPick(gameID, turnID string, storeSkip func() error) error
	EndGameTurn(gameID, turnID string)
}

type turnPhase int

const (
	turnPicking turnPhase = iota
	turnPlaying
	turnOver
)

type loopTurn struct {
	id        string
	pickTimer <-chan time.Time
	decided   chan struct{}
	ended     chan struct{}

	mu        sync.Mutex
	phase     turnPhase
	playTimer <-chan time.Time
}

func (t *loopTurn) endIfNotPlaying() (playing bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.phase != turnPlaying {
		t.phase = turnOver
	}
	return t.phase == turnPlaying
}

func (t *loopTurn) end() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.phase == turnPlaying {
		t.phase = turnOver
		close(t.ended)
	}
}

type runningGame struct {
	cancel       context.CancelFunc
	turnDuration time.Duration
	pickDuration time.Duration
	turns        chan *loopTurn
	current      *loopTurn
}

type gameLoop struct {
	mu            sync.Mutex
	games         map[string]*runningGame
	clock         Clock
	onTurnEnd     OnTurnEndHandler
	onPickTimeout OnPickTimeoutHandler
}

func NewGameLoop(clock Clock) GameLoop {
	return &gameLoop{
		games:         map[string]*runningGame{},
		clock:         clock,
		onTurnEnd:     func(context.Context, string) {},
		onPickTimeout: func(context.Context, string, string) {},
	}
}

func (l *gameLoop) SetOnTurnEndHandler(handler OnTurnEndHandler) {
	l.onTurnEnd = handler
}

func (l *gameLoop) SetOnPickTimeoutHandler(handler OnPickTimeoutHandler) {
	l.onPickTimeout = handler
}

func (l *gameLoop) Running(gameID string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	_, ok := l.games[gameID]
	return ok
}

func (l *gameLoop) Start(ctx context.Context, gameID string, turnDuration, pickDuration time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, ok := l.games[gameID]; ok {
		log.Printf("WARNING: GameLoop.Start called twice for game %s", gameID)
		return
	}
	ctx, cancel := context.WithCancel(ctx)
	g := &runningGame{
		cancel:       cancel,
		turnDuration: turnDuration,
		pickDuration: pickDuration,
		turns:        make(chan *loopTurn, 1),
	}
	l.games[gameID] = g
	go l.run(ctx, gameID, g.turns)
}

func (l *gameLoop) NextTurn(gameID, turnID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	g, ok := l.games[gameID]
	if !ok {
		return
	}
	t := &loopTurn{
		id:        turnID,
		pickTimer: l.clock.After(g.pickDuration),
		decided:   make(chan struct{}),
		ended:     make(chan struct{}),
	}
	select {
	case g.turns <- t:
		g.current = t
	default:
		log.Printf("WARNING: GameLoop.NextTurn called twice for game %s", gameID)
	}
}

func (l *gameLoop) seatedTurn(gameID, turnID string) (t *loopTurn, turnDuration time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	g, ok := l.games[gameID]
	if !ok || g.current == nil || g.current.id != turnID {
		return nil, 0
	}
	return g.current, g.turnDuration
}

func (l *gameLoop) BeginTurn(gameID, turnID string, storePick func() error) error {
	return l.decide(gameID, turnID, turnPlaying, storePick)
}

func (l *gameLoop) SkipPick(gameID, turnID string, storeSkip func() error) error {
	return l.decide(gameID, turnID, turnOver, storeSkip)
}

func (l *gameLoop) decide(gameID, turnID string, next turnPhase, store func() error) error {
	t, turnDuration := l.seatedTurn(gameID, turnID)
	if t == nil {
		return ErrTurnOver
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.phase != turnPicking {
		return ErrTurnOver
	}
	if err := store(); err != nil {
		return err
	}
	if next == turnPlaying {
		t.playTimer = l.clock.After(turnDuration)
	}
	t.phase = next
	close(t.decided)
	return nil
}

func (l *gameLoop) EndGameTurn(gameID, turnID string) {
	if t, _ := l.seatedTurn(gameID, turnID); t != nil {
		t.end()
	}
}

func (l *gameLoop) StopGame(gameID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if g, ok := l.games[gameID]; ok {
		g.cancel()
		delete(l.games, gameID)
	}
}

func (l *gameLoop) Stop() {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, g := range l.games {
		g.cancel()
	}
	clear(l.games)
}

func (l *gameLoop) run(ctx context.Context, gameID string, turns <-chan *loopTurn) {
	for {
		var t *loopTurn
		select {
		case <-ctx.Done():
			return
		case t = <-turns:
		}

		select {
		case <-ctx.Done():
		case <-t.decided:
		case <-t.pickTimer:
			if ctx.Err() == nil {
				l.onPickTimeout(ctx, gameID, t.id)
			}
		}

		if t.endIfNotPlaying() {
			select {
			case <-ctx.Done():
			case <-t.ended:
			case <-t.playTimer:
			}
			t.end()
		}

		if ctx.Err() != nil {
			return
		}
		l.onTurnEnd(ctx, gameID)
	}
}
