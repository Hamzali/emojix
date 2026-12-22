package emojix

import (
	"context"
	"emojix/model"
	"emojix/usecase"
	"strings"
	"testing"
	"time"
)

func leaderboardOf(me model.LeaderboardEntry, others ...string) []model.LeaderboardEntry {
	me.PlayerID, me.Nickname, me.Me = "u1", "Ann", true
	entries := []model.LeaderboardEntry{me}
	for _, name := range others {
		entries = append(entries, model.LeaderboardEntry{PlayerID: name, Nickname: name})
	}
	return entries
}

var (
	stillGuessing = leaderboardOf(model.LeaderboardEntry{}, "Bob")
	solvedIt      = leaderboardOf(model.LeaderboardEntry{GuessedWord: true}, "Bob")
)

func TestPage_AsksForWhatThePlayerHasToDo(t *testing.T) {
	ranked := func(iWin, bobWins bool) []model.Standing {
		return []model.Standing{
			{LeaderboardEntry: model.LeaderboardEntry{Nickname: "Bob"}, Winner: bobWins},
			{LeaderboardEntry: model.LeaderboardEntry{Nickname: "Ann", Me: true}, Winner: iWin},
		}
	}
	const guess, chat = "guess", "message"
	for name, tc := range map[string]struct {
		state  model.GameState
		moment string
		hurry  bool
		box    string
	}{
		"missing players":     {model.GameState{WaitingForPlayers: true, Leaderboard: stillGuessing}, "", false, chat},
		"my pick":             {model.GameState{TurnID: "t", IsTeller: true, AwaitingPick: true, Leaderboard: solvedIt}, "turn", true, ""},
		"my pick, too late":   {model.GameState{TurnID: "t", IsTeller: true, AwaitingPick: true, TurnEnded: true, Leaderboard: solvedIt}, "", false, ""},
		"someone else's pick": {model.GameState{TurnID: "t", AwaitingPick: true, Leaderboard: stillGuessing}, "", false, chat},
		"telling":             {model.GameState{TurnID: "t", IsTeller: true, Leaderboard: solvedIt}, "", false, ""},
		"guessing":            {model.GameState{TurnID: "t", WordCount: 2, Leaderboard: stillGuessing}, "", true, guess},
		"got it":              {model.GameState{TurnID: "t", Leaderboard: solvedIt}, "got", false, chat},
		"got it as the last":  {model.GameState{TurnID: "t", TurnEnded: true, Leaderboard: solvedIt}, "got", false, chat},
		"missed it":           {model.GameState{TurnID: "t", TurnEnded: true, Leaderboard: stillGuessing}, "", false, chat},
		"won":                 {model.GameState{Finished: true, Standings: ranked(true, false)}, "won", false, chat},
		"tied":                {model.GameState{Finished: true, Standings: ranked(true, true)}, "won", false, chat},
		"others won":          {model.GameState{Finished: true, Standings: ranked(false, true)}, "over", false, chat},
		"nobody scored":       {model.GameState{Finished: true, Standings: ranked(false, false)}, "", false, chat},
		"only watching":       {model.GameState{Finished: true, Spectator: true, Standings: ranked(false, true)}, "", false, ""},
	} {
		if got := (GamePageViewParam{GameState: tc.state}).Moment(); got != tc.moment {
			t.Errorf("%s: moment = %q, want %q", name, got, tc.moment)
		}
		page := pageFor(t, tc.state)
		if got := strings.Contains(page, "data-hurry"); got != tc.hurry {
			t.Errorf("%s: hurries = %v", name, got)
		}
		for _, box := range []string{guess, chat} {
			if got := strings.Contains(page, `hx-post="/game/g1/`+box+`"`); got != (box == tc.box) {
				t.Errorf("%s: a box for a %s: %v", name, box, got)
			}
		}
	}
}

func TestRecap(t *testing.T) {
	ann := model.Player{ID: "u1", Nickname: "Ann"}
	bob := model.Player{ID: "Bob", Nickname: "Bob"}
	gs := model.GameState{TurnID: "t1", TurnEnded: true, Word: "Jaws", TellerNickname: "Bob", NextTeller: ann, Leaderboard: stillGuessing,
		Recap: model.TurnRecap{Word: "Jaws", Hints: []string{"🦈", "🌊"}, Teller: bob, TellerPoints: 5,
			Solvers: []model.Solver{{Player: ann, Me: true, Points: 14, Extra: 3}}}}
	wantOnPage(t, "guessed", pageFor(t, gs), "Jaws", "🦈", "🌊", "+14", "first +3", "+5", "You're next!", "!Nobody got it")

	gs.Recap.Solvers, gs.Recap.Hints, gs.Recap.TellerPoints, gs.NextTeller = nil, nil, 0, bob
	wantOnPage(t, "nobody", pageFor(t, gs), "Nobody got it", "told by", "!+0", "!for each right guess", "!You're next", "Next up:", "React to the story")

	gs.EndReason = usecase.EndedIdle
	wantOnPage(t, "idle", pageFor(t, gs), "sent no emoji in time", "Jaws", "!Nobody got it", "!told by", "Next up:", "!React to the story")
	gs.Recap.Solvers = []model.Solver{{Player: ann, Points: 15}}
	wantOnPage(t, "idle, but guessed", pageFor(t, gs), "sent no emoji in time", "+15")
	gs.Recap.Solvers, gs.EndReason = nil, ""

	gs.LastTurn, gs.NextTeller = true, model.Player{}
	wantOnPage(t, "last turn", pageFor(t, gs), "Final scores…", "!Next up")

	gs.LastTurn, gs.Recap, gs.AwaitingPick, gs.Word = false, model.TurnRecap{}, true, ""
	wantOnPage(t, "no word", pageFor(t, gs), "pick a word in time", "Next turn…", "!Nobody got it")
	gs.EndReason = usecase.EndedSkipped
	wantOnPage(t, "skipped", pageFor(t, gs), "skipped this turn", "!pick a word in time", "!Nobody got it")
}

func TestFinalScreen(t *testing.T) {
	final := model.GameState{GameID: "g1", Finished: true, Standings: []model.Standing{
		{LeaderboardEntry: model.LeaderboardEntry{Nickname: "Ann", Avatar: "limon", Me: true, Score: 35}, Rank: 1, Winner: true},
		{LeaderboardEntry: model.LeaderboardEntry{Nickname: "Bob", Score: 25}, Rank: 2},
	}}
	wantOnPage(t, "player", pageFor(t, final), mascot("limon")+"&nbsp;<bdi>Ann</bdi> wins!", "Bob", "35", "25", "Play again", "sse-connect", "!Round ")

	watching := final
	watching.Spectator = true
	wantOnPage(t, "spectator, whose stream would be refused", pageFor(t, watching), "<bdi>Ann</bdi> wins!", "!Play again", "!sse-connect")

	rematch := final
	rematch.NextGameID = "g2"
	wantOnPage(t, "rematch", pageFor(t, rematch), `href="/game/g2"`, "!Play again")
	for trigger, want := range map[string]string{"": "/game/g2", "final": ""} {
		w := request(fakeUsecase{state: rematch}, "GET", "/game/g1", "", header{"HX-Request": "true", "HX-Trigger": trigger})
		if got := w.Header().Get("HX-Redirect"); got != want {
			t.Errorf("open final screen, redrawn by %q, goes to %q, want %q", trigger, got, want)
		}
	}
}

func TestGamePage_IsNeverCached(t *testing.T) {
	if got := request(fakeUsecase{}, "GET", "/game/g1", "", nil).Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q: going back would show an old clock", got)
	}
}

func TestStateVersion_IgnoresNames(t *testing.T) {
	state := func(name string) model.GameState {
		p := model.Player{ID: "u1", Nickname: name, Avatar: name}
		entry := model.LeaderboardEntry{PlayerID: "u1", Nickname: name, Avatar: name}
		recap := model.TurnRecap{Word: "Jaws", Teller: p, Solvers: []model.Solver{{Player: p}}}
		return model.GameState{TellerNickname: name, TellerAvatar: name, NextTeller: p,
			Leaderboard: []model.LeaderboardEntry{entry}, Standings: []model.Standing{{LeaderboardEntry: entry}},
			Recap: recap, Gallery: []model.TurnRecap{recap}, Awards: []model.Award{{Winners: []model.Player{p}}}}
	}
	ada := state("Ada")
	if stateVersion(ada) != stateVersion(state("Zoë")) {
		t.Error("a rename reloads every page that reconnects")
	}
	if namesVersion(ada) == namesVersion(state("Zoë")) {
		t.Error("a rename missed while offline goes unnoticed")
	}
	if ada.Leaderboard[0].Nickname != "Ada" || ada.Standings[0].Nickname != "Ada" {
		t.Error("stateVersion changed the state it was given")
	}
	next := state("Ada")
	next.NextTeller.ID = "u2"
	if stateVersion(ada) == stateVersion(next) {
		t.Error("another next teller goes unnoticed")
	}
}

func TestWaitingScreen_SaysWhoLeft(t *testing.T) {
	wantOnPage(t, "first in a rematch", pageFor(t, model.GameState{WaitingForPlayers: true}), "Share the link", "!left.")

	for players, want := range map[int]string{2: "<bdi>Ann</bdi> left.", 3: "<bdi>Ann</bdi> and <bdi>Bob</bdi> left.", 4: "Everyone else left."} {
		g := newSeatGame(t, players)
		for i, name := range []string{"Ann", "Bob", "Cat"}[:players-1] {
			if err := g.rename(context.Background(), g.players[i+1], name); err != nil {
				t.Fatal(err)
			}
			g.close(g.players[i+1])
		}
		g.advance(grace)
		g.waitPaused(g.players[0])
		wantOnPage(t, want, pageFor(t, g.state(g.players[0])), want, "goes on when they return or someone else joins")
	}
}

func TestFinishedGame_StaysFinishedForEveryPage(t *testing.T) {
	w := newRtWorld(t, usecase.Timings{Turn: 100 * time.Millisecond, Pick: 100 * time.Millisecond, Gap: time.Millisecond, Rejoin: 500 * time.Millisecond, Rounds: 1})
	ann, bob := w.player(), w.player()
	game := ann.newGame()
	bob.join(game)
	live := []*rtStream{ann.connect(ann.page()), bob.connect(bob.page())}
	for _, s := range live {
		s.next("gameover")
	}

	for _, when := range []string{"after the end", "after a restart"} {
		page := ann.page()
		wantOnPage(t, when, page, "Play again")
		s := ann.connect(page)
		late := w.player()
		late.game = game
		wantOnPage(t, when+", without a seat", late.page(), "!sse-connect")
		bobIsGoneForGood := w.timings.Rejoin + 200*time.Millisecond
		time.Sleep(bobIsGoneForGood)
		for len(s.events) > 0 {
			if e := <-s.events; e.typ != "init" {
				t.Errorf("%s: event %q", when, e.typ)
			}
		}
		if ann.page() != page {
			t.Errorf("%s: page changed", when)
		}
		if w.loop.Running(strings.TrimPrefix(game, "/game/")) {
			t.Errorf("%s: game runs again", when)
		}
		w.shutdown()
		w.boot()
	}

	missedTheRematch := bob.page()
	if code, next, _ := ann.do("POST", game+"/again", nil); code != 303 || next == game || next == "" {
		t.Fatalf("rematch = %d %q", code, next)
	}
	bob.connect(missedTheRematch).next("resync")

	if code, _, _ := bob.do("POST", "/game/unknown/again", nil); code != 404 {
		t.Errorf("rematch of an unknown game: status %d, want 404", code)
	}
}

func TestFinalScreen_FollowsRenames(t *testing.T) {
	w := newRtWorld(t, usecase.Timings{Turn: 300 * time.Millisecond, Pick: 300 * time.Millisecond, Gap: time.Millisecond, Rejoin: time.Minute, Rounds: 1})
	ann, bob := w.player(), w.player()
	ann.rename("Ada", "limon")
	bob.rename("Ada", "boncuk")
	bob.join(ann.newGame())
	ann.connect(ann.page()).next("gameover")

	page := ann.page()
	wantOnPage(t, "final", page, mascot("limon")+" <bdi>Ada</bdi> (you)", mascot("boncuk")+" <bdi>Ada (2)</bdi>", "Edit me")
	live := ann.connect(page)

	const pretendATurnStillRuns = "UPDATE game_turns SET ended_at = NULL, created_at = ?"
	mustExec(t, w.db, pretendATurnStillRuns, time.Now().Add(time.Hour).UnixMicro())
	ann.rename("Zoë", "tost")
	bob.rename("Zoë", "boncuk")
	live.next("profile")
	wantOnPage(t, "renamed", ann.page(), mascot("tost")+" <bdi>Zoë</bdi> (you)", "<bdi>Zoë (2)</bdi>")

	missedTheRename := ann.connect(page)
	missedTheRename.next("init")
	if e := missedTheRename.any(); e.typ != "profile" {
		t.Errorf("got %q, want profile, which redraws only the names", e.typ)
	}
}

func TestLeaderboard_RefetchedOnlyWhenItCanChange(t *testing.T) {
	page := pageFor(t, model.GameState{TurnID: "t", Leaderboard: stillGuessing})
	_, rest, _ := strings.Cut(page, `hx-get="/game/g1/leaderboard"`)
	_, trigger, _ := strings.Cut(rest, `hx-trigger="`)
	trigger, _, _ = strings.Cut(trigger, `"`)
	for _, event := range []string{"guessed", "join", "left", "profile"} {
		if !strings.Contains(trigger, "sse:"+event+",") && !strings.HasSuffix(trigger, "sse:"+event) {
			t.Errorf("a %s event leaves the leaderboard stale: %q", event, trigger)
		}
	}
	if strings.Contains(trigger, "sse:msg") {
		t.Errorf("every chat line refetches the leaderboard, though no line changes a score: %q", trigger)
	}
}

func TestPickAndSkip_RedrawInPlaceSoTheProfileDialogKeepsItsText(t *testing.T) {
	page := pageFor(t, model.GameState{TurnID: "t", IsTeller: true, AwaitingPick: true, Leaderboard: solvedIt,
		WordOptions: []model.Word{{ID: "w1", Word: "Apple"}}})
	for _, action := range []string{"pick", "skip"} {
		_, form, found := strings.Cut(page, `action="/game/g1/`+action+`"`)
		form, _, _ = strings.Cut(form, ">")
		if !found {
			t.Fatalf("no %s form", action)
		}
		for _, attr := range []string{`hx-post="/game/g1/` + action + `"`, `hx-select=".root"`, `hx-target="closest .root"`, `hx-swap="outerHTML"`} {
			if !strings.Contains(form, attr) {
				t.Errorf("the %s form loads a whole new page: no %s", action, attr)
			}
		}
	}
}
