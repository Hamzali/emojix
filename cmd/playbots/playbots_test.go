package main

import (
	"bytes"
	"context"
	"database/sql"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"emojix"
	"emojix/repository"
	"emojix/service"
	"emojix/usecase"
)

func TestOnlyOwnLocalServersAreAllowed(t *testing.T) {
	for _, ok := range []string{"http://127.0.0.1:9203", "http://127.0.0.1:9203/", "http://[::1]:8080", "http://127.0.0.2:1"} {
		if _, err := checkTarget(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{
		"", "127.0.0.1:9203", "http://127.0.0.1", "http://127.0.0.1:", "http://127.0.0.1:0",
		"http://127.0.0.1:80", "http://127.0.0.1:443", "http://127.0.0.1:9000", "http://127.0.0.1:09000", "http://[::1]:9000",
		"https://127.0.0.1:9203", "http://emojix.local:9203", "http://localhost:9203", "http://192.168.1.5:9203",
		"http://0.0.0.0:9203", "http://127.0.0.1@192.168.1.5:9203", "http://example.com:9203", "http://127.0.0.1:9203/game/x",
	} {
		if u, err := checkTarget(bad); err == nil {
			t.Errorf("%q was allowed as %s", bad, u)
		}
	}
}

func TestGuessPoints(t *testing.T) {
	const turn = 60 * time.Second
	for left, want := range map[time.Duration]int{
		turn: 15, turn - 1: 15, 54 * time.Second: 14, 30 * time.Second: 10, 6*time.Second + 1: 7, 6 * time.Second: 6, 1: 6, 0: 5, -turn: 5, 2 * turn: 15,
	} {
		if got := guessPoints(left, turn); got != want {
			t.Errorf("%v left: %d points, want %d", left, got, want)
		}
	}
}

// goodGame is a finished game of two players and one round.
func goodGame() *truth {
	start := time.Now().Add(-time.Minute)
	at := func(sec int) time.Time { return start.Add(time.Duration(sec) * time.Second) }
	return &truth{
		rounds: 1, finished: at(40), words: []string{"w", "x", "y", "z"},
		players: []player{{id: "a", name: "Ada", active: true}, {id: "b", name: "Bo", active: true}},
		turns: []turn{
			{id: "1", teller: "a", wordID: "w", word: "The Matrix", names: []string{"The Matrix"}, options: []string{"The Matrix", "Heat", "Up"}, optionIDs: []string{"w", "x", "y"}, created: at(0), started: at(1), ended: at(6)},
			{id: "2", teller: "b", options: []string{"Heat", "Up", "Speed"}, optionIDs: []string{"x", "y", "z"}, created: at(10), ended: at(40)},
		},
		messages: []message{{id: "m", turn: "1", player: "b", text: "matrix", created: at(6)}},
		scores: []score{
			{message: "m", turn: "1", player: "b", points: 13, created: at(6)}, // half the time left, and the first
			{message: "m", turn: "1", player: "a", points: 5, created: at(6)},
		},
	}
}

func TestCheckRules(t *testing.T) {
	const turnTime = 10 * time.Second
	if err := checkRules(goodGame(), turnTime); err != nil {
		t.Fatalf("a good game: %v", err)
	}
	if err := checkFullGame(goodGame()); err != nil {
		t.Fatalf("a good game: %v", err)
	}
	two := func(g *truth, points int) {
		g.players = append(g.players, player{id: "c", name: "Cy", active: true, missed: 1})
		g.messages = append(g.messages, message{id: "n", turn: "1", player: "c", text: "matrix", created: g.messages[0].created})
		g.scores = append(g.scores, score{message: "n", turn: "1", player: "c", points: points, created: g.scores[0].created},
			score{message: "n", turn: "1", player: "a", points: 5, created: g.scores[0].created})
	}
	g := goodGame()
	two(g, 10)
	if err := checkRules(g, turnTime); err != nil {
		t.Fatalf("two guessers: %v", err)
	}
	for name, spoil := range map[string]func(*truth){
		"both were first":        func(g *truth) { two(g, 13) },
		"nothing for the first":  func(g *truth) { g.scores[0].points = 10 },
		"teller loves own story": func(g *truth) { g.reactions = []reaction{{"1", "a"}} },
		"too many points":        func(g *truth) { g.scores[0].points++ },
		"too few points":         func(g *truth) { g.scores[0].points-- },
		"teller got nothing":     func(g *truth) { g.scores = g.scores[:1] },
		"teller got twice":       func(g *truth) { g.scores = append(g.scores, g.scores[1]) },
		"guesser got twice":      func(g *truth) { g.scores = append(g.scores, g.scores[0]) },
		"points for a wrong one": func(g *truth) { g.messages[0].text = "heat" },
		"teller guessed":         func(g *truth) { g.turns[0].teller = "b" },
		"word not on offer":      func(g *truth) { g.turns[0].options[0] = "Speed" },
		"word offered again":     func(g *truth) { g.turns[1].optionIDs[0] = "w" },
		"word of the last game":  func(g *truth) { g.played = map[string]bool{"y": true} },
		"skipped after an emoji": func(g *truth) { g.scores, g.turns[0].endReason, g.turns[0].hints = nil, "skipped", []string{"🎄"} },
		"skipped after a guess":  func(g *truth) { g.turns[0].endReason = "skipped" },
		"idle after an emoji": func(g *truth) {
			g.scores, g.turns[0].endReason, g.turns[0].hinted = nil, "idle", g.turns[0].started
		},
		"idle too early": func(g *truth) {
			g.scores = nil
			g.turns[0].endReason, g.turns[0].ended = "idle", g.turns[0].started.Add(3*time.Second)
		},
		"ended too early":       func(g *truth) { g.turns = g.turns[:1] },
		"one turn too many":     func(g *truth) { g.turns = append(g.turns, turn{id: "3", teller: "a"}) },
		"guessed after the end": func(g *truth) { g.turns[0].ended = g.messages[0].created.Add(-time.Second) },
		"guessed out of time": func(g *truth) {
			g.messages[0].created = g.turns[0].started.Add(turnTime + time.Second)
			g.turns[0].ended, g.scores[0].created, g.scores[0].points = time.Time{}, g.messages[0].created, 5
			g.turns[1].created = g.messages[0].created.Add(time.Second)
		},
		"turn cut short": func(g *truth) { g.turns[0].ended = time.Time{} },
	} {
		g := goodGame()
		spoil(g)
		if err := checkRules(g, turnTime); err == nil {
			t.Errorf("%s: not noticed", name)
		}
	}
}

// serveGame runs the real server behind a proxy that can tamper with answers.
func serveGame(t *testing.T, tamper func(*http.Response) error) config {
	t.Helper()
	file := filepath.Join(t.TempDir(), "game.db")
	plainDB, err := sql.Open("sqlite", file)
	if err != nil {
		t.Fatal(err)
	}
	m, err := repository.NewSQLiteMigrator(plainDB, emojix.DatabaseFS())
	if err == nil {
		err = m.UpCmd()
	}
	if err == nil {
		err = m.SeedCmd()
	}
	plainDB.Close()
	if err != nil {
		t.Fatal(err)
	}
	db, err := repository.InitSqliteDB(file)
	if err != nil {
		t.Fatal(err)
	}
	clock := service.NewRealClock()
	loop := service.NewGameLoop(clock)
	uc := usecase.NewEmojixUsecase(repository.NewUserRepository(db), repository.NewGameRepository(db), repository.NewWordRepository(db),
		repository.NewUnitOfWorkFactory(db), service.NewGameNotifier(), loop, clock,
		usecase.WithTimings(usecase.Timings{Turn: 2 * time.Second, Pick: time.Second, Gap: 200 * time.Millisecond}))
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	served := make(chan struct{})
	go func() {
		defer close(served)
		_ = emojix.NewWebServer(uc, emojix.NewHTMLView()).Serve(ctx, ln)
	}()
	proxy := httputil.NewSingleHostReverseProxy(&url.URL{Scheme: "http", Host: ln.Addr().String()})
	proxy.ModifyResponse = tamper
	proxy.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, _ error) { w.WriteHeader(http.StatusBadGateway) }
	front := httptest.NewServer(proxy)
	t.Cleanup(func() {
		stop()
		<-served
		front.Close()
		loop.Stop()
		db.Close()
	})
	return config{url: front.URL, db: file, players: 3, games: 1, rounds: 1, seed: 7, pace: "normal", maxLatency: 3 * time.Second, think: 100 * time.Millisecond}
}

// long is for tests that play for half a minute. Playing with the command finds
// the same and more.
func long(t *testing.T) {
	if os.Getenv("PLAYBOTS_LONG") == "" {
		t.Skip("set PLAYBOTS_LONG=1 to run it")
	}
}

func TestBotsPlayAGame(t *testing.T) {
	t.Parallel()
	cfg := serveGame(t, func(*http.Response) error { return nil })
	cfg.players, cfg.maxLatency, cfg.ownWords = 2, time.Second, true
	var out bytes.Buffer
	if err := play(t.Context(), cfg, &out); err != nil {
		t.Fatalf("%v\n%s", err, &out)
	}
	if !strings.Contains(out.String(), "1 of 1 games") || !strings.Contains(out.String(), "seed 7") {
		t.Errorf("summary:\n%s", &out)
	}
}

func TestBotsPlayWholeGames(t *testing.T) {
	long(t)
	t.Parallel()
	for name, chaos := range map[string]bool{"calm": false, "chaos": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cfg := serveGame(t, func(*http.Response) error { return nil })
			cfg.games, cfg.chaos = 2, chaos
			if !chaos {
				cfg.players = 2
			}
			var out bytes.Buffer
			if err := play(t.Context(), cfg, &out); err != nil {
				t.Fatalf("%v\n%s", err, &out)
			}
			if !strings.Contains(out.String(), "2 of 2 games") || !strings.Contains(out.String(), "seed 7") {
				t.Errorf("summary:\n%s", &out)
			}
		})
	}
}

// rewrite changes the HTML of answers to GET requests on paths that match.
func rewrite(path, old, with string) func(*http.Response) error {
	match, from := regexp.MustCompile(path), regexp.MustCompile(old)
	return func(resp *http.Response) error {
		if resp.Request.Method != http.MethodGet || !match.MatchString(resp.Request.URL.Path) {
			return nil
		}
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			return err
		}
		body = from.ReplaceAll(body, []byte(with))
		resp.Body = io.NopCloser(bytes.NewReader(body))
		resp.Header.Del("Content-Length")
		resp.ContentLength = -1
		return nil
	}
}

func TestBotsNoticeBrokenGames(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		tamper func(*http.Response) error
		want   string
		slow   bool
	}{
		"points on the page are wrong": {rewrite(`/leaderboard$`, `(</small> )?\d+</span>`, `99</span>`), "the page ranks", false},
		"letters are uncovered":        {rewrite(`^/game/\w+$`, `<span class="letter is-blank" aria-hidden="true"></span>`, `<span class="letter">x</span>`), "uncovers", true},
		"server error": {func(resp *http.Response) error {
			if strings.HasSuffix(resp.Request.URL.Path, "/hint") {
				resp.StatusCode = http.StatusInternalServerError
			}
			return nil
		}, "answered 500", true},
		"live chat lines get lost": {func(resp *http.Response) error {
			if strings.HasSuffix(resp.Request.URL.Path, "/sse") {
				resp.Body = &withoutChat{resp.Body}
			}
			return nil
		}, "is missing", true},
	} {
		t.Run(name, func(t *testing.T) {
			if tc.slow {
				long(t)
			}
			t.Parallel()
			cfg := serveGame(t, tc.tamper)
			cfg.maxLatency = 500 * time.Millisecond
			err := play(t.Context(), cfg, io.Discard)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("got %v, want it to say %q", err, tc.want)
			}
		})
	}
}

// withoutChat renames the chat events, so that no page listens to them.
type withoutChat struct{ io.ReadCloser }

func (w *withoutChat) Read(p []byte) (int, error) {
	n, err := w.ReadCloser.Read(p)
	copy(p, bytes.ReplaceAll(p[:n], []byte("event: msg"), []byte("event: xxx")))
	return n, err
}

// A bot that is still on its way has no page yet.
func TestBotsStopWhenARuleIsBrokenEarly(t *testing.T) {
	t.Parallel()
	cfg := serveGame(t, func(resp *http.Response) error {
		if strings.HasSuffix(resp.Request.URL.Path, "/start") {
			resp.StatusCode = http.StatusInternalServerError
		}
		return nil
	})
	cfg.games, cfg.players, cfg.chaos, cfg.maxLatency = 2, 10, true, 500*time.Millisecond
	if err := play(t.Context(), cfg, io.Discard); err == nil || !strings.Contains(err.Error(), "500") {
		t.Errorf("got %v", err)
	}
}

func count(t *testing.T, file, table string) (n int) {
	t.Helper()
	db, err := repository.OpenReadOnly(file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestBotsStopAtAnotherDatabase(t *testing.T) {
	t.Parallel()
	nothing := func(*http.Response) error { return nil }
	cfg, other := serveGame(t, nothing), serveGame(t, nothing)
	played := cfg.db
	cfg.db = other.db
	err := play(t.Context(), cfg, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "not the database") {
		t.Errorf("got %v", err)
	}
	if users, games := count(t, played, "users"), count(t, played, "games"); users > 1 || games > 0 {
		t.Errorf("left %d users and %d games behind", users, games)
	}
}

func TestBotsKeepOutOfRealGames(t *testing.T) {
	t.Parallel()
	cfg := serveGame(t, func(*http.Response) error { return nil })
	db, err := repository.InitSqliteDB(cfg.db)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	long, now := time.Now().Add(-time.Hour).UnixMicro(), time.Now().UnixMicro()
	exec(`INSERT INTO users (id, nickname, created_at, updated_at) VALUES ('u', 'Grandma', ?, ?)`, long, long)
	exec(`INSERT INTO games (id, list_id, rounds, created_at, updated_at) VALUES ('g', 'action', 1, ?, ?)`, long, long)
	exec(`INSERT INTO players (game_id, player_id, state, joined_at) VALUES ('g', 'u', 'active', ?)`, long)
	o, err := openOracle(cfg.db)
	if err != nil {
		t.Fatal(err)
	}
	defer o.db.Close()
	check := func(when string, want bool) {
		t.Helper()
		if busy, err := o.othersPlay(); err != nil || busy != want {
			t.Errorf("%s: others play %v, want %v (%v)", when, busy, want, err)
		}
	}
	check("left an hour ago", false)
	exec(`INSERT INTO messages (id, game_id, player_id, content, created_at) VALUES ('m', 'g', 'u', 'hi', ?)`, now)
	check("chatting", true)

	if err := play(t.Context(), cfg, io.Discard); err == nil || !strings.Contains(err.Error(), "-real-game") {
		t.Errorf("got %v", err)
	}
	if n := count(t, cfg.db, "users"); n != 1 {
		t.Errorf("the bots left %d users behind", n-1)
	}

	exec(`UPDATE users SET nickname = 'Botqwxzv'`)
	check("left over from bots", false)
	exec(`UPDATE users SET nickname = 'Bottom'`)
	check("a name that starts like one of a bot", true)
	exec(`UPDATE games SET finished_at = ?`, now)
	check("finished", false)
}

func TestEveryoneGetsTheSameLetters(t *testing.T) {
	r := &run{}
	for _, tc := range []struct {
		turn, mask string
		fits       bool
	}{{"1", "****", true}, {"1", "*e**", true}, {"1", "*e*t", true}, {"1", "*e**", true}, {"1", "**a*", false}, {"2", "**a*", true}} {
		if other := r.otherLetters(tc.turn, tc.mask); (other == "") != tc.fits {
			t.Errorf("turn %s, %q: does not fit to %q", tc.turn, tc.mask, other)
		}
	}
}

func TestLettersAllowed(t *testing.T) {
	start := time.Now()
	for _, tc := range []struct {
		word string
		sec  int
		want int
	}{{"Skyfall", 3, 0}, {"Skyfall", 4, 1}, {"Skyfall", 7, 2}, {"Up!", 9, 0}, {"Heat", 5, 1}, {"The Dark Knight", 6, 2}, {"The Dark Knight", 8, 4}} {
		u := turn{word: tc.word, started: start}
		if got := u.lettersAllowed(10*time.Second, start.Add(time.Duration(tc.sec)*time.Second)); got != tc.want {
			t.Errorf("%q after %d of 10 s: %d letters, want %d", tc.word, tc.sec, got, tc.want)
		}
	}
	for mask, want := range map[string]bool{"*ea*": true, "****": true, "e***": false, "***": false} {
		if _, right := uncovered(mask, "Heat"); right != want {
			t.Errorf("mask %q of Heat: right %v", mask, right)
		}
	}
}

func TestLeaksAreFound(t *testing.T) {
	fixed, err := fixedText()
	if err != nil {
		t.Fatal(err)
	}
	game := func(word string) *truth {
		return &truth{turns: []turn{{id: "1", teller: "t", wordID: "w", word: word, names: []string{word}, started: time.Now()}}}
	}
	for _, tc := range []struct {
		word, body string
		s          screen
		leak       bool
	}{
		{"Philosopher's Stone", `<p data-x="philosopher&#39;s  stone">`, screen{}, true},
		{"Philosopher's Stone", `<p>the stone of a philosopher</p>`, screen{}, false},
		{"Taken", `<p>mistaken</p>`, screen{}, false},
		{"Home", `<a>Home</a>`, screen{}, false}, // a button on every page
		{"Home", `<a>Home</a><p>home</p>`, screen{lines: []chatLine{{text: "is it home?"}}}, true},
		{"Zorro", `<p>***</p>`, screen{phase: phasePlaying, mask: "Z****"}, true},
		{"Terminator 2", `<p>** 2</p>`, screen{phase: phasePlaying, mask: "********** *"}, false},
	} {
		r := &run{ctx: t.Context(), cancel: func() {}, fixedText: fixed, turnTime: time.Minute, counts: map[string]int{}}
		b := &bot{r: r, userID: "guesser"}
		b.checkLeak("the page", tc.body, tc.s, game(tc.word))
		if leak := len(r.broken) > 0; leak != tc.leak {
			t.Errorf("%q in %q: leak %v, want %v", tc.word, tc.body, leak, tc.leak)
		}
		teller := &bot{r: &run{ctx: t.Context(), cancel: func() {}, fixedText: fixed, turnTime: time.Minute, counts: map[string]int{}}, userID: "t"}
		teller.checkLeak("the page", tc.body, tc.s, game(tc.word))
		if len(teller.r.broken) > 0 {
			t.Errorf("%q: the teller may see it", tc.word)
		}
	}
}
