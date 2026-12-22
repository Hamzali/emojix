package emojix

import (
	"emojix/model"
	"net/http"
	"unicode/utf8"
)

type Headline struct {
	Winners []model.Standing
	Says    string
}

func headline(standings []model.Standing) Headline {
	const lettersOnOneLineOfASmallPhone = 14
	var winners []model.Standing
	long := false
	for _, s := range standings {
		if s.Winner {
			winners = append(winners, s)
			long = long || utf8.RuneCountInString(s.Nickname) > lettersOnOneLineOfASmallPhone
		}
	}
	switch {
	case len(winners) == 0:
		return Headline{Says: "Nobody scored"}
	case len(winners) == 1:
		return Headline{winners, " wins!"}
	case len(winners) == 2 && !long:
		return Headline{winners, " tie!"}
	default:
		return Headline{Says: "It's a tie!"}
	}
}

func (e *webServer) PlayAgain(w http.ResponseWriter, r *http.Request) {
	session, err := e.getSession(w, r)
	if err != nil {
		return
	}
	nextGameID, err := e.emojixUsecase.PlayAgain(r.Context(), r.PathValue("id"), session.UserID)
	if err != nil {
		e.handleError(w, err, "failed to play again")
		return
	}
	http.Redirect(w, r, gameURL(nextGameID), http.StatusSeeOther)
}
