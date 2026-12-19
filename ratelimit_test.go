package emojix

import (
	"context"
	"emojix/usecase"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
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

func TestGuessFloodIsRefused(t *testing.T) {
	g := newSeatGame(t, 2)
	g.pick()
	p := g.players[1]
	word := g.state(g.players[0]).Word
	srv := &webServer{view: NewHTMLView(), emojixUsecase: g.uc}
	guess := func(text string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/game/"+g.id+"/guess", strings.NewReader(url.Values{"content": {text}}.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		srv.mux().ServeHTTP(w, withSession(r, p, "nick"))
		return w
	}

	accepted := 0
	for range 200 {
		if guess("nope").Code == http.StatusOK {
			accepted++
		}
	}
	if accepted == 0 || accepted == 200 {
		t.Fatalf("%d of 200 guesses at once accepted", accepted)
	}
	// Not a success, so the form keeps the text and shows the message.
	w := guess(word)
	if _, msg := userError(usecase.ErrTooFast); w.Code != http.StatusTooManyRequests ||
		!strings.Contains(w.Header().Get("Hx-Trigger"), `"rejected":{"message":"`+msg) {
		t.Errorf("refused guess = %d, Hx-Trigger %q", w.Code, w.Header().Get("Hx-Trigger"))
	}
	gs := g.state(p)
	if len(gs.Messages) != accepted {
		t.Errorf("%d guesses stored, want the %d accepted", len(gs.Messages), accepted)
	}
	for _, e := range gs.Leaderboard {
		if e.Score != 0 || (e.Me && e.GuessedWord) {
			t.Errorf("a refused guess changed the scores: %+v", e)
		}
	}

	g.advance(time.Second)
	if w := guess(word); w.Code != http.StatusOK || w.Header().Get("Hx-Trigger") != "guessed" {
		t.Errorf("same guess a second later = %d, Hx-Trigger %q", w.Code, w.Header().Get("Hx-Trigger"))
	}
}
