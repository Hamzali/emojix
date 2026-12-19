package emojix

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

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
	if !strings.Contains(page, tellerNick+" is thinking of a hint") {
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
