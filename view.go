package emojix

import (
	"embed"
	"emojix/model"
	"emojix/usecase"
	"html/template"
	"io"
	"slices"
	"time"
)

// templateFS embeds the templates into the binary so rendering (and its
// tests) works regardless of the process working directory.
//
//go:embed template/*.gohtml
var templateFS embed.FS

type IndexPageViewParam struct {
	Title    string
	Nickname string
	Lists    []model.WordList
	Rounds   []Choice
	Paces    []PaceChoice
	Form     lobbyForm

	MaxOwnText  int
	MaxOwnWords int
	Profile     ProfileViewParam
}

type GamePageViewParam struct {
	Now               time.Time // phones may have a wrong clock
	GameID            string
	Version           string // what the page shows; see stateVersion
	NamesVersion      string
	HintsVersion      string
	TurnID            string
	Leaderboard       []model.LeaderboardEntry
	Messages          []model.GameStateMessage
	MaskedWord        []string
	Hints             []string
	TurnStartedAt     time.Time
	TurnDuration      time.Duration
	AwaitingPick      bool
	WaitingRoom       bool
	CanStart          bool
	Invite            Invite // only in the waiting room
	Joined            bool   // came to the waiting room after someone else
	WaitingForPlayers bool
	LeftPlayers       []string
	EndReason         string
	AutoPicked        bool
	CanSkip           bool
	IdleWarnAt        time.Time
	IdleAt            time.Time
	IsTeller          bool
	TellerNickname    string
	TellerAvatar      string
	LetterCount       int
	WordCount         int
	WordOptions       []model.Word
	TurnEnded         bool
	Profile           ProfileViewParam
	Round             int
	Rounds            int
	Pace              string // its label, only in the waiting room
	LastTurn          bool

	// Between turns
	Recap      model.TurnRecap
	NextTeller model.Player
	NextIsMe   bool

	// Final screen
	Finished   bool
	Headline   string
	Standings  []model.Standing
	Spectator  bool
	NextGameID string
	Gallery    []model.TurnRecap
	Awards     []model.Award
}

// MyPick is while this player has to pick a word.
func (p GamePageViewParam) MyPick() bool {
	return p.IsTeller && p.AwaitingPick && !p.TurnEnded
}

func (p GamePageViewParam) me() (me model.LeaderboardEntry) {
	for _, entry := range p.Leaderboard {
		if entry.Me {
			me = entry
		}
	}
	return me
}

// RecapRow is a player in the recap.
type RecapRow struct {
	model.LeaderboardEntry
	Leader bool
	Told   int           // points for telling
	Solved *model.Solver // nil: did not get the word
}

// RecapRows lists the players by their total, with what the turn brought them.
func (p GamePageViewParam) RecapRows() (rows []RecapRow) {
	for _, entry := range p.Leaderboard {
		row := RecapRow{LeaderboardEntry: entry, Leader: entry.Score > 0 && entry.Score == p.Leaderboard[0].Score}
		if entry.PlayerID == p.Recap.Teller.ID {
			row.Told = p.Recap.TellerPoints
		}
		for i, s := range p.Recap.Solvers {
			if s.ID == entry.PlayerID {
				row.Solved = &p.Recap.Solvers[i]
			}
		}
		rows = append(rows, row)
	}
	return rows
}

// RecapStays is while someone else picks the word of the next turn.
func (p GamePageViewParam) RecapStays() bool {
	return p.AwaitingPick && !p.TurnEnded && p.Recap.Word != ""
}

// Story is the turn to react to.
type Story struct {
	TurnID string
	Teller model.Player // without a name if it is this player
}

// Story is nil unless this player knows the story of a turn.
func (p GamePageViewParam) Story() *Story {
	switch {
	case p.Recap.Word != "" && p.EndReason == "":
		story := &Story{TurnID: p.Recap.TurnID, Teller: p.Recap.Teller}
		if story.Teller.ID == p.me().PlayerID {
			story.Teller = model.Player{}
		}
		return story
	case !p.TurnEnded && p.Solved():
		return &Story{TurnID: p.TurnID, Teller: model.Player{Nickname: p.TellerNickname}}
	}
	return nil
}

func (GamePageViewParam) Reactions() any { return usecase.Reactions }

// Solved is whether this player guessed the word of the turn.
func (p GamePageViewParam) Solved() bool {
	return p.TurnID != "" && !p.IsTeller && p.me().GuessedWord
}

// MyTurnPoints is what this player scored in the turn.
func (p GamePageViewParam) MyTurnPoints() int { return p.me().TurnPoints }

// Moment is what feel.js celebrates for this player, once per MomentID: "turn"
// (time to pick a word), "got" (guessed it), "won", or "over" (others won).
// Empty if there is nothing to celebrate.
func (p GamePageViewParam) Moment() string {
	moment := ""
	switch {
	case p.Finished:
		for _, s := range p.Standings {
			if s.Winner && s.Me {
				return "won"
			}
			if s.Winner && !p.Spectator {
				moment = "over"
			}
		}
	case p.MyPick():
		moment = "turn"
	case p.Solved():
		moment = "got"
	}
	return moment
}

// MomentID tells moments of the same kind apart.
func (p GamePageViewParam) MomentID() string {
	if p.Finished {
		return p.GameID
	}
	return p.TurnID
}

// LastMessageID is the newest chat line on the page, empty if there is none.
func (p GamePageViewParam) LastMessageID() string {
	if len(p.Messages) == 0 {
		return ""
	}
	return p.Messages[len(p.Messages)-1].ID
}

// NewestFirst is the chat as it is shown: the latest line right under the box.
func (p GamePageViewParam) NewestFirst() []model.GameStateMessage {
	lines := slices.Clone(p.Messages)
	slices.Reverse(lines)
	return lines
}

type GameWordViewParam struct {
	MaskedWord []string
}

type GameHintViewParam struct {
	GameID         string
	TurnID         string
	AutoPicked     bool
	CanSkip        bool
	IdleWarnAt     time.Time
	IdleAt         time.Time
	Hints          []string
	IsTeller       bool
	TellerNickname string
	TellerAvatar   string
}

type GameLeaderboardViewParam struct {
	Leaderboard []model.LeaderboardEntry
}

type GameMsgViewParam = model.GameStateMessage

type View interface {
	// renderErrorPage shows msg, or a generic apology when it is empty.
	renderErrorPage(wr io.Writer, msg string) error

	renderIndexPage(wr io.Writer, params IndexPageViewParam) error

	renderGamePage(wr io.Writer, params GamePageViewParam) error
	renderGameWord(wr io.Writer, params GameWordViewParam) error
	renderGameHint(wr io.Writer, params GameHintViewParam) error
	renderGameMsg(wr io.Writer, params GameMsgViewParam) error
	renderGameLeaderboard(wr io.Writer, params GameLeaderboardViewParam) error
	renderProfileForm(wr io.Writer, params ProfileViewParam) error
	renderReaction(wr io.Writer, reaction usecase.ReactionNotification) error
}

type htmlView struct {
	indexPageTemplate       template.Template
	gamePageTemplate        template.Template
	gameWordTemplate        template.Template
	gameHintTemplate        template.Template
	gameMsgTemplate         template.Template
	gameLeaderboardTemplate template.Template
	errorPageTemplate       template.Template
	profileFormTemplate     template.Template
	reactionTemplate        template.Template
}

func NewHTMLView() View {
	indexPageTemplate := *template.Must(template.ParseFS(templateFS,
		"template/base.gohtml",
		"template/index.gohtml",
		"template/profile-form-def.gohtml",
	))

	gamePageTemplate := *template.Must(template.ParseFS(templateFS,
		"template/base.gohtml",
		"template/game.gohtml",
		"template/profile-form-def.gohtml",
		"template/game-msg-def.gohtml",
		"template/game-leaderboard-def.gohtml",
		"template/game-word-def.gohtml",
		"template/game-hint-def.gohtml",
		"template/skip-turn-def.gohtml",
		"template/game-over-def.gohtml",
		"template/game-recap-def.gohtml",
		"template/reaction-def.gohtml",
		"template/waiting-room-def.gohtml",
	))
	gameWordTemplate := *template.Must(template.ParseFS(templateFS,
		"template/game-word.gohtml",
		"template/game-word-def.gohtml",
	))
	gameHintTemplate := *template.Must(template.ParseFS(templateFS,
		"template/game-hint.gohtml",
		"template/game-hint-def.gohtml",
		"template/skip-turn-def.gohtml",
	))
	gameMsgTemplate := *template.Must(template.ParseFS(templateFS,
		"template/game-msg.gohtml",
		"template/game-msg-def.gohtml",
	))
	gameLeaderboardTemplate := *template.Must(template.ParseFS(templateFS,
		"template/game-leaderboard.gohtml",
		"template/game-leaderboard-def.gohtml",
	))

	errorPageTemplate := *template.Must(template.ParseFS(templateFS,
		"template/base.gohtml",
		"template/error.gohtml",
	))

	profileFormTemplate := *template.Must(template.ParseFS(templateFS,
		"template/profile-form.gohtml",
		"template/profile-form-def.gohtml",
	))

	reactionTemplate := *template.Must(template.ParseFS(templateFS,
		"template/reaction.gohtml",
		"template/reaction-def.gohtml",
	))

	return &htmlView{
		indexPageTemplate:       indexPageTemplate,
		gamePageTemplate:        gamePageTemplate,
		gameWordTemplate:        gameWordTemplate,
		gameHintTemplate:        gameHintTemplate,
		gameMsgTemplate:         gameMsgTemplate,
		gameLeaderboardTemplate: gameLeaderboardTemplate,
		errorPageTemplate:       errorPageTemplate,
		profileFormTemplate:     profileFormTemplate,
		reactionTemplate:        reactionTemplate,
	}
}

func (v *htmlView) renderIndexPage(wr io.Writer, params IndexPageViewParam) error {
	return v.indexPageTemplate.Execute(wr, params)
}

func (v *htmlView) renderGamePage(wr io.Writer, params GamePageViewParam) error {
	return v.gamePageTemplate.Execute(wr, params)
}

func (v *htmlView) renderGameLeaderboard(wr io.Writer, params GameLeaderboardViewParam) error {
	return v.gameLeaderboardTemplate.Execute(wr, params)
}

func (v *htmlView) renderGameHint(wr io.Writer, params GameHintViewParam) error {
	return v.gameHintTemplate.Execute(wr, params)
}

func (v *htmlView) renderGameMsg(wr io.Writer, params GameMsgViewParam) error {
	return v.gameMsgTemplate.Execute(wr, params)
}

func (v *htmlView) renderGameWord(wr io.Writer, params GameWordViewParam) error {
	return v.gameWordTemplate.Execute(wr, params)
}

func (v *htmlView) renderReaction(wr io.Writer, reaction usecase.ReactionNotification) error {
	return v.reactionTemplate.Execute(wr, reaction)
}

func (v *htmlView) renderProfileForm(wr io.Writer, params ProfileViewParam) error {
	return v.profileFormTemplate.Execute(wr, params)
}

func (v *htmlView) renderErrorPage(wr io.Writer, msg string) error {
	return v.errorPageTemplate.Execute(wr, msg)
}
