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
	w := newRtWorld(t, usecase.Timings{Turn: 100 * time.Millisecond, Pick: 100 * time.Millisecond, Gap: time.Millisecond, Rejoin: 500 * time.Millisecond})
	ann, bob := w.player(), w.player()
	_, game, _ := ann.do("POST", "/game/new", url.Values{"list-id": {"l1"}, "rounds": {"1"}})
	ann.game = game
	bob.join(game)
	live := []*rtStream{ann.connect(ann.page()), bob.connect(bob.page())}
	for _, s := range live {
		s.next("gameover") // nobody does anything, so both turns run out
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
		time.Sleep(700 * time.Millisecond) // bob is away for longer than Rejoin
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

func TestFinalScreen_FollowsRenames(t *testing.T) {
	w := newRtWorld(t, usecase.Timings{Turn: 300 * time.Millisecond, Pick: 300 * time.Millisecond, Gap: time.Millisecond, Rejoin: time.Minute})
	ann, bob := w.player(), w.player()
	ann.rename("Ada", "🦊")
	bob.rename("Ada", "🐸")
	_, game, _ := ann.do("POST", "/game/new", url.Values{"list-id": {"l1"}, "rounds": {"1"}})
	ann.game = game
	bob.join(game)
	live := ann.connect(ann.page())
	live.next("gameover")

	page := ann.page()
	for _, want := range []string{"🦊</span> <bdi>Ada</bdi> (you)", "🐸</span> <bdi>Ada (2)</bdi>", "Edit me", `hx-trigger="sse:profile"`} {
		if !strings.Contains(page, want) {
			t.Errorf("final screen lacks %s", want)
		}
	}
	live = ann.connect(page)

	// No lock and no reserved names once the game is over.
	w.db.Exec("UPDATE game_turns SET ended_at = NULL, created_at = ?", time.Now().Add(time.Hour).UnixMicro())
	ann.rename("Zoë", "🐼")
	bob.rename("Zoë", "🐸")
	live.next("profile")
	if page := ann.page(); !strings.Contains(page, "🐼</span> <bdi>Zoë</bdi> (you)") || !strings.Contains(page, "<bdi>Zoë (2)</bdi>") {
		t.Error("final screen does not show the new names")
	}

	// A rename missed while loading redraws the names, not the page.
	events := ann.connect(page)
	events.next("init")
	if e := <-events.events; e.typ != "profile" {
		t.Errorf("got %q, want profile", e.typ)
	}
}
