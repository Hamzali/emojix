package emojix

import (
	"context"
	"emojix/model"
	"emojix/usecase"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func postProfile(srv *webServer, form url.Values, htmx bool) *httptest.ResponseRecorder {
	r := withSession(newReq("POST", "/profile", strings.NewReader(form.Encode())), "u1", "")
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if htmx {
		r.Header.Set("HX-Request", "true")
	}
	w := httptest.NewRecorder()
	srv.mux().ServeHTTP(w, r)
	return w
}

func TestUpdateProfile_Handler(t *testing.T) {
	form := url.Values{"nickname": {" Çağrı "}, "avatar": {"🦊"}}

	t.Run("htmx save re-renders the form from the DB", func(t *testing.T) {
		uc := newMockUsecase()
		uc.GetUserFn = func(_ context.Context, id string) (model.User, error) {
			return model.User{ID: id, Nickname: "Çağrı", Avatar: "🦊"}, nil
		}
		var gotName, gotAvatar string
		uc.UpdateProfileFn = func(_ context.Context, _, name, avatar string) error {
			gotName, gotAvatar = name, avatar
			return nil
		}
		w := postProfile(&webServer{view: NewHTMLView(), emojixUsecase: uc}, form, true)
		if w.Code != http.StatusOK || w.Header().Get("HX-Trigger") != "profilesaved" {
			t.Errorf("status %d, HX-Trigger %q", w.Code, w.Header().Get("HX-Trigger"))
		}
		if gotName != " Çağrı " || gotAvatar != "🦊" {
			t.Errorf("usecase got %q %q", gotName, gotAvatar)
		}
		if !strings.Contains(w.Body.String(), `value="Çağrı"`) {
			t.Errorf("form does not show the saved name:\n%s", w.Body)
		}
	})

	t.Run("plain form post goes back to the lobby", func(t *testing.T) {
		w := postProfile(newServer(newMockUsecase(), &MockView{}), form, false)
		if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/" {
			t.Errorf("status %d, Location %q", w.Code, w.Header().Get("Location"))
		}
	})

	t.Run("invalid input explains itself and keeps what was typed", func(t *testing.T) {
		uc := newMockUsecase()
		uc.UpdateProfileFn = func(context.Context, string, string, string) error { return usecase.ErrNicknameTooLong }
		w := postProfile(&webServer{view: NewHTMLView(), emojixUsecase: uc}, url.Values{"nickname": {`"><b>long`}, "avatar": {"🦊"}}, true)
		body := w.Body.String()
		if w.Code != http.StatusUnprocessableEntity || w.Header().Get("HX-Trigger") != "" {
			t.Errorf("status %d, HX-Trigger %q", w.Code, w.Header().Get("HX-Trigger"))
		}
		if !strings.Contains(body, "20 characters") || !strings.Contains(body, "long") || strings.Contains(body, "<b>") {
			t.Errorf("body:\n%s", body)
		}
	})

	t.Run("storage failure is a 500, not a validation hint", func(t *testing.T) {
		uc := newMockUsecase()
		uc.UpdateProfileFn = func(context.Context, string, string, string) error { return errSentinel }
		view := &MockView{}
		w := postProfile(newServer(uc, view), form, true)
		if w.Code != http.StatusInternalServerError || view.renderProfileFormCalls != 0 {
			t.Errorf("status %d, form renders %d", w.Code, view.renderProfileFormCalls)
		}
	})
}

// Two real players: a userid cookie alone is a session, names are read from
// the DB, duplicates get a suffix, and the other player is told live.
func TestE2EProfile(t *testing.T) {
	ts, client := newE2EServer(t)
	host, _ := initSession(t, ts, client)
	guest, _ := initSession(t, ts, client)
	if len(host) != 1 || host[0].Name != userIdCookieKey {
		t.Fatalf("cookies = %v, want only userid", host)
	}

	do := func(method, path string, form url.Values, who []*http.Cookie) (*http.Response, string) {
		t.Helper()
		var body io.Reader
		if form != nil {
			body = strings.NewReader(form.Encode())
		}
		resp := doWithCookies(t, client, method, ts.URL+path, body, who)
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp, string(b)
	}

	for _, who := range [][]*http.Cookie{host, guest} {
		if resp, _ := do("POST", "/profile", url.Values{"nickname": {"Işık, Çağrı"}, "avatar": {"🦊"}}, who); resp.StatusCode != http.StatusSeeOther {
			t.Fatalf("save status = %d", resp.StatusCode)
		}
	}
	if _, page := do("GET", "/", nil, host); !strings.Contains(page, "Işık, Çağrı") {
		t.Error("lobby does not show the saved name")
	}

	resp, _ := do("POST", "/game/new", url.Values{"list-id": {"l1"}}, host)
	game := resp.Header.Get("Location")

	// Host listens before the guest arrives.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", ts.URL+game+"/sse", nil)
	req.AddCookie(host[0])
	stream, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Body.Close()
	waitFor := func(want string) {
		t.Helper()
		var got strings.Builder
		buf := make([]byte, 4096)
		for !strings.Contains(got.String(), want) {
			n, err := stream.Body.Read(buf)
			got.Write(buf[:n])
			if err != nil {
				t.Fatalf("waiting for %q: %v; got %q", want, err, got.String())
			}
		}
	}
	waitFor("event: init")

	if resp, _ := do("GET", game, nil, guest); resp.Header.Get("Location") != game {
		t.Fatalf("shared link did not seat the guest: %d", resp.StatusCode)
	}
	if _, lb := do("GET", game+"/leaderboard", nil, host); !strings.Contains(lb, "Işık, Çağrı (2)") {
		t.Errorf("duplicate names look the same:\n%s", lb)
	}

	if resp, _ := do("POST", "/profile", url.Values{"nickname": {"Zoë, ok"}, "avatar": {"🐸"}}, guest); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("in-game save status = %d", resp.StatusCode)
	}
	waitFor("event: profile")
	if _, lb := do("GET", game+"/leaderboard", nil, host); !strings.Contains(lb, "Zoë, ok") || !strings.Contains(lb, "🐸") {
		t.Errorf("leaderboard is stale:\n%s", lb)
	}

	do("POST", game+"/start", nil, host)
	// Chat carries the current name and avatar; a comma in the name is harmless.
	do("POST", game+"/pick", url.Values{"word-id": {"w1"}}, host)
	do("POST", game+"/message", url.Values{"content": {"1"}}, guest)
	waitFor("Zoë, ok")

	// Nobody can write the word in their name while it is being guessed. The
	// page keeps the choice and sends it again, marked as pending.
	for _, who := range [][]*http.Cookie{host, guest} {
		form := url.Values{"nickname": {"apple"}, "avatar": {"🐸"}}
		if resp, body := do("POST", "/profile", form, who); resp.StatusCode != http.StatusAccepted || !strings.Contains(body, `value="apple"`) || !strings.Contains(body, "profile-pending") {
			t.Errorf("save during the turn: status = %d, want 202 and the pending form:\n%s", resp.StatusCode, body)
		}
		form.Set("pending", "1")
		if resp, _ := do("POST", "/profile", form, who); resp.StatusCode != http.StatusNoContent {
			t.Errorf("asking again during the turn: status = %d, want 204", resp.StatusCode)
		}
	}
	if _, lb := do("GET", game+"/leaderboard", nil, host); strings.Contains(lb, "apple") {
		t.Error("the name changed during the turn")
	}

	if resp, _ := do("POST", "/profile", url.Values{"nickname": {"IŞIK, çağrı"}, "avatar": {"🐸"}}, guest); resp.StatusCode != http.StatusConflict {
		t.Errorf("taking the host's name: status = %d, want 409", resp.StatusCode)
	}
	if _, line := do("POST", game+"/guess", url.Values{"content": {"apple"}}, guest); !strings.Contains(line, "Zoë, ok got it!") {
		t.Errorf("own line = %s", line)
	}
	waitFor("Zoë, ok got it!")
	// Everyone solved it, so the turn is over and the lock with it.
	if resp, _ := do("POST", "/profile", url.Values{"nickname": {"apple"}, "avatar": {"🐸"}}, guest); resp.StatusCode != http.StatusSeeOther {
		t.Errorf("rename after the turn: status = %d, want 303", resp.StatusCode)
	}
}

func TestStateVersion_IgnoresNames(t *testing.T) {
	before := model.GameState{TellerNickname: "Ada", TellerAvatar: "🦊", Leaderboard: []model.LeaderboardEntry{{PlayerID: "u1", Nickname: "Ada", Avatar: "🦊"}}}
	after := model.GameState{TellerNickname: "Eve", TellerAvatar: "🐸", Leaderboard: []model.LeaderboardEntry{{PlayerID: "u1", Nickname: "Eve", Avatar: "🐸"}}}
	if stateVersion(before) != stateVersion(after) {
		t.Error("a rename reloads every page that reconnects")
	}
	if namesVersion(before) == namesVersion(after) {
		t.Error("a rename missed while offline goes unnoticed")
	}
	if before.Leaderboard[0].Nickname != "Ada" {
		t.Error("stateVersion changed the leaderboard it was given")
	}
}
