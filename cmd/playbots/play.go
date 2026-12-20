package main

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"emojix/usecase"
)

// This file is what a person does with the page in front of them.

// act starts what the page on the screen asks for.
func (b *bot) act(p *page) {
	once := func(what string, do func()) {
		b.mu.Lock()
		first := !b.done[what]
		b.done[what] = true
		b.mu.Unlock()
		if first {
			b.r.wg.Go(do)
		}
	}
	switch {
	case p.phase == phaseWaiting:
		b.mu.Lock()
		start := p.start
		press := start != nil && !p.starting
		p.starting = p.starting || press
		b.mu.Unlock()
		if press {
			b.r.wg.Go(func() { b.startGame(p, start) })
		}
	case p.phase == phasePicking && len(p.picks) > 0:
		b.r.wg.Go(func() { b.pick(p) })
	case p.phase == phasePicking && p.say != "" && b.chance(0.2):
		b.r.wg.Go(func() {
			if b.think() {
				b.say(p, "zy "+b.letters(8))
			}
		})
	case p.phase == phaseEnded && p.react != nil:
		once("react after "+p.react.values.Get("turn-id"), func() { b.reactAlong(p) })
	case p.phase == phasePlaying && p.hintURL != "":
		once("tell "+p.turnID, func() { b.tell(p.turnID) })
	case p.phase == phasePlaying && p.say != "":
		if p.guessing {
			once("guess "+p.turnID, func() { b.guessAlong(p.turnID) })
		}
		once("chat "+p.turnID, func() { b.chatAlong(p.turnID) })
		if p.react != nil {
			once("react "+p.turnID, func() { b.reactAlong(p) })
		}
	}
}

// taps is how often an impatient player hits a button.
func (b *bot) taps() int {
	if b.r.cfg.chaos && b.chance(0.3) {
		return 2
	}
	return 1
}

// press submits a form that leads to a game page, perhaps twice at once.
func (b *bot) press(p *page, f *form, htmx bool) {
	var taps sync.WaitGroup
	for range b.taps() {
		taps.Go(func() {
			next, _, err := b.load(f.action, f.values, htmx)
			if err == nil && next != nil {
				b.show(next, p)
			}
		})
	}
	taps.Wait()
}

// startGame lets everyone reach for the button once all are there; the fastest
// wins. Not at once: the auditor has to see that everyone is on every screen.
func (b *bot) startGame(p *page, start *form) {
	if b.r.waitAllIn() && b.wait(b.r.cfg.maxLatency+3*auditEvery) && b.think() && b.isOn(p) {
		b.r.count("starts pressed")
		b.press(p, start, false)
	}
}

func (b *bot) isOn(p *page) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.page == p && !b.asleep
}

func (b *bot) pick(p *page) {
	if !b.r.waitAllIn() || !b.think() || !b.isOn(p) {
		return
	}
	if _, pickTime := b.r.times(); pickTime < 15*time.Second && b.chance(0.08) {
		b.r.count("picks left out")
		return // looks away: the time runs out
	}
	if p.skip != nil && b.chance(0.08) {
		b.skip(p)
		return
	}
	b.press(p, p.picks[b.upTo(len(p.picks)-1)], true)
}

// skip gives up the turn.
func (b *bot) skip(p *page) {
	b.r.count("turns skipped")
	turnID := p.skip.values.Get("turn-id")
	b.press(p, p.skip, true)
	t, err := b.r.truth(p.gameID)
	if err != nil {
		return
	}
	turnTime, pickTime := b.r.times()
	phase, _, known := t.phase(pickTime, turnTime, time.Now())
	if u := t.latest(); u.id == turnID && len(u.hints) == 0 && !t.solvedByAny(u.id) && known && (phase == phasePicking || phase == phasePlaying) {
		b.r.fail(b, "skipped the turn, but it goes on")
	}
}

func (b *bot) tell(turnID string) {
	if p, _ := b.onScreen(turnID); p != nil && p.skip != nil {
		switch {
		case b.chance(0.08):
			if b.think() {
				b.skip(p)
			}
			return
		case b.chance(0.08):
			b.r.count("idle tellers")
			return // the turn has to end by itself
		}
	}
	for range 1 + b.upTo(5) {
		if !b.think() {
			return
		}
		p, gone := b.onScreen(turnID)
		if gone {
			return
		}
		if p == nil {
			continue
		}
		if b.chance(0.1) {
			b.reactTooEarly(p.gameID, turnID, http.StatusForbidden, func(t *truth) bool {
				turnTime, _ := b.r.times()
				return t.latest().id == turnID && t.canTell(b.userID, turnTime)
			})
		}
		path, values := p.hintURL, url.Values{"emoji": {b.r.emojis[b.upTo(len(b.r.emojis)-1)]}}
		if b.chance(0.1) {
			path, values = path+"/undo", url.Values{}
		} else if b.chance(0.05) {
			path, values = path+"/clear", url.Values{}
		}
		var taps sync.WaitGroup
		for range b.taps() {
			taps.Go(func() { b.hint(p, path, values) })
		}
		taps.Wait()
	}
}

// reactAlong taps a reaction now and then, sometimes a few.
func (b *bot) reactAlong(p *page) {
	if !b.chance(0.5) {
		return
	}
	for range 1 + b.upTo(2) {
		if !b.think() || !b.isOn(p) {
			return
		}
		if got, err := b.react(p.gameID, p.react.values.Get("turn-id")); err != nil {
			return
		} else if t, err := b.r.truth(p.gameID); err != nil {
			return
		} else if me, _ := t.player(b.userID); me.active && got.status != http.StatusNoContent && got.status != http.StatusTooManyRequests {
			b.r.fail(b, "a reaction was refused with %d: %s", got.status, strings.TrimSpace(got.body))
		}
		b.r.count("reactions")
	}
}

func (b *bot) react(gameID, turnID string) (reply, error) {
	emoji := usecase.Reactions[b.upTo(len(usecase.Reactions)-1)].Emoji
	return b.request("reaction", "/game/"+gameID+"/react", url.Values{"turn-id": {turnID}, "emoji": {emoji}}, true)
}

// reactTooEarly tries to react without being allowed to, which the page does
// not offer: a guesser does not know the word yet, a teller has told it.
func (b *bot) reactTooEarly(gameID, turnID string, want int, may func(t *truth) bool) {
	before, err := b.r.truth(gameID)
	if err != nil {
		return
	}
	got, err := b.react(gameID, turnID)
	if err != nil {
		return
	}
	if after, err := b.r.truth(gameID); err == nil && may(before) && may(after) {
		b.r.count("reactions that are not allowed")
		if got.status != want {
			b.r.fail(b, "a reaction that is not allowed was answered with %d, expected %d", got.status, want)
		}
	}
}

func (b *bot) hint(p *page, path string, values url.Values) {
	before, err := b.r.truth(p.gameID)
	if err != nil {
		return
	}
	got, err := b.request("hint", path, values, true)
	if err != nil {
		return
	}
	after, err := b.r.truth(p.gameID)
	if err != nil {
		return
	}
	turnTime, _ := b.r.times()
	if got.status != http.StatusOK && before.canTell(b.userID, turnTime) && after.canTell(b.userID, turnTime) {
		b.r.fail(b, "the teller's emoji was refused with %d: %s", got.status, strings.TrimSpace(got.body))
	}
}

func (b *bot) chatAlong(turnID string) {
	for range b.upTo(2) {
		if !b.think() {
			return
		}
		p, gone := b.onScreen(turnID)
		if gone {
			return
		}
		if p == nil || p.say == "" {
			continue
		}
		text := "zx " + b.letters(8) // no words, they could be near the answer
		t, err := b.r.truth(p.gameID)
		if err != nil {
			return
		}
		if b.chance(0.2) && t.latest().word != "" && !t.solved(turnID, b.userID) {
			b.r.count("answers blurted out in the chat")
			names := t.latest().names
			text += " " + names[b.upTo(len(names)-1)] // the server must keep this from the others
			_, _ = b.post(p, "chat", p.say, text)
			continue
		}
		b.say(p, text)
	}
}

func (b *bot) guessAlong(turnID string) {
	// Few know the word without an emoji. If all did, no turn would end as idle.
	wrong, tooSlow, psychic := b.upTo(3), b.chance(0.15), b.chance(0.1)
	for b.think() {
		p, gone := b.onScreen(turnID)
		switch {
		case gone:
			b.guessLate(turnID)
			return
		case p == nil || !p.guessing:
		case b.chance(0.1):
			b.reactTooEarly(p.gameID, turnID, http.StatusConflict, func(t *truth) bool {
				turnTime, _ := b.r.times()
				return t.canGuess(turnID, b.userID, turnTime)
			})
		case wrong > 0:
			if b.chance(0.3) {
				b.guessClose(p, turnID)
			} else {
				b.guessWrong(p)
			}
			wrong--
		case !tooSlow && (psychic || b.seesEmoji(p)): // else waits, maybe for the turn to be over
			b.guessRight(p, turnID)
			return
		}
	}
}

func (b *bot) seesEmoji(p *page) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(p.hints) > 0
}

// guessLate sends the answer when the turn is over, like a guess that was on its
// way. It must not count, which checkRules finds out.
func (b *bot) guessLate(turnID string) {
	p := b.current()
	t, err := b.r.truth(p.gameID)
	if err != nil {
		return
	}
	for _, u := range t.turns {
		if u.id == turnID && !t.solved(turnID, b.userID) {
			b.r.count("guesses after the end")
			_, _ = b.request("guess", "/game/"+p.gameID+"/guess", url.Values{"content": {u.word}}, true)
		}
	}
}

// say posts a harmless chat line, which has to reach everyone.
func (b *bot) say(p *page, text string) {
	before, err := b.r.truth(p.gameID)
	if err != nil {
		return
	}
	got, err := b.post(p, "chat", p.say, text)
	if err != nil {
		return
	}
	after, err := b.r.truth(p.gameID)
	if err != nil {
		return
	}
	if got.status == http.StatusOK {
		b.checkStored(after, text)
	} else if turnTime, _ := b.r.times(); !p.guessing && before.canChat(b.userID) && after.canChat(b.userID) ||
		p.guessing && before.canGuess(p.turnID, b.userID, turnTime) && after.canGuess(p.turnID, b.userID, turnTime) {
		b.r.fail(b, "a chat line was refused with %d: %s", got.status, strings.TrimSpace(got.body))
	}
}

func (b *bot) guessWrong(p *page) {
	text := "zq" + b.letters(8)
	got, err := b.post(p, "guess", p.say, text)
	if err != nil || got.status != http.StatusOK {
		return
	}
	if got.header.Get("Hx-Trigger") == "guessed" {
		b.r.fail(b, "the wrong guess %q was taken as right", text)
	}
	if after, err := b.r.truth(p.gameID); err == nil {
		b.checkStored(after, text)
	}
}

// guessClose makes a typo. The player and the teller get to know that it was
// close, nobody else sees it.
func (b *bot) guessClose(p *page, turnID string) {
	before, err := b.r.truth(p.gameID)
	if err != nil {
		return
	}
	text := []rune(before.latest().word)
	if before.latest().id != turnID || len(text) < 9 || !unicode.IsLetter(text[len(text)-1]) {
		return // short words are a letter away from too many others
	}
	text[len(text)-1] = 'ж'
	got, err := b.post(p, "guess", p.say, string(text))
	if err != nil {
		return
	}
	after, err := b.r.truth(p.gameID)
	if err != nil {
		return
	}
	turnTime, _ := b.r.times()
	if trigger := got.header.Get("Hx-Trigger"); trigger == "closeguess" || trigger == "wordyguess" { // the latter if a shorter name of the word is in it
		b.r.count("near misses")
	} else if before.canGuess(turnID, b.userID, turnTime) && after.canGuess(turnID, b.userID, turnTime) {
		b.r.fail(b, "the near miss %q was answered with %q (status %d)", string(text), trigger, got.status)
	}
	if slices.ContainsFunc(after.messages, func(m message) bool { return m.text == string(text) }) {
		b.r.fail(b, "the near miss %q is in the chat for everyone", string(text))
	}
}

func (b *bot) checkStored(t *truth, text string) {
	n := 0
	for _, m := range t.messages {
		if m.player == b.userID && m.text == text {
			n++
		}
	}
	if n != 1 {
		b.r.fail(b, "the line %q was accepted but is stored %d times", text, n)
	}
}

func (b *bot) guessRight(p *page, turnID string) {
	before, err := b.r.truth(p.gameID)
	if err != nil || before.latest().id != turnID {
		return
	}
	answer, names := before.latest().word, before.latest().names
	if b.chance(0.3) {
		answer = names[b.upTo(len(names)-1)]
	}
	text := []string{answer, strings.ToLower(answer), strings.ToUpper(answer)}[b.upTo(2)]

	var taps sync.WaitGroup
	var mu sync.Mutex
	results := []reply{}
	for range b.taps() {
		taps.Go(func() {
			if got, err := b.post(p, "guess", p.say, text); err == nil {
				mu.Lock()
				results = append(results, got)
				mu.Unlock()
			}
		})
	}
	taps.Wait()
	after, err := b.r.truth(p.gameID)
	if err != nil || len(results) == 0 {
		return
	}
	turnTime, _ := b.r.times()
	taken := 0
	for _, got := range results {
		if got.header.Get("Hx-Trigger") == "guessed" {
			taken++
		}
	}
	switch {
	case taken > 1:
		b.r.fail(b, "the same right guess counted %d times", taken)
	case taken == 1:
		b.r.count("right guesses")
		if !after.solved(turnID, b.userID) {
			b.r.fail(b, "the right guess %q got no points", text)
		}
		if i := slices.IndexFunc(p.regions, func(r region) bool { return r.whole }); i >= 0 {
			b.redraw(p, p.regions[i].url) // from now on the box is for chat
		}
		b.checkWord(p.gameID, turnID, before.latest().word)
	case before.canGuess(turnID, b.userID, turnTime) && after.canGuess(turnID, b.userID, turnTime):
		b.r.fail(b, "the right guess %q was not accepted (status %d)", text, results[0].status)
	}
}

// checkWord sees that the word is uncovered for someone who solved it.
func (b *bot) checkWord(gameID, turnID, answer string) {
	got, err := b.request("part of a page", "/game/"+gameID+"/word", nil, true)
	if err != nil || got.status != http.StatusOK {
		return
	}
	root, err := parseHTML(got.body)
	if err != nil {
		b.r.fail(b, "broken HTML in /word: %v", err)
		return
	}
	after, err := b.r.truth(gameID)
	if err == nil && after.latest().id == turnID && plain(readMask(root)) != plain(answer) {
		b.r.fail(b, "solved %q, but the page shows %q", answer, readMask(root))
	}
}

// post sends a chat line or guess and adds the answer to the page, also if that
// was redrawn meanwhile. Some lines go out twice, as if the first answer got lost.
func (b *bot) post(p *page, kind, path, text string) (reply, error) {
	values := url.Values{"content": {text}, "id": {b.lineID()}}
	if b.r.cfg.chaos && b.chance(0.15) {
		b.r.count("lines sent again")
		if _, err := b.request(kind, path, values, true); err != nil {
			return reply{}, err
		}
	}
	got, err := b.request(kind, path, values, true)
	if err != nil || got.status != http.StatusOK {
		return got, err
	}
	root, err := parseHTML(got.body)
	if err != nil {
		return got, b.r.fail(b, "broken HTML in the answer to a %s: %v", kind, err)
	}
	if now := b.current(); now != nil && now.gameID == p.gameID {
		p = now
	}
	for _, l := range readLines(root) {
		b.addLine(p, l)
	}
	return got, nil
}

func (t *truth) canChat(playerID string) bool {
	p, _ := t.player(playerID)
	return p.active && (t.latest().teller != playerID || !t.finished.IsZero())
}

func (t *truth) canGuess(turnID, playerID string, turnTime time.Duration) bool {
	p, _ := t.player(playerID)
	u := t.latest()
	return p.active && u.id == turnID && u.teller != playerID && t.running(turnTime) && !t.solved(turnID, playerID)
}

func (t *truth) canTell(playerID string, turnTime time.Duration) bool {
	p, _ := t.player(playerID)
	return p.active && t.latest().teller == playerID && t.running(turnTime)
}

func (t *truth) running(turnTime time.Duration) bool {
	u := t.latest()
	return u.wordID != "" && u.ended.IsZero() && t.finished.IsZero() && time.Now().Before(u.started.Add(turnTime))
}
