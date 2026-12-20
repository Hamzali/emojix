package main

import (
	"encoding/xml"
	"errors"
	"html"
	"io"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// node is an element of a page, or a piece of text if tag is empty.
type node struct {
	tag, text string
	attr      map[string]string
	kids      []*node
}

// notXML is what the XML parser would stumble over: scripts, and attributes like
// hx-on::load="…" with two colons in the name.
var notXML = regexp.MustCompile(`(?s)<script.*?</script>|hx-on::[\w-]+="[^"]*"`)

// parseHTML reads the HTML our templates make. The standard library has no HTML
// parser, but its XML one is lenient enough once the scripts are gone.
func parseHTML(s string) (*node, error) {
	dec := xml.NewDecoder(strings.NewReader(notXML.ReplaceAllString(s, "")))
	dec.Strict, dec.AutoClose, dec.Entity = false, xml.HTMLAutoClose, xml.HTMLEntity
	root := &node{}
	open := []*node{root}
	for {
		token, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return root, nil
		}
		if err != nil {
			return nil, err
		}
		top := open[len(open)-1]
		switch t := token.(type) {
		case xml.StartElement:
			n := &node{tag: t.Name.Local, attr: map[string]string{}}
			for _, a := range t.Attr {
				name := a.Name.Local
				if a.Name.Space != "" {
					name = a.Name.Space + ":" + name
				}
				n.attr[name] = a.Value
			}
			top.kids = append(top.kids, n)
			open = append(open, n)
		case xml.EndElement:
			open = open[:len(open)-1]
		case xml.CharData:
			top.kids = append(top.kids, &node{text: string(t)})
		}
	}
}

func (n *node) has(class string) bool {
	for _, c := range strings.Fields(n.attr["class"]) {
		if c == class {
			return true
		}
	}
	return false
}

func (n *node) all(match func(*node) bool) []*node {
	found := []*node{}
	for _, kid := range n.kids {
		if kid.tag != "" && match(kid) {
			found = append(found, kid)
		}
		found = append(found, kid.all(match)...)
	}
	return found
}

func (n *node) class(name string) []*node {
	return n.all(func(n *node) bool { return n.has(name) })
}

// content is the text in n with its whitespace collapsed.
func (n *node) content() string {
	var b strings.Builder
	var walk func(*node)
	walk = func(n *node) {
		b.WriteString(n.text)
		for _, kid := range n.kids {
			walk(kid)
		}
	}
	walk(n)
	return strings.Join(strings.Fields(b.String()), " ")
}

func first(nodes []*node) *node {
	if len(nodes) == 0 {
		return &node{}
	}
	return nodes[0]
}

// form is something the player can submit, with the values it has already.
type form struct {
	action string
	values url.Values
}

func readForm(n *node) *form {
	f := &form{action: n.attr["action"], values: url.Values{}}
	if post := n.attr["hx-post"]; post != "" {
		f.action = post
	}
	for _, in := range n.all(func(n *node) bool { return n.attr["name"] != "" }) {
		name := in.attr["name"]
		_, checked := in.attr["checked"]
		switch {
		case in.tag == "select":
			options := in.all(func(n *node) bool { return n.tag == "option" })
			value := first(options).attr["value"]
			for _, o := range options {
				if _, ok := o.attr["selected"]; ok {
					value = o.attr["value"]
				}
			}
			f.values.Set(name, value)
		case in.tag == "button", (in.attr["type"] == "radio" || in.attr["type"] == "checkbox") && !checked:
		default:
			f.values.Add(name, in.attr["value"])
		}
	}
	return f
}

// region is a part of the page that loads itself again on events.
type region struct {
	url    string
	events []string
	whole  bool // replaces the whole board of the game
	gather bool // only the players in the waiting room
}

type chatLine struct {
	id, text string
	system   bool
}

type place struct {
	name  string
	score int
	rank  string
	me    bool
}

const (
	phaseWaiting  = "waiting"
	phasePicking  = "picking"
	phasePlaying  = "playing"
	phaseEnded    = "ended"
	phaseFinished = "finished"
)

// screen is what a game page shows.
type screen struct {
	phase    string
	sse      string // empty for a spectator
	regions  []region
	turnID   string // only while the turn is played
	duration time.Duration
	places   []place // leaderboard, or the final standings
	lines    []chatLine
	hints    []string
	picks    []*form
	start    *form // waiting room
	skip     *form // gives up the turn, until the first emoji
	again    *form
	react    *form   // to the story of the turn, for who knows the word
	recap    []place // the totals after a turn
	next     string  // link to the rematch
	say      string  // where to post what is typed
	guessing bool    // and whether that is a guess
	hintURL  string  // where the teller posts emojis
	mask     string  // the word with "*" for hidden letters
}

func readScreen(root *node, gameID string) (screen, error) {
	var s screen
	board := first(root.class("root"))
	if board.tag == "" {
		return s, errors.New("there is no game on the page")
	}
	s.sse = board.attr["sse-connect"]
	for _, n := range board.all(func(n *node) bool { return n.attr["hx-get"] != "" }) {
		r := region{url: n.attr["hx-get"], whole: n.attr["hx-target"] == "closest .root", gather: n.attr["id"] == "gathered"}
		for _, trigger := range strings.Split(n.attr["hx-trigger"], ",") {
			if event, ok := strings.CutPrefix(strings.TrimSpace(trigger), "sse:"); ok {
				r.events = append(r.events, event)
			}
		}
		s.regions = append(s.regions, r)
	}
	for _, n := range board.all(func(n *node) bool { return n.tag == "form" }) {
		f := readForm(n)
		switch f.action {
		case "/game/" + gameID + "/start":
			if _, off := first(n.all(func(n *node) bool { return n.tag == "button" })).attr["disabled"]; !off {
				s.start = f
			}
		case "/game/" + gameID + "/pick":
			s.picks = append(s.picks, f)
		case "/game/" + gameID + "/skip":
			s.skip = f
		case "/game/" + gameID + "/react":
			s.react = f
		case "/game/" + gameID + "/again":
			s.again = f
		case "/game/" + gameID + "/guess", "/game/" + gameID + "/message":
			s.say, s.guessing = f.action, strings.HasSuffix(f.action, "/guess")
			s.turnID = n.attr["data-turn"]
		}
	}
	picker := first(board.class("picker"))
	if picker.tag != "" {
		s.hintURL, s.turnID = picker.attr["data-hint-url"], picker.attr["data-turn"]
	}
	if ms, err := strconv.Atoi(first(board.class("turn-timer-bar")).attr["data-duration"]); err == nil {
		s.duration = time.Duration(ms) * time.Millisecond
	}
	s.lines = readLines(board)
	s.hints = readHints(board)
	s.mask = readMask(board)
	s.places = readLeaderboard(board)
	for _, n := range board.class("recap-player") {
		score, _ := strconv.Atoi(first(n.class("recap-total")).content())
		s.recap = append(s.recap, place{name: first(n.all(func(n *node) bool { return n.tag == "bdi" })).content(), score: score})
	}

	switch {
	case board.has("is-over"):
		s.phase = phaseFinished
		s.places = nil
		for _, n := range board.class("standing") {
			score, _ := strconv.Atoi(first(n.class("score")).content())
			s.places = append(s.places, place{
				name:  first(n.all(func(n *node) bool { return n.tag == "bdi" })).content(),
				rank:  first(n.class("standing-rank")).content(),
				score: score,
				me:    n.has("is-me"),
			})
		}
		for _, a := range board.all(func(n *node) bool { return n.tag == "a" }) {
			if link := a.attr["href"]; strings.HasPrefix(link, "/game/") {
				s.next = link
			}
		}
	case len(board.class("hint-board")) > 0:
		s.phase = phasePlaying
	case len(board.class("turn-timer")) > 0: // perhaps with the recap of the turn before
		s.phase = phasePicking
	case board.has("is-between"):
		s.phase = phaseEnded
	default:
		s.phase = phaseWaiting
	}
	return s, nil
}

func readLines(root *node) []chatLine {
	lines := []chatLine{}
	for _, n := range root.class("msg") {
		l := chatLine{id: n.attr["data-id"], system: n.has("is-system")}
		if l.system {
			l.text = n.content()
		} else {
			// The name, then the text in an element of its own.
			l.text = first(n.all(func(k *node) bool { return k.tag == "strong" })).content()
			for _, kid := range n.kids {
				if kid.tag == "span" && !kid.has("msg-name") {
					l.text = kid.content()
				}
			}
		}
		lines = append(lines, l)
	}
	return lines
}

func readHints(root *node) []string {
	hints := []string{}
	for _, li := range first(root.class("hint-list")).all(func(n *node) bool { return n.tag == "li" }) {
		hints = append(hints, li.content())
	}
	return hints
}

// readMask is the word as shown, with "*" for hidden letters.
func readMask(root *node) string {
	var b strings.Builder
	for _, n := range root.class("letter") {
		switch {
		case n.has("is-blank"):
			b.WriteByte('*')
		case n.has("is-space"):
			b.WriteByte(' ')
		default:
			b.WriteString(n.content())
		}
	}
	return b.String()
}

func readLeaderboard(root *node) []place {
	places := []place{}
	for _, n := range root.class("player") {
		total := ""
		for _, kid := range first(n.class("score")).kids {
			total += kid.text // leaves out the points of this turn, an element of its own
		}
		score, _ := strconv.Atoi(strings.TrimSpace(total))
		places = append(places, place{name: first(n.class("player-nick")).content(), score: score, me: n.has("is-me")})
	}
	for _, n := range root.class("gather-player") { // nobody has points yet
		places = append(places, place{name: first(n.all(func(n *node) bool { return n.tag == "bdi" })).content(), me: n.has("is-me")})
	}
	return places
}

// plain is text as lower-case words between single spaces, for whole-word search.
func plain(text string) string {
	words := strings.FieldsFunc(strings.ToLower(html.UnescapeString(text)), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})
	return " " + strings.Join(words, " ") + " "
}
