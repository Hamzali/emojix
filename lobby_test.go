package emojix

import (
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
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
