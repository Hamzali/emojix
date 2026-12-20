package service

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"
)

// OnTurnEndHandler is the callback type for when a turn ends.
// It runs synchronously in the GameLoop's goroutine. ctx is done once that loop
// is stopped, also while the handler runs.
type OnTurnEndHandler func(ctx context.Context, gameID string)

// OnPickTimeoutHandler is called in the GameLoop's goroutine when turnID was not
// picked in time. The turn still waits: the handler may call BeginTurn, and if
// nobody has by the time it returns, the turn is over.
type OnPickTimeoutHandler func(ctx context.Context, gameID, turnID string)

// Clock interface for time-based operations. Allows deterministic testing.
type Clock interface {
	After(d time.Duration) <-chan time.Time
	Now() time.Time
}

// RealClock is the default clock implementation using real time.
type RealClock struct{}

func (RealClock) After(d time.Duration) <-chan time.Time {
	return time.After(d)
}

func (RealClock) Now() time.Time {
	return time.Now()
}

// ErrTurnOver is returned by BeginTurn when turnID can no longer be picked:
// the pick timed out, the word was already picked, or the loop is not running.
var ErrTurnOver = errors.New("turn is no longer waiting for a pick")

// GameLoop paces games: each turn waits for a pick, then plays, then calls the
// OnTurnEnd handler, which must either seat the NextTurn or StopGame.
// Signals name the turn they are meant for, so a late one never affects
// another turn.
type GameLoop interface {
	// Start begins the game loop for a game, which then waits for NextTurn.
	// pickDuration bounds the wait for BeginTurn; on expiry OnPickTimeout may still
	// begin the turn, else OnTurnEnd runs so the next teller can be seated.
	// turnDuration bounds play after BeginTurn.
	// Logs a warning and returns early if gameID already has an active loop.
	Start(ctx context.Context, gameID string, turnDuration, pickDuration time.Duration)

	// Running reports whether gameID has an active loop.
	Running(gameID string) bool

	// NextTurn seats turnID and starts its pick timer. Call it once after Start
	// and once per OnTurnEnd. No-op if the loop is not running.
	NextTurn(gameID, turnID string)

	// BeginTurn runs pick (which stores the word) and starts the turn timer,
	// atomically with respect to the pick timeout. Returns ErrTurnOver without
	// calling pick if turnID is not waiting for a pick. If pick fails its error
	// is returned and the turn keeps waiting.
	BeginTurn(gameID, turnID string, pick func() error) error

	// SkipPick ends turnID without a pick. It runs store (which stores that) under
	// the same rules as BeginTurn runs pick, so only one of the two happens.
	SkipPick(gameID, turnID string, store func() error) error

	// EndGameTurn signals that turnID is over before its time, e.g. all have guessed. No-op unless
	// that turn is being played.
	EndGameTurn(gameID, turnID string)

	// SetOnTurnEndHandler sets the handler called when a turn ends.
	// Must be called before Start.
	SetOnTurnEndHandler(handler OnTurnEndHandler)

	// SetOnPickTimeoutHandler sets the optional handler called when a pick is due.
	// Must be called before Start.
	SetOnPickTimeoutHandler(handler OnPickTimeoutHandler)

	// StopGame cancels a specific game's loop (e.g., game ended, all players left).
	StopGame(gameID string)

	// Stop cancels ALL game loops (e.g., server shutdown).
	Stop()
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

	mu        sync.Mutex // held while the pick is stored; guards phase
	phase     turnPhase
	playTimer <-chan time.Time // set before decided is closed
	decided   chan struct{}    // closed once the turn began or was skipped
	ended     chan struct{}    // buffered; over before its time
}

type runningGame struct {
	cancel       context.CancelFunc
	turnDuration time.Duration
	pickDuration time.Duration
	turns        chan *loopTurn
	current      *loopTurn // guarded by gameLoop.mu
}

type gameLoop struct {
	mu            sync.Mutex
	games         map[string]*runningGame
	clock         Clock
	onTurnEnd     OnTurnEndHandler
	onPickTimeout OnPickTimeoutHandler
}

// NewRealClock creates a new RealClock that uses real time.
func NewRealClock() Clock {
	return RealClock{}
}

func NewGameLoop(clock Clock) GameLoop {
	return &gameLoop{games: make(map[string]*runningGame), clock: clock}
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
	go l.run(ctx, gameID, g)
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
		ended:     make(chan struct{}, 1),
	}
	select {
	case g.turns <- t:
		g.current = t
	default:
		log.Printf("WARNING: GameLoop.NextTurn called twice for game %s", gameID)
	}
}

// turn returns the seated turn and its play time, or nil if it isn't turnID.
func (l *gameLoop) turn(gameID, turnID string) (*loopTurn, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	g, ok := l.games[gameID]
	if !ok || g.current == nil || g.current.id != turnID {
		return nil, 0
	}
	return g.current, g.turnDuration
}

func (l *gameLoop) BeginTurn(gameID, turnID string, pick func() error) error {
	t, turnDuration := l.turn(gameID, turnID)
	if t == nil {
		return ErrTurnOver
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.phase != turnPicking {
		return ErrTurnOver
	}
	if err := pick(); err != nil {
		return err
	}
	t.phase = turnPlaying
	t.playTimer = l.clock.After(turnDuration)
	close(t.decided)
	return nil
}

func (l *gameLoop) SkipPick(gameID, turnID string, store func() error) error {
	t, _ := l.turn(gameID, turnID)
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
	t.phase = turnOver
	close(t.decided)
	return nil
}

func (l *gameLoop) EndGameTurn(gameID, turnID string) {
	t, _ := l.turn(gameID, turnID)
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.phase != turnPlaying {
		return
	}
	select {
	case t.ended <- struct{}{}:
	default: // already signaled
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
	l.games = make(map[string]*runningGame)
}

func (l *gameLoop) run(ctx context.Context, gameID string, g *runningGame) {
	for {
		var t *loopTurn
		select {
		case <-ctx.Done():
			return
		case t = <-g.turns:
		}

		select {
		case <-ctx.Done():
		case <-t.decided:
		case <-t.pickTimer:
			if l.onPickTimeout != nil && ctx.Err() == nil {
				l.onPickTimeout(ctx, gameID, t.id)
			}
		}

		// A pick that got in before this point wins; a later one is rejected.
		t.mu.Lock()
		playing := t.phase == turnPlaying
		if !playing {
			t.phase = turnOver
		}
		t.mu.Unlock()

		if playing {
			select {
			case <-ctx.Done():
			case <-t.ended:
			case <-t.playTimer:
			}
			t.mu.Lock()
			t.phase = turnOver
			t.mu.Unlock()
		}

		if ctx.Err() != nil {
			return
		}
		if l.onTurnEnd != nil {
			l.onTurnEnd(ctx, gameID)
		}
	}
}
