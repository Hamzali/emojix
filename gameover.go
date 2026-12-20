package emojix

import (
	"emojix/model"
	"emojix/usecase"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"
)

func parseRounds(s string) (int, error) {
	if s == "" {
		return usecase.DefaultRounds, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, usecase.ErrInvalidRounds
	}
	return n, nil
}

func headline(standings []model.Standing) string {
	const lettersOnOneLineOfASmallPhone = 14
	var winners []string
	long := false
	for _, s := range standings {
		if s.Winner {
			winners = append(winners, strings.TrimPrefix(s.Avatar+"\u00a0"+s.Nickname, "\u00a0"))
			long = long || utf8.RuneCountInString(s.Nickname) > lettersOnOneLineOfASmallPhone
		}
	}
	switch {
	case len(winners) == 0:
		return "Nobody scored"
	case len(winners) == 1:
		return winners[0] + " wins!"
	case len(winners) == 2 && !long:
		return winners[0] + " and " + winners[1] + " tie!"
	default:
		return "It's a tie!"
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
