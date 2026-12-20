package emojix

import (
	"bytes"
	"emojix/model"
	"strings"
	"testing"
	"time"
)

// TestNewHTMLViewParsesAllTemplates asserts that NewHTMLView parses every
// embedded template without panicking. A panic (from template.Must on a
// malformed or missing file) surfaces as a test failure here.
func TestNewHTMLViewParsesAllTemplates(t *testing.T) {
	_ = NewHTMLView()
}

// TestRenderEveryTemplate renders every View method with representative
// sample params and asserts that each render succeeds, produces a non-empty
// buffer, and contains a representative expected substring. The goal is to
// catch template shape/typo regressions in a single test, not to lock in
// exact HTML (which would couple the test to design changes).
func TestRenderEveryTemplate(t *testing.T) {
	view := NewHTMLView()

	type tc struct {
		name     string
		contains string
		render   func(buf *bytes.Buffer) error
	}
	cases := []tc{
		{
			name:     "renderErrorPage",
			contains: "Something broke",
			render: func(buf *bytes.Buffer) error {
				return view.renderErrorPage(buf, "")
			},
		},
		{
			name:     "renderIndexPage",
			contains: "<em><bdi>y</bdi></em>",
			render: func(buf *bytes.Buffer) error {
				return view.renderIndexPage(buf, IndexPageViewParam{Title: "x", Nickname: "y"})
			},
		},
		{
			name:     "renderGamePage",
			contains: "Me-nickname",
			render: func(buf *bytes.Buffer) error {
				return view.renderGamePage(buf, GamePageViewParam{
					GameID: "game-1",
					Leaderboard: []model.LeaderboardEntry{
						{PlayerID: "p1", Nickname: "Me-nickname", Me: true, GuessedWord: true, Score: 10},
						{PlayerID: "p2", Nickname: "Other-nickname", Me: false, GuessedWord: false, Score: 3},
					},
					Messages: []model.GameStateMessage{
						{Me: true, Content: "guess-1", Nickname: "Me-nickname"},
						{Me: false, Content: "guess-2", Nickname: "Other-nickname"},
					},
					MaskedWord:    []string{"_", "_", "_", "_"},
					Hints:         []string{"🐝"},
					TurnStartedAt: time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC),
					LetterCount:   4,
					WordCount:     1,
				})
			},
		},
		{
			name:     "renderGamePage status chrome",
			contains: "teller",
			render: func(buf *bytes.Buffer) error {
				return view.renderGamePage(buf, GamePageViewParam{
					GameID: "game-1",
					Leaderboard: []model.LeaderboardEntry{
						{PlayerID: "p1", Nickname: "Me-nickname", Me: true, Score: 1},
						{PlayerID: "p2", Nickname: "Announcer", Me: false, IsTeller: true, GuessedWord: true, Score: 2},
					},
					MaskedWord:    []string{"*", "*", "*", " ", "*", "*", "*", "*", "*"},
					Hints:         []string{"🍨"},
					TurnStartedAt: time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC),
					LetterCount:   8,
					WordCount:     2,
				})
			},
		},
		{
			name:     "renderGamePage waiting names teller",
			contains: "<bdi>Announcer</bdi>…",
			render: func(buf *bytes.Buffer) error {
				return view.renderGamePage(buf, GamePageViewParam{
					GameID:         "game-1",
					AwaitingPick:   true,
					IsTeller:       false,
					TellerNickname: "Announcer",
					Leaderboard: []model.LeaderboardEntry{
						{PlayerID: "p2", Nickname: "Announcer", IsTeller: true},
					},
				})
			},
		},
		{
			name:     "renderGamePageInPlaceTurnRefresh",
			contains: `hx-trigger="sse:turnended,sse:wordpicked,sse:newturn,sse:paused,sse:resync,sse:gameover,sse:playagain,guessed from:body,retry"`,
			render: func(buf *bytes.Buffer) error {
				return view.renderGamePage(buf, GamePageViewParam{GameID: "game-1"})
			},
		},
		{
			name:     "renderGamePageTurnEnded",
			contains: "Next turn",
			render: func(buf *bytes.Buffer) error {
				return view.renderGamePage(buf, GamePageViewParam{
					GameID:    "game-1",
					TurnEnded: true,
				})
			},
		},
		{
			name:     "renderGamePageTellerPicker",
			contains: `data-hint-url="/game/game-1/hint"`,
			render: func(buf *bytes.Buffer) error {
				return view.renderGamePage(buf, GamePageViewParam{
					GameID:   "game-1",
					IsTeller: true,
				})
			},
		},
		{
			name:     "renderGameWord",
			contains: "letter is-blank",
			render: func(buf *bytes.Buffer) error {
				return view.renderGameWord(buf, GameWordViewParam{MaskedWord: []string{"_", "_", "_", "_"}})
			},
		},
		{
			name:     "renderGameHint",
			contains: "<li>👨‍👩‍👧</li>",
			render: func(buf *bytes.Buffer) error {
				return view.renderGameHint(buf, GameHintViewParam{Hints: []string{"🍎", "👨‍👩‍👧"}})
			},
		},
		{
			name:     "renderGameMsg",
			contains: "hello",
			render: func(buf *bytes.Buffer) error {
				return view.renderGameMsg(buf, GameMsgViewParam{Me: true, Content: "hello", Nickname: "y"})
			},
		},
		{
			name:     "renderGameMsgSystem",
			contains: "is-system",
			render: func(buf *bytes.Buffer) error {
				return view.renderGameMsg(buf, GameMsgViewParam{
					Content: "Ada got it!", Nickname: "Ada", IsSystem: true,
				})
			},
		},
		{
			name:     "renderGameLeaderboard",
			contains: "n1",
			render: func(buf *bytes.Buffer) error {
				return view.renderGameLeaderboard(buf, GameLeaderboardViewParam{
					Leaderboard: []model.LeaderboardEntry{
						{PlayerID: "p1", Nickname: "n1", Score: 1},
						{PlayerID: "p2", Nickname: "n2", Score: 2},
					},
				})
			},
		},
		{
			name:     "renderGameLeaderboard teller badge",
			contains: "teller-badge",
			render: func(buf *bytes.Buffer) error {
				return view.renderGameLeaderboard(buf, GameLeaderboardViewParam{
					Leaderboard: []model.LeaderboardEntry{
						{PlayerID: "p1", Nickname: "n1", IsTeller: true, GuessedWord: true, Score: 1},
					},
				})
			},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := c.render(&buf); err != nil {
				t.Fatalf("%s: render returned error: %v", c.name, err)
			}
			if buf.Len() == 0 {
				t.Fatalf("%s: rendered buffer is empty", c.name)
			}
			if !strings.Contains(buf.String(), c.contains) {
				t.Fatalf("%s: rendered output missing expected substring %q\noutput:\n%s", c.name, c.contains, buf.String())
			}
		})
	}
}

func TestRenderGamePageStatusChromeDetails(t *testing.T) {
	view := NewHTMLView()
	var buf bytes.Buffer
	err := view.renderGamePage(&buf, GamePageViewParam{
		GameID: "game-1",
		Leaderboard: []model.LeaderboardEntry{
			{PlayerID: "p2", Nickname: "Announcer", IsTeller: true, GuessedWord: true, Score: 2},
		},
		MaskedWord:    []string{"*", "*", "*"},
		TurnStartedAt: time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC),
		LetterCount:   8,
		WordCount:     2,
	})
	if err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{
		"teller-badge",
		"8 letters · 2 words",
		"turn-timer-text",
		"word-meta",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}
}

// There is one box: for guesses while there is something to guess, else for chat.
func TestRenderGamePage_OneBox(t *testing.T) {
	me := func(guessed bool) []model.LeaderboardEntry {
		return []model.LeaderboardEntry{{Nickname: "Ann", Me: true, GuessedWord: guessed}}
	}
	for name, tc := range map[string]struct {
		page GamePageViewParam
		box  string // where its lines go, empty: no box
	}{
		"guessing":     {GamePageViewParam{TurnID: "t", WordCount: 2, Leaderboard: me(false)}, "guess"},
		"solved":       {GamePageViewParam{TurnID: "t", Leaderboard: me(true)}, "message"},
		"waiting":      {GamePageViewParam{WaitingForPlayers: true}, "message"},
		"picking":      {GamePageViewParam{TurnID: "t", AwaitingPick: true, Leaderboard: me(false)}, "message"},
		"between":      {GamePageViewParam{TurnID: "t", TurnEnded: true, Leaderboard: me(false)}, "message"},
		"final screen": {GamePageViewParam{Finished: true}, "message"},
		"telling":      {GamePageViewParam{TurnID: "t", IsTeller: true}, ""},
	} {
		tc.page.GameID = "g"
		var b strings.Builder
		if err := NewHTMLView().renderGamePage(&b, tc.page); err != nil {
			t.Fatal(err)
		}
		boxes := strings.Count(b.String(), `name="content"`)
		if tc.box == "" {
			if boxes != 0 {
				t.Errorf("%s: %d boxes, want none", name, boxes)
			}
			continue
		}
		if boxes != 1 || !strings.Contains(b.String(), `hx-post="/game/g/`+tc.box+`"`) {
			t.Errorf("%s: %d boxes, want one for a %s", name, boxes, tc.box)
		}
		if got := strings.Contains(b.String(), "You got it!"); got != (name == "solved") {
			t.Errorf("%s: says they got it: %v", name, got)
		}
	}
}
