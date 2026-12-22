package emojix

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"emojix/usecase"
)

func TestHintBoard_OnlyTheTellerEditsIt(t *testing.T) {
	w := newRtWorld(t, calmTimings)
	teller, guesser := w.player(), w.player()
	teller.rename("Ada", "limon")
	guesser.join(teller.newGame())
	post := func(name, path, emoji string, p *rtPlayer, wantStatus int, want ...string) {
		t.Helper()
		code, _, body := p.do("POST", teller.game+path, url.Values{"emoji": {emoji}})
		if code != wantStatus {
			t.Errorf("%s: status = %d, want %d (%s)", name, code, wantStatus, body)
		}
		wantOnPage(t, name, body, want...)
	}

	post("before the pick", "/hint", "🔫", teller, 409, "!<li>")
	wantOnPage(t, "choosing", teller.page(), "!🍎", "!🍌", "!🍒")
	teller.pick(options(teller.page())[0])
	wantOnPage(t, "empty board, guesser", guesser.page(), "<bdi>Ada</bdi> is thinking of a hint", `!class="picker"`)
	wantOnPage(t, "empty board, teller", teller.page(), "Add an emoji to start", `class="picker"`)

	post("first", "/hint", "🔫", teller, 200, boardOf("🔫"))
	post("second", "/hint", "🏴‍☠️", teller, 200, boardOf("🔫", "🏴‍☠️"))
	post("guesser", "/hint", "🍎", guesser, 403, "!<li>")
	post("guesser undo", "/hint/undo", "", guesser, 403, "!<li>")
	post("letters", "/hint", "apple", teller, 422, "!<li>")
	if resp, _ := teller.say("🍎"); resp.StatusCode != http.StatusForbidden {
		t.Errorf("teller chats: %d, want 403", resp.StatusCode)
	}
	wantOnPage(t, "guesser's page", guesser.page(), boardOf("🔫", "🏴‍☠️"))

	post("undo", "/hint/undo", "", teller, 200, boardOf("🔫"), "!🏴‍☠️")
	post("clear", "/hint/clear", "", teller, 200, "Add an emoji to start", "!<li>")
	for range usecase.MaxHints {
		post("fill", "/hint", "🔥", teller, 200, "<li>")
	}
	post("full", "/hint", "🔥", teller, 409, "full", "!<li>")
}

func boardOf(emojis ...string) (html string) {
	for _, e := range emojis {
		html += "<li>" + string(emojiHTML(e)) + "</li>"
	}
	return html
}

func TestEmojiData(t *testing.T) {
	w := request(fakeUsecase{}, "GET", "/emoji.json", "", nil)
	if w.Header().Get("Content-Type") != "application/json" || !strings.Contains(w.Body.String(), "water pistol") {
		t.Errorf("unexpected emoji data: %s, %d bytes", w.Header().Get("Content-Type"), w.Body.Len())
	}
	if again := request(fakeUsecase{}, "GET", "/emoji.json", "", header{"If-None-Match": w.Header().Get("ETag")}); again.Code != http.StatusNotModified {
		t.Errorf("asked again: %d, want 304", again.Code)
	}
}

func TestHintBoard_CatchesUpAfterReconnectAndRestart(t *testing.T) {
	w := newRtWorld(t, calmTimings)
	host, friend := w.player(), w.player()
	friend.join(host.newGame())
	host.pick(options(host.page())[0])
	page := friend.page()
	board := func() string {
		_, _, body := friend.do("GET", friend.game+"/hint", nil)
		return body
	}

	host.hint("🔫")
	host.hint("🏠")
	events := friend.connect(page)
	events.next("init")
	if e := events.any(); e.typ != "hint" {
		t.Errorf("after missing hints: got %q, want hint", e.typ)
	}
	host.hint("🎄")
	if e := events.any(); e.typ != "hint" {
		t.Errorf("live hint: got %q", e.typ)
	}
	events.close()

	upToDate := friend.connect(friend.page())
	upToDate.next("init")
	upToDate.wantSilence("up-to-date page")

	w.shutdown()
	w.boot()
	if got := board(); !strings.Contains(got, boardOf("🔫", "🏠", "🎄")) {
		t.Errorf("board after restart: %s", got)
	}
	if code, _ := friend.hint("🍎"); code != http.StatusForbidden {
		t.Errorf("guesser's hint after restart = %d, want 403", code)
	}
	host.connect(host.page())
	friend.connect(page).next("newturn")
	if got := board(); strings.Contains(got, "<li>") {
		t.Errorf("the old board is still shown in the new turn: %s", got)
	}
	if code, _ := host.hint("🍎"); code == http.StatusOK {
		t.Error("the teller of an older turn must not reach the new board")
	}
}

func TestHintBoard_EndsWithTheGame(t *testing.T) {
	w := newRtWorld(t, usecase.Timings{Turn: time.Minute, Pick: time.Minute, Gap: 200 * time.Millisecond, Rejoin: time.Minute, Rounds: 1})
	w.onlyWord("Skyfall")
	ann, bob := w.player(), w.player()
	bob.join(ann.newGame())
	live := ann.connect(ann.page())

	for _, turn := range []struct {
		teller, guesser *rtPlayer
		next            string
	}{{ann, bob, "newturn"}, {bob, ann, "gameover"}} {
		turn.teller.pick(options(turn.teller.page())[0])
		if code, board := turn.teller.hint("🔫"); code != 200 || strings.Count(board, "<li>") != 1 {
			t.Fatalf("hint = %d, want a board with only this one: %s", code, board)
		}
		turn.guesser.guess("Skyfall")
		if code, _ := turn.teller.hint("🔫"); code != http.StatusConflict {
			t.Errorf("hint between turns = %d, want 409", code)
		}
		wantOnPage(t, "between turns", turn.teller.page(), "The word was", `!class="picker"`)
		live.next(turn.next)
	}

	for _, p := range []*rtPlayer{ann, bob} {
		wantOnPage(t, "final screen", p.page(), `!class="picker"`, `!class="hint-board"`)
		if code, _ := p.hint("🔫"); code != http.StatusForbidden {
			t.Errorf("hint after the game = %d, want 403", code)
		}
		if resp, _ := p.say("good game"); resp.StatusCode != 200 {
			t.Errorf("chat after the game = %d, want 200", resp.StatusCode)
		}
	}

	_, rematch, _ := ann.do("POST", ann.game+"/again", nil)
	ann.game = rematch
	bob.join(rematch)
	ann.pick(options(ann.page())[0])
	for _, p := range []*rtPlayer{ann, bob} {
		wantOnPage(t, "rematch", p.page(), `class="hint-board"`, "!"+boardOf("🔫"))
	}
}
