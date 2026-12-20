package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

type bot struct {
	r      *run
	name   string
	userID string
	client *http.Client

	mu          sync.Mutex
	rng         *rand.Rand
	page        *page
	asleep      bool
	onlineSince time.Time
	done        map[string]bool
	redraws     []time.Time
	problem     string
	reported    bool
}

type page struct {
	screen
	gameID      string
	stop        context.CancelFunc
	redrawing   bool
	starting    bool
	loading     map[string]bool
	lastEventID string
	reload      map[string]bool
}

func newBot(r *run, n int) *bot {
	b := &bot{r: r, rng: rand.New(rand.NewPCG(r.cfg.seed, uint64(n))), done: map[string]bool{}}
	b.name = "Bot" + b.letters(botNameLetters)
	jar, _ := cookiejar.New(nil)
	b.client = &http.Client{
		Jar:       jar,
		Transport: &http.Transport{MaxIdleConnsPerHost: 8},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if req.URL.Host != r.base.Host || req.URL.Scheme != r.base.Scheme || len(via) > 10 {
				return fmt.Errorf("refusing the redirect to %s", req.URL)
			}
			return nil
		},
	}
	return b
}

func (b *bot) chance(p float64) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.rng.Float64() < p
}

func (b *bot) upTo(n int) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.rng.IntN(n + 1)
}

const (
	botLettersThatFormNoWord = "bcdfghjkmpqvwxz"
	botNameLetters           = 5
)

var botNames = "Bot" + strings.Repeat("["+botLettersThatFormNoWord+"]", botNameLetters)

func (b *bot) letters(n int) string {
	var s strings.Builder
	for range n {
		s.WriteByte(botLettersThatFormNoWord[b.upTo(len(botLettersThatFormNoWord)-1)])
	}
	return s.String()
}

func (b *bot) lineID() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return fmt.Sprintf("%016x%016x", b.rng.Uint64(), b.rng.Uint64())
}

func (b *bot) wait(d time.Duration) bool { return sleep(b.r.ctx, d) }

func (b *bot) think() bool {
	return b.wait(b.r.cfg.think/4 + b.r.cfg.think*time.Duration(b.upTo(100))/100)
}

func sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

type reply struct {
	status int
	header http.Header
	path   string
	body   string
}

var errStopped = errors.New("the run is over")

func (b *bot) request(kind, path string, form url.Values, htmx bool) (reply, error) {
	ctx, cancel := context.WithTimeout(b.r.ctx, 10*time.Second)
	defer cancel()
	method, body := http.MethodGet, io.Reader(nil)
	if form != nil {
		method, body = http.MethodPost, strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, b.r.base.String()+path, body)
	if err != nil {
		return reply{}, err
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if htmx {
		req.Header.Set("HX-Request", "true")
	}
	start := time.Now()
	resp, err := b.client.Do(req)
	if err == nil {
		defer resp.Body.Close()
		var content []byte
		if content, err = io.ReadAll(resp.Body); err == nil {
			b.r.measure(kind, time.Since(start))
			r := reply{resp.StatusCode, resp.Header, resp.Request.URL.Path, string(content)}
			if r.status >= 500 {
				b.r.fail(b, "%s %s answered %d", method, path, r.status)
			} else if r.status >= 400 {
				b.r.count("refused " + kind)
			}
			b.checkLogins(method+" "+path, r.body)
			return r, nil
		}
	}
	if b.r.ctx.Err() != nil {
		return reply{}, errStopped
	}
	b.r.fail(b, "%s %s failed: %v", method, path, err)
	return reply{}, err
}

func (b *bot) checkLogins(where, body string) {
	for _, other := range b.r.bots {
		if other.userID != "" && strings.Contains(body, other.userID) {
			b.r.fail(b, "%s gives away the login of %s", where, other.name)
		}
	}
}

func (b *bot) signUp() (*node, error) {
	lobby, err := b.request("page", "/", nil, false)
	if err != nil {
		return nil, err
	}
	for _, c := range b.client.Jar.Cookies(b.r.base) {
		if c.Name == "userid" {
			b.userID = c.Value
		}
	}
	if b.userID == "" {
		return nil, errors.New("got no userid cookie")
	}
	if known, err := b.r.oracle.hasUser(b.userID); err != nil {
		return nil, err
	} else if !known {
		return nil, fmt.Errorf("%s is not the database of %s", b.r.cfg.db, b.r.base)
	}
	root, err := parseHTML(lobby.body)
	if err != nil {
		return nil, fmt.Errorf("read the lobby: %w", err)
	}
	profile := readForm(first(root.class("profile-form")))
	if profile.action == "" {
		return nil, fmt.Errorf("no profile form in the lobby (status %d)", lobby.status)
	}
	profile.values.Set("nickname", b.name)
	saved, err := b.request("profile", profile.action, profile.values, true)
	if err != nil {
		return nil, err
	}
	if saved.status != http.StatusOK {
		return nil, fmt.Errorf("could not save the name %q: status %d", b.name, saved.status)
	}
	return root, nil
}

func (b *bot) open(path string) error {
	p, _, err := b.load(path, nil, false)
	if err == nil && p != nil {
		b.show(p, nil)
	}
	return err
}

func (b *bot) load(path string, form url.Values, htmx bool) (p *page, elsewhere string, err error) {
	gameID := b.r.gameID()
	if id, ok := strings.CutPrefix(path, "/game/"); ok {
		id, _, _ = strings.Cut(id, "/")
		if id != "new" && !strings.HasPrefix(id, "join?") {
			gameID = id
		}
	}
	var before *truth
	if gameID != "" {
		if before, err = b.r.truth(gameID); err != nil {
			return nil, "", err
		}
	}
	kind := "page"
	if form != nil {
		kind = "page after a post"
	}
	got, err := b.request(kind, path, form, htmx)
	if err != nil {
		return nil, "", err
	}
	if to := got.header.Get("HX-Redirect"); to != "" {
		return nil, to, nil
	}
	if got.status != http.StatusOK {
		if got.status == http.StatusConflict && strings.HasSuffix(path, "/skip") {
			return nil, "", nil
		}
		if b.r.cfg.chaos && got.status < 500 {
			return nil, "", nil
		}
		return nil, "", b.r.fail(b, "%s answered %d: %s", path, got.status, strings.TrimSpace(got.body[:min(200, len(got.body))]))
	}
	landed, ok := strings.CutPrefix(got.path, "/game/")
	if !ok {
		return nil, "", b.r.fail(b, "%s led to %s, not to a game", path, got.path)
	}
	root, err := parseHTML(got.body)
	if err != nil {
		return nil, "", b.r.fail(b, "%s is broken HTML: %v", path, err)
	}
	s, err := readScreen(root, landed)
	if err != nil {
		return nil, "", b.r.fail(b, "%s: %v", path, err)
	}
	b.r.learn(s)
	p = &page{screen: s, gameID: landed, loading: map[string]bool{}, reload: map[string]bool{}}
	after, err := b.r.truth(landed)
	if err != nil {
		return nil, "", err
	}
	b.checkLeak("the page", got.body, s, after)
	if landed == gameID {
		b.checkPlaces(s.phase == phaseFinished, s.places, before, after)
		if len(s.recap) > 0 {
			b.r.count("recaps checked")
			b.checkPlaces(false, s.recap, before, after)
		}
	}
	return p, "", nil
}

func (b *bot) show(p, old *page) {
	b.mu.Lock()
	if b.asleep || (old != nil && b.page != old) {
		b.mu.Unlock()
		return
	}
	if b.page != nil && b.page.stop != nil {
		b.page.stop()
	}
	if b.page != nil && b.page.gameID != p.gameID {
		b.onlineSince = time.Time{}
	}
	b.page = p
	b.connect(p)
	b.mu.Unlock()
	b.act(p)
}

func (b *bot) connect(p *page) {
	if p.sse == "" {
		b.onlineSince = time.Time{}
		return
	}
	ctx, stop := context.WithCancel(b.r.ctx)
	p.stop = stop
	b.r.wg.Go(func() {
		for ctx.Err() == nil {
			status, err := b.listen(ctx, p)
			if ctx.Err() != nil {
				return
			}
			b.mu.Lock()
			b.onlineSince = time.Time{}
			b.mu.Unlock()
			if status != http.StatusOK && status != 0 {
				if !b.r.cfg.chaos || status >= 500 {
					b.r.fail(b, "live updates were refused with %d", status)
				}
				_ = b.open("/game/" + p.gameID)
				return
			}
			b.r.count("streams lost")
			if !b.r.cfg.chaos {
				b.r.fail(b, "lost the live updates: %v", err)
			}
			sleep(ctx, 200*time.Millisecond)
		}
	})
}

func (b *bot) listen(ctx context.Context, p *page) (status int, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.r.base.String()+p.sse, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept", "text/event-stream")
	b.mu.Lock()
	if p.lastEventID != "" {
		req.Header.Set("Last-Event-ID", p.lastEventID)
	}
	b.mu.Unlock()
	started := time.Now()
	resp, err := b.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, nil
	}
	in := bufio.NewReader(resp.Body)
	event, data := "", []string{}
	for {
		line, err := in.ReadString('\n')
		if err != nil {
			return resp.StatusCode, err
		}
		line = strings.TrimSuffix(line, "\n")
		switch {
		case line == "":
			if event != "" {
				b.onEvent(p, event, strings.Join(data, "\n"), started)
			}
			event, data = "", nil
		case strings.HasPrefix(line, "id: "):
			b.mu.Lock()
			p.lastEventID = line[len("id: "):]
			b.mu.Unlock()
		case strings.HasPrefix(line, "event: "):
			event = line[len("event: "):]
		case strings.HasPrefix(line, "data: "):
			data = append(data, line[len("data: "):])
		}
	}
}

func (b *bot) onEvent(p *page, event, data string, listeningSince time.Time) {
	arrived := time.Now()
	b.r.count("events")
	if event == "init" {
		b.mu.Lock()
		if b.page == p && !b.asleep && b.onlineSince.IsZero() {
			b.onlineSince = arrived
		}
		b.mu.Unlock()
		return
	}
	t, err := b.r.truth(p.gameID)
	if err != nil {
		return
	}
	b.checkLogins("the event "+event, data)
	happened := time.Time{}
	switch event {
	case "msg":
		root, err := parseHTML(data)
		if err != nil {
			b.r.fail(b, "broken HTML in an event: %v", err)
			return
		}
		lines := readLines(root)
		b.checkLeak("a live chat line", data, screen{lines: lines}, t)
		for _, l := range lines {
			b.addLine(p, l)
			if i := slices.IndexFunc(t.messages, func(m message) bool { return m.id == l.id }); i >= 0 {
				happened = t.messages[i].created
			} else {
				b.r.count("near misses shown to the teller")
				if p.hintURL == "" && t.latest().teller != b.userID {
					b.r.fail(b, "got the line %q, which is only for the teller", l.text)
				}
			}
		}
	case "reaction":
		b.r.count("reactions shown")
		if turnTime, _ := b.r.times(); t.canGuess(t.latest().id, b.userID, turnTime) {
			b.r.fail(b, "got a reaction while still guessing")
		}
		b.checkLeak("a reaction", data, screen{}, t)
	case "wordpicked":
		happened = t.latest().started
	case "newturn":
		happened = t.latest().created
	default:
		b.checkLeak("the event "+event, data, screen{}, t)
	}
	if happened.After(listeningSince) {
		late := arrived.Sub(happened)
		b.r.measure("live "+event, late)
		if late > b.r.cfg.maxLatency {
			b.r.fail(b, "the event %s came %v late", event, late)
		}
	}

	for _, region := range p.regions {
		if !slices.Contains(region.events, event) {
			continue
		}
		if region.whole {
			b.redraw(p, region.url)
		} else {
			b.refresh(p, region)
		}
	}
}

func (b *bot) addLine(p *page, l chatLine) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if l.id != "" && slices.ContainsFunc(p.lines, func(o chatLine) bool { return o.id == l.id }) {
		return
	}
	p.lines = append(p.lines, l)
}

func (b *bot) redraw(p *page, path string) {
	b.mu.Lock()
	if b.page != p || p.redrawing {
		b.mu.Unlock()
		return
	}
	p.redrawing = true
	now := time.Now()
	b.redraws = append(slices.DeleteFunc(b.redraws, func(at time.Time) bool { return now.Sub(at) > 3*time.Second }), now)
	tooMany := len(b.redraws) > 60
	b.mu.Unlock()
	if tooMany {
		b.r.fail(b, "the page keeps loading itself: %d times in 3 seconds", 60)
	}
	b.r.wg.Go(func() {
		next, elsewhere, err := b.load(path, nil, true)
		switch {
		case err != nil:
		case elsewhere != "":
			b.mu.Lock()
			current := b.page == p && !b.asleep
			b.mu.Unlock()
			if current {
				_ = b.open(elsewhere)
			}
		case next != nil:
			b.show(next, p)
		}
	})
}

func (b *bot) refresh(p *page, part region) {
	path := part.url
	board, word := strings.HasSuffix(path, "/leaderboard"), strings.HasSuffix(path, "/word")
	if !board && !word && !part.gather && !strings.HasSuffix(path, "/hint") {
		return
	}
	b.mu.Lock()
	if p.loading[path] {
		p.reload[path] = true
		b.mu.Unlock()
		return
	}
	p.loading[path] = true
	b.mu.Unlock()
	b.r.wg.Go(func() {
		for again := true; again; {
			if part.gather {
				b.refreshGathered(p, path)
			} else {
				b.refreshOnce(p, path, board, word)
			}
			b.mu.Lock()
			again = p.reload[path] && b.page == p && b.r.ctx.Err() == nil
			p.reload[path] = false
			p.loading[path] = again
			b.mu.Unlock()
		}
	})
}

func (b *bot) refreshGathered(p *page, path string) {
	next, _, err := b.load(path, nil, true)
	if err != nil || next == nil || !slices.ContainsFunc(next.regions, func(r region) bool { return r.gather }) {
		return
	}
	b.mu.Lock()
	p.places, p.start = next.places, next.start
	current := b.page == p && !b.asleep
	b.mu.Unlock()
	if current {
		b.act(p)
	}
}

func (b *bot) refreshOnce(p *page, path string, board, word bool) {
	before, err := b.r.truth(p.gameID)
	if err != nil {
		return
	}
	got, err := b.request("part of a page", path, nil, true)
	if err != nil || got.status != http.StatusOK {
		if err == nil && !b.r.cfg.chaos {
			b.r.fail(b, "%s answered %d", path, got.status)
		}
		return
	}
	after, err := b.r.truth(p.gameID)
	if err != nil {
		return
	}
	root, err := parseHTML(got.body)
	if err != nil {
		b.r.fail(b, "%s is broken HTML: %v", path, err)
		return
	}
	s := screen{hints: readHints(root), places: readLeaderboard(root), mask: readMask(root)}
	b.checkLeak(path, got.body, s, after)
	if board {
		b.checkPlaces(false, s.places, before, after)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	switch {
	case board:
		p.places = s.places
	case word:
		p.mask = s.mask
	default:
		p.hints = s.hints
	}
}

func (b *bot) sleepFor(d time.Duration, reload bool) {
	b.mu.Lock()
	p := b.page
	if p == nil {
		b.mu.Unlock()
		return
	}
	b.asleep, b.onlineSince = true, time.Time{}
	if p.stop != nil {
		p.stop()
	}
	b.mu.Unlock()
	b.wait(d)
	b.mu.Lock()
	b.asleep = false
	p.redrawing = false
	if !reload && p.sse != "" {
		b.connect(p)
	}
	b.mu.Unlock()
	if reload || p.sse == "" {
		_ = b.open("/game/" + p.gameID)
	} else {
		b.act(p)
	}
}

func (b *bot) onScreen(turnID string) (p *page, gone bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.asleep {
		return nil, false
	}
	if b.page == nil || b.page.turnID != turnID || b.page.phase != phasePlaying {
		return nil, true
	}
	return b.page, false
}
