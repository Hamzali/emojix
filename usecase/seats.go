package usecase

import (
	"context"
	"emojix/model"
	"log"
	"slices"
	"sync"
	"time"
)

type seat struct{ gameID, userID string }

type seatWatcher struct {
	mu    sync.Mutex
	seats map[seat]*seatPresence
}

type seatPresence struct {
	streams        int
	absentSince    time.Time
	releasePending bool
}

func (w *seatWatcher) getLocked(s seat) *seatPresence {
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
	e.seats.getLocked(s).streams++
}

func (e *emojixUsecase) streamClosed(s seat) {
	e.seats.mu.Lock()
	defer e.seats.mu.Unlock()
	p := e.seats.getLocked(s)
	if p.streams--; p.streams == 0 {
		e.startAbsenceLocked(s, p)
	}
}

func (e *emojixUsecase) seatAbsent(s seat) {
	e.seats.mu.Lock()
	defer e.seats.mu.Unlock()
	if p := e.seats.getLocked(s); p.streams == 0 && !p.releasePending {
		e.startAbsenceLocked(s, p)
	}
}

func (e *emojixUsecase) startAbsenceLocked(s seat, p *seatPresence) {
	p.absentSince = e.clock.Now()
	if !p.releasePending {
		p.releasePending = true
		go e.releaseWhenGone(s, p)
	}
}

func (e *emojixUsecase) cameBack(s seat) bool {
	e.seats.mu.Lock()
	defer e.seats.mu.Unlock()
	return e.seats.seats[s] != nil
}

func (e *emojixUsecase) releaseWhenGone(s seat, p *seatPresence) {
	for {
		e.seats.mu.Lock()
		if p.streams > 0 {
			p.releasePending = false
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

func (e *emojixUsecase) releaseSeat(ctx context.Context, s seat) error {
	e.startMu.Lock()
	defer e.startMu.Unlock()
	if e.cameBack(s) || e.isFinished(ctx, s.gameID) {
		return nil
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
		over, err := e.noTurnsLeft(ctx, s.gameID, e.filterActivePlayers(players))
		if err != nil {
			return err
		}
		if over {
			return e.finishGameLocked(ctx, s.gameID)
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
		e.pauseGameLocked(s.gameID)
	} else if e.cameBack(s) {
		e.gameNotifier.PubAll(s.gameID, &ResyncNotification{})
	}
	return nil
}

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
	pausing := len(active) < minPlayersToStart
	if !pausing && !allGuessed(active, scores, turn) {
		return nil
	}
	if err := e.gameRepo.EndTurn(ctx, turn.ID); err != nil {
		return err
	}
	if !pausing {
		e.gameLoop.EndGameTurn(gameID, turn.ID)
	}
	return nil
}
