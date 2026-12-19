package emojix

import (
	"embed"
	"emojix/model"
	"html/template"
	"io"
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
}

type GamePageViewParam struct {
	GameID            string
	Leaderboard       []model.LeaderboardEntry
	Messages          []model.GameStateMessage
	MaskedWord        []string
	Hints             []string
	TurnStartedAt     time.Time
	TurnDuration      time.Duration
	AwaitingPick      bool
	WaitingForPlayers bool
	IsTeller          bool
	TellerNickname    string
	LetterCount       int
	WordCount         int
	WordOptions       []model.Word
	TurnEnded         bool
}

type GameWordViewParam struct {
	MaskedWord []string
}

type GameHintViewParam struct {
	Hints          []string
	IsTeller       bool
	TellerNickname string
}

type GameLeaderboardViewParam struct {
	Leaderboard []model.LeaderboardEntry
}

type GameMsgViewParam = model.GameStateMessage

type View interface {
	renderErrorPage(wr io.Writer) error

	renderIndexPage(wr io.Writer, params IndexPageViewParam) error

	renderGamePage(wr io.Writer, params GamePageViewParam) error
	renderGameWord(wr io.Writer, params GameWordViewParam) error
	renderGameHint(wr io.Writer, params GameHintViewParam) error
	renderGameMsg(wr io.Writer, params GameMsgViewParam) error
	renderGameLeaderboard(wr io.Writer, params GameLeaderboardViewParam) error
}

type htmlView struct {
	indexPageTemplate       template.Template
	gamePageTemplate        template.Template
	gameWordTemplate        template.Template
	gameHintTemplate        template.Template
	gameMsgTemplate         template.Template
	gameLeaderboardTemplate template.Template
	errorPageTemplate       template.Template
}

func NewHTMLView() View {
	indexPageTemplate := *template.Must(template.ParseFS(templateFS,
		"template/base.gohtml",
		"template/index.gohtml",
	))

	gamePageTemplate := *template.Must(template.ParseFS(templateFS,
		"template/base.gohtml",
		"template/game.gohtml",
		"template/game-msg-def.gohtml",
		"template/game-leaderboard-def.gohtml",
		"template/game-word-def.gohtml",
		"template/game-hint-def.gohtml",
	))
	gameWordTemplate := *template.Must(template.ParseFS(templateFS,
		"template/game-word.gohtml",
		"template/game-word-def.gohtml",
	))
	gameHintTemplate := *template.Must(template.ParseFS(templateFS,
		"template/game-hint.gohtml",
		"template/game-hint-def.gohtml",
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

	return &htmlView{
		indexPageTemplate:       indexPageTemplate,
		gamePageTemplate:        gamePageTemplate,
		gameWordTemplate:        gameWordTemplate,
		gameHintTemplate:        gameHintTemplate,
		gameMsgTemplate:         gameMsgTemplate,
		gameLeaderboardTemplate: gameLeaderboardTemplate,
		errorPageTemplate:       errorPageTemplate,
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

func (v *htmlView) renderErrorPage(wr io.Writer) error {
	return v.errorPageTemplate.Execute(wr, nil)
}
