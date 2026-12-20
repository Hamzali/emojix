package main

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
)

// checkLeak fails if the player can find a word in body that they must not know
// yet. t has to be read after body arrived: if the word is a secret then, it
// was one all along.
func (b *bot) checkLeak(where, body string, s screen, t *truth) {
	turnTime, _ := b.r.times()
	secrets := t.secrets(b.userID, turnTime, time.Now())
	if len(secrets) == 0 {
		return
	}
	b.r.count("leak checks")
	if u := t.latest(); s.mask != "" && u.wordID != "" {
		n, right := uncovered(s.mask, u.word)
		if allowed := u.lettersAllowed(turnTime, time.Now()); n > allowed {
			b.r.fail(b, "%s uncovers %q of the word %q, %d letters are allowed by now", where, s.mask, u.word, allowed)
		} else if n > 0 && !right {
			b.r.fail(b, "%s shows %q for the word %q", where, s.mask, u.word)
		} else if other := b.r.otherLetters(u.id, s.mask); other != "" {
			b.r.fail(b, "%s uncovers %q, another player got %q: everyone should get the same letters", where, s.mask, other)
		}
	}
	if slices.ContainsFunc(t.turns[:len(t.turns)-1], func(old turn) bool { return old.wordID == t.latest().wordID }) {
		return // the word came around again, so the older chat may well have it
	}
	all := plain(body)
	for _, secret := range secrets {
		word := plain(secret)
		if !strings.ContainsFunc(word, unicode.IsLetter) {
			continue // just a number, those are all over the page
		}
		text := all
		if strings.Contains(b.r.fixedText, word) {
			// The page always has this word somewhere, so look only at what players put there.
			var lines strings.Builder
			for _, l := range s.lines {
				lines.WriteString(l.text + " / ")
			}
			text = plain(lines.String() + strings.Join(s.hints, " "))
		}
		if strings.Contains(text, word) {
			b.r.fail(b, "%s contains %q before the player solved it", where, secret)
		}
	}
}

// otherLetters returns a mask that a player saw in the same turn and that does
// not fit: as letters only get added, one of two masks has all of the other.
func (r *run) otherLetters(turnID, mask string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.masksOf != turnID {
		r.masksOf, r.masks = turnID, nil
	}
	if slices.Contains(r.masks, mask) {
		return ""
	}
	for _, other := range r.masks {
		if !hasLettersOf(mask, other) && !hasLettersOf(other, mask) {
			return other
		}
	}
	r.masks = append(r.masks, mask)
	return ""
}

func hasLettersOf(mask, other string) bool {
	a, b := []rune(mask), []rune(other)
	for i := range b {
		if unicode.IsLetter(b[i]) || unicode.IsNumber(b[i]) {
			if i >= len(a) || a[i] != b[i] {
				return false
			}
		}
	}
	return true
}

// checkPlaces compares a ranking with the stored points. If they changed while
// it was loading there is no saying what it should have been.
func (b *bot) checkPlaces(final bool, shown []place, before, after *truth) {
	if before == nil || before.boardState != after.boardState || !before.finished.Equal(after.finished) || final == after.finished.IsZero() {
		return
	}
	b.r.count("ranking checks")
	if diff := compareRanking(shown, after.ranking(final), final); diff != "" {
		b.r.fail(b, "%s", diff)
	}
}

// compareRanking says what is wrong with a ranking, or nothing.
func compareRanking(shown, want []place, final bool) string {
	list := func(places []place) string {
		s := []string{}
		for _, p := range places {
			if final {
				s = append(s, fmt.Sprintf("%s. %s %d", p.rank, p.name, p.score))
			} else {
				s = append(s, fmt.Sprintf("%s %d", p.name, p.score))
			}
		}
		return strings.Join(s, ", ")
	}
	if got, want := list(shown), list(want); got != want {
		return fmt.Sprintf("the page ranks [%s], expected [%s]", got, want)
	}
	return ""
}

// auditor compares what is on the screens with what is stored, again and again.
// Screens get maxLatency to follow a change.
type auditor struct {
	r          *run
	gameID     string
	seen       *truth
	boardSince time.Time
	hintsSince time.Time
	stuckSince time.Time
	idleTurn   string // the last one that went on without an emoji
}

func (a *auditor) tick() {
	r, now := a.r, time.Now()
	id := r.gameID()
	if id == "" {
		return
	}
	t, err := r.truth(id)
	if err != nil {
		return
	}
	turnTime, pickTime := r.times()
	if id != a.gameID {
		a.gameID, a.seen, a.stuckSince = id, nil, now
	}
	if a.seen == nil || a.seen.boardState != t.boardState || a.seen.finished != t.finished {
		a.boardSince = now
	}
	if a.seen == nil || a.seen.latest().id != t.latest().id || !slices.Equal(a.seen.latest().hints, t.latest().hints) {
		a.hintsSince = now
	}
	if a.seen != t {
		if err := checkRules(t, turnTime); err != nil {
			r.fail(nil, "%v", err)
		}
	}
	a.seen = t

	phase, since, known := t.phase(pickTime, turnTime, now)
	if known && phase != phaseEnded || !r.allIn() {
		a.stuckSince = now // moving on is up to the players or a timer
	} else if now.Sub(a.stuckSince) > stuckAfter {
		r.fail(nil, "nothing happens for %v: %d players are seated, last turn: %+v", stuckAfter, t.active(), t.latest())
		a.stuckSince = now
	}

	old := now.Add(-r.cfg.maxLatency)
	if u := t.latest(); known && phase == phasePlaying && u.id != a.idleTurn && u.hinted.IsZero() && !t.solvedByAny(u.id) && u.started.Add(idleAfter(turnTime)).Before(old) {
		a.idleTurn = u.id
		r.fail(nil, "the turn goes on %v after the pick without any emoji", now.Sub(u.started).Round(10*time.Millisecond))
	}
	for _, b := range r.bots {
		b.audit(func(p *page, onlineSince time.Time) string {
			if p.gameID != id {
				return ""
			}
			if onlineSince.After(old) { // may still be catching up, but nothing can be there twice
				return b.checkLines(p.lines, t.seenBy(p), time.Time{})
			}
			if known && since.Before(old) && p.phase != phase {
				return fmt.Sprintf("still shows the phase %q, it is %q since %v", p.phase, phase, now.Sub(since).Round(10*time.Millisecond))
			}
			if a.boardSince.Before(old) && (p.phase == phaseFinished) == !t.finished.IsZero() {
				if diff := compareRanking(p.places, t.ranking(p.phase == phaseFinished), p.phase == phaseFinished); diff != "" {
					return "the screen is out of date: " + diff
				}
			}
			if a.hintsSince.Before(old) && known && phase == phasePlaying && p.phase == phasePlaying && !slices.Equal(p.hints, t.latest().hints) {
				return fmt.Sprintf("the screen is out of date: it shows the emojis %v, sent were %v", p.hints, t.latest().hints)
			}
			if u := t.latest(); known && phase == phasePlaying && p.guessing && p.turnID == u.id {
				if n, _ := uncovered(p.mask, u.word); n < u.lettersAllowed(turnTime, old) {
					return fmt.Sprintf("the screen is out of date: it shows %q of the word %q, too few letters after %v", p.mask, u.word, now.Sub(u.started).Round(10*time.Millisecond))
				}
			}
			r.count("screens compared")
			return b.checkLines(p.lines, t.seenBy(p), old)
		})
	}
}

// checkLines looks for chat lines missing from the screen or on it twice. Lines
// newer than old may still be on their way.
func (b *bot) checkLines(lines []chatLine, t *truth, old time.Time) string {
	byID, mine := map[string]int{}, map[string]int{}
	for _, l := range lines {
		if l.id != "" {
			byID[l.id]++
		} else {
			mine[l.text]++ // the answer to our own post has no ID
		}
	}
	// "got it" lines are all alike, so their own lines are compared by text.
	type tally struct{ shown, old, sent int }
	own := map[string]tally{}
	for _, m := range t.messages {
		text := m.text
		if t.solvedWith(m.id, m.player) {
			author, _ := t.player(m.player)
			text = author.name + " got it!"
		}
		n := byID[m.id]
		if n > 1 {
			return fmt.Sprintf("the chat line %q is there %d times", text, n)
		}
		isOld := m.created.Before(old)
		if m.player == b.userID {
			sum := own[text]
			sum.shown += n
			sum.sent++
			if isOld {
				sum.old++
			}
			own[text] = sum
		} else if n == 0 && isOld {
			return fmt.Sprintf("someone else's chat line %q is missing %v after it was sent", text, time.Since(m.created).Round(10*time.Millisecond))
		}
	}
	for text, sum := range own {
		if sum.shown += mine[text]; sum.shown > sum.sent {
			return fmt.Sprintf("their own chat line %q is there %d times, sent %d times", text, sum.shown, sum.sent)
		}
		if sum.shown < sum.old {
			return fmt.Sprintf("their own chat line %q is missing long after it was sent", text)
		}
	}
	return ""
}

// seenBy leaves out the chat that p does not show: while telling, the teller
// sees only what came since the word was picked.
func (t *truth) seenBy(p *page) *truth {
	if p.hintURL == "" {
		return t
	}
	seen := *t
	seen.messages = slices.DeleteFunc(slices.Clone(t.messages), func(m message) bool { return m.created.Before(t.latest().started) })
	return &seen
}

func (t *truth) solvedWith(messageID, playerID string) bool {
	return slices.ContainsFunc(t.scores, func(s score) bool { return s.message == messageID && s.player == playerID })
}

func (t *truth) solvedByAny(turnID string) bool {
	return slices.ContainsFunc(t.scores, func(s score) bool { return s.turn == turnID })
}

// audit runs check on the screen. A problem counts once it is there twice in a
// row, as the screen may be ahead of what was read from the database.
func (b *bot) audit(check func(p *page, onlineSince time.Time) string) {
	b.mu.Lock()
	if b.page == nil || b.asleep || b.onlineSince.IsZero() {
		b.problem = ""
		b.mu.Unlock()
		return
	}
	problem := check(b.page, b.onlineSince)
	kind := func(s string) string { return strings.Join(strings.Fields(s)[:min(6, len(strings.Fields(s)))], " ") }
	again := problem != "" && kind(problem) == kind(b.problem)
	report := again && !b.reported
	b.problem, b.reported = problem, again
	b.mu.Unlock()
	if report {
		b.r.fail(b, "%s", problem)
	}
}
