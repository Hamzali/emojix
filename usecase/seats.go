package usecase

import (
	"context"
	"emojix/model"
	"log"
	"slices"
	"sync"
	"time"
)

// seat is one player's place in one game.
type seat struct{ gameID, userID string }

// seatWatcher knows which seats have an open event stream. Streams come and go
// with every page refresh, so a seat is released only once it had none for the
// whole Timings.Rejoin, with at most one release pending per seat.
type seatWatcher struct {
	mu    sync.Mutex
	seats map[seat]*seatPresence
}

type seatPresence struct {
	streams     int
	absentSince time.Time // when the last stream closed
	pending     bool      // a goroutine is waiting to release the seat
}

// get returns the presence of s. Callers hold mu.
func (w *seatWatcher) get(s seat) *seatPresence {
	if w.seats == nil {
		w.seats = map[seat]*seatPresence{}
	}
	if w.seats[s] == nil {
		w.seats[s] = &seatPresence{}
	}
	return w.seats[s]
}

func (e *emojixUsecase) streamOpened(s seat) {
	e.seats.mu.Lock()
	defer e.seats.mu.Unlock()
	e.seats.get(s).streams++
}

func (e *emojixUsecase) streamClosed(s seat) {
	e.seats.mu.Lock()
	defer e.seats.mu.Unlock()
	p := e.seats.get(s)
	p.streams--
	if p.streams > 0 {
		return
	}
	p.absentSince = e.clock.Now()
	if !p.pending {
		p.pending = true
		go e.releaseWhenGone(s, p)
	}
}

// seatAbsent starts the grace period of a seat that has no stream to close:
// after a server restart, or when it was just taken. Not everyone who loads the
// page ever connects, e.g. link previews. No-op if it is being watched already.
func (e *emojixUsecase) seatAbsent(s seat) {
	e.seats.mu.Lock()
	defer e.seats.mu.Unlock()
	if p := e.seats.get(s); p.streams == 0 && !p.pending {
		p.absentSince = e.clock.Now()
		p.pending = true
		go e.releaseWhenGone(s, p)
	}
}

// seatWatched reports whether the seat has a stream, or had one just now and
// started a new grace period.
func (e *emojixUsecase) seatWatched(s seat) bool {
	e.seats.mu.Lock()
	defer e.seats.mu.Unlock()
	return e.seats.seats[s] != nil
}

func (e *emojixUsecase) releaseWhenGone(s seat, p *seatPresence) {
	for {
		e.seats.mu.Lock()
		if p.streams > 0 {
			p.pending = false
			e.seats.mu.Unlock()
			return
		}
		left := p.absentSince.Add(e.timings.Rejoin).Sub(e.clock.Now())
		if left <= 0 {
			delete(e.seats.seats, s)
			e.seats.mu.Unlock()
			break
		}
		e.seats.mu.Unlock()
		<-e.clock.After(left)
	}
	if err := e.releaseSeat(context.Background(), s); err != nil {
		log.Printf("failed to release a seat in game %q: %v", s.gameID, err)
	}
}

type UserLeftNotification struct{}

func (gmn *UserLeftNotification) GetType() string { return "left" }
func (gmn *UserLeftNotification) GetData() string { return "" }

// releaseSeat marks the player as gone and stops the others from playing a turn
// that has become pointless. No-op if the seat is free already or the player is
// back.
func (e *emojixUsecase) releaseSeat(ctx context.Context, s seat) error {
	e.startMu.Lock()
	defer e.startMu.Unlock()
	if e.seatWatched(s) {
		return nil // came back while this waited for the lock
	}
	if e.isFinished(ctx, s.gameID) {
		return nil // keep who was there at the end
	}

	players, err := e.gameRepo.GetPlayers(ctx, s.gameID)
	if err != nil {
		return err
	}
	others := e.filterActivePlayers(players)
	seated := len(others)
	others = slices.DeleteFunc(others, func(p model.Player) bool { return p.ID == s.userID })
	if len(others) == seated {
		return nil
	}
	if len(others) == 1 {
		// The last one waits only if this player or they still have a turn: a lost
		// connection must not cost it. Who left earlier is not waited for. If this
		// fails the seat stays taken, so the next page to connect leads here again.
		over, err := e.noTurnsLeft(ctx, s.gameID, e.filterActivePlayers(players))
		if err != nil {
			return err
		}
		if over {
			return e.finishGame(ctx, s.gameID)
		}
	}
	if err := e.gameRepo.SetPlayerState(ctx, s.gameID, s.userID, model.InactivePlayerState); err != nil {
		return err
	}
	e.gameNotifier.Pub(s.gameID, s.userID, &UserLeftNotification{})

	if err := e.endPointlessTurn(ctx, s.gameID, others); err != nil {
		log.Printf("failed to end the turn of game %q: %v", s.gameID, err)
	}
	if len(others) < minPlayersToStart {
		e.pauseGame(s.gameID)
	} else if e.seatWatched(s) {
		// Came back during the release, so connected but without a seat. Loading
		// the page again takes one, as it does after a pause. Streams opened from
		// now on see for themselves that the seat is gone.
		e.gameNotifier.PubAll(s.gameID, &ResyncNotification{})
	}
	return nil
}

// endPointlessTurn ends the running turn if too few players are left to play it,
// or nobody who still has to guess.
func (e *emojixUsecase) endPointlessTurn(ctx context.Context, gameID string, active []model.Player) error {
	if !e.gameLoop.Running(gameID) {
		return nil
	}
	turn, err := e.gameRepo.GetLatestTurn(ctx, gameID)
	if err != nil {
		return err
	}
	if turn.StartedAt.IsZero() || e.turnOver(turn) {
		return nil
	}
	scores, err := e.gameRepo.GetScores(ctx, gameID)
	if err != nil {
		return err
	}
	stillGuessing := slices.ContainsFunc(active, func(p model.Player) bool {
		return p.ID != turn.TellerID && !solvedTurn(scores, turn.ID, p.ID)
	})
	pausing := len(active) < minPlayersToStart
	if stillGuessing && !pausing {
		return nil
	}
	if err := e.gameRepo.EndTurn(ctx, turn.ID); err != nil {
		return err
	}
	if !pausing { // pausing stops the whole loop
		e.gameLoop.EndGameTurn(gameID, turn.ID)
	}
	return nil
}
