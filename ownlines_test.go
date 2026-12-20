package emojix

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"emojix/usecase"
)

// Sending a line again after a lost answer must not post it twice.
func TestRealtime_SameLineTwice(t *testing.T) {
	w := newRtWorld(t, usecase.Timings{Turn: time.Minute, Pick: time.Minute, Gap: time.Minute, Rejoin: time.Minute})
	if _, err := w.db.Exec(`UPDATE words SET word = 'Skyfall'`); err != nil {
		t.Fatal(err)
	}
	teller, guesser, other := w.player(), w.player(), w.player()
	guesser.join(teller.newGame())
	other.join(teller.game)
	teller.pick(options(teller.page())[0])
	tellerEvents, otherEvents := teller.connect(teller.page()), other.connect(other.page())

	id := func(digit string) string { return strings.Repeat(digit, 32) }
	for i, tc := range []struct{ path, text, seenBy string }{
		{"/message", "hello", "all"},
		{"/guess", "alien", "all"},
		{"/guess", "skyfal", "teller"},
		{"/message", "skyfall", "nobody"},
		{"/guess", "skyfall", "all"},
	} {
		line := id(string(rune('1' + i)))
		for range 2 {
			code, _, body := guesser.do("POST", guesser.game+tc.path, url.Values{"content": {tc.text}, "id": {line}})
			if code != 200 || strings.Count(body, `data-id="`+line+`"`) != 1 {
				t.Errorf("%s %q: %d %s", tc.path, tc.text, code, body)
			}
		}
		var stored int
		if err := w.db.QueryRow(`SELECT COUNT(*) FROM messages WHERE id = ?`, line).Scan(&stored); err != nil {
			t.Fatal(err)
		}
		if want := map[bool]int{true: 1}[tc.seenBy == "all"]; stored != want {
			t.Errorf("%q stored %d times, want %d", tc.text, stored, want)
		}
	}
	guesser.do("POST", guesser.game+"/message", url.Values{"content": {"the end"}, "id": {`"><b>`}})

	var near []string
	seen := func(s *rtStream) (ids []string) {
		for {
			e := s.next("msg")
			_, rest, ok := strings.Cut(e.data, `data-id="`)
			if !ok {
				t.Errorf("line without id: %s", e.data)
			}
			if strings.Contains(e.data, "the end") {
				if strings.Contains(e.data, "<b>") {
					t.Error("a made-up id was taken over")
				}
				return ids
			}
			if regexp.MustCompile(`\bskyfal\b`).MatchString(e.data) {
				near = append(near, rest[:32])
				continue
			}
			// A line sent while the stream opens can come twice, live and as a
			// missed one. Pages drop the second by its id, and so does this.
			if !slices.Contains(ids, rest[:1]) {
				ids = append(ids, rest[:1])
			}
		}
	}
	if got := strings.Join(seen(tellerEvents), ""); got != "125" {
		t.Errorf("teller got lines %s", got)
	}
	// The near miss comes twice; the teller's page drops the second by its id.
	if len(near) != 2 || near[0] != near[1] {
		t.Errorf("teller got near misses %q, want the same one twice", near)
	}
	near = nil
	if got := strings.Join(seen(otherEvents), ""); got != "125" {
		t.Errorf("other guesser got lines %s", got)
	}
	if len(near) != 0 {
		t.Error("the other guesser got the near miss")
	}
	var scores int
	if err := w.db.QueryRow(`SELECT COUNT(*) FROM game_scores`).Scan(&scores); err != nil || scores != 2 {
		t.Errorf("%d scores, %v, want one for the guesser and one for the teller", scores, err)
	}
}

// A used id hides no other line: not from the guessers, not from the teller, and
// a right answer under it counts.
func TestRealtime_UsedLineID(t *testing.T) {
	w := newRtWorld(t, usecase.Timings{Turn: time.Minute, Pick: time.Minute, Gap: time.Minute, Rejoin: time.Minute})
	if _, err := w.db.Exec(`UPDATE words SET word = 'Skyfall'`); err != nil {
		t.Fatal(err)
	}
	teller, guesser, other := w.player(), w.player(), w.player()
	guesser.join(teller.newGame())
	other.join(teller.game)

	mine, others := strings.Repeat("a", 32), strings.Repeat("b", 32)
	post := func(p *rtPlayer, path, text, id string) {
		t.Helper()
		if code, _, body := p.do("POST", p.game+path, url.Values{"content": {text}, "id": {id}}); code != 200 {
			t.Errorf("%s %q: %d %s", path, text, code, body)
		}
	}
	post(guesser, "/message", "Skyfall", mine) // a lucky line before the pick
	post(other, "/message", "hello", others)
	teller.pick(options(teller.page())[0])
	tellerEvents, otherEvents := teller.connect(teller.page()), other.connect(other.page())

	post(guesser, "/guess", "alien", mine)
	post(guesser, "/guess", "hello", others) // same text, but someone else's
	post(guesser, "/message", "nice one", others)
	post(guesser, "/guess", "skyfal", others)
	post(guesser, "/guess", "Skyfall", mine)

	for name, tc := range map[string]struct {
		events *rtStream
		want   []string
	}{
		"teller": {tellerEvents, []string{"alien", "hello", "nice one", "skyfal", "got it"}},
		"other":  {otherEvents, []string{"alien", "hello", "nice one", "got it"}},
	} {
		for _, want := range tc.want {
			e := tc.events.next("msg")
			if !strings.Contains(e.data, want) || strings.Contains(e.data, mine) || strings.Contains(e.data, others) {
				t.Errorf("%s got %q, want %q under an id of its own", name, e.data, want)
			}
		}
	}
	var lines, scores int
	if err := w.db.QueryRow(`SELECT COUNT(*), (SELECT COUNT(*) FROM game_scores) FROM messages`).Scan(&lines, &scores); err != nil || lines != 6 || scores != 2 {
		t.Errorf("%d lines, %d scores, %v, want 6 and 2", lines, scores, err)
	}
}

// The answer to a line got lost, and by the time it is sent again the next turn
// has begun.
func TestRealtime_LineSentAgainInTheNextTurn(t *testing.T) {
	w := newRtWorld(t, usecase.Timings{Turn: time.Minute, Pick: time.Minute, Gap: 10 * time.Millisecond, Rejoin: time.Minute})
	teller, next, guesser := w.player(), w.player(), w.player()
	next.join(teller.newGame())
	guesser.join(teller.game)
	events := guesser.connect(guesser.page())
	events.next("init")

	line := url.Values{"content": {"hello"}, "id": {strings.Repeat("a", 32)}}
	guesser.do("POST", guesser.game+"/message", line)
	var turn string
	if err := w.db.QueryRow(`SELECT id FROM game_turns`).Scan(&turn); err != nil {
		t.Fatal(err)
	}
	if code, _, body := teller.do("POST", teller.game+"/skip", url.Values{"turn-id": {turn}}); code >= 400 {
		t.Fatalf("skip: %d %s", code, body)
	}
	events.next("newturn")
	if code, _, body := guesser.do("POST", guesser.game+"/message", line); code != 200 {
		t.Fatalf("line sent again: %d %s", code, body)
	}

	var stored int
	if err := w.db.QueryRow(`SELECT COUNT(*) FROM messages`).Scan(&stored); err != nil || stored != 1 {
		t.Errorf("stored %d times, %v, want once", stored, err)
	}
}
