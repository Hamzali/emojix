package emojix

import (
	"emojix/usecase"
	"net/url"
	"strings"
	"testing"
	"time"
)

// A finished game on the real server: connecting, losing the connection and
// restarting must neither change it nor make any page reload forever.
func TestFinishedGame_StaysFinishedForEveryPage(t *testing.T) {
	w := newRtWorld(t, usecase.Timings{Turn: time.Minute, Pick: 100 * time.Millisecond, Gap: time.Millisecond, Rejoin: 50 * time.Millisecond})
	ann, bob := w.player(), w.player()
	_, game, _ := ann.do("POST", "/game/new", url.Values{"list-id": {"l1"}, "rounds": {"1"}})
	ann.game = game
	bob.join(game)
	live := []*rtStream{ann.connect(ann.page()), bob.connect(bob.page())}
	for _, s := range live {
		s.next("gameover") // nobody picks, so both turns run out
	}

	for _, when := range []string{"after the end", "after a restart"} {
		page := ann.page()
		if !strings.Contains(page, "Play again") {
			t.Fatalf("%s: no final screen", when)
		}
		s := ann.connect(page)
		late := w.player()
		late.game = game
		if strings.Contains(late.page(), "sse-connect") {
			t.Errorf("%s: a visitor without a seat would be refused and reload forever", when)
		}
		time.Sleep(200 * time.Millisecond) // bob is away for longer than Rejoin
		for len(s.events) > 0 {
			if e := <-s.events; e.typ != "init" {
				t.Errorf("%s: event %q", when, e.typ)
			}
		}
		if ann.page() != page {
			t.Errorf("%s: page changed", when)
		}
		if w.loop.Running(strings.TrimPrefix(game, "/game/")) {
			t.Errorf("%s: game runs again", when)
		}
		w.shutdown()
		w.boot()
	}

	// A final screen that missed the rematch announcement catches up.
	page := bob.page()
	if _, next, _ := ann.do("POST", game+"/again", url.Values{}); next == game || next == "" {
		t.Fatalf("rematch = %q", next)
	}
	bob.connect(page).next("resync")

	if code, _, _ := bob.do("POST", "/game/unknown/again", url.Values{}); code != 404 {
		t.Errorf("rematch of an unknown game: status %d, want 404", code)
	}
}
