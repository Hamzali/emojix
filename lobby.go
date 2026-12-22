package emojix

import (
	"emojix/model"
	"emojix/usecase"
	"net/http"
)

const (
	ownWordsID                 = "own"
	maxOwnTextInUTF16          = 20_000
	maxURLEncodedBytesPerUTF16 = 9
)

type IndexPageViewParam struct {
	Lists       []model.WordList
	Form        lobbyForm
	MaxOwnText  int
	MaxOwnWords int
	Profile     ProfileViewParam
	Origin      string
}

type lobbyForm struct {
	ListID   string
	OwnWords string
	Error    string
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

	e.renderPage(w, status, e.view.index, IndexPageViewParam{
		Lists:       lists,
		Form:        form,
		MaxOwnText:  maxOwnTextInUTF16,
		MaxOwnWords: usecase.MaxOwnWords,
		Profile:     newProfileViewParam(session.Nickname, session.Avatar),
		Origin:      siteOrigin(r),
	})
}
