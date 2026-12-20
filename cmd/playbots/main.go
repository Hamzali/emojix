// Command playbots plays whole games against a running server the way browsers
// do, and fails when the game breaks its rules. It needs the database file of
// that server, to know the answers and what really happened.
package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"net/url"
	"os"
	"os/signal"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"emojix"
	"emojix/usecase"
)

const (
	auditEvery = 100 * time.Millisecond
	stuckAfter = 20 * time.Second
)

type config struct {
	url, db                string
	players, games, rounds int
	seed                   uint64
	chaos, keepGoing       bool
	ownWords, realGame     bool
	pace                   string // empty: any
	maxLatency, think      time.Duration
	ignore                 *regexp.Regexp // nil: nothing
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := mainWith(ctx, os.Args[1:], os.Stdout); err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(os.Stderr, "playbots:", err)
		}
		os.Exit(1)
	}
}

func mainWith(ctx context.Context, args []string, out io.Writer) error {
	var cfg config
	fs := flag.NewFlagSet("playbots", flag.ContinueOnError)
	fs.StringVar(&cfg.url, "url", "", "your own server, like http://127.0.0.1:9203 (loopback only)")
	fs.StringVar(&cfg.db, "db", "", "the database file of that server; it is only read")
	fs.IntVar(&cfg.players, "players", 4, "number of bots, 2 to 10")
	fs.IntVar(&cfg.games, "games", 1, "games to play, each the rematch of the one before")
	fs.IntVar(&cfg.rounds, "rounds", 0, "rounds per game (default: what the lobby suggests)")
	fs.Uint64Var(&cfg.seed, "seed", 0, "repeat the choices of an earlier run (default: random)")
	fs.BoolVar(&cfg.chaos, "chaos", false, "also lose connections, reload, tap twice and join late")
	fs.BoolVar(&cfg.ownWords, "own-words", false, "play with words the host types, instead of a random list")
	fs.StringVar(&cfg.pace, "pace", "", "relaxed, normal or fast (default: random)")
	fs.BoolVar(&cfg.realGame, "real-game", false, "play although people are in a game on this server")
	fs.BoolVar(&cfg.keepGoing, "keep-going", false, "play on after a broken rule and list them all at the end")
	fs.Func("ignore", "only count problems that match this `regexp`, for a bug that is known already", func(s string) (err error) {
		cfg.ignore, err = regexp.Compile(s)
		return err
	})
	fs.DurationVar(&cfg.maxLatency, "max-latency", 2*time.Second, "how long a change may take to reach every screen")
	fs.DurationVar(&cfg.think, "think", 300*time.Millisecond, "about how long a bot takes for one step")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if cfg.players < 2 || cfg.players > 10 || cfg.games < 1 || cfg.db == "" {
		return errors.New("needs -url, -db, -players from 2 to 10 and -games from 1")
	}
	if cfg.seed == 0 {
		cfg.seed = rand.Uint64()
	}
	return play(ctx, cfg, out)
}

// run is one series of games.
type run struct {
	cfg       config
	out       io.Writer
	base      *url.URL
	oracle    *oracle
	bots      []*bot
	emojis    []string
	fixedText string // the words that are on our pages anyway

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	calm   atomic.Bool // no chaos for now

	mu                 sync.Mutex
	game               string
	in                 chan struct{} // closed once everyone who is on time sits in the game
	turnTime, pickTime time.Duration
	broken             []string
	masksOf            string   // the turn that masks belong to
	masks              []string // how players saw its word
	counts             map[string]int
	latencies          map[string][]time.Duration
}

// play returns an error if a rule was broken or the games could not be played.
func play(ctx context.Context, cfg config, out io.Writer) error {
	base, err := checkTarget(cfg.url)
	if err != nil {
		return err
	}
	db, err := openOracle(cfg.db)
	if err != nil {
		return err
	}
	defer db.db.Close()
	if busy, err := db.othersPlay(); err != nil {
		return err
	} else if busy && !cfg.realGame {
		return errors.New("people are in a game on this server; use one for the bots alone, or -real-game if you mean it")
	}
	r := &run{cfg: cfg, out: out, base: base, oracle: db, in: make(chan struct{}), counts: map[string]int{}, latencies: map[string][]time.Duration{}}
	if r.fixedText, err = fixedText(); err != nil {
		return err
	}
	r.ctx, r.cancel = context.WithCancel(ctx)
	fmt.Fprintf(out, "playing %d games with %d bots on %s, chaos %v, seed %d\n", cfg.games, cfg.players, base, cfg.chaos, cfg.seed)

	start := time.Now()
	err = r.games()
	r.cancel()
	r.wg.Wait()
	r.summary(time.Since(start))
	if len(r.broken) > 0 {
		return fmt.Errorf("%d broken rules (repeat the choices with -seed %d):\n  %s", len(r.broken), cfg.seed, strings.Join(r.broken, "\n  "))
	}
	if err == nil && ctx.Err() != nil {
		err = ctx.Err()
	}
	if err == nil && r.counts["turns"] >= 8 && (r.counts["right guesses"] == 0 || len(r.latencies["hint"]) == 0) {
		err = errors.New("nobody guessed a word or nobody sent an emoji: do the bots still know the page?")
	}
	if err == nil && (r.counts["leak checks"] == 0 || r.counts["ranking checks"] == 0 || r.counts["screens compared"] == 0) {
		err = errors.New("the games were too short to check anything, use longer turns")
	}
	return err
}

// fixedText is every word of the page templates and of the avatar names.
func fixedText() (string, error) {
	var text strings.Builder
	templates := emojix.TemplateFS()
	files, err := fs.Glob(templates, "template/*")
	if err != nil {
		return "", err
	}
	for _, file := range files {
		content, err := fs.ReadFile(templates, file)
		if err != nil {
			return "", err
		}
		text.Write(content)
	}
	for _, a := range usecase.Avatars {
		text.WriteString(" " + a.Label)
	}
	for _, re := range usecase.Reactions {
		text.WriteString(" " + re.Label)
	}
	return plain(text.String()), nil
}

func (r *run) games() error {
	if err := r.loadEmojis(); err != nil {
		return err
	}
	var lobby *node
	for i := range r.cfg.players {
		b := newBot(r, i)
		root, err := b.signUp()
		if err != nil {
			return err
		}
		lobby = root
		r.bots = append(r.bots, b)
	}

	// Nothing above was a game yet, and nothing below works with another database.
	p, err := r.createGame(lobby)
	if err != nil {
		return err
	}
	r.setGame(p.gameID)
	r.bots[0].show(p, nil)
	r.wg.Go(func() {
		a := auditor{r: r}
		for sleep(r.ctx, auditEvery) {
			a.tick()
		}
	})
	if r.cfg.chaos {
		for _, b := range r.bots {
			r.wg.Go(b.beUnlucky)
		}
	}
	if err := r.join(p.gameID); err != nil {
		return err
	}

	for n := 1; ; n++ {
		if err := r.finish(n); err != nil {
			return err
		}
		if n == r.cfg.games || r.ctx.Err() != nil { // or a rule was broken
			return nil
		}
		if err := r.rematch(); err != nil {
			return err
		}
	}
}

func (r *run) loadEmojis() error {
	got, err := newBot(r, -1).request("page", "/emoji.json", nil, false)
	if err != nil {
		return err
	}
	var data struct {
		Groups []struct {
			Name  string
			Emoji [][]any
		}
	}
	if err := json.Unmarshal([]byte(got.body), &data); err != nil {
		return fmt.Errorf("read /emoji.json: %w", err)
	}
	for _, g := range data.Groups {
		if g.Name == "Flags" {
			continue // only one at a time is allowed
		}
		for _, e := range g.Emoji {
			if text, ok := e[0].(string); ok {
				r.emojis = append(r.emojis, text)
			}
		}
	}
	if len(r.emojis) == 0 {
		return errors.New("there are no emojis in /emoji.json")
	}
	return nil
}

// ownWords is what the host types as their own list. It is as short as allowed,
// so that the words come around again.
var ownWords = []string{
	"Grandma's soup", "Our cat", "Beach holiday", "Şemsiye", "Çay bahçesi",
	"Uncle Bob's old car", "Pizza", "The big storm", "Çocuk parkı", "Football match",
}

func (r *run) createGame(lobby *node) (*page, error) {
	host := r.bots[0]
	for _, n := range lobby.all(func(n *node) bool { return n.tag == "form" && n.attr["action"] == "/game/new" }) {
		f := readForm(n)
		for _, sel := range n.all(func(n *node) bool { return n.tag == "select" && n.attr["name"] == "list-id" }) {
			options := sel.all(func(n *node) bool { return n.tag == "option" })
			list := options[host.upTo(len(options)-1)].attr["value"]
			f.values.Del("own-words") // the page turns the field off
			if r.cfg.ownWords || list == "own" {
				list = "own"
				f.values.Set("own-words", strings.Join(ownWords, "\n"))
			}
			f.values.Set("list-id", list)
			fmt.Fprintf(r.out, "words: %s\n", list)
		}
		for _, sel := range n.all(func(n *node) bool { return n.tag == "select" && n.attr["name"] == "pace" }) {
			options := sel.all(func(n *node) bool { return n.tag == "option" })
			pace := cmp.Or(r.cfg.pace, options[host.upTo(len(options)-1)].attr["value"])
			f.values.Set("pace", pace)
			fmt.Fprintf(r.out, "pace: %s\n", pace)
		}
		if r.cfg.rounds > 0 {
			f.values.Set("rounds", strconv.Itoa(r.cfg.rounds))
		}
		p, _, err := host.load(f.action, f.values, false)
		if err == nil && p == nil {
			err = errors.New("could not create a game")
		}
		return p, err
	}
	return nil, errors.New("there is no form for a new game in the lobby")
}

// join lets everybody but the host follow the link, some of them late.
func (r *run) join(gameID string) error {
	var onTime sync.WaitGroup
	errs := make([]error, len(r.bots))
	for i, b := range r.bots[1:] {
		paths := []string{
			"/game/" + gameID,
			"/game/" + gameID + "/join",
			"/game/join?game-id=" + url.QueryEscape(r.base.String()+"/game/"+gameID),
		}
		path := paths[b.upTo(2)]
		if r.cfg.chaos && i > 0 && b.chance(0.4) {
			r.count("late joins")
			r.wg.Go(func() {
				if b.wait(time.Duration(b.upTo(6000)) * time.Millisecond) {
					_ = b.open(path)
				}
			})
			continue
		}
		onTime.Go(func() {
			for range b.taps() - 1 { // a second tap on the link
				onTime.Go(func() { _ = b.open(path) })
			}
			errs[i] = b.open(path)
		})
	}
	onTime.Wait()
	close(r.in)
	return errors.Join(errs...)
}

// finish waits for the end of the game and checks the final screens.
func (r *run) finish(n int) error {
	id := r.gameID()
	for {
		if !sleep(r.ctx, 50*time.Millisecond) {
			return nil
		}
		t, err := r.truth(id)
		if err != nil {
			return err
		}
		if !t.finished.IsZero() {
			break
		}
	}
	r.calm.Store(true)
	// People talk about it on the final screen; everyone has to get there first.
	settled := time.Now().Add(r.cfg.maxLatency + 5*time.Second)
	for _, b := range r.bots {
		for {
			if p := b.current(); p != nil && p.phase == phaseFinished && p.gameID == id {
				if p.say != "" && p.sse != "" {
					b.say(p, "gg "+b.letters(8))
				}
				break
			}
			if time.Now().After(settled) {
				return r.fail(b, "does not get to see the final screen")
			}
			if !sleep(r.ctx, 50*time.Millisecond) {
				return nil
			}
		}
	}
	// The auditor looks at the last lines on the screens meanwhile.
	if !sleep(r.ctx, r.cfg.maxLatency+3*auditEvery) {
		return nil
	}

	t, err := r.truth(id)
	if err != nil {
		return err
	}
	turnTime, _ := r.times()
	if err := checkRules(t, turnTime); err != nil {
		r.fail(nil, "%v", err)
	}
	if !r.cfg.chaos {
		if err := checkFullGame(t); err != nil {
			r.fail(nil, "%v", err)
		}
	}
	for _, b := range r.bots {
		p, _, err := b.load("/game/"+id, nil, false) // compares the ranking too
		if err != nil || p == nil {
			return err
		}
		if len(p.lines) != len(t.messages) {
			r.fail(b, "the final page has %d chat lines, %d were sent", len(p.lines), len(t.messages))
		}
		if problem := b.checkLines(p.lines, t, time.Now()); problem != "" {
			r.fail(b, "on the final page %s", problem)
		}
	}
	places := t.ranking(true)
	fmt.Fprintf(r.out, "game %d: %d turns, %d right guesses, %d chat lines and wrong guesses, won by %s with %d points\n",
		n, len(t.turns), t.rightGuesses(), len(t.messages)-t.rightGuesses(), places[0].name, places[0].score)
	r.countN("games", 1)
	r.countN("turns", len(t.turns))
	r.countN("chat lines and guesses", len(t.messages))
	return nil
}

func (t *truth) rightGuesses() int {
	n := 0
	for _, m := range t.messages {
		if t.solvedWith(m.id, m.player) {
			n++
		}
	}
	return n
}

// rematch presses "Play again" and waits until everyone is in the next game.
func (r *run) rematch() error {
	old := r.gameID()
	seated := slices.DeleteFunc(slices.Clone(r.bots), func(b *bot) bool { return b.current().again == nil })
	if len(seated) == 0 {
		return r.fail(nil, "nobody can press \"Play again\"")
	}
	first := r.bots[0].upTo(len(seated) - 1)
	var presses sync.WaitGroup
	for i, b := range seated {
		// With chaos, two players at the same moment.
		if i == first || (r.cfg.chaos && i == (first+1)%len(seated)) {
			presses.Go(func() { b.press(b.current(), b.current().again, false) })
		}
	}
	presses.Wait()
	t, err := r.truth(old)
	if err != nil {
		return err
	}
	if t.next == "" {
		return r.fail(seated[first], "pressed \"Play again\", but there is no new game")
	}
	r.mu.Lock()
	r.game, r.in = t.next, make(chan struct{})
	r.mu.Unlock()

	deadline := time.Now().Add(r.cfg.maxLatency)
	for _, b := range r.bots {
		for b.current().gameID != t.next {
			if b.current().sse == "" { // an onlooker has to load the page and follow the link
				p, _, err := b.load("/game/"+old, nil, false)
				if err != nil {
					return err
				}
				if p == nil || p.next != "/game/"+t.next {
					return r.fail(b, "sees no link to the new game")
				}
				if err := b.open(p.next); err != nil {
					return err
				}
				continue
			}
			if time.Now().After(deadline) {
				return r.fail(b, "was not taken to the new game")
			}
			if !sleep(r.ctx, 20*time.Millisecond) {
				return nil
			}
		}
	}
	close(r.in)
	r.calm.Store(false)
	return nil
}

// beUnlucky loses connections and reloads pages, until the run is over.
func (b *bot) beUnlucky() {
	for b.wait(time.Duration(200+b.upTo(3000)) * time.Millisecond) {
		if b.r.calm.Load() || b.current() == nil {
			continue
		}
		switch n := b.upTo(9); {
		case n < 3:
			b.r.count("reloads")
			_ = b.open("/game/" + b.current().gameID)
		case n < 8:
			b.r.count("short disconnects")
			b.sleepFor(time.Duration(b.upTo(500))*time.Millisecond, b.chance(0.3))
		default:
			b.r.count("long disconnects")
			b.sleepFor(time.Duration(1000+b.upTo(3000))*time.Millisecond, b.chance(0.5))
		}
	}
}

func (b *bot) current() *page {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.page
}

func (r *run) gameID() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.game
}

func (r *run) setGame(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.game = id
}

func (r *run) allIn() bool {
	r.mu.Lock()
	in := r.in
	r.mu.Unlock()
	select {
	case <-in:
		return true
	default:
		return false
	}
}

func (r *run) waitAllIn() bool {
	r.mu.Lock()
	in := r.in
	r.mu.Unlock()
	select {
	case <-in:
		return true
	case <-r.ctx.Done():
		return false
	}
}

// truth is oracle.game, ending the run if the database can't be read.
func (r *run) truth(gameID string) (*truth, error) {
	t, err := r.oracle.game(gameID)
	if err != nil {
		return nil, r.fail(nil, "%v", err)
	}
	return t, nil
}

// learn keeps how long the server lets turns and picks last.
func (r *run) learn(s screen) {
	known := &r.turnTime
	switch {
	case s.duration == 0:
		return
	case s.phase == phasePicking:
		known = &r.pickTime
	case s.phase != phasePlaying:
		return
	}
	r.mu.Lock()
	before := *known
	*known = s.duration
	r.mu.Unlock()
	if before != 0 && before != s.duration { // a rematch keeps the pace
		r.fail(nil, "the time for %s changed from %v to %v", s.phase, before, s.duration)
	}
}

func (r *run) times() (turnTime, pickTime time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.turnTime, r.pickTime
}

// fail records a broken rule and, unless told to keep going, ends the run.
func (r *run) fail(b *bot, format string, args ...any) error {
	if r.ctx.Err() != nil {
		return errStopped
	}
	problem := fmt.Sprintf(format, args...)
	if r.cfg.ignore != nil && r.cfg.ignore.MatchString(problem) {
		r.count("ignored problems")
		return errors.New(problem)
	}
	who := ""
	if b != nil {
		who = b.name + ": "
	}
	r.mu.Lock()
	text := fmt.Sprintf("%s [%sgame %s] %s", time.Now().Format("15:04:05.000"), who, r.game, problem)
	if len(r.broken) < 50 {
		r.broken = append(r.broken, text)
	}
	r.mu.Unlock()
	if !r.cfg.keepGoing {
		r.cancel()
	}
	return errors.New(text)
}

func (r *run) count(what string) { r.countN(what, 1) }

func (r *run) countN(what string, n int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.counts[what] += n
}

func (r *run) measure(what string, d time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.latencies[what] = append(r.latencies[what], d)
}

func (r *run) summary(took time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	fmt.Fprintf(r.out, "\n%d of %d games in %v\n", r.counts["games"], r.cfg.games, took.Round(time.Second))
	for _, what := range sortedKeys(r.counts) {
		if what != "games" {
			fmt.Fprintf(r.out, "  %-34s %d\n", what, r.counts[what])
		}
	}
	fmt.Fprintf(r.out, "  %-24s %7s %7s %7s %7s %7s\n", "latency in ms", "count", "p50", "p95", "p99", "max")
	for _, what := range sortedKeys(r.latencies) {
		ds := r.latencies[what]
		slices.Sort(ds)
		at := func(p float64) float64 { return float64(ds[int(p*float64(len(ds)-1))].Microseconds()) / 1000 }
		fmt.Fprintf(r.out, "  %-24s %7d %7.1f %7.1f %7.1f %7.1f\n", what, len(ds), at(0.5), at(0.95), at(0.99), at(1))
	}
}

func sortedKeys[V any](m map[string]V) []string {
	keys := []string{}
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
