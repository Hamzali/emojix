package emojix

import (
	"cmp"
	"emojix/model"
	"emojix/usecase"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

const (
	ownWordsID                 = "own"
	maxOwnTextInUTF16          = 20_000
	maxURLEncodedBytesPerUTF16 = 9
)

type IndexPageViewParam struct {
	Lists       []model.WordList
	Rounds      []Choice
	Paces       []PaceChoice
	Form        lobbyForm
	MaxOwnText  int
	MaxOwnWords int
	Profile     ProfileViewParam
}

type lobbyForm struct {
	ListID   string
	Rounds   int
	Pace     string
	OwnWords string
	Error    string
}

func readLobbyForm(form url.Values) (lobbyForm, error) {
	rounds, err := parseRounds(form.Get("rounds"))
	return lobbyForm{ListID: form.Get("list-id"), Rounds: rounds, Pace: cmp.Or(form.Get("pace"), usecase.PaceNormal), OwnWords: form.Get("own-words")}, err
}

func (e *webServer) renderLobby(w http.ResponseWriter, r *http.Request, session Session, status int, form lobbyForm) {
	lists, err := e.emojixUsecase.ListWordLists(r.Context())
	if err != nil {
		e.handleError(w, err, "failed to load word lists")
		return
	}
	lists = append(lists, model.WordList{ID: ownWordsID, Title: "Your own words"})
	if form.ListID == "" {
		form.ListID = lists[0].ID
	}
	form.Pace = cmp.Or(form.Pace, usecase.PaceNormal)

	e.renderPage(w, status, e.view.index, IndexPageViewParam{
		Lists:       lists,
		Rounds:      roundChoices(form.Rounds),
		Paces:       e.paceChoices(form.Pace),
		Form:        form,
		MaxOwnText:  maxOwnTextInUTF16,
		MaxOwnWords: usecase.MaxOwnWords,
		Profile:     newProfileViewParam(session.Nickname, session.Avatar),
	})
}

type Choice struct {
	Value    int
	Label    string
	Selected bool
}

func roundChoices(selected int) []Choice {
	choices := []Choice{}
	for _, n := range usecase.RoundOptions {
		label := fmt.Sprint(n, " rounds")
		if n == 1 {
			label = "1 round"
		}
		choices = append(choices, Choice{Value: n, Label: label, Selected: n == selected})
	}
	return choices
}

type PaceChoice struct {
	ID, Label, LabelOnceChosen string
	Selected                   bool
}

func (e *webServer) paceChoices(selected string) []PaceChoice {
	choices := []PaceChoice{}
	for _, p := range usecase.Paces {
		seconds := e.emojixUsecase.TurnLength(p.ID).Round(time.Second).Seconds()
		choices = append(choices, PaceChoice{
			ID: p.ID, Label: fmt.Sprintf("%s · %.0f s", p.Name, seconds), LabelOnceChosen: usecase.PaceLabel(p.ID), Selected: p.ID == selected,
		})
	}
	return choices
}
