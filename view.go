package emojix

import (
	"embed"
	"emojix/emoji"
	"emojix/model"
	"emojix/usecase"
	"html/template"
	"log"
	"net/http"
	"strings"
	"time"
)

//go:embed template/*.gohtml
var templateFS embed.FS

var templateFuncs = template.FuncMap{
	"avatar":        avatarHTML,
	"emoji":         emojiHTML,
	"spriteURL":     func() string { return spriteURL },
	"static":        asset,
	"mascotScripts": mascotScripts,
}

func emojiHTML(text string) template.HTML {
	safe := template.HTMLEscapeString(text)
	id, drawn := emoji.Symbol(text)
	if !drawn {
		return template.HTML(safe)
	}
	return template.HTML(`<span class="emoji"><svg width="24" height="24" aria-hidden="true"><use href="` + spriteURL + `#` + id + `"/></svg><span class="sr-only">` + safe + `</span></span>`)
}

type htmlView struct {
	index, game, failure, admin, preview *template.Template
}

func avatarHTML(id string) template.HTML {
	if !usecase.IsAvatar(id) {
		return ""
	}
	return template.HTML(`<svg class="mascot" aria-hidden="true"><use href="` + mascotsURL + `#` + id + `"/></svg>`)
}

func NewHTMLView() *htmlView {
	page := func(files ...string) *template.Template {
		return template.Must(template.New("base.gohtml").Funcs(templateFuncs).ParseFS(templateFS, append([]string{"template/base.gohtml"}, files...)...))
	}
	return &htmlView{
		index:   page("template/index.gohtml", "template/social-def.gohtml", "template/profile-form-def.gohtml"),
		game:    page("template/game.gohtml", "template/*-def.gohtml"),
		failure: page("template/error.gohtml"),
		admin:   page("template/admin.gohtml"),
		preview: page("template/preview.gohtml", "template/social-def.gohtml"),
	}
}

func (e *webServer) renderPage(w http.ResponseWriter, status int, page *template.Template, data any) {
	render(w, status, page, "base.gohtml", data)
}

func (e *webServer) renderFragment(w http.ResponseWriter, status int, name string, data any) {
	render(w, status, e.view.game, name, data)
}

func (e *webServer) fragment(name string, data any) (string, error) {
	var html strings.Builder
	err := e.view.game.ExecuteTemplate(&html, name, data)
	return html.String(), err
}

func render(w http.ResponseWriter, status int, page *template.Template, name string, data any) {
	var html strings.Builder
	if err := page.ExecuteTemplate(&html, name, data); err != nil {
		log.Printf("failed to render %s: %v", name, err)
		http.Error(w, "Something broke", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if w.Header().Get("Cache-Control") == "" {
		w.Header().Set("Cache-Control", "private, no-cache")
	}
	w.WriteHeader(status)
	_, _ = w.Write([]byte(html.String()))
}

type GamePageViewParam struct {
	model.GameState
	Now          time.Time
	Version      string
	NamesVersion string
	HintsVersion string
	MaskedWord   []string
	Invite       Invite
	Joined       bool
	NextIsMe     bool
	Headline     Headline
	Profile      ProfileViewParam
}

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

type RecapRow struct {
	model.LeaderboardEntry
	Leader           bool
	PointsForTelling int
	Solved           *model.Solver
}

func (p GamePageViewParam) RecapRows() (rows []RecapRow) {
	for _, entry := range p.Leaderboard {
		row := RecapRow{LeaderboardEntry: entry, Leader: entry.Score > 0 && entry.Score == p.Leaderboard[0].Score}
		if entry.PlayerID == p.Recap.Teller.ID {
			row.PointsForTelling = p.Recap.TellerPoints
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

func (p GamePageViewParam) RecapStays() bool {
	return p.AwaitingPick && !p.TurnEnded && p.Recap.Word != ""
}

type Story struct {
	TurnID  string
	AskedOf string
}

func (p GamePageViewParam) StoryToReactTo() *Story {
	switch {
	case p.Recap.Word != "" && p.EndReason == "":
		if p.Recap.Teller.ID == p.me().PlayerID {
			return &Story{TurnID: p.Recap.TurnID}
		}
		return &Story{TurnID: p.Recap.TurnID, AskedOf: p.Recap.Teller.Nickname}
	case !p.TurnEnded && p.Solved():
		return &Story{TurnID: p.TurnID, AskedOf: p.TellerNickname}
	}
	return nil
}

func (GamePageViewParam) Reactions() any { return usecase.Reactions }

func (p GamePageViewParam) Solved() bool {
	return p.TurnID != "" && !p.IsTeller && p.me().GuessedWord
}

func (p GamePageViewParam) MyTurnPoints() int { return p.me().TurnPoints }

func (p GamePageViewParam) Moment() string {
	switch {
	case p.Finished:
		return p.finalMoment()
	case p.MyPick():
		return "turn"
	case p.Solved():
		return "got"
	}
	return ""
}

func (p GamePageViewParam) finalMoment() string {
	moment := ""
	for _, s := range p.Standings {
		if s.Winner && s.Me {
			return "won"
		}
		if s.Winner && !p.Spectator {
			moment = "over"
		}
	}
	return moment
}

func (p GamePageViewParam) MomentID() string {
	if p.Finished {
		return p.GameID
	}
	return p.TurnID
}

func (p GamePageViewParam) LastMessageID() string {
	if len(p.Messages) == 0 {
		return ""
	}
	return p.Messages[len(p.Messages)-1].ID
}
