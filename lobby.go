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

// ownWordsID is what the word list select posts for "Your own words".
const ownWordsID = "own"

// maxOwnText is how many characters (UTF-16, as browsers count) the page sends.
// It is well over what usecase.MaxOwnWords can need.
const maxOwnText = 20_000

// lobbyForm is what the player chose for a new game.
type lobbyForm struct {
	ListID   string // empty: the first list
	Rounds   int
	Pace     string
	OwnWords string
	Error    string // what to fix in OwnWords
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

	if status != http.StatusOK { // left open otherwise, for a render error
		w.WriteHeader(status)
	}
	err = e.view.renderIndexPage(w, IndexPageViewParam{
		Title:    "Emojix!",
		Nickname: session.Nickname,
		Lists:    lists,
		Rounds:   roundChoices(form.Rounds),
		Paces:    e.paceChoices(form.Pace),
		Form:     form,

		MaxOwnText:  maxOwnText,
		MaxOwnWords: usecase.MaxOwnWords,
		Profile:     newProfileViewParam(session.Nickname, session.Avatar),
	})
	if err != nil {
		e.handleError(w, err, "failed to render template")
	}
}

// Choice is an option of a select in the lobby.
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

// PaceChoice is an option of the select for the pace.
type PaceChoice struct {
	ID, Label string
	Chosen    string // what the closed options say about it
	Selected  bool
}

func (e *webServer) paceChoices(selected string) []PaceChoice {
	choices := []PaceChoice{}
	for _, p := range usecase.Paces {
		seconds := e.emojixUsecase.TurnLength(p.ID).Round(time.Second).Seconds()
		choices = append(choices, PaceChoice{
			ID: p.ID, Label: fmt.Sprintf("%s · %.0f s", p.Name, seconds), Chosen: usecase.PaceLabel(p.ID), Selected: p.ID == selected,
		})
	}
	return choices
}
