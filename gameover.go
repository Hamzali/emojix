package emojix

import (
	"emojix/model"
	"emojix/usecase"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"
)

// parseRounds reads the posted rounds; leaving them out means the default.
// Which numbers are allowed is up to InitGame.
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

// headline announces who won a finished game. The ranking right below it names
// everyone, so a tie stays short if it is of more than two or a name is long.
func headline(standings []model.Standing) string {
	const fits = 14 // letters on one line of a small phone, as in the names we give
	var winners []string
	long := false
	for _, s := range standings {
		if s.Winner {
			winners = append(winners, strings.TrimPrefix(s.Avatar+"\u00a0"+s.Nickname, "\u00a0"))
			long = long || utf8.RuneCountInString(s.Nickname) > fits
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
	http.Redirect(w, r, "/game/"+nextGameID, http.StatusSeeOther)
}
