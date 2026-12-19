package emojix

import (
	"context"
	"emojix/usecase"
	"errors"
	"net/http"
	"testing"
)

func TestFloodIsRefused(t *testing.T) {
	g := newSeatGame(t, 2)
	ctx := context.Background()
	p := g.players[1]
	flood := func(do func() error) (err error) {
		for range 200 {
			if err = do(); errors.Is(err, usecase.ErrTooFast) {
				return nil
			}
		}
		return errors.New("200 at once were accepted")
	}
	if err := flood(func() error { return g.uc.Message(ctx, g.id, p, "hi") }); err != nil {
		t.Errorf("chat: %v", err)
	}
	if err := g.uc.UpdateProfile(ctx, p, "Ann", "🦊"); !errors.Is(err, usecase.ErrTooFast) {
		t.Errorf("rename during a chat flood = %v, want the same limit", err)
	}
	g.pick()
	teller := g.players[0]
	if err := flood(func() error {
		err := g.uc.AddHint(ctx, g.id, teller, "🐶")
		return errors.Join(err, g.uc.UndoHint(ctx, g.id, teller))
	}); err != nil {
		t.Errorf("hints: %v", err)
	}
	if status, msg := userError(usecase.ErrTooFast); status != http.StatusTooManyRequests || msg == "" {
		t.Errorf("answer = %d %q", status, msg)
	}
}
