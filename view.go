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
	Paces    []usecase.Pace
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

	// Final screen
	Finished   bool
	Headline   string
	Standings  []model.Standing
	Spectator  bool
	NextGameID string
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

	return &htmlView{
		indexPageTemplate:       indexPageTemplate,
		gamePageTemplate:        gamePageTemplate,
		gameWordTemplate:        gameWordTemplate,
		gameHintTemplate:        gameHintTemplate,
		gameMsgTemplate:         gameMsgTemplate,
		gameLeaderboardTemplate: gameLeaderboardTemplate,
		errorPageTemplate:       errorPageTemplate,
		profileFormTemplate:     profileFormTemplate,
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

func (v *htmlView) renderProfileForm(wr io.Writer, params ProfileViewParam) error {
	return v.profileFormTemplate.Execute(wr, params)
}

func (v *htmlView) renderErrorPage(wr io.Writer, msg string) error {
	return v.errorPageTemplate.Execute(wr, msg)
}
