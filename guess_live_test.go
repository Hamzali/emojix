package emojix

import (
	"emojix/usecase"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// A guess that is nearly right: its author is told, the teller sees it, and the
// other guessers learn nothing, live or from a reload.
func TestRealtime_NearMiss(t *testing.T) {
	w := newRtWorld(t, usecase.Timings{Turn: time.Minute, Pick: time.Minute, Gap: time.Minute, Rejoin: time.Minute})
	teller, guesser, other := w.player(), w.player(), w.player()
	guesser.join(teller.newGame())
	other.join(teller.game)
	if _, err := w.db.Exec(`UPDATE words SET word = 'Skyfall'`); err != nil {
		t.Fatal(err)
	}
	teller.pick(options(teller.page())[0])
	tellerEvents, otherEvents := teller.connect(teller.page()), other.connect(other.page())

	post := func(text string) (trigger string) {
		form := strings.NewReader(url.Values{"content": {text}}.Encode())
		resp := doWithCookies(t, w.client, "POST", w.ts.URL+guesser.game+"/guess", form, guesser.cookies)
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("guess %q: status %d", text, resp.StatusCode)
		}
		return resp.Header.Get("Hx-Trigger")
	}
	if trigger := post("skyfal"); trigger != "closeguess" {
		t.Errorf("trigger = %q, want closeguess", trigger)
	}
	if line := tellerEvents.next("msg").data; !strings.Contains(line, "skyfal") || !strings.Contains(line, "so close") {
		t.Errorf("teller got %q", line)
	}
	if trigger := post("is it a bird or a plane"); trigger != "notaguess" {
		t.Errorf("trigger = %q, want notaguess", trigger)
	}
	if line := otherEvents.next("msg").data; !strings.Contains(line, "a bird") {
		t.Errorf("other guesser got %q, want only the chat line", line)
	}
	if page := other.page(); strings.Contains(page, "skyfal") || strings.Contains(page, "Skyfall") {
		t.Error("the other guesser's page gives the word away")
	}
}
