package emojix

import (
	"context"
	"emojix/model"
	"emojix/usecase"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

type fakeUsecase struct {
	usecase.EmojixUsecase
	err     error
	joinErr error
	state   model.GameState
}

func (f fakeUsecase) GetUser(_ context.Context, id string) (model.User, error) {
	return model.User{ID: id, Nickname: "Ann"}, nil
}
func (f fakeUsecase) CheckPlayer(context.Context, string, string) error { return f.err }
func (f fakeUsecase) TurnLength(string) time.Duration                   { return time.Minute }
func (f fakeUsecase) ListWordLists(context.Context) ([]model.WordList, error) {
	return nil, f.err
}
func (f fakeUsecase) InitGame(context.Context, string, string, int, string) (model.Game, error) {
	return model.Game{}, f.err
}
func (f fakeUsecase) PlayAgain(context.Context, string, string) (string, error) { return "", f.err }
func (f fakeUsecase) JoinGame(context.Context, string, string) error            { return f.joinErr }
func (f fakeUsecase) StartGame(context.Context, string, string) error           { return f.err }
func (f fakeUsecase) PickWord(context.Context, string, string, string) error    { return f.err }
func (f fakeUsecase) SkipTurn(context.Context, string, string, string) error    { return f.err }
func (f fakeUsecase) AddHint(context.Context, string, string, string) error     { return f.err }
func (f fakeUsecase) Message(context.Context, string, string, string) error     { return f.err }
func (f fakeUsecase) React(context.Context, string, string, string, string) error {
	return f.err
}
func (f fakeUsecase) UpdateProfile(context.Context, string, string, string) error { return f.err }
func (f fakeUsecase) Guess(context.Context, string, string, string) (usecase.GuessResult, error) {
	return usecase.GuessWrong, f.err
}
func (f fakeUsecase) Leaderboard(context.Context, string, string) ([]model.LeaderboardEntry, error) {
	return nil, f.err
}
func (f fakeUsecase) GameWord(context.Context, string, string) (string, error) { return "", f.err }
func (f fakeUsecase) GameState(context.Context, string, string) (model.GameState, error) {
	return f.state, f.err
}

type header map[string]string

func request(uc usecase.EmojixUsecase, method, target, body string, headers header) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.Header.Set("Cookie", userIdCookieKey+"=u1")
	if method == http.MethodPost {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	if host := r.Header.Get("Host"); host != "" {
		r.Host = host
	}
	w := httptest.NewRecorder()
	NewWebServer(uc, NewHTMLView()).handler().ServeHTTP(w, r)
	return w
}

func pageFor(t *testing.T, gs model.GameState) string {
	t.Helper()
	gs.GameID = "g1"
	w := request(fakeUsecase{state: gs}, "GET", "/game/g1", "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", w.Code, w.Body)
	}
	return w.Body.String()
}

func TestUnexpectedErrors_ShowAnApologyWithoutDetails(t *testing.T) {
	broken := fakeUsecase{err: errors.New("secret detail")}
	for _, route := range []string{
		"GET /", "POST /game/new", "POST /profile",
		"GET /game/g1", "GET /game/g1/leaderboard", "GET /game/g1/word", "GET /game/g1/hint",
		"POST /game/g1/start", "POST /game/g1/pick", "POST /game/g1/skip", "POST /game/g1/again",
		"POST /game/g1/message", "POST /game/g1/guess", "POST /game/g1/react", "POST /game/g1/hint",
	} {
		method, path, _ := strings.Cut(route, " ")
		w := request(broken, method, path, "list-id=l1", nil)
		if w.Code != http.StatusInternalServerError || !strings.Contains(w.Body.String(), "Something broke") {
			t.Errorf("%s = %d %s", route, w.Code, w.Body)
		}
		if strings.Contains(w.Body.String(), "secret") || w.Header().Get("Hx-Trigger") != "" {
			t.Errorf("%s gives away the error: %v %s", route, w.Header(), w.Body)
		}
	}
	joining := fakeUsecase{joinErr: broken.err}
	if w := request(joining, "GET", "/game/g1/join", "", nil); w.Code != http.StatusInternalServerError {
		t.Errorf("join = %d", w.Code)
	}
}

func TestRender_FailureSendsNoHalfPage(t *testing.T) {
	w := httptest.NewRecorder()
	render(w, http.StatusOK, NewHTMLView().game, "base.gohtml", "not a game")
	if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "<html") {
		t.Errorf("got %d %s", w.Code, w.Body)
	}
}

func TestRejectedInput_TellsThePlayerInPlace(t *testing.T) {
	for _, tc := range []struct {
		err    error
		body   string
		status int
	}{
		{usecase.ErrSpoiler, "content=x", 422},
		{usecase.ErrTurnOver, "content=x", 409},
		{usecase.ErrUserNotInGame, "content=x", 403},
		{nil, "content=" + strings.Repeat("x", maxBody), 413},
		{nil, "content=%zz", 400},
	} {
		for _, action := range []string{"message", "guess", "hint", "react"} {
			w := request(fakeUsecase{err: tc.err}, "POST", "/game/g1/"+action, tc.body, nil)
			var event struct{ Rejected struct{ Message string } }
			if err := json.Unmarshal([]byte(w.Header().Get("Hx-Trigger")), &event); err != nil || event.Rejected.Message == "" {
				t.Errorf("%s %v: no message for the player in %q", action, tc.err, w.Header().Get("Hx-Trigger"))
			}
			if w.Code != tc.status || strings.TrimSpace(w.Body.String()) != event.Rejected.Message {
				t.Errorf("%s %v: %d %s, want %d and only the message", action, tc.err, w.Code, w.Body, tc.status)
			}
		}
	}
	for _, form := range []string{"pick", "skip"} {
		refused := fakeUsecase{err: usecase.ErrNotTeller}
		if w := request(refused, "POST", "/game/g1/"+form, "", header{"HX-Request": "true"}); w.Code != 403 || !strings.Contains(w.Header().Get("Hx-Trigger"), "Only the teller") {
			t.Errorf("%s: %d, Hx-Trigger %q", form, w.Code, w.Header().Get("Hx-Trigger"))
		}
		if w := request(refused, "POST", "/game/g1/"+form, "", nil); w.Code != 403 || !strings.Contains(w.Body.String(), "Only the teller") || !strings.Contains(w.Body.String(), "<html") {
			t.Errorf("%s without htmx: %d %s", form, w.Code, w.Body)
		}
	}
}

func TestJoin(t *testing.T) {
	const strangersLink = "https://evil.example/game/g1"
	for _, tc := range []struct {
		path     string
		err      error
		status   int
		location string
	}{
		{"/game/g1/join", nil, 302, "/game/g1"},
		{"/game/join?game-id=g1", nil, 302, "/game/g1"},
		{"/game/join?game-id=" + url.QueryEscape(strangersLink), nil, 302, "/game/g1"},
		{"/game/g1/join", usecase.ErrJoinGameUserAlreadyJoined, 302, "/game/g1"},
		{"/game/g1/join", usecase.ErrJoinGameRoomFull, 409, ""},
	} {
		w := request(fakeUsecase{joinErr: tc.err}, "GET", tc.path, "", nil)
		if w.Code != tc.status || w.Header().Get("Location") != tc.location {
			t.Errorf("%s, %v: %d to %q", tc.path, tc.err, w.Code, w.Header().Get("Location"))
		}
	}
	unseated := fakeUsecase{err: usecase.ErrUserNotInGame, joinErr: usecase.ErrJoinGameRoomFull}
	if w := request(unseated, "GET", "/game/g1", "", nil); w.Code != 409 || !strings.Contains(w.Body.String(), "This game is full.") {
		t.Errorf("page of a full game: %d %s", w.Code, w.Body)
	}
}

func TestJoinByPastedText_StaysOnThisSite(t *testing.T) {
	for _, pasted := range []string{
		"//evil.example", "https://evil.example/", `\\evil.example`, "../../evil", "g1?x#y", "a b\r\nX: y",
	} {
		w := request(fakeUsecase{}, "GET", "/game/join?game-id="+url.QueryEscape(pasted), "", nil)
		loc, err := url.Parse(w.Header().Get("Location"))
		if err != nil || loc.Host != "" || loc.Scheme != "" || !strings.HasPrefix(loc.EscapedPath(), "/game/") ||
			strings.Count(loc.EscapedPath(), "/") != 2 || loc.RawQuery != "" {
			t.Errorf("%q redirects to %q (%v)", pasted, w.Header().Get("Location"), err)
		}
	}
}

func TestGameIDFrom(t *testing.T) {
	for input, want := range map[string]string{
		"  abc123\n":                                "abc123",
		"http://localhost:9000/game/abc123/":        "abc123",
		"https://x.example/game/abc123/join":        "abc123",
		"https://x.example/game/abc123?a=/game/b#c": "abc123",
		"x.example/game/abc123":                     "abc123",
		"Play with me: http://x/game/abc123 now":    "abc123",
		"https://x.example/game/":                   "",
		"":                                          "",
	} {
		if got := gameIDFrom(input); got != want {
			t.Errorf("%q = %q, want %q", input, got, want)
		}
	}
}

func TestLocalPath(t *testing.T) {
	for from, want := range map[string]string{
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
		if got := localPath(from); got != want {
			t.Errorf("from %q redirects to %q, want %q", from, got, want)
		}
	}
}

func TestHeadline(t *testing.T) {
	for _, tc := range []struct {
		winners []string
		want    string
	}{
		{nil, "Nobody scored"},
		{[]string{"Ann"}, "Ann wins!"},
		{[]string{"Ann", "Bob"}, "Ann and Bob tie!"},
		{[]string{"Ann", "Bob", "Cat"}, "It's a tie!"},
		{[]string{"Ann", "Bartholomew Smith"}, "It's a tie!"},
	} {
		standings := []model.Standing{}
		for _, name := range tc.winners {
			standings = append(standings, model.Standing{LeaderboardEntry: model.LeaderboardEntry{Nickname: name}, Winner: true})
		}
		standings = append(standings, model.Standing{LeaderboardEntry: model.LeaderboardEntry{Nickname: "Loser"}})
		if got := headline(standings); got != tc.want {
			t.Errorf("headline = %q, want %q", got, tc.want)
		}
	}
}

func TestOtherSites_CannotActForThePlayer(t *testing.T) {
	for _, tc := range []struct {
		headers header
		status  int
	}{
		{header{"Sec-Fetch-Site": "same-site"}, http.StatusForbidden},
		{header{"Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
		{header{"Origin": "http://emojix.local:8080", "Host": "emojix.local"}, http.StatusForbidden},
		{header{"Sec-Fetch-Site": "same-origin"}, http.StatusSeeOther},
		{header{"Origin": "http://emojix.local", "Host": "emojix.local"}, http.StatusSeeOther},
		{header{}, http.StatusSeeOther},
	} {
		if w := request(fakeUsecase{}, "POST", "/game/g1/start", "", tc.headers); w.Code != tc.status {
			t.Errorf("%v: status %d, want %d", tc.headers, w.Code, tc.status)
		}
	}
}

func TestRefusedStream_CannotForgeALogLine(t *testing.T) {
	var logged strings.Builder
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	request(fakeUsecase{err: usecase.ErrUserNotInGame}, "GET", "/game/x%0AFORGED/sse", "", nil)
	if strings.Contains(logged.String(), "\nFORGED") || !strings.Contains(logged.String(), "FORGED") {
		t.Errorf("log: %q", logged.String())
	}
}
