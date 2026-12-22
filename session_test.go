package emojix

import (
	"context"
	"emojix/model"
	"errors"
	"html"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"emojix/usecase"
)

func TestFirstVisit_GetsAPlayerAndComesBack(t *testing.T) {
	w := newRtWorld(t, calmTimings)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, deleted := range []bool{false, true} {
		if deleted {
			mustExec(t, w.db, `DELETE FROM users`)
		}
		for _, visit := range []string{"first", "second"} {
			r, _ := http.NewRequest("GET", w.ts.URL+"/", nil)
			r.Header.Set("Accept", "text/html,*/*;q=0.8")
			resp, err := (&http.Client{Jar: jar}).Do(r)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if n := queryInt(t, w.db, `SELECT COUNT(*) FROM users`); resp.StatusCode != http.StatusOK || n != 1 {
				t.Errorf("%s visit, player deleted %v: status %d, %d players, want one", visit, deleted, resp.StatusCode, n)
			}
		}
	}
}

func TestSessionCookie(t *testing.T) {
	for env, secure := range map[string]bool{"": false, "prod": true} {
		t.Setenv("ENV", env)
		w := newRtWorld(t, calmTimings)
		c := w.browserWithoutSession().firstVisit("/init?from=" + url.QueryEscape("/game/x?a=1"))
		if !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.MaxAge < 30*24*60*60 || c.Secure != secure {
			t.Errorf("ENV=%q: cookie %s", env, c.Raw)
		}
	}
}

func TestNoSession_ComesBackExceptToAPost(t *testing.T) {
	w := newRtWorld(t, calmTimings)
	for _, tc := range []struct{ method, path, want string }{
		{"GET", "/game/g1/join", "/init?cookies&from=%2Fgame%2Fg1%2Fjoin"},
		{"POST", "/game/new", "/init?cookies&from=%2F"},
	} {
		if code, loc, _ := w.browserWithoutSession().do(tc.method, tc.path, nil); code != http.StatusFound || loc != tc.want {
			t.Errorf("%s %s = %d to %q, want %q", tc.method, tc.path, code, loc, tc.want)
		}
	}
}

func TestStrangerIsLockedOut(t *testing.T) {
	w := newRtWorld(t, calmTimings)
	host, guest, stranger := w.player(), w.player(), w.player()
	game := host.newGame()
	if resp, _ := host.say("hi"); resp.StatusCode != 409 {
		t.Errorf("chat in a waiting game = %d, want 409", resp.StatusCode)
	}
	guest.join(game)
	host.pick(options(host.page())[0])
	host.hint("🔫")

	for _, req := range [][2]string{
		{"POST", "/message"}, {"POST", "/guess"}, {"POST", "/pick"}, {"POST", "/hint"}, {"POST", "/react"},
		{"GET", "/hint"}, {"GET", "/word"}, {"GET", "/leaderboard"}, {"GET", "/sse"},
	} {
		code, _, body := stranger.do(req[0], game+req[1], url.Values{"content": {"apple"}, "emoji": {"👏"}, "word-id": {"w1"}})
		if code != 403 || strings.Contains(body, "🔫") {
			t.Errorf("stranger %s %s = %d %s, want 403", req[0], req[1], code, body)
		}
	}
	nobody := w.browserWithoutSession()
	nobody.headers.Set("Cookie", userIdCookieKey+"=deleted")
	if code, _, _ := nobody.do("GET", game+"/sse", nil); code != 401 {
		t.Errorf("stream for an unknown player = %d, want 401", code)
	}
	if code, _, _ := stranger.do("GET", "/game/no-such-game", nil); code != 404 {
		t.Errorf("unknown game = %d, want 404", code)
	}
	if code, loc, _ := stranger.do("GET", game, nil); code != 302 || loc != game {
		t.Errorf("opening the shared link = %d to %q, want a seat and the game", code, loc)
	}
	if code, _, _ := stranger.do("GET", game+"/word", nil); code != 200 {
		t.Errorf("after joining: %d, want 200", code)
	}
}

func TestProfile(t *testing.T) {
	w := newRtWorld(t, calmTimings)
	host, guest := w.player(), w.player()
	host.rename("Işık, Çağrı", "limon")
	guest.rename("Işık, Çağrı", "tost")
	if _, _, lobby := host.do("GET", "/", nil); !strings.Contains(lobby, "Işık, Çağrı") {
		t.Error("lobby does not show the saved name")
	}
	game := host.newGame()
	live := host.connect(host.page())
	guest.enter(game)
	leaderboard := func() string {
		_, _, body := host.do("GET", game+"/leaderboard", nil)
		return body
	}
	if !strings.Contains(leaderboard(), "Işık, Çağrı (2)") {
		t.Errorf("duplicate names look the same:\n%s", leaderboard())
	}
	guest.rename("Zoë, ok", "boncuk")
	live.next("profile")
	if lb := leaderboard(); !strings.Contains(lb, "Zoë, ok") || !strings.Contains(lb, mascot("boncuk")) {
		t.Errorf("leaderboard is stale:\n%s", lb)
	}

	mascots := map[*rtPlayer]string{host: "limon", guest: "boncuk"}
	save := func(p *rtPlayer, name string, pending string) (*http.Response, string) {
		p.headers.Set("HX-Request", "true")
		defer p.headers.Del("HX-Request")
		return p.send("POST", "/profile", url.Values{"nickname": {name}, "avatar": {mascots[p]}, "pending": {pending}})
	}
	for name, want := range map[string]struct {
		status int
		says   string
	}{
		`"><b>` + strings.Repeat("x", usecase.MaxNicknameLength): {422, "20 characters"},
		"IŞIK, çağrı": {409, "already uses"},
	} {
		resp, form := save(guest, name, "")
		if resp.StatusCode != want.status || !strings.Contains(form, want.says) || strings.Contains(form, "<b>") || resp.Header.Get("HX-Trigger") != "" {
			t.Errorf("%q: %d, HX-Trigger %q\n%s", name, resp.StatusCode, resp.Header.Get("HX-Trigger"), form)
		}
	}
	if resp, form := save(guest, " Zoë ", ""); resp.StatusCode != 200 || resp.Header.Get("HX-Trigger") != "profilesaved" || !strings.Contains(form, `value="Zoë"`) {
		t.Errorf("save = %d, HX-Trigger %q\n%s", resp.StatusCode, resp.Header.Get("HX-Trigger"), form)
	}

	mascots[guest] = "limon"
	if resp, form := save(guest, "Zoë", ""); resp.StatusCode != 409 || !strings.Contains(form, "already has that mascot") || !regexp.MustCompile(`value="boncuk"[^>]*checked`).MatchString(form) {
		t.Errorf("taking the mascot of the host = %d\n%s", resp.StatusCode, form)
	}
	mascots[guest] = "boncuk"

	w.onlyWord("Apple")
	host.do("POST", game+"/start", nil)
	host.pick(options(host.page())[0])
	for _, p := range []*rtPlayer{host, guest} {
		if resp, form := save(p, "apple", ""); resp.StatusCode != 202 || !strings.Contains(form, `value="apple"`) || !strings.Contains(form, "profile-pending") {
			t.Errorf("save during the turn: status = %d, want 202 and the pending form:\n%s", resp.StatusCode, form)
		}
		if resp, _ := save(p, "apple", "1"); resp.StatusCode != 204 {
			t.Errorf("asking again during the turn: status = %d, want 204", resp.StatusCode)
		}
	}
	if strings.Contains(leaderboard(), "apple") {
		t.Error("the name changed during the turn")
	}
	if _, line := guest.guess("apple"); !strings.Contains(line, "Zoë got it!") {
		t.Errorf("own line = %s", line)
	}
	guest.rename("apple", "boncuk")
}

func TestLiveLines_AreSignedWithTheRoomName(t *testing.T) {
	w := newRtWorld(t, calmTimings)
	w.onlyWord("Skyfall")
	host, friend := w.player(), w.player()
	host.rename("Ada", "limon")
	friend.rename("Ada", "boncuk")
	friend.join(host.newGame())
	host.pick(options(host.page())[0])
	events := host.connect(host.page())
	friend.say("hello")
	if line := events.next("msg").data; !strings.Contains(line, "Ada (2)") || !strings.Contains(line, mascot("boncuk")) {
		t.Errorf("chat line = %s", line)
	}
	friend.guess("Skyfall")
	if line := events.next("msg").data; !strings.Contains(line, "Ada (2) got it!") {
		t.Errorf("system line = %s", line)
	}
}

func TestNewGame_OnlyFromAnOfferedList(t *testing.T) {
	w := newRtWorld(t, calmTimings)
	for _, list := range []string{"", "nope"} {
		if code, _, _ := w.player().do("POST", "/game/new", url.Values{"list-id": {list}}); code != 400 {
			t.Errorf("list %q: status %d, want 400", list, code)
		}
	}
}

func TestPick_ADoubleTapEndsOnTheRunningTurn(t *testing.T) {
	w := newRtWorld(t, calmTimings)
	host, friend := w.player(), w.player()
	friend.join(host.newGame())
	word := options(host.page())[0]
	for range 2 {
		if code, loc := host.pick(word); code != http.StatusSeeOther || loc != host.game {
			t.Errorf("pick = %d %q, want a redirect to the game", code, loc)
		}
	}
	if n := queryInt(t, w.db, `SELECT COUNT(*) FROM game_turns`); n != 1 || slices.Contains(options(host.page()), word) {
		t.Errorf("%d turns, want the picked one to run", n)
	}
}

func TestGuess_SaysHowCloseItWas(t *testing.T) {
	w := newRtWorld(t, calmTimings)
	w.onlyWord("Skyfall")
	teller, guesser := w.player(), w.player()
	guesser.join(teller.newGame())
	teller.pick(options(teller.page())[0])
	word := func() string {
		_, _, letters := guesser.do("GET", guesser.game+"/word", nil)
		return letters
	}
	if strings.Contains(word(), "S") {
		t.Fatal("the word is shown before it is guessed")
	}
	for _, tc := range []struct{ guess, trigger, line string }{
		{"alien", "wrongguess", "is-guess"},
		{"skyfal", "closeguess", "so close"},
		{"skyfall it is", "wordyguess", "so close"},
		{"what a nice hint", "notaguess", "!is-guess"},
		{"Skyfall", "guessed", "is-system"},
	} {
		resp, line := guesser.guess(tc.guess)
		if got := resp.Header.Get("Hx-Trigger"); got != tc.trigger {
			t.Errorf("%q: Hx-Trigger %q, want %q", tc.guess, got, tc.trigger)
		}
		wantOnPage(t, tc.guess, line, tc.line)
	}
	wantOnPage(t, "after the guess", word(), `<span class="letter">S</span>`)
}

type flakyStore struct {
	usecase.EmojixUsecase
	err error
}

func (f flakyStore) GetUser(context.Context, string) (model.User, error) { return model.User{}, f.err }
func (f flakyStore) InitUser(context.Context) (model.User, error) {
	return model.User{ID: "a new player instead of the one in the cookie"}, nil
}

func TestBusyStore_KeepsThePlayer(t *testing.T) {
	busy := flakyStore{err: errors.New("database is locked")}
	for _, path := range []string{"/", "/game/g1", "/init?from=/game/g1"} {
		w := request(busy, "GET", path, "", nil)
		if w.Code != http.StatusInternalServerError || len(w.Result().Cookies()) != 0 {
			t.Errorf("%s: %d to %q, cookies %v; want 500 and the cookie kept", path, w.Code, w.Header().Get("Location"), w.Result().Cookies())
		}
	}
}

func TestStaleCookie_StillJoinsByLink(t *testing.T) {
	w := newRtWorld(t, calmTimings)
	host := w.player()
	game := host.newGame()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	site, _ := url.Parse(w.ts.URL)
	jar.SetCookies(site, []*http.Cookie{{Name: userIdCookieKey, Value: "deleted"}})
	resp, err := (&http.Client{Jar: jar}).Get(w.ts.URL + game + "/join")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Request.URL.Path != game {
		t.Errorf("ended on %s with %d, want the game", resp.Request.URL, resp.StatusCode)
	}
}

func TestNoCookies_NoEndlessPlayers(t *testing.T) {
	w := newRtWorld(t, calmTimings)
	client := &http.Client{CheckRedirect: func(_ *http.Request, via []*http.Request) error {
		if len(via) > 5 {
			return errors.New("redirect loop")
		}
		return nil
	}}
	game := w.player().newGame()
	before := queryInt(t, w.db, `SELECT COUNT(*) FROM users`)
	resp, err := client.Get(w.ts.URL + game)
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(page), "needs cookies") {
		t.Errorf("status %d, page %.200s", resp.StatusCode, page)
	}
	if n := queryInt(t, w.db, `SELECT COUNT(*) FROM users`); n != before {
		t.Errorf("%d players stored for a browser that keeps none", n)
	}
}

func TestNoCookies_TryAgainOnceAllowedKeepsTheJoinLink(t *testing.T) {
	w := newRtWorld(t, calmTimings)
	game := w.player().newGame()
	joinByLink := w.ts.URL + game + "/join"

	refused, err := http.Get(joinByLink)
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(refused.Body)
	refused.Body.Close()
	tryAgain := regexp.MustCompile(`<a[^>]*href="([^"]*)"[^>]*>Try again</a>`).FindStringSubmatch(string(page))
	if tryAgain == nil {
		t.Fatalf("no way on after the refusal:\n%s", page)
	}

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	retry := w.ts.URL + html.UnescapeString(tryAgain[1])
	resp, err := (&http.Client{Jar: jar}).Get(retry)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Request.URL.Path != game {
		t.Errorf("try again at %s ends on %s with %d, want the game", retry, resp.Request.URL, resp.StatusCode)
	}
}
