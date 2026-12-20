package emojix

import (
	"emojix/usecase"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestLobby_OwnWords(t *testing.T) {
	ts, client := newE2EServer(t)
	cookies, _ := initSession(t, ts, client)
	post := func(words string) (*http.Response, string) {
		t.Helper()
		form := url.Values{"list-id": {"own"}, "rounds": {"3"}, "own-words": {words}}
		resp := doWithCookies(t, client, "POST", ts.URL+"/game/new", strings.NewReader(form.Encode()), cookies)
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		return resp, string(body)
	}

	resp, page := post("</textarea><b>hi</b>\nkedi")
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("status = %d, want 422", resp.StatusCode)
	}
	for _, want := range []string{
		"That makes 2 different words. Add at least 8 more.",
		"&lt;/textarea&gt;&lt;b&gt;hi&lt;/b&gt;\nkedi</textarea>", // typed text, as text
		`<option value="own" selected>`, `<option value="3" selected>`, `class="game-options" open`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q", want)
		}
	}

	resp, _ = post("one,two,three,four,five,six,seven,eight,nine,ten")
	if resp.StatusCode != http.StatusSeeOther || !strings.HasPrefix(resp.Header.Get("Location"), "/game/") {
		t.Fatalf("status = %d, Location = %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	resp = doWithCookies(t, client, "GET", ts.URL+"/", nil, cookies)
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if page := string(body); strings.Contains(page, "Own words<") || !strings.Contains(page, `<option value="l1" selected>`) {
		t.Error("the lobby must offer the public lists only, the first one selected")
	}

	form := url.Values{"list-id": {"nope"}}
	resp = doWithCookies(t, client, "POST", ts.URL+"/game/new", strings.NewReader(form.Encode()), cookies)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("unknown list: status = %d, want 400", resp.StatusCode)
	}
}

func postNewGame(t *testing.T, srv *webServer, user, words string) *httptest.ResponseRecorder {
	t.Helper()
	form := url.Values{"list-id": {"own"}, "rounds": {"1"}, "own-words": {words}}
	r := httptest.NewRequest("POST", "/game/new", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	srv.handler().ServeHTTP(w, withSession(r, user, "nick"))
	return w
}

func TestNewGame_TakesTheLongestAllowedList(t *testing.T) {
	g := newSeatGame(t, 2)
	srv := NewWebServer(g.uc, NewHTMLView())
	var list strings.Builder
	for i := range usecase.MaxOwnWords {
		// Characters of 4 bytes, each sent as %XX.
		fmt.Fprintf(&list, "%s %03d\r\n", strings.Repeat("𠀀", 23)+" "+strings.Repeat("𠀀", 12), i)
	}
	if w := postNewGame(t, srv, g.players[0], list.String()); w.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want 303", w.Code)
	}

	w := postNewGame(t, srv, g.players[0], strings.Repeat("x", maxNewGameBody))
	if w.Code != http.StatusRequestEntityTooLarge || !strings.Contains(w.Body.String(), "200 words is the most") ||
		!strings.Contains(w.Body.String(), `class="game-options" open`) {
		t.Errorf("a paste beyond that: status = %d", w.Code)
	}

	// Everything else keeps the small limit.
	r := httptest.NewRequest("POST", "/game/g/message", strings.NewReader("content="+strings.Repeat("x", maxBody)))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	srv.handler().ServeHTTP(rec, withSession(r, g.players[0], "nick"))
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("long chat line: status = %d, want 413", rec.Code)
	}
}

func TestNewGame_FloodIsRefused(t *testing.T) {
	const words = "one,two,three,four,five,six,seven,eight,nine,ten"
	g := newSeatGame(t, 2)
	srv := NewWebServer(g.uc, NewHTMLView())
	host, other := g.players[0], g.players[1]
	for range 50 { // fixing a list is free
		if w := postNewGame(t, srv, other, "one,two"); w.Code != http.StatusUnprocessableEntity {
			t.Fatalf("too few words: status = %d, want 422", w.Code)
		}
	}
	made := 0
	for range 50 {
		if postNewGame(t, srv, host, words).Code == http.StatusSeeOther {
			made++
		}
	}
	if made < 5 || made > 15 {
		t.Errorf("%d of 50 games at once were made", made)
	}
	w := postNewGame(t, srv, host, words)
	if _, msg := userError(usecase.ErrTooFast); w.Code != http.StatusTooManyRequests ||
		!strings.Contains(w.Body.String(), msg) || !strings.Contains(w.Body.String(), words+"</textarea>") {
		t.Errorf("refused: status = %d, want 429 with the message and the typed text", w.Code)
	}
	if _, err := g.uc.InitGame(t.Context(), host, "l", 1, usecase.PaceNormal); !errors.Is(err, usecase.ErrTooFast) {
		t.Errorf("game with a public list: %v, want the same limit", err)
	}
	if w := postNewGame(t, srv, other, words); w.Code != http.StatusSeeOther {
		t.Errorf("someone else: status = %d, want 303", w.Code)
	}
	g.advance(time.Minute)
	if w := postNewGame(t, srv, host, words); w.Code != http.StatusSeeOther {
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
