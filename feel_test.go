package emojix

import (
	"context"
	"emojix/model"
	"emojix/usecase"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMoment(t *testing.T) {
	me := func(guessed bool) []model.LeaderboardEntry {
		return []model.LeaderboardEntry{{Nickname: "Ann", Me: true, GuessedWord: guessed}, {Nickname: "Bob", GuessedWord: true}}
	}
	ranked := func(iWin, anyoneWins bool) []model.Standing {
		return []model.Standing{
			{LeaderboardEntry: model.LeaderboardEntry{Nickname: "Bob"}, Winner: anyoneWins},
			{LeaderboardEntry: model.LeaderboardEntry{Nickname: "Ann", Me: true}, Winner: iWin},
		}
	}
	for name, tc := range map[string]struct {
		page GamePageViewParam
		want string
	}{
		"waiting room":        {GamePageViewParam{WaitingRoom: true, Leaderboard: me(false)}, ""},
		"my pick":             {GamePageViewParam{TurnID: "t", IsTeller: true, AwaitingPick: true, Leaderboard: me(true)}, "turn"},
		"my pick, too late":   {GamePageViewParam{TurnID: "t", IsTeller: true, AwaitingPick: true, TurnEnded: true, Leaderboard: me(true)}, ""},
		"someone else's pick": {GamePageViewParam{TurnID: "t", AwaitingPick: true, Leaderboard: me(false)}, ""},
		"telling":             {GamePageViewParam{TurnID: "t", IsTeller: true, Leaderboard: me(true)}, ""},
		"guessing":            {GamePageViewParam{TurnID: "t", Leaderboard: me(false)}, ""},
		"got it":              {GamePageViewParam{TurnID: "t", Leaderboard: me(true)}, "got"},
		"got it as the last":  {GamePageViewParam{TurnID: "t", TurnEnded: true, Leaderboard: me(true)}, "got"},
		"missed it":           {GamePageViewParam{TurnID: "t", TurnEnded: true, Leaderboard: me(false)}, ""},
		"won":                 {GamePageViewParam{Finished: true, Standings: ranked(true, false)}, "won"},
		"tied":                {GamePageViewParam{Finished: true, Standings: ranked(true, true)}, "won"},
		"others won":          {GamePageViewParam{Finished: true, Standings: ranked(false, true)}, "over"},
		"nobody scored":       {GamePageViewParam{Finished: true, Standings: ranked(false, false)}, ""},
		"only watching":       {GamePageViewParam{Finished: true, Spectator: true, Standings: ranked(false, true)}, ""},
	} {
		if got := tc.page.Moment(); got != tc.want {
			t.Errorf("%s: moment = %q, want %q", name, got, tc.want)
		}
	}
}

// getPage renders the game page that player u1 gets for a state.
func getPage(t *testing.T, gs model.GameState) string {
	t.Helper()
	uc := newMockUsecase()
	uc.GameStateFn = func(context.Context, string, string) (model.GameState, error) { return gs, nil }
	w := httptest.NewRecorder()
	newServer(uc, nil).renderWith(NewHTMLView()).Game(w, setGameID(withSession(newReq("GET", "/game/g1", nil), "u1", "nick"), "g1"))
	return w.Body.String()
}

func wantOnPage(t *testing.T, when, page string, want ...string) {
	t.Helper()
	page = strings.Join(strings.Fields(page), " ")
	for _, s := range want {
		if absent, not := strings.CutPrefix(s, "!"); not && strings.Contains(page, absent) {
			t.Errorf("%s: page has %q", when, absent)
		} else if !not && !strings.Contains(page, s) {
			t.Errorf("%s: page lacks %q", when, s)
		}
	}
}

func TestMyTurn_IsHardToMiss(t *testing.T) {
	gs := model.GameState{GameID: "g1", TurnID: "t1", AwaitingPick: true, IsTeller: true, WordOptions: []model.Word{{ID: "w", Word: "Jaws"}}}
	wantOnPage(t, "my pick", getPage(t, gs), "Your turn! · Emojix</title>", "Your turn!</h1>", `data-moment="turn" data-moment-id="t1"`, "is-my-turn")
	gs.IsTeller, gs.WordOptions = false, nil
	wantOnPage(t, "someone else's pick", getPage(t, gs), "<title>Emojix</title>", "!Your turn!", "!data-moment", "!is-my-turn\"")
}

func TestBetweenTurns(t *testing.T) {
	ann := model.Player{ID: "u1", Nickname: "Ann", Avatar: "🦊"}
	bob := model.Player{ID: "u2", Nickname: "Bob", Avatar: "🐸"}
	gs := model.GameState{GameID: "g1", TurnID: "t1", TurnEnded: true, Word: "Jaws", Round: 1, Rounds: 2, TellerNickname: "Bob", NextTeller: ann,
		Leaderboard: []model.LeaderboardEntry{{PlayerID: "u1", Nickname: "Ann", Avatar: "🦊", Me: true, Score: 40, TurnPoints: 17}, {PlayerID: "u2", Nickname: "Bob", Avatar: "🐸", IsTeller: true, Score: 25, TurnPoints: 5}},
		Recap: model.TurnRecap{Word: "Jaws", Hints: []string{"🦈", "🌊"}, Teller: bob, TellerPoints: 5,
			Solvers: []model.Solver{{Player: ann, Me: true, Points: 14, Extra: 3}}}}
	wantOnPage(t, "guessed", getPage(t, gs), ">Jaws</h1>", "<li>🦈</li><li>🌊</li>", "<bdi>Ann</bdi>", "!12 s", "+14", "first +3", "<bdi>Bob</bdi>", "+5 for each right guess",
		`<strong class="recap-total">40</strong>`, `<strong class="recap-total">25</strong>`, `value="😂"`,
		"You're next!", "Round 1 of 2", "!Nobody got it", "!data-hurry")

	gs.Recap.Solvers, gs.Recap.Hints, gs.Recap.TellerPoints, gs.NextTeller = nil, nil, 0, bob
	wantOnPage(t, "nobody", getPage(t, gs), "Nobody got it", "!hint-list", "!+0", "!for each right guess", "!You're next", "Next up:")

	gs.EndReason = usecase.EndedIdle
	wantOnPage(t, "idle", getPage(t, gs), "sent no emoji in time", ">Jaws</h1>", "!Nobody got it", "!told by", "Next up:", "!reaction-bar")
	gs.Recap.Solvers = []model.Solver{{Player: ann, Points: 15}}
	wantOnPage(t, "idle, but guessed", getPage(t, gs), "sent no emoji in time", "+15")
	gs.Recap.Solvers, gs.EndReason = nil, ""

	gs.LastTurn, gs.NextTeller = true, model.Player{}
	wantOnPage(t, "last turn", getPage(t, gs), "Final scores…", "!Next up")

	gs.LastTurn, gs.Recap, gs.AwaitingPick, gs.Word = false, model.TurnRecap{}, true, ""
	wantOnPage(t, "no word", getPage(t, gs), "pick a word in time", "Next turn…", "!Nobody got it")
	gs.EndReason = usecase.EndedSkipped
	wantOnPage(t, "skipped", getPage(t, gs), "skipped this turn", "!pick a word in time", "!Nobody got it")
}

func TestFinalScreen_GalleryAndAwards(t *testing.T) {
	ann, bob := model.Player{ID: "u1", Nickname: "Ann"}, model.Player{ID: "u2", Nickname: "Bob"}
	gs := model.GameState{GameID: "g1", Finished: true,
		Standings: []model.Standing{{LeaderboardEntry: model.LeaderboardEntry{Nickname: "Ann", Me: true, Score: 20}, Rank: 1, Winner: true}},
		Gallery: []model.TurnRecap{
			{Word: "Jaws", Hints: []string{"🦈"}, Teller: bob, Solvers: []model.Solver{{Player: ann, Points: 15}}},
			{Word: "Heat", Teller: ann},
		},
		Awards: []model.Award{{Icon: "⚡", Title: "Fastest guess", Winners: []model.Player{ann, bob}, Detail: "a word in 3 s"}},
	}
	wantOnPage(t, "final", getPage(t, gs), `data-moment="won" data-moment-id="g1"`, "Jaws", "<li>🦈</li>", "Heat", "Fastest guess", "a word in 3 s", "Sounds")

	gs.Gallery, gs.Awards = nil, nil
	wantOnPage(t, "nothing was told", getPage(t, gs), `!class="gallery`, `!class="awards`)
}

func TestHurry_OnlyForWhoHasToAct(t *testing.T) {
	me := []model.LeaderboardEntry{{Me: true}}
	done := []model.LeaderboardEntry{{Me: true, GuessedWord: true}}
	for name, tc := range map[string]struct {
		gs   model.GameState
		want string
	}{
		"guessing":            {model.GameState{TurnID: "t", Leaderboard: me}, `data-hurry="guess"`},
		"got it":              {model.GameState{TurnID: "t", Leaderboard: done}, "!data-hurry"},
		"telling":             {model.GameState{TurnID: "t", IsTeller: true, Leaderboard: done}, "!data-hurry"},
		"picking":             {model.GameState{TurnID: "t", IsTeller: true, AwaitingPick: true, Leaderboard: done}, `data-hurry="pick"`},
		"someone else's pick": {model.GameState{TurnID: "t", AwaitingPick: true, Leaderboard: me}, "!data-hurry"},
	} {
		tc.gs.GameID = "g1"
		wantOnPage(t, name, getPage(t, tc.gs), tc.want)
	}
}

// A page that shows a recap or the gallery must not be told to reload forever,
// nor because of a new name.
func TestStateVersion_IgnoresNamesInRecaps(t *testing.T) {
	state := func(name string) model.GameState {
		p := model.Player{ID: "u1", Nickname: name}
		recap := model.TurnRecap{Word: "Jaws", Teller: p, Solvers: []model.Solver{{Player: p}}}
		return model.GameState{Recap: recap, NextTeller: p, Gallery: []model.TurnRecap{recap}, Awards: []model.Award{{Winners: []model.Player{p}}}}
	}
	if stateVersion(state("Ann")) != stateVersion(state("Zoë")) {
		t.Error("a rename changes the state version")
	}
	next := state("Ann")
	next.NextTeller.ID = "u2"
	if stateVersion(state("Ann")) == stateVersion(next) {
		t.Error("another next teller goes unnoticed")
	}
}

func TestRecap_WhileSomeoneElsePicks(t *testing.T) {
	ann, bob := model.Player{ID: "u1", Nickname: "Ann"}, model.Player{ID: "u2", Nickname: "Bob"}
	gs := model.GameState{GameID: "g1", TurnID: "t2", AwaitingPick: true, TellerNickname: "Cat", TurnDuration: 20 * time.Second,
		Leaderboard: []model.LeaderboardEntry{{PlayerID: "u1", Nickname: "Ann", Me: true, Score: 40}, {PlayerID: "u2", Nickname: "Bob", Score: 25}},
		Recap:       model.TurnRecap{TurnID: "t1", Word: "Jaws", Teller: bob, TellerPoints: 5, Solvers: []model.Solver{{Player: ann, Points: 14, Extra: 3}}}}
	wantOnPage(t, "picking", getPage(t, gs), ">Jaws</h1>", "is picking a word…", `data-duration="20000"`, "+14", "first +3", `<span class="turn-points">+5</span>`,
		`name="turn-id" value="t1"`, "Did you like", "<bdi>Bob</bdi>'s story?", "!Next up", "!Waiting for", "!You got it", "!data-moment")

	gs.Recap = model.TurnRecap{}
	wantOnPage(t, "nothing told before", getPage(t, gs), "Waiting for", "!is picking", "!reaction-bar", "!is-between")
}

func TestReactionBar_AsksAboutTheStory(t *testing.T) {
	me := []model.LeaderboardEntry{{PlayerID: "u1", Nickname: "Ann", Me: true, GuessedWord: true}}
	solved := model.GameState{GameID: "g1", TurnID: "t1", TellerNickname: "Bob", Leaderboard: me}
	wantOnPage(t, "solved", getPage(t, solved), `name="turn-id" value="t1"`, "<bdi>Bob</bdi>'s story?")
	own := model.GameState{GameID: "g1", TurnID: "t1", TurnEnded: true, IsTeller: true, Leaderboard: me,
		Recap: model.TurnRecap{TurnID: "t1", Word: "Jaws", Teller: model.Player{ID: "u1", Nickname: "Ann"}}}
	wantOnPage(t, "my own story", getPage(t, own), "!Did you like")
}
