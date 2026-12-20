package emojix

import (
	"net/url"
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
			ids = append(ids, rest[:1])
		}
	}
	// The near miss comes twice; the teller's page drops the second by its id.
	if got := strings.Join(seen(tellerEvents), ""); got != "12335" {
		t.Errorf("teller got lines %s", got)
	}
	if got := strings.Join(seen(otherEvents), ""); got != "125" {
		t.Errorf("other guesser got lines %s", got)
	}
	var scores int
	if err := w.db.QueryRow(`SELECT COUNT(*) FROM game_scores`).Scan(&scores); err != nil || scores != 2 {
		t.Errorf("%d scores, %v, want one for the guesser and one for the teller", scores, err)
	}
}

// An id belongs to the line it was first used for.
func TestRealtime_LineIDOfSomeoneElse(t *testing.T) {
	w := newRtWorld(t, usecase.Timings{Turn: time.Minute, Pick: time.Minute, Gap: time.Minute, Rejoin: time.Minute})
	host, friend := w.player(), w.player()
	friend.join(host.newGame())
	id := strings.Repeat("a", 32)
	host.pick(options(host.page())[0])
	friend.do("POST", friend.game+"/message", url.Values{"content": {"mine"}, "id": {id}})
	var word string
	if err := w.db.QueryRow(`SELECT word FROM words JOIN game_turns ON words.id = word_id`).Scan(&word); err != nil {
		t.Fatal(err)
	}
	friend.do("POST", friend.game+"/guess", url.Values{"content": {word}, "id": {id}})
	var content string
	var scores int
	if err := w.db.QueryRow(`SELECT content, (SELECT COUNT(*) FROM game_scores) FROM messages`).Scan(&content, &scores); err != nil || content != "mine" || scores != 0 {
		t.Errorf("stored %q with %d scores, %v", content, scores, err)
	}
}
