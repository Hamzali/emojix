package emojix

import (
	"context"
	"emojix/model"
	"emojix/usecase"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHeadline(t *testing.T) {
	standings := func(names ...string) []model.Standing {
		s := []model.Standing{}
		for _, n := range names {
			s = append(s, model.Standing{LeaderboardEntry: model.LeaderboardEntry{Nickname: n}, Winner: true})
		}
		return append(s, model.Standing{LeaderboardEntry: model.LeaderboardEntry{Nickname: "Loser"}})
	}
	for want, s := range map[string][]model.Standing{
		"Nobody scored":           standings(),
		"Ann wins!":               standings("Ann"),
		"Ann and Bob tie!":        standings("Ann", "Bob"),
		"Ann, Bob and Cat tie!":   standings("Ann", "Bob", "Cat"),
		"A, B, C and D tie!":      standings("A", "B", "C", "D"),
		"A, B, C and 7 more tie!": standings("A", "B", "C", "D", "E", "F", "G", "H", "I", "J"),
	} {
		if got := headline(s); got != want {
			t.Errorf("headline = %q, want %q", got, want)
		}
	}
}

func TestNewGame_Rounds(t *testing.T) {
	for _, tc := range []struct {
		form       string
		wantStatus int
		wantRounds int
	}{
		{"list-id=l", 303, 2},
		{"list-id=l&rounds=5", 303, 5},
		{"list-id=l&rounds=x", 400, 0},
		{"list-id=l&rounds=4", 400, 4},
	} {
		uc := newMockUsecase()
		uc.InitGameFn = func(_ context.Context, _, _ string, rounds int, _ string) (model.Game, error) {
			if rounds == 4 {
				return model.Game{}, usecase.ErrInvalidRounds
			}
			return model.Game{ID: "g"}, nil
		}
		r := withSession(newReq("POST", "/game/new", strings.NewReader(tc.form)), "u1", "nick")
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		newServer(uc, &MockView{}).NewGame(w, r)
		if w.Code != tc.wantStatus || uc.InitGameLastRounds != tc.wantRounds {
			t.Errorf("%s: status=%d rounds=%d, want %d and %d", tc.form, w.Code, uc.InitGameLastRounds, tc.wantStatus, tc.wantRounds)
		}
	}
}

func TestFinalScreen(t *testing.T) {
	final := model.GameState{GameID: "g1", Finished: true, Standings: []model.Standing{
		{LeaderboardEntry: model.LeaderboardEntry{Nickname: "Ann", Avatar: "🦊", Me: true, Score: 35}, Rank: 1, Winner: true},
		{LeaderboardEntry: model.LeaderboardEntry{Nickname: "Bob", Score: 25}, Rank: 2},
	}}
	trigger := ""
	get := func(gs model.GameState, htmx bool) *httptest.ResponseRecorder {
		uc := newMockUsecase()
		uc.GameStateFn = func(context.Context, string, string) (model.GameState, error) { return gs, nil }
		r := setGameID(withSession(newReq("GET", "/game/g1", nil), "u1", "nick"), "g1")
		if htmx {
			r.Header.Set("HX-Request", "true")
			r.Header.Set("HX-Trigger", trigger)
		}
		w := httptest.NewRecorder()
		newServer(uc, nil).renderWith(NewHTMLView()).Game(w, r)
		return w
	}
	const again, chat, guess = `action="/game/g1/again"`, `id="say-input"`, `Your guess`

	page := get(final, false).Body.String()
	for _, want := range []string{"🦊 Ann wins!", "Bob", "35", "25", again, chat, `href="/"`, "sse:playagain"} {
		if !strings.Contains(page, want) {
			t.Errorf("player's final screen lacks %q", want)
		}
	}
	if strings.Contains(page, guess) || strings.Contains(page, "Round ") {
		t.Error("final screen still shows play controls")
	}

	watching := final
	watching.Spectator = true
	page = get(watching, false).Body.String()
	if strings.Contains(page, again) || strings.Contains(page, chat) {
		t.Error("spectator can't start a rematch or chat")
	}
	// The server refuses them, and the page answers a refusal by reloading.
	if strings.Contains(page, "sse-connect") {
		t.Error("spectator's page must not ask for live updates")
	}

	rematch := final
	rematch.NextGameID = "g2"
	page = get(rematch, false).Body.String()
	if !strings.Contains(page, `href="/game/g2"`) || strings.Contains(page, again) {
		t.Error("reloaded final screen should link to the existing rematch")
	}
	if got := get(rematch, true).Header().Get("HX-Redirect"); got != "/game/g2" {
		t.Errorf("open final screen goes to %q, want /game/g2", got)
	}
	trigger = "final"
	if got := get(rematch, true).Header().Get("HX-Redirect"); got != "" {
		t.Errorf("redrawing the names leads away to %q", got)
	}
}

func (e *webServer) renderWith(v View) *webServer { e.view = v; return e }

func TestBetweenTurns_ShowsWordOrSkippedPick(t *testing.T) {
	render := func(p GamePageViewParam) string {
		var b strings.Builder
		p.TurnEnded, p.TellerNickname, p.Round, p.Rounds = true, "Ann", 1, 2
		if err := NewHTMLView().renderGamePage(&b, p); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	page := render(GamePageViewParam{MaskedWord: []string{"H", "i"}, LastTurn: true})
	for _, want := range []string{"The word was", `<span class="letter">H</span>`, "Final scores…", "Round 1 of 2"} {
		if !strings.Contains(page, want) {
			t.Errorf("after the last turn the page lacks %q", want)
		}
	}
	page = render(GamePageViewParam{AwaitingPick: true})
	if !strings.Contains(page, "pick a word in time") || !strings.Contains(page, "Next turn…") {
		t.Error("skipped pick is not explained")
	}
}

func TestPlayAgain_RedirectsToRematch(t *testing.T) {
	uc := newMockUsecase()
	uc.PlayAgainFn = func(_ context.Context, gameID, userID string) (string, error) {
		if gameID != "g1" || userID != "u1" {
			t.Errorf("PlayAgain(%q, %q)", gameID, userID)
		}
		return "g2", nil
	}
	w := httptest.NewRecorder()
	newServer(uc, &MockView{}).mux().ServeHTTP(w, withSession(newReq("POST", "/game/g1/again", io.NopCloser(strings.NewReader(""))), "u1", "n"))
	if w.Code != 303 || w.Header().Get("Location") != "/game/g2" {
		t.Errorf("status=%d location=%q", w.Code, w.Header().Get("Location"))
	}
}
