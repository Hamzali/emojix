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

var calmTimings = usecase.Timings{Turn: time.Minute, Pick: time.Minute, Gap: time.Minute, Rejoin: time.Minute}

func newTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := repository.InitSqliteDB(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	m, err := repository.NewSQLiteMigrator(db, DatabaseFS())
	if err != nil {
		t.Fatal(err)
	}
	if err := m.UpCmd(); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `INSERT INTO word_lists (id, title) VALUES ('l1', 'L');
		INSERT INTO words (id, list_id, word, hint) VALUES
			('w1','l1','Apple','🍎'),('w2','l1','Banana','🍌'),('w3','l1','Cherry','🍒'),
			('w4','l1','Date','🌴'),('w5','l1','Elder','🌳'),('w6','l1','Grape','🍇')`)
	return db
}

func mustExec(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatal(err)
	}
}

func queryInt(t *testing.T, db *sql.DB, query string, args ...any) (n int) {
	t.Helper()
	if err := db.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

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
	w := &rtWorld{t: t, db: newTestDB(t), timings: timings, client: &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	w.boot()
	t.Cleanup(w.shutdown)
	return w
}

func (w *rtWorld) boot() {
	clock := service.NewRealClock()
	w.loop = service.NewGameLoop(clock)
	w.gn = service.NewGameNotifier()
	uc := usecase.NewEmojixUsecase(repository.NewUserRepository(w.db), repository.NewGameRepository(w.db),
		repository.NewWordRepository(w.db), repository.NewUnitOfWorkFactory(w.db), w.gn, w.loop, clock, usecase.WithTimings(w.timings))
	w.ts = httptest.NewServer(NewWebServer(uc, NewHTMLView()).handler())
}

func (w *rtWorld) shutdown() {
	w.loop.Stop()
	w.ts.CloseClientConnections()
	w.ts.Close()
}

func (w *rtWorld) onlyWord(word string) { mustExec(w.t, w.db, `UPDATE words SET word = ?`, word) }

type rtPlayer struct {
	w       *rtWorld
	id      string
	game    string
	headers http.Header
}

func (w *rtWorld) browserWithoutSession() *rtPlayer {
	return &rtPlayer{w: w, headers: http.Header{}}
}

func (w *rtWorld) player() *rtPlayer {
	w.t.Helper()
	p := w.browserWithoutSession()
	p.id = p.firstVisit("/init").Value
	p.headers.Set("Cookie", userIdCookieKey+"="+p.id)
	return p
}

func (p *rtPlayer) firstVisit(path string) *http.Cookie {
	p.w.t.Helper()
	for range 3 {
		resp, _ := p.send("GET", path, nil)
		for _, c := range resp.Cookies() {
			if c.Name == userIdCookieKey {
				return c
			}
			p.headers.Add("Cookie", c.Name+"="+c.Value)
		}
		path = resp.Header.Get("Location")
	}
	p.w.t.Fatal("no session")
	return nil
}

func (p *rtPlayer) request(ctx context.Context, method, path string, form url.Values) *http.Request {
	p.w.t.Helper()
	req, err := http.NewRequestWithContext(ctx, method, p.w.ts.URL+path, strings.NewReader(form.Encode()))
	if err != nil {
		p.w.t.Fatal(err)
	}
	req.Header = p.headers.Clone()
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req
}

func (p *rtPlayer) send(method, path string, form url.Values) (*http.Response, string) {
	p.w.t.Helper()
	resp, err := p.w.client.Do(p.request(context.Background(), method, path, form))
	if err != nil {
		p.w.t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		p.w.t.Fatal(err)
	}
	return resp, string(body)
}

func (p *rtPlayer) do(method, path string, form url.Values) (int, string, string) {
	p.w.t.Helper()
	resp, body := p.send(method, path, form)
	return resp.StatusCode, resp.Header.Get("Location"), body
}

func (p *rtPlayer) newGame() string {
	_, p.game, _ = p.do("POST", "/game/new", url.Values{"list-id": {"l1"}})
	return p.game
}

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

func (p *rtPlayer) rename(name, avatar string) {
	p.w.t.Helper()
	if code, _, body := p.do("POST", "/profile", url.Values{"nickname": {name}, "avatar": {avatar}}); code != http.StatusSeeOther {
		p.w.t.Fatalf("rename status = %d: %s", code, body)
	}
}

func (p *rtPlayer) pick(word string) (int, string) {
	code, loc, _ := p.do("POST", p.game+"/pick", url.Values{"word-id": {word}})
	return code, loc
}

func (p *rtPlayer) say(text string) (*http.Response, string) {
	return p.send("POST", p.game+"/message", url.Values{"content": {text}})
}

func (p *rtPlayer) guess(text string) (*http.Response, string) {
	return p.send("POST", p.game+"/guess", url.Values{"content": {text}})
}

func (p *rtPlayer) hint(emoji string) (int, string) {
	code, _, board := p.do("POST", p.game+"/hint", url.Values{"emoji": {emoji}})
	return code, board
}

var wordOption = regexp.MustCompile(`name="word-id" value="([^"]+)"`)

func options(page string) []string {
	ids := []string{}
	for _, m := range wordOption.FindAllStringSubmatch(page, -1) {
		ids = append(ids, m[1])
	}
	return ids
}

func turnOnPage(t *testing.T, page string) string {
	t.Helper()
	_, rest, ok := strings.Cut(page, `data-turn="`)
	turn, _, _ := strings.Cut(rest, `"`)
	if !ok || turn == "" {
		t.Fatal("no turn on the page")
	}
	return turn
}

func mascot(id string) string {
	return `<span class="avatar" data-mascot="` + id + `" aria-hidden="true"><svg class="mascot" aria-hidden="true"><use href="/static/asset/mascots.svg#` + id + `"/></svg></span>`
}

func wantOnPage(t *testing.T, when, page string, want ...string) {
	t.Helper()
	page = strings.Join(strings.Fields(page), " ")
	for _, s := range want {
		if absent, not := strings.CutPrefix(s, "!"); not && strings.Contains(page, absent) {
			t.Errorf("%s: page has %q", when, absent)
		} else if !not && !strings.Contains(page, s) {
			t.Errorf("%s: page lacks %q", when, s)
		}
	}
}

type rtEvent struct{ id, typ, data string }

type rtStream struct {
	t      *testing.T
	events chan rtEvent
	close  func()
}

var sseURL = regexp.MustCompile(`sse-connect="([^"]+)"`)

func (p *rtPlayer) connect(page string) *rtStream { return p.reconnect(page, "") }

func (p *rtPlayer) reconnect(page, lastEventID string) *rtStream {
	t := p.w.t
	t.Helper()
	m := sseURL.FindStringSubmatch(page)
	if m == nil {
		t.Fatal("page has no event stream")
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	req := p.request(ctx, "GET", html.UnescapeString(m[1]), nil)
	req.Header.Set("Last-Event-ID", lastEventID)
	resp, err := p.w.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	s := &rtStream{t: t, events: make(chan rtEvent, 1000), close: cancel}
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

func (s *rtStream) any() rtEvent {
	s.t.Helper()
	select {
	case e, ok := <-s.events:
		if !ok {
			s.t.Fatal("stream ended")
		}
		return e
	case <-time.After(5 * time.Second):
		s.t.Fatal("no event")
	}
	return rtEvent{}
}

func (s *rtStream) next(typ string) rtEvent {
	s.t.Helper()
	for {
		if e := s.any(); e.typ == typ {
			return e
		}
	}
}

func (s *rtStream) wantSilence(when string) {
	s.t.Helper()
	select {
	case e := <-s.events:
		s.t.Errorf("%s: got %q, want no event", when, e.typ)
	case <-time.After(100 * time.Millisecond):
	}
}
