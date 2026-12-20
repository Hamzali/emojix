package emojix

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"emojix/usecase"
)

// TestE2EHintBoard plays the teller's side through the real stack.
func TestE2EHintBoard(t *testing.T) {
	ts, client := newE2EServer(t)
	teller, tellerNick := initSession(t, ts, client)
	guesser, _ := initSession(t, ts, client)
	stranger, _ := initSession(t, ts, client)

	do := func(method, path string, form url.Values, cookies []*http.Cookie) (int, string, http.Header) {
		t.Helper()
		resp := doWithCookies(t, client, method, ts.URL+path, strings.NewReader(form.Encode()), cookies)
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, string(body), resp.Header
	}
	_, _, header := do("POST", "/game/new", url.Values{"list-id": {"l1"}}, teller)
	game := header.Get("Location")
	do("GET", game+"/join", nil, guesser)
	do("POST", game+"/start", nil, guesser)

	// steps run in order against the same turn
	post := func(name, path, emoji string, cookies []*http.Cookie, wantStatus int, want, notWant string) {
		t.Helper()
		status, body, _ := do("POST", game+path, url.Values{"emoji": {emoji}}, cookies)
		if status != wantStatus {
			t.Errorf("%s: status = %d, want %d (%s)", name, status, wantStatus, body)
		}
		if !strings.Contains(body, want) {
			t.Errorf("%s: missing %q in %s", name, want, body)
		}
		if notWant != "" && strings.Contains(body, notWant) {
			t.Errorf("%s: unexpected %q in %s", name, notWant, body)
		}
	}

	post("before the pick", "/hint", "🔫", teller, 409, "", "<li>")

	_, page, _ := do("GET", game, nil, teller)
	if strings.Contains(page, "🍎") || strings.Contains(page, "🍌") {
		t.Error("pick buttons show a prewritten hint")
	}
	if status, _, _ := do("POST", game+"/pick", url.Values{"word-id": {"w1"}}, teller); status != http.StatusSeeOther {
		t.Fatalf("pick status = %d", status)
	}

	_, page, _ = do("GET", game, nil, guesser)
	if !strings.Contains(page, "<bdi>"+tellerNick+"</bdi>") || !strings.Contains(page, "is thinking of a hint") {
		t.Error("guesser's empty board has no friendly text")
	}
	if strings.Contains(page, `class="picker"`) {
		t.Error("guesser must not get the picker")
	}
	_, page, _ = do("GET", game, nil, teller)
	if !strings.Contains(page, "Tap an emoji") || !strings.Contains(page, `class="picker"`) {
		t.Error("teller's page has no nudge or picker")
	}

	post("first", "/hint", "🔫", teller, 200, "<li>🔫</li>", "")
	post("second", "/hint", "👨‍👩‍👧", teller, 200, "<li>🔫</li><li>👨‍👩‍👧</li>", "")
	post("guesser", "/hint", "🍎", guesser, 403, "", "<li>")
	post("stranger", "/hint", "🍎", stranger, 403, "", "<li>")
	post("guesser undo", "/hint/undo", "", guesser, 403, "", "<li>")
	post("letters", "/hint", "apple", teller, 422, "", "<li>")
	post("regional letter", "/hint", "🇦", teller, 422, "", "<li>")
	post("two at once", "/hint", "🍎 🍌", teller, 422, "", "<li>")
	if status, _, _ := do("POST", game+"/message", url.Values{"content": {"🍎"}}, teller); status == http.StatusOK {
		t.Error("teller must not be able to chat")
	}

	// The same board for the guesser, live and after a reload.
	for _, path := range []string{game, game + "/hint"} {
		if _, body, _ := do("GET", path, nil, guesser); !strings.Contains(body, "<li>🔫</li><li>👨‍👩‍👧</li>") {
			t.Errorf("GET %s: board missing", path)
		}
	}
	if status, body, _ := do("GET", game+"/hint", nil, stranger); status != 403 || strings.Contains(body, "🔫") {
		t.Errorf("stranger reads the board: %d %s", status, body)
	}

	post("undo", "/hint/undo", "", teller, 200, "<li>🔫</li>", "👨‍👩‍👧")
	post("clear", "/hint/clear", "", teller, 200, "Tap an emoji", "<li>")
	post("flag", "/hint", "🇹🇴", teller, 200, "<li>🇹🇴</li>", "")
	post("second flag", "/hint", "🇵🇬", teller, 409, "One country flag", "<li>")
	post("undo the flag", "/hint/undo", "", teller, 200, "Tap an emoji", "<li>")
	post("flag after undo", "/hint", "🇵🇬", teller, 200, "<li>🇵🇬</li>", "")
	post("clear the flag", "/hint/clear", "", teller, 200, "Tap an emoji", "<li>")
	for range usecase.MaxHints {
		post("fill", "/hint", "🔥", teller, 200, "<li>", "")
	}
	post("full", "/hint", "🔥", teller, 409, "full", "<li>")

	if status, _, _ := do("POST", game+"/guess", url.Values{"content": {"apple"}}, guesser); status != 200 {
		t.Fatalf("guess status = %d", status)
	}
	post("after everyone guessed", "/hint/undo", "", teller, 409, "over", "<li>")
}

func TestEmojiData(t *testing.T) {
	ts, client := newE2EServer(t)
	resp := doWithCookies(t, client, "GET", ts.URL+"/emoji.json", nil, nil)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	script := doWithCookies(t, client, "GET", ts.URL+"/static/script/emoji-picker.js", nil, nil)
	script.Body.Close()
	if script.StatusCode != http.StatusOK {
		t.Errorf("picker script status = %d", script.StatusCode)
	}
	if resp.Header.Get("Content-Type") != "application/json" || !strings.Contains(string(body), "water pistol") {
		t.Errorf("unexpected emoji data: %s, %d bytes", resp.Header.Get("Content-Type"), len(body))
	}
}

// Hints sent while a guesser was offline show up without a page reload, and the
// board and the teller's rights survive a server restart.
func TestHintBoard_CatchesUpAfterReconnectAndRestart(t *testing.T) {
	w := newRtWorld(t, calmTimings)
	host, friend := w.player(), w.player()
	friend.join(host.newGame())
	host.pick(options(host.page())[0])
	page := friend.page()
	hint := func(p *rtPlayer, emoji string) int {
		code, _, _ := p.do("POST", p.game+"/hint", url.Values{"emoji": {emoji}})
		return code
	}
	board := func() string {
		_, _, body := friend.do("GET", friend.game+"/hint", nil)
		return body
	}

	hint(host, "🔫")
	hint(host, "🏢")
	events := friend.connect(page)
	events.next("init")
	if e := <-events.events; e.typ != "hint" {
		t.Errorf("after missing hints: got %q, want hint", e.typ)
	}
	hint(host, "🎄")
	if e := <-events.events; e.typ != "hint" {
		t.Errorf("live hint: got %q", e.typ)
	}
	events.close()

	upToDate := friend.connect(friend.page())
	upToDate.next("init")
	select {
	case e := <-upToDate.events:
		t.Errorf("up-to-date page got %q, want no event", e.typ)
	case <-time.After(100 * time.Millisecond):
	}

	w.shutdown()
	w.boot()
	if got := board(); !strings.Contains(got, "<li>🔫</li><li>🏢</li><li>🎄</li>") {
		t.Errorf("board after restart: %s", got)
	}
	if code := hint(friend, "🍎"); code != http.StatusForbidden {
		t.Errorf("guesser's hint after restart = %d, want 403", code)
	}
	// Both players are back: the game goes on with a fresh turn and empty board.
	host.connect(host.page())
	friend.connect(page)
	deadline := time.Now().Add(5 * time.Second)
	for strings.Contains(board(), "<li>") {
		if time.Now().After(deadline) {
			t.Fatal("the old board is still shown in the new turn")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if code := hint(host, "🍎"); code == http.StatusOK {
		t.Error("the teller of an older turn must not reach the new board")
	}
}

// The board belongs to a running turn: once the game is over only the gallery
// still shows it, and a rematch starts empty.
func TestHintBoard_EndsWithTheGame(t *testing.T) {
	w := newRtWorld(t, usecase.Timings{Turn: time.Minute, Pick: time.Minute, Gap: 200 * time.Millisecond, Rejoin: time.Minute})
	ann, bob := w.player(), w.player()
	_, ann.game, _ = ann.do("POST", "/game/new", url.Values{"list-id": {"l1"}, "rounds": {"1"}})
	bob.join(ann.game)
	live := ann.connect(ann.page())

	answer := map[string]string{"w1": "Apple", "w2": "Banana", "w3": "Cherry", "w4": "Date", "w5": "Elder", "w6": "Fig"}
	hint := url.Values{"emoji": {"🔫"}}
	for _, turn := range []struct {
		teller, guesser *rtPlayer
		next            string
	}{{ann, bob, "newturn"}, {bob, ann, "gameover"}} {
		word := options(turn.teller.page())[0]
		turn.teller.pick(word)
		if code, _, body := turn.teller.do("POST", ann.game+"/hint", hint); code != 200 || strings.Count(body, "<li>") != 1 {
			t.Fatalf("hint = %d, want a board with only this one: %s", code, body)
		}
		turn.guesser.do("POST", ann.game+"/guess", url.Values{"content": {answer[word]}})
		if code, _, _ := turn.teller.do("POST", ann.game+"/hint", hint); code != http.StatusConflict {
			t.Errorf("hint between turns = %d, want 409", code)
		}
		if page := turn.teller.page(); !strings.Contains(page, "The word was") || strings.Contains(page, `class="picker"`) {
			t.Error("the reveal is missing or still has the picker")
		}
		live.next(turn.next)
	}

	for _, p := range []*rtPlayer{ann, bob} {
		page := p.page()
		for _, gone := range []string{`class="picker"`, `class="hint-board"`, "is-telling"} {
			if strings.Contains(page, gone) {
				t.Errorf("final screen still has %s", gone)
			}
		}
		for _, path := range []string{"/hint", "/hint/undo", "/hint/clear"} {
			if code, _, _ := p.do("POST", ann.game+path, hint); code != http.StatusForbidden {
				t.Errorf("%s after the game = %d, want 403", path, code)
			}
		}
		if code, _, _ := p.do("POST", ann.game+"/message", url.Values{"content": {"good game"}}); code != 200 {
			t.Errorf("chat after the game = %d, want 200", code)
		}
	}

	_, rematch, _ := ann.do("POST", ann.game+"/again", url.Values{})
	ann.game = rematch
	bob.join(rematch)
	ann.pick(options(ann.page())[0])
	for _, p := range []*rtPlayer{ann, bob} {
		p.game = rematch
		if page := p.page(); !strings.Contains(page, `class="hint-board"`) || strings.Contains(page, "<li>🔫") {
			t.Error("the rematch must start with an empty board")
		}
	}
}
