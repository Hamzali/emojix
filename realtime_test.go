package emojix

import (
	"bufio"
	"context"
	"database/sql"
	"emojix/repository"
	"emojix/service"
	"emojix/usecase"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// rtWorld is a real server whose process can be "restarted": the database
// stays, everything in memory is lost.
type rtWorld struct {
	t       *testing.T
	db      *sql.DB
	client  *http.Client
	timings usecase.Timings
	ts      *httptest.Server
	loop    service.GameLoop
	gn      service.GameNotifier
}

func newRtWorld(t *testing.T, timings usecase.Timings) *rtWorld {
	t.Helper()
	path := filepath.Join(t.TempDir(), "rt.db")
	db, err := repository.InitSqliteDB(path)
	if err != nil {
		t.Fatal(err)
	}
	m, err := repository.NewSQLiteMigrator(db, DatabaseFS())
	if err != nil {
		t.Fatal(err)
	}
	if err := m.UpCmd(); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO word_lists (id, title) VALUES ('l1', 'L');
		INSERT INTO words (id, list_id, word, hint) VALUES ('w1','l1','Apple','a'),('w2','l1','Banana','b'),
			('w3','l1','Cherry','c'),('w4','l1','Date','d'),('w5','l1','Elder','e'),('w6','l1','Fig','f')`); err != nil {
		t.Fatal(err)
	}
	w := &rtWorld{t: t, db: db, timings: timings, client: &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	w.boot()
	t.Cleanup(func() { w.shutdown(); db.Close() })
	return w
}

func (w *rtWorld) boot() {
	w.loop = service.NewGameLoop(service.NewRealClock())
	w.gn = service.NewGameNotifier()
	uc := usecase.NewEmojixUsecase(repository.NewUserRepository(w.db), repository.NewGameRepository(w.db),
		repository.NewWordRepository(w.db), repository.NewUnitOfWorkFactory(w.db), w.gn,
		w.loop, service.NewRealClock(), usecase.WithTimings(w.timings))
	w.ts = httptest.NewServer((&webServer{view: NewHTMLView(), emojixUsecase: uc}).mux())
}

func (w *rtWorld) shutdown() {
	w.loop.Stop()
	w.ts.CloseClientConnections()
	w.ts.Close()
}

type rtPlayer struct {
	w       *rtWorld
	cookies []*http.Cookie
	id      string
	game    string // path
}

func (w *rtWorld) player() *rtPlayer {
	cookies, _ := initSession(w.t, w.ts, w.client)
	p := &rtPlayer{w: w, cookies: cookies}
	for _, c := range cookies {
		if c.Name == userIdCookieKey {
			p.id = c.Value
		}
	}
	return p
}

func (p *rtPlayer) do(method, path string, form url.Values) (int, string, string) {
	p.w.t.Helper()
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	resp := doWithCookies(p.w.t, p.w.client, method, p.w.ts.URL+path, body, p.cookies)
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header.Get("Location"), string(b)
}

func (p *rtPlayer) newGame() string {
	_, loc, _ := p.do("POST", "/game/new", url.Values{"list-id": {"l1"}})
	p.game = loc
	return loc
}

// join enters a game and gets it going, if it is not running already.
func (p *rtPlayer) join(game string) {
	p.w.t.Helper()
	p.enter(game)
	if code, _, _ := p.do("POST", game+"/start", nil); code != http.StatusSeeOther {
		p.w.t.Fatalf("start status = %d", code)
	}
}

func (p *rtPlayer) enter(game string) {
	p.w.t.Helper()
	p.game = game
	if code, _, _ := p.do("GET", game+"/join", nil); code != http.StatusFound {
		p.w.t.Fatalf("join status = %d", code)
	}
}

func (p *rtPlayer) page() string {
	p.w.t.Helper()
	code, _, body := p.do("GET", p.game, nil)
	if code != http.StatusOK {
		p.w.t.Fatalf("page status = %d", code)
	}
	return body
}

type rtEvent struct{ id, typ, data string }

type rtStream struct {
	t      *testing.T
	events chan rtEvent
	close  func()
}

var sseURL = regexp.MustCompile(`sse-connect="([^"]+)"`)

// connect opens the event stream that the given page would open and waits until
// the server has subscribed it. A browser that lost the stream opens it again by
// itself and sends the last event ID it got.
func (p *rtPlayer) connect(page string, lastID ...string) *rtStream {
	t := p.w.t
	t.Helper()
	m := sseURL.FindStringSubmatch(page)
	if m == nil {
		t.Fatal("page has no event stream")
	}
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "GET", p.w.ts.URL+html.UnescapeString(m[1]), nil)
	for _, c := range p.cookies {
		req.AddCookie(c)
	}
	for _, id := range lastID {
		req.Header.Set("Last-Event-ID", id)
	}
	resp, err := p.w.client.Do(req)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	s := &rtStream{t: t, events: make(chan rtEvent, 1000), close: cancel}
	t.Cleanup(cancel)
	go func() {
		defer resp.Body.Close()
		defer close(s.events)
		e, lines := rtEvent{}, []string{}
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			switch k, v, _ := strings.Cut(sc.Text(), ": "); k {
			case "id":
				e.id = v
			case "event":
				e.typ = v
			case "data":
				lines = append(lines, v)
			case "":
				e.data = strings.Join(lines, "\n")
				s.events <- e
				e, lines = rtEvent{}, nil
			}
		}
	}()
	for !slices.Contains(p.w.gn.Subs(strings.TrimPrefix(p.game, "/game/")), p.id) {
		time.Sleep(time.Millisecond)
	}
	return s
}

// next returns the first event of the given type, skipping others.
func (s *rtStream) next(typ string) rtEvent {
	s.t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case e, ok := <-s.events:
			if !ok {
				s.t.Fatalf("stream ended while waiting for %q", typ)
			}
			if e.typ == typ {
				return e
			}
		case <-timeout:
			s.t.Fatalf("no %q event", typ)
		}
	}
}

var wordOption = regexp.MustCompile(`name="word-id" value="([^"]+)"`)

func options(page string) []string {
	ids := []string{}
	for _, m := range wordOption.FindAllStringSubmatch(page, -1) {
		ids = append(ids, m[1])
	}
	return ids
}

func (p *rtPlayer) pick(word string) (int, string) {
	code, loc, _ := p.do("POST", p.game+"/pick", url.Values{"word-id": {word}})
	return code, loc
}

// The sequence a reviewer used to hang the game: a pick in the gap after the
// pick timeout, followed by the next teller's pick.
func TestRealtime_LatePickDoesNotDisturbNextTeller(t *testing.T) {
	w := newRtWorld(t, usecase.Timings{Turn: 2 * time.Second, Pick: 500 * time.Millisecond, Gap: 500 * time.Millisecond, Rejoin: time.Minute})
	host, friend := w.player(), w.player()
	friend.join(host.newGame())
	hostPage := host.page()
	opts := options(hostPage)
	if len(opts) != 3 {
		t.Fatalf("host options = %v, want 3", opts)
	}
	events := friend.connect(friend.page())

	events.next("turnended")
	for name, page := range map[string]string{"old teller": host.page(), "guesser": friend.page()} {
		if !strings.Contains(page, "next-up") || len(options(page)) != 0 {
			t.Errorf("%s must see only the between-turns state in the gap", name)
		}
	}
	if code, loc := host.pick(opts[0]); code != http.StatusSeeOther || loc != host.game {
		t.Errorf("late pick = %d %q, want redirect back to the game", code, loc)
	}
	var picked int
	if err := w.db.QueryRow(`SELECT COUNT(*) FROM game_turns WHERE word_id IS NOT NULL`).Scan(&picked); err != nil || picked != 0 {
		t.Errorf("late pick was stored (%d, %v)", picked, err)
	}

	events.next("newturn")
	opts = options(friend.page())
	if len(opts) != 3 {
		t.Fatalf("friend should be the next teller, options = %v", opts)
	}
	start := time.Now()
	if code, _ := friend.pick(opts[0]); code != http.StatusSeeOther {
		t.Fatalf("next teller's pick status = %d", code)
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("next teller's pick took %v", d)
	}
	friend.do("POST", friend.game+"/hint", url.Values{"emoji": {"🍕"}}) // not idle
	events.next("wordpicked")
	events.next("turnended")
	if d := time.Since(start); d < w.timings.Turn || d > w.timings.Turn+time.Second {
		t.Errorf("next turn lasted %v, want %v", d, w.timings.Turn)
	}
}

func TestRealtime_ChatArrivesIntactAndNoIDsLeak(t *testing.T) {
	w := newRtWorld(t, usecase.Timings{Turn: time.Minute, Pick: time.Minute, Gap: time.Minute, Rejoin: time.Second})
	host, friend := w.player(), w.player()
	host.newGame()
	events := host.connect(host.page())
	friend.join(host.game)
	var seen strings.Builder
	record := func(e rtEvent) string { seen.WriteString(e.typ + e.data); return e.data }
	record(events.next("join"))
	friendStream := friend.connect(friend.page())

	for _, text := range []string{"hello, world", "a,b,c", "fake news,1", "first\r\nsecond\rthird"} {
		friend.do("POST", friend.game+"/message", url.Values{"content": {text}})
		got := record(events.next("msg"))
		// Browsers read CRLF, CR and LF all as a newline.
		want := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text)
		if !strings.Contains(got, want) || strings.Contains(got, "is-system") {
			t.Errorf("sent %q, host got %q", text, got)
		}
	}

	opts := options(host.page())
	host.pick(opts[0])
	var word string
	if err := w.db.QueryRow(`SELECT word FROM words WHERE id = ?`, opts[0]).Scan(&word); err != nil {
		t.Fatal(err)
	}
	seen.WriteString(host.page() + friend.page())
	friend.do("POST", friend.game+"/guess", url.Values{"content": {word}})
	record(events.next("guessed"))
	friendStream.close()
	record(events.next("left"))

	for _, p := range []*rtPlayer{host, friend} {
		if strings.Contains(seen.String(), p.id) {
			t.Error("a user ID was sent to clients")
		}
	}
}

func TestRealtime_ResyncsWhenEventsWereMissed(t *testing.T) {
	w := newRtWorld(t, usecase.Timings{Turn: time.Minute, Pick: time.Minute, Gap: time.Minute, Rejoin: time.Minute})
	host, friend := w.player(), w.player()
	friend.join(host.newGame())
	page := friend.page()

	fresh := friend.connect(page)
	fresh.next("init")
	select {
	case e := <-fresh.events:
		t.Errorf("up-to-date page got %q, want no event", e.typ)
	case <-time.After(100 * time.Millisecond):
	}
	host.pick(options(host.page())[0])
	fresh.next("wordpicked")
	fresh.close()

	friend.connect(page).next("resync") // same URL, as EventSource reconnects
	if page = friend.page(); !strings.Contains(page, "Type your guess") {
		t.Error("reloaded page does not show the running turn")
	}
}

func TestRealtime_MissedChatIsSentWithoutReload(t *testing.T) {
	w := newRtWorld(t, usecase.Timings{Turn: time.Minute, Pick: time.Minute, Gap: time.Minute, Rejoin: time.Minute})
	host, friend, other := w.player(), w.player(), w.player()
	friend.join(host.newGame())
	other.join(host.game)
	host.pick(options(host.page())[0])
	say := func(p *rtPlayer, text string) { p.do("POST", p.game+"/message", url.Values{"content": {text}}) }
	say(other, "🍎")
	page := friend.page() // already shows the first line
	say(other, "🍌")
	say(friend, "mine")
	say(other, "🍒")

	// Every reconnect of a busy chat gets lines, never a reload.
	for range 2 {
		events := friend.connect(page)
		events.next("init")
		for _, want := range []string{"🍌", "mine", "🍒"} {
			e := <-events.events
			if e.typ != "msg" || !strings.Contains(e.data, want) || !strings.Contains(e.data, "data-id=") {
				t.Errorf("got %q %q, want the missed line %q", e.typ, e.data, want)
			}
		}
		events.close()
	}
}

func TestRealtime_ResumesAfterRestartAndFreesGhostSeats(t *testing.T) {
	w := newRtWorld(t, usecase.Timings{Turn: time.Minute, Pick: time.Minute, Gap: time.Minute, Rejoin: time.Minute})
	host, friend, ghost := w.player(), w.player(), w.player()
	friend.join(host.newGame())
	ghost.join(host.game)
	host.pick(options(host.page())[0])
	gameID := strings.TrimPrefix(host.game, "/game/")
	count := func(q string) (n int) {
		t.Helper()
		if err := w.db.QueryRow(q, gameID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	turns := func() int { return count(`SELECT COUNT(*) FROM game_turns WHERE game_id = ?`) }

	w.shutdown()
	w.timings.Rejoin = 300 * time.Millisecond // not before: the old process must not release seats
	w.boot()

	hostPage, friendPage := host.page(), friend.page()
	hostEvents := host.connect(hostPage)
	hostEvents.next("init")
	if n := turns(); n != 1 {
		t.Fatalf("resumed for a single player: %d turns", n)
	}
	friend.connect(friendPage)
	friend.connect(friendPage) // a second tab at the same moment
	hostEvents.next("newturn")
	hostEvents.next("left") // the ghost
	if n := turns(); n != 2 {
		t.Errorf("turns = %d, want exactly one fresh turn", n)
	}
	if n := count(`SELECT COUNT(*) FROM players WHERE game_id = ? AND state = 'active'`); n != 2 {
		t.Errorf("active players = %d, want 2", n)
	}

	// The ghost's page wakes up much later: the stream is refused, which makes
	// the page reload, and that seats it again.
	if code, _, _ := ghost.do("GET", ghost.game+"/sse", nil); code != http.StatusForbidden {
		t.Errorf("ghost stream status = %d, want 403", code)
	}
	if code, loc, _ := ghost.do("GET", ghost.game, nil); code != http.StatusFound || loc != ghost.game {
		t.Errorf("ghost reload = %d %q, want rejoin", code, loc)
	}
}

func TestRealtime_LastPlayerSeesWaitingLive(t *testing.T) {
	w := newRtWorld(t, usecase.Timings{Turn: time.Minute, Pick: 400 * time.Millisecond, Gap: 200 * time.Millisecond, Rejoin: 500 * time.Millisecond})
	host, friend := w.player(), w.player()
	host.newGame()
	events := host.connect(host.page())
	friend.join(host.game)
	leaving := friend.connect(friend.page())
	leaving.next("init")
	leaving.close()

	events.next("paused")
	if !strings.Contains(host.page(), "Waiting for players") {
		t.Error("remaining player does not see the waiting state")
	}
	friend.join(host.game)
	events.next("newturn")
	if strings.Contains(host.page(), "Waiting for players") {
		t.Error("game did not resume when the player came back")
	}
}

// What changed and changed back while a page was away leaves the state as it was
// when the page was loaded, but not as the page shows it since.
func TestRealtime_ReopenedStreamRefreshesThePlayers(t *testing.T) {
	w := newRtWorld(t, usecase.Timings{Turn: time.Minute, Pick: time.Minute, Gap: time.Minute, Rejoin: time.Minute})
	host, guest := w.player(), w.player()
	guest.join(host.newGame())

	page := host.page()
	first := host.connect(page)
	id := first.next("init").id
	if id == "" {
		t.Fatal("the stream has no event ID, so a reopened one looks like a new one")
	}
	first.close()

	host.connect(page, id).next("profile")

	fresh := host.connect(host.page())
	fresh.next("init")
	guest.do("POST", guest.game+"/message", url.Values{"content": {"hello"}})
	for e := range fresh.events {
		if e.typ == "profile" {
			t.Error("a page that was just loaded refreshes the players")
		}
		if e.typ == "msg" {
			break
		}
	}
}
