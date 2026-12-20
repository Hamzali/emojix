package emojix

import (
	"context"
	"emojix/model"
	"emojix/usecase"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func TestInitSession_RedirectsToLocalPathsOnly(t *testing.T) {
	for from, want := range map[string]string{
		"/game/x":              "/game/x",
		"/game/x?a=1":          "/game/x?a=1",
		"":                     "/",
		"game/x":               "/",
		"https://evil.example": "/",
		"//evil.example":       "/",
		`/\evil.example`:       "/",
		"/\t/evil.example":     "/",
		"/x\r\nSet-Cookie: a":  "/",
		"javascript:alert(1)":  "/",
	} {
		srv := newServer(newMockUsecase(), &MockView{})
		w := httptest.NewRecorder()
		srv.InitSession(w, newReq("GET", "/init?from="+url.QueryEscape(from), nil))
		if got := w.Header().Get("Location"); got != want {
			t.Errorf("from %q redirects to %q, want %q", from, got, want)
		}
	}
}

func TestRejectedInput_TellsThePlayer(t *testing.T) {
	for _, name := range []string{"message", "guess"} {
		for _, tc := range []struct {
			err    error
			body   string
			status int
		}{
			{usecase.ErrSpoiler, "content=x", 422},
			{usecase.ErrEmptyMessage, "content=", 422},
			{usecase.ErrTurnOver, "content=x", 409},
			{usecase.ErrUserNotInGame, "content=x", 403},
			{nil, "content=" + strings.Repeat("x", maxBody), 413},
			{nil, "content=%zz", 400},
		} {
			uc := newMockUsecase()
			uc.MessageFn = func(context.Context, string, string, string) error { return tc.err }
			uc.GuessFn = func(context.Context, string, string, string) (usecase.GuessResult, error) {
				return usecase.GuessWrong, tc.err
			}
			view := &MockView{}
			r := withSession(newReq("POST", "/game/g1/"+name, strings.NewReader(tc.body)), "u1", "nick")
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			w := httptest.NewRecorder()
			newServer(uc, view).handler().ServeHTTP(w, r)

			if w.Code != tc.status {
				t.Errorf("%s %v: status = %d, want %d", name, tc.err, w.Code, tc.status)
			}
			var event struct{ Rejected struct{ Message string } }
			if err := json.Unmarshal([]byte(w.Header().Get("Hx-Trigger")), &event); err != nil || event.Rejected.Message == "" {
				t.Errorf("%s %v: no message for the player in %q", name, tc.err, w.Header().Get("Hx-Trigger"))
			}
			if view.renderErrorPageCalls != 0 {
				t.Errorf("%s %v: answered with a full page", name, tc.err)
			}
		}
	}
}

func TestPickWord_DoubleClickReturnsToGame(t *testing.T) {
	uc := newMockUsecase()
	uc.PickWordFn = func(context.Context, string, string, string) error { return usecase.ErrAlreadyPicked }
	w := httptest.NewRecorder()
	newServer(uc, &MockView{}).PickWord(w, setGameID(withSession(newReq("POST", "/game/g1/pick", nil), "u1", "nick"), "g1"))
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/game/g1" {
		t.Errorf("got %d to %q", w.Code, w.Header().Get("Location"))
	}
}

func TestSse_RefusalDoesNotSubscribe(t *testing.T) {
	for name, tc := range map[string]struct {
		userErr, playerErr error
		status             int
	}{
		"unknown user": {usecase.ErrUserNotFound, nil, 401},
		"not a player": {nil, usecase.ErrUserNotInGame, 403},
	} {
		t.Run(name, func(t *testing.T) {
			uc := newMockUsecase()
			uc.GetUserFn = func(context.Context, string) (model.User, error) { return model.User{}, tc.userErr }
			uc.CheckPlayerFn = func(context.Context, string, string) error { return tc.playerErr }
			srv := newServer(uc, &MockView{})
			w := httptest.NewRecorder()
			srv.Sse(w, setGameID(withSession(newReq("GET", "/game/g1/sse", nil), "u1", "nick"), "g1"))

			uc.mu.Lock()
			defer uc.mu.Unlock()
			if w.Code != tc.status {
				t.Errorf("status = %d, want %d", w.Code, tc.status)
			}
			if uc.GameUpdatesCalls != 0 {
				t.Errorf("updates=%d, want none", uc.GameUpdatesCalls)
			}
		})
	}
}

// The real stack: a stranger with a session gets nothing out of a game until
// they open its page, which joins them.
func TestE2EStrangerIsLockedOut(t *testing.T) {
	ts, client := newE2EServer(t)
	host, _ := initSession(t, ts, client)
	guest, _ := initSession(t, ts, client)
	stranger, _ := initSession(t, ts, client)

	do := func(method, path, form string, cookies []*http.Cookie) (status int, location string) {
		t.Helper()
		var body io.Reader
		if form != "" {
			body = strings.NewReader(form)
		}
		resp := doWithCookies(t, client, method, ts.URL+path, body, cookies)
		resp.Body.Close()
		return resp.StatusCode, resp.Header.Get("Location")
	}

	_, game := do("POST", "/game/new", "list-id=l1", host)
	if status, _ := do("POST", game+"/message", "content=hi", host); status != 409 {
		t.Errorf("chat in a waiting game = %d, want 409", status)
	}
	do("GET", game+"/join", "", guest)
	do("POST", game+"/start", "", guest)
	do("POST", game+"/pick", "word-id=w1", host)

	for _, req := range [][3]string{
		{"POST", "/message", "content=hi"}, {"POST", "/guess", "content=apple"}, {"POST", "/pick", "word-id=w1"},
		{"GET", "/word", ""}, {"GET", "/leaderboard", ""}, {"GET", "/sse", ""},
	} {
		if status, _ := do(req[0], game+req[1], req[2], stranger); status != 403 {
			t.Errorf("stranger %s %s = %d, want 403", req[0], req[1], status)
		}
	}
	if status, _ := do("GET", "/game/no-such-game", "", stranger); status != 404 {
		t.Errorf("unknown game = %d, want 404", status)
	}
	do("GET", game, "", stranger)
	if status, _ := do("GET", game+"/word", "", stranger); status != 200 {
		t.Errorf("after joining: %d, want 200", status)
	}
}

// Text with the answer must look exactly like any other text to its sender.
func TestE2ESpoilerLooksLikeAnyOtherMessage(t *testing.T) {
	ts, client := newE2EServer(t)
	host, _ := initSession(t, ts, client)
	guest, _ := initSession(t, ts, client)
	post := func(path, content string, cookies []*http.Cookie) (string, http.Header) {
		t.Helper()
		form := url.Values{"content": {content}, "list-id": {"l1"}, "word-id": {"w1"}}
		resp := doWithCookies(t, client, "POST", ts.URL+path, strings.NewReader(form.Encode()), cookies)
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		resp.Header.Del("Date")
		// Lines differ in their ids, but a line without one would stand out.
		line := regexp.MustCompile(`data-id="[0-9a-f]{32}"`).ReplaceAllString(string(body), "ID")
		return resp.Status + strings.ReplaceAll(line, content, "TEXT"), resp.Header
	}
	_, header := post("/game/new", "-", host)
	game := header.Get("Location")
	doWithCookies(t, client, "GET", ts.URL+game+"/join", nil, guest).Body.Close()
	post(game+"/start", "-", guest)
	post(game+"/pick", "-", host)

	for _, box := range []string{"/message", "/guess"} {
		spoiler, spoilerHeader := post(game+box, "kiwi plum pear fig apple", guest)
		normal, normalHeader := post(game+box, "kiwi plum pear fig peach", guest)
		if spoiler != normal || !reflect.DeepEqual(spoilerHeader, normalHeader) {
			t.Errorf("%s differs:\n%s %v\n%s %v", box, spoiler, spoilerHeader, normal, normalHeader)
		}
		if !strings.HasPrefix(normal, "200") || !strings.Contains(normal, " ID>") {
			t.Errorf("%s = %s, want it posted", box, normal)
		}
	}
}
