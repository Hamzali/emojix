package emojix

import (
	"emojix/usecase"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

const tenWords = "one,two,three,four,five,six,seven,eight,nine,ten"

func TestLobby_OwnWords(t *testing.T) {
	p := newRtWorld(t, calmTimings).player()
	post := func(words string) (int, string, string) {
		return p.do("POST", "/game/new", url.Values{"list-id": {"own"}, "rounds": {"3"}, "own-words": {words}})
	}

	status, _, page := post("</textarea><b>hi</b>\nkedi")
	if status != http.StatusUnprocessableEntity {
		t.Errorf("status = %d, want 422", status)
	}
	for _, want := range []string{
		"That makes 2 different words. Add at least 8 more.",
		"&lt;/textarea&gt;&lt;b&gt;hi&lt;/b&gt;\nkedi</textarea>",
		`<option value="own" selected>`, `<option value="3" selected>`, `class="game-options" open`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q", want)
		}
	}

	if status, loc, _ := post(tenWords); status != http.StatusSeeOther || !strings.HasPrefix(loc, "/game/") {
		t.Fatalf("status = %d, Location = %q", status, loc)
	}
	if _, _, page := p.do("GET", "/", nil); strings.Contains(page, "Own words<") || !strings.Contains(page, `<option value="l1" selected>`) {
		t.Error("the lobby must offer the public lists only, the first one selected")
	}
}

func newGameWithWords(uc usecase.EmojixUsecase, user, words string) *httptest.ResponseRecorder {
	form := url.Values{"list-id": {"own"}, "rounds": {"1"}, "own-words": {words}}
	return request(uc, "POST", "/game/new", form.Encode(), header{"Cookie": userIdCookieKey + "=" + user})
}

func TestNewGame_TakesTheLongestAllowedList(t *testing.T) {
	g := newSeatGame(t, 2)
	const fourBytes = "𠀀"
	var list strings.Builder
	for i := range usecase.MaxOwnWords {
		fmt.Fprintf(&list, "%s %s %03d\r\n", strings.Repeat(fourBytes, 23), strings.Repeat(fourBytes, 12), i)
	}
	if w := newGameWithWords(g.uc, g.players[0], list.String()); w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want 303", w.Code)
	}

	w := newGameWithWords(g.uc, g.players[0], strings.Repeat("x", maxNewGameBody))
	if w.Code != http.StatusRequestEntityTooLarge || !strings.Contains(w.Body.String(), "200 words is the most") ||
		!strings.Contains(w.Body.String(), `class="game-options" open`) {
		t.Errorf("a paste beyond that: status = %d", w.Code)
	}
}

func TestNewGame_FloodIsRefused(t *testing.T) {
	g := newSeatGame(t, 2)
	host, other := g.players[0], g.players[1]
	for range 50 {
		if w := newGameWithWords(g.uc, other, "one,two"); w.Code != http.StatusUnprocessableEntity {
			t.Fatalf("fixing a list must be free: status = %d, want 422", w.Code)
		}
	}
	made := 0
	for range 50 {
		if newGameWithWords(g.uc, host, tenWords).Code == http.StatusSeeOther {
			made++
		}
	}
	if made < 5 || made > 15 {
		t.Errorf("%d of 50 games at once were made", made)
	}
	w := newGameWithWords(g.uc, host, tenWords)
	if _, msg := userError(usecase.ErrTooFast); w.Code != http.StatusTooManyRequests ||
		!strings.Contains(w.Body.String(), msg) || !strings.Contains(w.Body.String(), tenWords+"</textarea>") {
		t.Errorf("refused: status = %d, want 429 with the message and the typed text", w.Code)
	}
	if _, err := g.uc.InitGame(t.Context(), host, "l1", 1, usecase.PaceNormal); !errors.Is(err, usecase.ErrTooFast) {
		t.Errorf("game with a public list: %v, want the same limit", err)
	}
	if w := newGameWithWords(g.uc, other, tenWords); w.Code != http.StatusSeeOther {
		t.Errorf("someone else: status = %d, want 303", w.Code)
	}
	g.advance(time.Minute)
	if w := newGameWithWords(g.uc, host, tenWords); w.Code != http.StatusSeeOther {
		t.Errorf("a minute later: status = %d, want 303", w.Code)
	}
}

func TestWordLetters(t *testing.T) {
	for word, want := range map[string][]string{
		"":            {},
		"** *":        {"*", "*", " ", "*"},
		"Zoe\u0308":   {"Z", "o", "e\u0308"},
		"Işık":        {"I", "ş", "ı", "k"},
		"قطة سوداء":   {"قطة سوداء"},
		"नमस्ते":      {"नमस्ते"},
		"👩\u200d🚀 go": {"👩\u200d🚀", " ", "g", "o"},
	} {
		if got := wordLetters(word); !slices.Equal(got, want) {
			t.Errorf("wordLetters(%q) = %q, want %q", word, got, want)
		}
	}
}
