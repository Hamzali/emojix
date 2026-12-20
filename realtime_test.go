package emojix

import (
	"emojix/usecase"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestRealtime_LatePickDoesNotDisturbNextTeller(t *testing.T) {
	w := newRtWorld(t, usecase.Timings{Turn: 2 * time.Second, Pick: 500 * time.Millisecond, Gap: 500 * time.Millisecond, Rejoin: time.Minute})
	host, friend := w.player(), w.player()
	friend.join(host.newGame())
	hostPage := host.page()
	opts := options(hostPage)
	if len(opts) != 3 {
		t.Fatalf("host options = %v, want 3", opts)
	}
	events := friend.connect(friend.page())

	events.next("turnended")
	for name, page := range map[string]string{"old teller": host.page(), "guesser": friend.page()} {
		if !strings.Contains(page, "next-up") || len(options(page)) != 0 {
			t.Errorf("%s must see only the between-turns state in the gap", name)
		}
	}
	if code, loc := host.pick(opts[0]); code != http.StatusSeeOther || loc != host.game {
		t.Errorf("late pick = %d %q, want redirect back to the game", code, loc)
	}
	if queryInt(t, w.db, `SELECT COUNT(*) FROM game_turns WHERE word_id IS NOT NULL`) != 0 {
		t.Error("late pick was stored")
	}

	events.next("newturn")
	opts = options(friend.page())
	if len(opts) != 3 {
		t.Fatalf("friend should be the next teller, options = %v", opts)
	}
	start := time.Now()
	if code, _ := friend.pick(opts[0]); code != http.StatusSeeOther {
		t.Fatalf("next teller's pick status = %d", code)
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("next teller's pick took %v", d)
	}
	friend.hint("🍕")
	events.next("wordpicked")
	events.next("turnended")
	if d := time.Since(start); d < w.timings.Turn || d > w.timings.Turn+time.Second {
		t.Errorf("next turn lasted %v, want %v", d, w.timings.Turn)
	}
}

func TestRealtime_ChatArrivesIntactAndNoIDsLeak(t *testing.T) {
	w := newRtWorld(t, usecase.Timings{Turn: time.Minute, Pick: time.Minute, Gap: time.Minute, Rejoin: time.Second})
	host, friend := w.player(), w.player()
	host.newGame()
	events := host.connect(host.page())
	friend.join(host.game)
	var seen strings.Builder
	record := func(e rtEvent) string { seen.WriteString(e.typ + e.data); return e.data }
	record(events.next("join"))
	friendStream := friend.connect(friend.page())

	for _, text := range []string{"hello, world", "a,b,c", "fake news,1", "first\r\nsecond\rthird"} {
		friend.say(text)
		got := record(events.next("msg"))
		asBrowsersReadNewlines := strings.NewReplacer("\r\n", "\n", "\r", "\n")
		want := asBrowsersReadNewlines.Replace(text)
		if !strings.Contains(got, want) || strings.Contains(got, "is-system") {
			t.Errorf("sent %q, host got %q", text, got)
		}
	}

	opts := options(host.page())
	host.pick(opts[0])
	var word string
	if err := w.db.QueryRow(`SELECT word FROM words WHERE id = ?`, opts[0]).Scan(&word); err != nil {
		t.Fatal(err)
	}
	seen.WriteString(host.page() + friend.page())
	friend.guess(word)
	record(events.next("guessed"))
	friendStream.close()
	record(events.next("left"))

	for _, p := range []*rtPlayer{host, friend} {
		if strings.Contains(seen.String(), p.id) {
			t.Error("a user ID was sent to clients")
		}
	}
}

func TestRealtime_ResyncsWhenEventsWereMissed(t *testing.T) {
	w := newRtWorld(t, calmTimings)
	host, friend := w.player(), w.player()
	friend.join(host.newGame())
	page := friend.page()

	fresh := friend.connect(page)
	fresh.next("init")
	fresh.wantSilence("up-to-date page")
	host.pick(options(host.page())[0])
	fresh.next("wordpicked")
	fresh.close()

	friend.connect(page).next("resync")
	if page = friend.page(); !strings.Contains(page, "Type your guess") {
		t.Error("reloaded page does not show the running turn")
	}
}

func TestRealtime_MissedChatIsSentWithoutReload(t *testing.T) {
	w := newRtWorld(t, calmTimings)
	host, friend, other := w.player(), w.player(), w.player()
	friend.join(host.newGame())
	other.join(host.game)
	host.pick(options(host.page())[0])
	other.say("already on the page")
	page := friend.page()
	other.say("🍌")
	friend.say("mine")
	other.say("🍒")

	for range 2 {
		events := friend.connect(page)
		events.next("init")
		for _, want := range []string{"🍌", "mine", "🍒"} {
			e := events.any()
			if e.typ != "msg" || !strings.Contains(e.data, want) || !strings.Contains(e.data, "data-id=") {
				t.Errorf("got %q %q, want the missed line %q", e.typ, e.data, want)
			}
		}
		events.close()
	}
}

func TestRealtime_ResumesAfterRestartAndFreesGhostSeats(t *testing.T) {
	w := newRtWorld(t, calmTimings)
	host, friend, ghost := w.player(), w.player(), w.player()
	friend.join(host.newGame())
	ghost.join(host.game)
	host.pick(options(host.page())[0])
	gameID := strings.TrimPrefix(host.game, "/game/")
	turns := func() int { return queryInt(t, w.db, `SELECT COUNT(*) FROM game_turns WHERE game_id = ?`, gameID) }

	w.shutdown()
	soonEnoughForThisTest := 300 * time.Millisecond
	w.timings.Rejoin = soonEnoughForThisTest
	w.boot()

	hostPage, friendPage := host.page(), friend.page()
	hostEvents := host.connect(hostPage)
	hostEvents.next("init")
	if n := turns(); n != 1 {
		t.Fatalf("resumed for a single player: %d turns", n)
	}
	for range 2 {
		friend.connect(friendPage)
	}
	hostEvents.next("newturn")
	hostEvents.next("left")
	if n := turns(); n != 2 {
		t.Errorf("turns = %d, want exactly one fresh turn", n)
	}
	if n := queryInt(t, w.db, `SELECT COUNT(*) FROM players WHERE game_id = ? AND state = 'active'`, gameID); n != 2 {
		t.Errorf("active players = %d, want 2", n)
	}

	if code, _, _ := ghost.do("GET", ghost.game+"/sse", nil); code != http.StatusForbidden {
		t.Errorf("ghost stream status = %d, want 403", code)
	}
	if code, loc, _ := ghost.do("GET", ghost.game, nil); code != http.StatusFound || loc != ghost.game {
		t.Errorf("ghost reload = %d %q, want rejoin", code, loc)
	}
}

func TestRealtime_LastPlayerSeesWaitingLive(t *testing.T) {
	w := newRtWorld(t, usecase.Timings{Turn: time.Minute, Pick: 400 * time.Millisecond, Gap: 200 * time.Millisecond, Rejoin: 500 * time.Millisecond})
	host, friend := w.player(), w.player()
	host.newGame()
	events := host.connect(host.page())
	friend.join(host.game)
	leaving := friend.connect(friend.page())
	leaving.next("init")
	leaving.close()

	events.next("paused")
	if !strings.Contains(host.page(), "Waiting for players") {
		t.Error("remaining player does not see the waiting state")
	}
	friend.join(host.game)
	events.next("newturn")
	if strings.Contains(host.page(), "Waiting for players") {
		t.Error("game did not resume when the player came back")
	}
}

func TestRealtime_ReopenedStreamRefreshesThePlayers(t *testing.T) {
	w := newRtWorld(t, calmTimings)
	host, guest := w.player(), w.player()
	guest.join(host.newGame())

	page := host.page()
	first := host.connect(page)
	id := first.next("init").id
	if id == "" {
		t.Fatal("the stream has no event ID, so a reopened one looks like a new one")
	}
	first.close()

	host.reconnect(page, id).next("profile")

	fresh := host.connect(host.page())
	fresh.next("init")
	guest.say("hello")
	for e := range fresh.events {
		if e.typ == "profile" {
			t.Error("a page that was just loaded refreshes the players")
		}
		if e.typ == "msg" {
			break
		}
	}
}
