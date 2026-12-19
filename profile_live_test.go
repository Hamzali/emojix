package emojix

import (
	"emojix/usecase"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

var calmTimings = usecase.Timings{Turn: time.Minute, Pick: time.Minute, Gap: time.Minute, Rejoin: time.Minute}

func (p *rtPlayer) rename(name, avatar string) {
	p.w.t.Helper()
	if code, _, body := p.do("POST", "/profile", url.Values{"nickname": {name}, "avatar": {avatar}}); code != http.StatusSeeOther {
		p.w.t.Fatalf("rename status = %d: %s", code, body)
	}
}

// A rename between loading the page and opening its stream is not lost, and
// does not cost a reload.
func TestRealtime_MissedRenameIsAnnounced(t *testing.T) {
	w := newRtWorld(t, calmTimings)
	host, friend, third := w.player(), w.player(), w.player()
	friend.join(host.newGame())
	third.join(host.game)
	page := third.page()
	friend.rename("Zoë", "🐸")

	events := third.connect(page)
	events.next("init")
	select {
	case e := <-events.events:
		if e.typ != "profile" {
			t.Errorf("got %q, want profile", e.typ)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the missed rename was not announced")
	}
}

// Lines sent live carry the same name and avatar as the leaderboard.
func TestRealtime_LiveLinesAreSignedWithRoomName(t *testing.T) {
	w := newRtWorld(t, calmTimings)
	host, friend := w.player(), w.player()
	host.rename("Ada", "🦊")
	friend.rename("Ada", "🐸")
	friend.join(host.newGame())
	for _, id := range options(host.page()) {
		host.pick(id)
	}
	events := host.connect(host.page())

	friend.do("POST", friend.game+"/message", url.Values{"content": {"hello"}})
	if line := events.next("msg").data; !strings.Contains(line, "Ada (2)") || !strings.Contains(line, "🐸") {
		t.Errorf("chat line = %s", line)
	}
	for _, guess := range []string{"apple", "banana", "cherry", "date", "elder", "fig"} {
		friend.do("POST", friend.game+"/guess", url.Values{"content": {guess}})
	}
	for {
		line := events.next("msg").data
		if strings.Contains(line, "got it!") {
			if !strings.Contains(line, "Ada (2) got it!") {
				t.Errorf("system line = %s", line)
			}
			return
		}
	}
}

// What shows names listens for renames.
func TestGamePage_RefreshesNamesLive(t *testing.T) {
	w := newRtWorld(t, calmTimings)
	host, friend := w.player(), w.player()
	friend.join(host.newGame())
	page := friend.page() // waiting for the host to pick
	for _, class := range []string{`class="players"`, `class="pick-wait pick-wait-teller"`} {
		_, tag, ok := strings.Cut(page, class)
		tag, _, _ = strings.Cut(tag, ">")
		if !ok || !strings.Contains(tag, "hx-get=") || !strings.Contains(tag, "sse:profile") {
			t.Errorf("%s does not refresh on a rename: %s", class, tag)
		}
	}
}
